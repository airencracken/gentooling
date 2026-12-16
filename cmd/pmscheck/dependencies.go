package main

import (
	"strconv"
	"strings"
)

// These tables describe outcomes independently of either parser. Each USE
// row is indexed by the caller (off, on). "*" means no active restriction.
var useRules = []struct{ template, required string }{
	{"x", "11"}, {"-x", "00"}, {"x?", "*1"}, {"!x?", "0*"},
	{"x=", "01"}, {"!x=", "10"},
}

func dependencies() []vector {
	var rows []vector
	add := func(section, op string, want bool, args ...string) {
		rows = append(rows, vector{section, op, args, strconv.FormatBool(want)})
	}
	for _, rule := range useRules {
		for _, fallback := range []struct {
			spelling string
			value    byte
		}{{"", '-'}, {"(+)", '1'}, {"(-)", '0'}} {
			query := "cat/pkg[" + strings.Replace(rule.template, "x", "x"+fallback.spelling, 1) + "]"
			for caller, flags := range []string{"", "x"} {
				need := rule.required[caller]
				for _, state := range []struct {
					declared, enabled string
					value             byte
				}{
					{"x", "", '0'}, {"x", "x", '1'}, {"", "", fallback.value},
				} {
					// Distinguish match semantics from preflight validation.
					// Don't score an inactive condition on an undeclared
					// flag with no default, where the stage matters.
					if need == '*' && state.value == '-' {
						continue
					}
					add("8.3.4", "use-match", need == '*' || need == state.value, query, state.declared, state.enabled, flags)
				}
			}
		}
	}
	// Every ordered pair, first on one flag, then on independent flags.
	for _, left := range useRules {
		for _, right := range useRules {
			for _, independent := range []bool{false, true} {
				domain := "x"
				names := []string{"", "x"}
				second := right.template
				if independent {
					domain = "x y"
					names = []string{"", "x", "y", "x y"}
					second = strings.Replace(second, "x", "y", 1)
				}
				query := "cat/pkg[" + left.template + "," + second + "]"
				for c, caller := range names {
					for p, provider := range names {
						i, j := c, p
						if independent {
							i, j = c>>1, p>>1
						}
						want := accepts(left.required[c&1], p&1) && accepts(right.required[i], j)
						add("8.3.4", "use-match", want, query, domain, provider, caller)
					}
				}
			}
		}
	}
	for _, rule := range []struct{ constraint, matches string }{
		{"", "11111"}, {":*", "11111"}, {":=", "11111"},
		{":2", "11100"}, {":2=", "11100"},
		{":2/2", "11000"}, {":2/2=", "11000"},
		{":2/3", "00100"}, {":2/3=", "00100"}, {":3/2", "00001"},
	} {
		for i, slot := range []string{"2", "2/2", "2/3", "3", "3/2"} {
			add("8.3.3", "slot-match", rule.matches[i] == '1', "cat/pkg"+rule.constraint, slot)
		}
	}
	for _, group := range []struct {
		section  string
		valid    bool
		suffixes []string
	}{
		{"8.3.3", true, []string{":2", ":2/3", ":*", ":=", ":2=", ":2/3[x]", ":2=[x]"}},
		{"8.3.3", false, []string{":", ":/2", ":2/", ":2/3/4", ":2*", ":2/3*", ":*2", ":2/3=", ":2/3=[x]", ":==", ":*=", ":=2", ":2/=", ":2=-", ":2:3", "[x]:2"}},
		{"8.3.4", true, []string{"[x,x]", "[x,-x]", "[x?,!x?]", "[x(+),x(+)]", "[x,-y,z?,!w(-)=]", "[c++,a@b]"}},
		{"8.3.4", false, []string{"[]", "[x,]", "[,x]", "[x,,y]", "[x][y]", "[x", "[!x]", "[-x?]", "[-x=]", "[x?(+)]", "[x=(-)]", "[x(+)(-)]", "[x??]", "[!x?=]", "[+x]", "[_x]", "[x, y]", "[x\x00]"}},
	} {
		for _, suffix := range group.suffixes {
			add(group.section, "source-atom", group.valid, "cat/pkg"+suffix)
		}
	}
	return rows
}

func accepts(required byte, value int) bool {
	return required == '*' || required == '0'+byte(value)
}

func flagSet(raw string) map[string]bool {
	flags := make(map[string]bool)
	for name := range strings.FieldsSeq(raw) {
		flags[name] = true
	}
	return flags
}
