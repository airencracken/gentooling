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
		info := &types.Info{Selections: map[*ast.SelectorExpr]*types.Selection{}, Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}, Types: map[ast.Expr]types.TypeAndValue{}}
		if _, err := config.Check(pkg.ImportPath, fset, files, info); err != nil {
			return nil, err
		}
		for _, file := range files {
			fileInfo := &analysisInfo{Info: info, ranges: map[types.Object][]string{}, presence: map[*ast.CallExpr]bool{}}
			a.body(file, fileInfo, "", nil)
		}
	}
	a.resolveCalls()
	return a.findings(), nil
}

// Each typed object, parameter and result position is a separate node.
// Function keys include the package path and receiver so calls from another
// package connect even when go/types loaded the declaration from export data.
type slot struct {
	object   types.Object
	function string
	index    int
	field    string
	literal  bool
}

var source = slot{function: "EAPI"}

type audit struct {
	fset     *token.FileSet
	flow     map[slot][]slot
	sinks    map[slot][]string
	reverse  map[slot][]slot
	calls    []indirect
	concrete map[slot]types.Type
	methods  map[slot]methodValue
}

func newAudit(fset *token.FileSet) *audit {
	return &audit{
		fset: fset, flow: map[slot][]slot{}, reverse: map[slot][]slot{},
		sinks: map[slot][]string{}, concrete: map[slot]types.Type{}, methods: map[slot]methodValue{},
	}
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

func callTarget(info *analysisInfo, expr ast.Expr) *types.Func {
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
func value(info *analysisInfo, expr ast.Expr, index int) slot {
	switch x := ast.Unparen(expr).(type) {
	case *ast.Ident:
		if identifier(x.Name) {
			return source
		}
		if obj := info.ObjectOf(x); obj != nil {
			return slot{object: obj}
		}
	case *ast.SelectorExpr:
		if sel := info.Selections[x]; sel != nil && sel.Kind() == types.MethodVal && types.IsInterface(sel.Recv()) {
			return slot{function: localKey(x)}
		}
		if sel := info.Selections[x]; sel != nil && sel.Kind() == types.FieldVal && !identifier(x.Sel.Name) {
			base := value(info, x.X, 0)
			if base != (slot{}) && base.field == "" {
				return base.member("." + x.Sel.Name)
			}
		}
		return value(info, x.Sel, index)
	case *ast.FuncLit:
		return slot{function: localKey(x), literal: true}
	case *ast.UnaryExpr:
		if x.Op == token.AND {
			return value(info, x.X, 0)
		}
	case *ast.CompositeLit:
		return slot{function: localKey(x)}
	case *ast.TypeAssertExpr:
		if index == 0 {
			return value(info, x.X, 0)
		}
	case *ast.IndexListExpr:
		return value(info, x.X, index)
	case *ast.IndexExpr:
		if index != 0 {
			return slot{}
		}
		if k := info.Types[x.Index].Value; k != nil && k.ExactString() == `"EAPI"` {
			return source
		}
		if t := info.TypeOf(x.X); t != nil {
			switch t.Underlying().(type) {
			case *types.Map:
				return value(info, x.X, 0).member(mapKey(info, x.Index))
			case *types.Array, *types.Slice, *types.Signature:
				return value(info, x.X, 0)
			}
		}
	case *ast.CallExpr:
		if fn := direct(info, x.Fun); fn != nil {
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
		return slot{function: localKey(x), index: -1 - index}
	}
	return slot{}
}

func (a *audit) edge(from, to slot) {
	if from != (slot{}) && to != (slot{}) && from != to && !slices.Contains(a.flow[from], to) {
		a.flow[from] = append(a.flow[from], to)
		a.reverse[to] = append(a.reverse[to], from)
	}
}

func localKey(x ast.Node) string { return fmt.Sprintf("@%d", x.Pos()) }

func direct(info *analysisInfo, expr ast.Expr) *types.Func {
	switch x := ast.Unparen(expr).(type) {
	case *ast.IndexExpr:
		return direct(info, x.X)
	case *ast.IndexListExpr:
		return direct(info, x.X)
	case *ast.SelectorExpr:
		if sel := info.Selections[x]; sel != nil && types.IsInterface(sel.Recv()) {
			return nil
		}
	}
	return callTarget(info, expr)
}

func (a *audit) input(info *analysisInfo, e ast.Expr, index int) slot {
	key := value(info, e, index)
	t := info.TypeOf(e)
	if tuple, ok := t.(*types.Tuple); ok && index < tuple.Len() {
		t = tuple.At(index).Type()
	}
	if key != (slot{}) && key != source && t != nil && !types.IsInterface(t) {
		switch types.Unalias(t).(type) {
		case *types.Pointer, *types.Named:
			a.concrete[key] = t
		}
	}
	return key
}

// Visit each function separately. Returns in a closure belong to its own
// signature even when it captures variables from an enclosing function.
func (a *audit) body(node ast.Node, info *analysisInfo, name string, sig *types.Signature) {
	var returns []slot
	if sig != nil {
		for i := 0; i < sig.Params().Len(); i++ {
			p := sig.Params().At(i)
			dst := slot{object: p}
			a.edge(slot{function: name, index: i}, dst)
			if identifier(p.Name()) || i == 0 && (strings.HasSuffix(name, ".LookupEAPI") || strings.HasSuffix(name, ".KnownEAPI")) {
				a.edge(source, dst)
			}
		}
		for i := 0; i < sig.Results().Len(); i++ {
			result := sig.Results().At(i)
			dst := slot{function: name, index: -1 - i}
			returns = append(returns, dst)
			a.edge(slot{object: result}, dst)
		}
	}
	assign := func(from []ast.Expr, to []slot) {
		for i, dst := range to {
			if i < len(from) {
				a.edge(a.input(info, from[i], 0), dst)
			} else if len(from) == 1 {
				if _, ok := info.TypeOf(from[0]).(*types.Tuple); ok {
					a.edge(a.input(info, from[0], i), dst)
				}
			}
		}
	}
	ast.Inspect(node, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncDecl:
			if x.Body != nil {
				fn, ok := info.Defs[x.Name].(*types.Func)
				if !ok {
					return false
				}
				sig := fn.Type().(*types.Signature)
				a.body(x.Body, info, fn.FullName(), sig)
				if fn.Name() == "Lookup" && fn.Pkg().Name() == "eapi" {
					for i := 0; i < sig.Params().Len(); i++ {
						a.edge(source, slot{object: sig.Params().At(i)})
					}
				}
				if identifier(fn.Name()) {
					a.edge(source, slot{function: fn.FullName(), index: -1})
				}
			}
			return false
		case *ast.FuncLit:
			key := localKey(x)
			a.body(x.Body, info, key, info.TypeOf(x).(*types.Signature))
			return false
		case *ast.SelectorExpr:
			if sel := info.Selections[x]; sel != nil && sel.Kind() == types.MethodVal && types.IsInterface(sel.Recv()) {
				a.methods[value(info, x, 0)] = methodValue{a.input(info, x.X, 0), sel.Obj().(*types.Func)}
			}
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
			if len(x.Results) > 0 && identifier(name[strings.LastIndex(name, ".")+1:]) {
				a.edge(source, value(info, x.Results[0], 0))
			}
			assign(x.Results, returns)
		case *ast.IndexExpr:
			if keys := info.keys(x.Index); len(keys) > 0 {
				if _, ok := info.TypeOf(x.X).Underlying().(*types.Map); ok {
					for _, key := range keys {
						from := value(info, x.X, 0).member(key)
						if key == `["EAPI"]` {
							from = source
						}
						a.edge(from, value(info, x, 0))
					}
				}
			}
		case *ast.RangeStmt:
			info.recordKeys(x)
			if x.Value != nil {
				switch info.TypeOf(x.X).Underlying().(type) {
				case *types.Map:
					a.edge(value(info, x.X, 0).member("*"), value(info, x.Value, 0))
				case *types.Slice, *types.Array:
					a.edge(value(info, x.X, 0), value(info, x.Value, 0))
				}
			}
		case *ast.CompositeLit:
			switch t := info.TypeOf(x).Underlying().(type) {
			case *types.Map:
				for _, element := range x.Elts {
					kv := element.(*ast.KeyValueExpr)
					a.edge(a.input(info, kv.Value, 0), value(info, x, 0).member(mapKey(info, kv.Key)))
				}
			case *types.Array, *types.Slice:
				for _, element := range x.Elts {
					if kv, ok := element.(*ast.KeyValueExpr); ok {
						element = kv.Value
					}
					a.edge(a.input(info, element, 0), value(info, x, 0))
				}
			case *types.Struct:
				for i, e := range x.Elts {
					if kv, ok := e.(*ast.KeyValueExpr); ok {
						a.edge(a.input(info, kv.Value, 0), value(info, x, 0).member("."+kv.Key.(*ast.Ident).Name))
					} else {
						a.edge(a.input(info, e, 0), value(info, x, 0).member("."+t.Field(i).Name()))
					}
				}
			}
		case *ast.BinaryExpr:
			if x.Op == token.EQL || x.Op == token.NEQ {
				info.presenceCheck(x.X, x.Y)
				info.presenceCheck(x.Y, x.X)
			}
			switch x.Op {
			case token.LSS, token.LEQ, token.GTR, token.GEQ:
				for _, arg := range []ast.Expr{x.X, x.Y} {
					a.flag(value(info, arg, 0), x.Pos(), x.Op.String())
				}
			}
		case *ast.CallExpr:
			a.call(x, info)
		}
		return true
	})
}

func (a *audit) flag(key slot, pos token.Pos, op string) {
	if key != (slot{}) {
		a.sinks[key] = append(a.sinks[key], fmt.Sprintf("%s: EAPI used with %s", a.fset.Position(pos), op))
	}
}
