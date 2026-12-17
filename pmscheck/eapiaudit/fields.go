package eapiaudit

import (
	"go/ast"
	"go/token"
	"go/types"
)

// Keep the EAPI distinct from a version, build ID or path in the same
// metadata record. A range or variable subscript may read any stored key.
func mapKey(info *analysisInfo, e ast.Expr) string {
	if k := info.Types[e].Value; k != nil {
		return "[" + k.ExactString() + "]"
	}
	if len(info.keys(e)) > 0 {
		return localKey(e)
	}
	return "*"
}

func (s slot) member(name string) slot {
	if s != (slot{}) {
		s.field = name
	}
	return s
}

func (a *audit) projectFields() {
	seen := map[slot]bool{}
	var queue []slot
	for s := range a.reverse {
		if s.field != "" {
			queue = append(queue, s)
		}
	}
	for len(queue) > 0 {
		s := queue[0]
		queue = queue[1:]
		if seen[s] {
			continue
		}
		seen[s] = true
		base := s.member("")
		if s.field[0] == '[' {
			a.edge(s, base.member("*"))
		}
		for _, next := range a.flow[base] {
			if next.field != "" || next == source {
				continue
			}
			dst := next.member(s.field)
			a.edge(s, dst)
			queue = append(queue, dst)
		}
	}
}

type analysisInfo struct {
	*types.Info
	ranges   map[types.Object][]string
	presence map[*ast.CallExpr]bool
}

func (info *analysisInfo) keys(e ast.Expr) []string {
	if id, ok := ast.Unparen(e).(*ast.Ident); ok {
		return info.ranges[info.ObjectOf(id)]
	}
	return nil
}

// A loop over an explicit list of dependency field names cannot select a
// sibling EAPI field. Give up this refinement if the variable can change.
func (info *analysisInfo) recordKeys(loop *ast.RangeStmt) {
	id, ok := loop.Value.(*ast.Ident)
	lit, literal := loop.X.(*ast.CompositeLit)
	if !ok || !literal || loop.Tok != token.DEFINE {
		return
	}
	if _, ok := info.TypeOf(lit).Underlying().(*types.Slice); !ok {
		return
	}
	var keys []string
	for _, element := range lit.Elts {
		if info.Types[element].Value == nil {
			return
		}
		keys = append(keys, mapKey(info, element))
	}
	obj := info.ObjectOf(id)
	ast.Inspect(loop.Body, func(n ast.Node) bool {
		var writes []ast.Expr
		switch x := n.(type) {
		case *ast.AssignStmt:
			writes = x.Lhs
		case *ast.UnaryExpr:
			if x.Op == token.AND {
				writes = []ast.Expr{x.X}
			}
		case *ast.RangeStmt:
			writes = []ast.Expr{x.Key, x.Value}
		case *ast.IncDecStmt:
			writes = []ast.Expr{x.X}
		}
		for _, e := range writes {
			if name, ok := ast.Unparen(e).(*ast.Ident); ok && info.ObjectOf(name) == obj {
				keys = nil
				return false
			}
		}
		return true
	})
	if len(keys) > 0 {
		info.ranges[obj] = keys
	}
}
