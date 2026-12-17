package eapiaudit

import (
	"go/ast"
	"go/token"
	"go/types"
)

// An indirect call is connected only to values reaching its callee or
// interface receiver. Matching every method with the same name would
// incorrectly flag ordinary version comparisons.
type methodValue struct {
	receiver slot
	method   *types.Func
}

type indirect struct {
	target  slot
	args    []slot
	results int
	key     string
	pos     token.Pos
}

func (a *audit) call(x *ast.CallExpr, info *analysisInfo) {
	if info.Types[x.Fun].IsType() || info.presence[x] {
		return
	}
	if id, ok := x.Fun.(*ast.Ident); ok {
		if b, ok := info.ObjectOf(id).(*types.Builtin); ok {
			if b.Name() == "append" {
				for _, arg := range x.Args {
					a.edge(a.input(info, arg, 0), value(info, x, 0))
				}
			}
			return
		}
	}
	c := indirect{pos: x.Pos()}
	for _, arg := range x.Args {
		c.args = append(c.args, a.input(info, arg, 0))
		if tuple, ok := info.TypeOf(arg).(*types.Tuple); ok {
			for i := 1; i < tuple.Len(); i++ {
				c.args = append(c.args, a.input(info, arg, i))
			}
		}
	}
	if fn := direct(info, x.Fun); fn != nil {
		a.bind(c, fn.FullName())
		return
	}
	c.target = value(info, x.Fun, 0)
	if c.target == (slot{}) {
		return
	}
	c.key = localKey(x)
	c.results = 1
	if tuple, ok := info.TypeOf(x).(*types.Tuple); ok {
		c.results = tuple.Len()
	}
	a.calls = append(a.calls, c)
}

func (a *audit) bind(c indirect, name string) {
	for i, arg := range c.args {
		a.edge(arg, slot{function: name, index: i})
		switch name {
		case "strconv.Atoi", "strconv.ParseInt", "strconv.ParseUint", "strconv.ParseFloat", "strings.Compare", "cmp.Compare", "cmp.Less", "sort.Strings", "slices.Sort", "slices.Compare", "strings.EqualFold", "strings.TrimSpace", "strings.ToLower", "strings.ToUpper", "strings.HasPrefix", "strings.HasSuffix", "bytes.Compare":
			a.flag(arg, c.pos, name)
		}
	}
	for i := 0; i < c.results; i++ {
		a.edge(slot{function: name, index: -1 - i}, slot{function: c.key, index: -1 - i})
	}
}

func (a *audit) target(method *types.Func, s slot) string {
	if method != nil {
		if t := a.concrete[s]; t != nil {
			obj, _, _ := types.LookupFieldOrMethod(t, false, method.Pkg(), method.Name())
			if fn, ok := obj.(*types.Func); ok {
				return fn.FullName()
			}
		}
		return ""
	}
	if fn, ok := s.object.(*types.Func); ok {
		return fn.FullName()
	}
	if s.literal {
		return s.function
	}
	return ""
}

// A callback may itself return another callback. Resolve to a fixed point
// and connect each distinct call site and target only once.
func (a *audit) resolveCalls() {
	type binding struct {
		pos  token.Pos
		name string
	}
	bound := map[binding]bool{}
	for {
		a.projectFields()
		before := len(bound)
		for _, c := range a.calls {
			pending := []methodValue{{receiver: c.target}}
			seen := map[methodValue]bool{}
			for len(pending) != 0 {
				step := pending[0]
				s := step.receiver
				pending = pending[1:]
				if seen[step] || s == source {
					continue
				}
				seen[step] = true
				if m, ok := a.methods[s]; ok {
					pending = append(pending, m)
				}
				name := a.target(step.method, s)
				key := binding{c.pos, name}
				if name != "" && !bound[key] {
					bound[key] = true
					a.bind(c, name)
				}
				for _, prev := range a.reverse[s] {
					pending = append(pending, methodValue{prev, step.method})
				}
			}
		}
		if len(bound) == before {
			return
		}
	}
}

// An immediate blank-field check consumes a boolean, not a normalized
// identifier. A stored result or comparison with a nonempty string remains
// a finding. This is useful for required fields in multi-key records.
func (info *analysisInfo) presenceCheck(expr, other ast.Expr) {
	c, ok := ast.Unparen(expr).(*ast.CallExpr)
	if !ok {
		return
	}
	if v := info.Types[other].Value; v == nil || v.ExactString() != `""` {
		return
	}
	if f := direct(info, c.Fun); f != nil && f.FullName() == "strings.TrimSpace" {
		info.presence[c] = true
	}
}
