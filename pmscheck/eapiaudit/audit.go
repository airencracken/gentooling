// Package eapiaudit checks Go consumers of EAPI identifiers for order
// comparisons and conversions that erase identity (PMS 2.1).
package eapiaudit

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

type listedPackage struct {
	ImportPath, Dir, Export string
	GoFiles, CgoFiles       []string
}

// Check examines the production packages matched by go list in dir, using
// the active build configuration. Include imported readers explicitly.
// Export data supplies type information for other dependencies.
func Check(ctx context.Context, dir string, patterns ...string) ([]string, error) {
	if len(patterns) == 0 {
		return nil, fmt.Errorf("no EAPI audit patterns")
	}
	cmd := exec.CommandContext(ctx, "go", "list", "-deps", "-export", "-json=ImportPath,Dir,Export,GoFiles,CgoFiles,DepOnly")
	cmd.Args = append(cmd.Args, patterns...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("list EAPI consumers: %w: %s", err, stderr.String())
	}
	exports := map[string]string{}
	var selected []listedPackage
	d := json.NewDecoder(bytes.NewReader(out))
	for d.More() {
		var p struct {
			listedPackage
			DepOnly bool
		}
		if err := d.Decode(&p); err != nil {
			return nil, err
		}
		exports[p.ImportPath] = p.Export
		if !p.DepOnly {
			selected = append(selected, p.listedPackage)
		}
	}
	if len(selected) == 0 {
		return nil, fmt.Errorf("no packages for EAPI audit")
	}
	fset := token.NewFileSet()
	config := types.Config{Importer: importer.ForCompiler(fset, "gc", func(path string) (io.ReadCloser, error) {
		return os.Open(exports[path])
	})}
	a := newAudit(fset)
	for _, pkg := range selected {
		if len(pkg.CgoFiles) > 0 {
			return nil, fmt.Errorf("cannot audit cgo package %s", pkg.ImportPath)
		}
		var files []*ast.File
		for _, name := range pkg.GoFiles {
			file, err := parser.ParseFile(fset, filepath.Join(pkg.Dir, name), nil, parser.SkipObjectResolution)
			if err != nil {
				return nil, err
			}
			files = append(files, file)
		}
		info := &types.Info{Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}, Types: map[ast.Expr]types.TypeAndValue{}}
		if _, err := config.Check(pkg.ImportPath, fset, files, info); err != nil {
			return nil, err
		}
		for _, file := range files {
			a.scan(file, info)
		}
	}
	return a.findings(), nil
}

// Each typed object, parameter and result position is a separate node.
// Function keys include the package path and receiver so calls from another
// package connect even when go/types loaded the declaration from export data.
type slot struct {
	object   types.Object
	function string
	index    int
}

var source = slot{function: "EAPI"}

type audit struct {
	fset  *token.FileSet
	flow  map[slot][]slot
	sinks map[slot][]string
}

func newAudit(fset *token.FileSet) *audit {
	return &audit{fset: fset, flow: map[slot][]slot{}, sinks: map[slot][]string{}}
}

func (a *audit) findings() []string {
	seen := map[slot]bool{}
	var result []string
	queue := []slot{source}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		if seen[current] {
			continue
		}
		seen[current] = true
		result = append(result, a.sinks[current]...)
		queue = append(queue, a.flow[current]...)
	}
	slices.Sort(result)
	return slices.Compact(result)
}

func identifier(name string) bool {
	switch strings.ToLower(name) {
	case "eapi", "sourceeapi", "profileeapi", "repositoryeapi", "readeapi", "readknowneapi", "readebuildeapi", "readprofileeapi", "readselectedeapi", "headereapi", "ebuildheader", "gpkgeapi", "effectiveprofileeapi":
		return true
	}
	return false
}

func callTarget(info *types.Info, expr ast.Expr) *types.Func {
	var id *ast.Ident
	switch x := ast.Unparen(expr).(type) {
	case *ast.Ident:
		id = x
	case *ast.SelectorExpr:
		id = x.Sel
	default:
		return nil
	}
	fn, _ := info.ObjectOf(id).(*types.Func)
	return fn
}

