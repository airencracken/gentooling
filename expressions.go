package gentooling

import (
	"fmt"
	"strings"
)

// RequiredUse is a validated REQUIRED_USE expression for EAPIs 7–9.
// The zero value is an empty expression. Parsed values can be shared.
type RequiredUse struct{ code []instruction }

// LicenseExpression is a validated LICENSE expression for EAPIs 7–9.
// The zero value is an empty expression. Parsed values can be shared.
type LicenseExpression struct{ code []instruction }

// ParseRequiredUse checks every flag reference, including inactive branches.
// Pass the keys of IUSE_EFFECTIVE as declared, or nil to check syntax alone.
// Map values are ignored. No reference to the map is retained.
func ParseRequiredUse(raw string, declared map[string]bool) (RequiredUse, error) {
	code, err := parseExpression(raw, declared, false)
	return RequiredUse{code}, err
}

// ParseLicense checks LICENSE syntax and conditional flags as in ParseRequiredUse.
// The caller checks that license names exist in the appropriate repository.
func ParseLicense(raw string, declared map[string]bool) (LicenseExpression, error) {
	code, err := parseExpression(raw, declared, true)
	return LicenseExpression{code}, err
}

// Matches evaluates a concrete USE selection. A missing key is disabled.
func (r RequiredUse) Matches(enabled map[string]bool) bool {
	return matchesExpression(r.code, enabled, enabled)
}

// Names returns the distinct license names in first appearance order.
// Use it to look up every file required by PMS 7.3 and 4.5, including
// inactive USE branches and unselected alternatives. The caller owns the slice.
func (l LicenseExpression) Names() []string {
	var names []string
	seen := make(map[string]bool)
	for _, item := range l.code {
		if item.op == leaf && !seen[item.name] {
			seen[item.name] = true
			names = append(names, item.name)
		}
	}
	return names
}

// Matches evaluates LICENSE with an explicit set of accepted license names.
// The caller expands groups, resets and wildcards into final decisions first.
func (l LicenseExpression) Matches(enabled, accepted map[string]bool) bool {
	return matchesExpression(l.code, enabled, accepted)
}

type operation uint8

const (
	leaf operation = iota
	all
	anyOf
	exactlyOne
	atMostOne
	conditional
	endGroup
)

type instruction struct {
	name    string
	op      operation
	negated bool
}

// Record paired opening and closing instructions. Both parsing and matching
// use an explicit stack so nested metadata cannot exhaust the Go call stack.
func parseExpression(raw string, domain map[string]bool, license bool) ([]instruction, error) {
	var code []instruction
	depth := 0
	var pending instruction
	for token := range strings.FieldsSeq(raw) {
		if pending.op != leaf && token != "(" {
			return nil, fmt.Errorf("%w: expected '(' before %.96q", ErrInvalidData, token)
		}
		var item instruction
		switch token {
		case "(":
			item, pending = pending, instruction{}
			if item.op == leaf {
				item.op = all
			}
			depth++
		case ")":
			if depth == 0 || (code[len(code)-1].op != leaf && code[len(code)-1].op != endGroup) {
				return nil, fmt.Errorf("%w: unexpected ')' or empty group", ErrInvalidData)
			}
			item.op = endGroup
			depth--
		case "||":
			pending.op = anyOf
			continue
		case "^^", "??":
			if license {
				return nil, fmt.Errorf("%w: %s in LICENSE", ErrInvalidData, token)
			}
			pending.op = exactlyOne
			if token == "??" {
				pending.op = atMostOne
			}
			continue
		default:
			name, guard := strings.CutSuffix(token, "?")
			if !guard && license {
				if !ValidLicenseName(token) {
					return nil, fmt.Errorf("%w: license name %.96q", ErrInvalidData, token)
				}
				item.name = token
				break
			}
			item.name, item.negated = strings.CutPrefix(name, "!")
			if !ValidUseName(item.name) {
				return nil, fmt.Errorf("%w: flag %.96q", ErrInvalidData, token)
			}
			if _, ok := domain[item.name]; domain != nil && !ok {
				return nil, fmt.Errorf("%w: %.96q absent from IUSE_EFFECTIVE", ErrInvalidData, item.name)
			}
			if guard {
				item.op = conditional
				pending = item
				continue
			}
		}
		code = append(code, item)
	}
	if depth != 0 || pending.op != leaf {
		return nil, fmt.Errorf("%w: incomplete group", ErrInvalidData)
	}
	return code, nil
}

type expressionGroup struct {
	op             operation
	matched, total int
}

func (g expressionGroup) satisfied() bool {
	switch g.op {
	case anyOf:
		return g.matched > 0
	case exactlyOne:
		return g.matched == 1
	case atMostOne:
		return g.matched <= 1
	default:
		return g.matched == g.total
	}
}

func matchesExpression(code []instruction, enabled, leaves map[string]bool) bool {
	stack := []expressionGroup{{op: all}}
	skip := 0
	for _, item := range code {
		if skip > 0 {
			switch item.op {
			case leaf:
			case endGroup:
				skip--
			default:
				skip++
			}
			continue
		}
		var match bool
		switch item.op {
		case leaf:
			match = leaves[item.name] != item.negated
		case endGroup:
			match = stack[len(stack)-1].satisfied()
			stack = stack[:len(stack)-1]
		default:
			// Only an inactive immediate conditional disappears. Other
			// groups still contribute one result even with zero active terms.
			if item.op == conditional && enabled[item.name] == item.negated {
				skip = 1
				continue
			}
			stack = append(stack, expressionGroup{op: item.op})
			continue
		}
		g := &stack[len(stack)-1]
		g.total++
		if match {
			g.matched++
		}
	}
	return stack[0].satisfied()
}
