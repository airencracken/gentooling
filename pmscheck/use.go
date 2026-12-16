package pmscheck

import "strings"

// UseChoice describes a REQUIRED_USE selection for EAPIs 7–9.
// Matched counts matching immediate children of the outer operator.
type UseChoice struct {
	Section, Expression, IUSE, Use string
	Matched                        int
	Want                           bool
}

func choices(terms, use string, n int) []UseChoice {
	const iuse = "a b c d e"
	return []UseChoice{
		{"8.2.3", "|| ( " + terms + " )", iuse, use, n, n > 0},
		{"8.2.4", "^^ ( " + terms + " )", iuse, use, n, n == 1},
		{"8.2.5", "?? ( " + terms + " )", iuse, use, n, n <= 1},
	}
}

func selected(bits int) string {
	var flags []string
	for i, flag := range []string{"a", "b", "c", "d", "e"} {
		if bits&(1<<i) != 0 {
			flags = append(flags, flag)
		}
	}
	return strings.Join(flags, " ")
}

// UseChoices enumerates the original eight shapes across all five flags.
// The truth tables are independent of the expression parser.
func UseChoices() []UseChoice {
	var rows []UseChoice
	for bits := range 32 {
		a, b, c, d, e := bits&1 != 0, bits&2 != 0, bits&4 != 0, bits&8 != 0, bits&16 != 0
		flags := selected(bits)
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
			rows = append(rows, choices(tc.terms, flags, n)...)
		}
	}
	return rows
}

// DirectUseChoices removes the explicit all-of wrapper from ( a? ( b ) ) c.
// An inactive direct conditional contributes zero. With the wrapper the
// all-of child matches when a is off. Flags d and e stay disabled.
func DirectUseChoices() []UseChoice {
	var rows []UseChoice
	for bits := range 8 {
		n := 0
		if bits&3 == 3 {
			n++
		}
		if bits&4 != 0 {
			n++
		}
		rows = append(rows, choices("a? ( b ) c", selected(bits), n)...)
	}
	return rows
}