// Trace aliases, assignments, tuple returns, indexed metadata and direct
// calls. Equality, ordinary switch cases and exact table lookups are fine.
func value(info *types.Info, expr ast.Expr, index int) slot {
	switch x := ast.Unparen(expr).(type) {
	case *ast.Ident:
		if identifier(x.Name) {
			return source
		}
		if obj := info.ObjectOf(x); obj != nil {
			return slot{object: obj}
		}
	case *ast.SelectorExpr:
		return value(info, x.Sel, index)
	case *ast.IndexExpr:
		if k := info.Types[x.Index].Value; k != nil && k.ExactString() == `"EAPI"` {
			return source
		}
	case *ast.CallExpr:
		if fn := callTarget(info, x.Fun); fn != nil {
			if index == 0 && identifier(fn.Name()) {
				return source
			}
			if fn.FullName() == "strings.TrimSuffix" && len(x.Args) == 2 {
				return value(info, x.Args[0], 0)
			}
			return slot{function: fn.FullName(), index: -1 - index}
		}
		if info.Types[x.Fun].IsType() && len(x.Args) == 1 {
			return value(info, x.Args[0], 0)
		}
	}
	return slot{}
}

func (a *audit) edge(from, to slot) {
	if from != (slot{}) && to != (slot{}) && from != to {
		a.flow[from] = append(a.flow[from], to)
	}
}

func (a *audit) scan(file *ast.File, info *types.Info) {
	assign := func(from []ast.Expr, to []slot) {
		for i, dst := range to {
			if i < len(from) {
				a.edge(value(info, from[i], 0), dst)
			} else if len(from) == 1 {
				if _, ok := info.TypeOf(from[0]).(*types.Tuple); ok {
					a.edge(value(info, from[0], i), dst)
				}
			}
		}
	}
	flag := func(arg ast.Expr, pos token.Pos, op string) {
		key := value(info, arg, 0)
		if key != (slot{}) {
			a.sinks[key] = append(a.sinks[key], fmt.Sprintf("%s: EAPI used with %s", a.fset.Position(pos), op))
		}
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		f := info.Defs[fn.Name].(*types.Func)
		sig := f.Type().(*types.Signature)
		for i := 0; i < sig.Params().Len(); i++ {
			p := sig.Params().At(i)
			dst := slot{object: p}
			a.edge(slot{function: f.FullName(), index: i}, dst)
			if identifier(p.Name()) || f.Name() == "Lookup" && f.Pkg().Name() == "eapi" || i == 0 && (f.Name() == "LookupEAPI" || f.Name() == "KnownEAPI") {
				a.edge(source, dst)
			}
		}
		var returns []slot
		for i := 0; i < sig.Results().Len(); i++ {
			dst := slot{function: f.FullName(), index: -1 - i}
			returns = append(returns, dst)
			a.edge(slot{object: sig.Results().At(i)}, dst)
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.AssignStmt:
				var dst []slot
				for _, e := range x.Lhs {
					dst = append(dst, value(info, e, 0))
				}
				assign(x.Rhs, dst)
			case *ast.ValueSpec:
				var dst []slot
				for _, id := range x.Names {
					dst = append(dst, value(info, id, 0))
				}
				assign(x.Values, dst)
			case *ast.ReturnStmt:
				if identifier(f.Name()) && len(x.Results) > 0 {
					a.edge(source, value(info, x.Results[0], 0))
				}
				assign(x.Results, returns)
			case *ast.BinaryExpr:
				switch x.Op {
				case token.LSS, token.LEQ, token.GTR, token.GEQ:
					flag(x.X, x.Pos(), x.Op.String())
					flag(x.Y, x.Pos(), x.Op.String())
				}
			case *ast.CallExpr:
				callee := callTarget(info, x.Fun)
				if callee == nil {
					break
				}
				name := callee.FullName()
				for i, arg := range x.Args {
					a.edge(value(info, arg, 0), slot{function: name, index: i})
					switch name {
					case "strconv.Atoi", "strconv.ParseInt", "strconv.ParseUint", "strconv.ParseFloat", "strings.Compare", "cmp.Compare", "strings.EqualFold", "strings.TrimSpace", "strings.ToLower", "strings.ToUpper", "strings.HasPrefix", "strings.HasSuffix", "bytes.Compare":
						flag(arg, x.Pos(), name)
					}
				}
			}
			return true
		})
	}
}
