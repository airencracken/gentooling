package main

import (
	"strconv"
	"strings"
)

// Expected values are Boolean formulas over the inputs. They do not use
// any parser. Keep the first eight shapes in sync with Arise's original
// cross-manager comparison for a common baseline.
func groupCases() []vector {
	var rows []vector
	add := func(section, op string, want bool, args ...string) {
		rows = append(rows, vector{section, op, args, strconv.FormatBool(want)})
	}
	for bits := range 32 {
		a, b, c, d, e := bits&1 != 0, bits&2 != 0, bits&4 != 0, bits&8 != 0, bits&16 != 0
		flags := selection(bits, "a", "b", "c", "d", "e")
		for _, tc := range []struct {
			terms   string
			matches []bool
		}{
			{"a b !c", []bool{a, b, !c}},
			{"a? ( b !c ) !b? ( d ) e", []bool{a && b && !c, !b && d, e}},
			{"a? ( b ) !c? ( d e )", []bool{a && b, !c && d && e}},
			{"( a b ) ( c !d ) e", []bool{a && b, c && !d, e}},
			{"a? ( b? ( c ) ) d", []bool{a && (!b || c), d}},
			{"( a? ( b ) ) c", []bool{!a || b, c}},
			{"|| ( a b ) ^^ ( c d ) !e", []bool{a || b, c != d, !e}},
			{"?? ( a b ) c? ( d ) !e", []bool{!a || !b, c && d, !e}},
		} {
			n := 0
			for _, matched := range tc.matches {
				if matched {
					n++
				}
			}
			add("8.2.3", "required-use", n > 0, "|| ( "+tc.terms+" )", "a b c d e", flags)
			add("8.2.4", "required-use", n == 1, "^^ ( "+tc.terms+" )", "a b c d e", flags)
			add("8.2.5", "required-use", n <= 1, "?? ( "+tc.terms+" )", "a b c d e", flags)
		}
		use, accepted := selection(bits, "a", "b"), selection(bits>>2, "MIT", "BSD", "ISC")
		for _, tc := range []struct {
			section, expr string
			want          bool
		}{
			{"8.2.1", "MIT ( BSD ISC )", c && d && e},
			{"8.2.2", "a? ( MIT !b? ( BSD ) ) ISC", (!a || c && (b || d)) && e},
			{"8.2.3", "|| ( a? ( MIT ) !b? ( BSD ) )", a && c || !b && d},
			{"8.2.3", "|| ( a? ( MIT BSD ) ISC )", a && c && d || e},
			{"8.2.3", "|| ( a? ( b? ( MIT ) ) BSD )", a && (!b || c) || d},
			{"8.2.3", "|| ( ( a? ( MIT ) ) BSD )", !a || c || d},
			{"8.2.3", "|| ( ( MIT || ( BSD ISC ) ) !a? ( BSD ) )", c && (d || e) || !a && d},
			{"8.2.3", "|| ( a? ( || ( b? ( MIT ) ) ) ISC )", a && b && c || e},
		} {
			add(tc.section, "license-match", tc.want, tc.expr, "a b", use, accepted)
		}
	}
	for _, kind := range []string{"required-use-syntax", "license-syntax"} {
		for _, raw := range []string{"", "a", "a? ( b )", "!a? ( b )", "|| ( a ( b a ) )", "a\t!b? (\na\n)"} {
			add("8.2", kind, true, raw, "a b")
		}
		for _, raw := range []string{"( )", "|| ( )", "a? ( )", "a? (b )", "( a)", "||( a b )", "a ? ( b )", "( a", "a )", "a?", "||", "!!a? ( b )", "_a? ( b )", "a? ( missing? ( b ) )", "|| ( a !b? ( -bad ) )", "a\x00b"} {
			add("8.2", kind, false, raw, "a b")
		}
		for _, raw := range []string{"^^ ( a b )", "?? ( a b )", "!a", "a? ( !b )"} {
			add("8.2", kind, kind == "required-use-syntax", raw, "a b")
		}
		for _, raw := range []string{"_a", "GPL-2.0+", "a? ( missing )", "|| ( a missing )"} {
			add("8.2", kind, kind == "license-syntax", raw, "a b")
		}
	}
	// A repository needs every named file, regardless of which USE
	// conditions or license alternatives happen to match on this host.
	for bits := range 8 {
		files := selection(bits, "MIT", "BSD", "ISC")
		for _, tc := range []struct {
			expr     string
			required int
		}{
			{"MIT", 1},
			{"MIT MIT BSD", 3},
			{"|| ( MIT BSD )", 3},
			{"a? ( MIT !b? ( ISC ) )", 5},
			{"|| ( a? ( MIT BSD ) !a? ( ISC ) )", 7},
		} {
			add("7.3", "license-files", bits&tc.required == tc.required, tc.expr, "a b", files)
		}
	}
	add("7.3", "license-files", true, "", "", "")
	add("7.3", "license-files", false, "MIT", "", "mit")
	add("7.3", "license-files", false, "GPL-2", "", "GPL-2+")
	add("7.3", "license-files", true, "GPL-2+ _custom", "", "_custom GPL-2+")
	return rows
}

func selection(bits int, names ...string) string {
	var selected []string
	for i, name := range names {
		if bits&(1<<i) != 0 {
			selected = append(selected, name)
		}
	}
	return strings.Join(selected, " ")
}
