package main

import (
	"strconv"
	"strings"
)

// Keep the grammar here independent of every implementation under test.
// Three-character probes avoid accidentally forming a version suffix.
func boundaries() []vector {
	const letters = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	const alnum = letters + "0123456789"
	const base = alnum + "_"
	const common = base + "+.-"
	const extended = base + "-"
	var rows []vector
	for _, g := range []struct{ op, section, first, rest string }{
		{"category", "3.1.1", base, common},
		{"package", "3.1.2", base, base + "+-"},
		{"slot", "3.1.3", base, common},
		{"use", "3.1.4", alnum, base + "+@-"},
		{"repository", "3.1.5", base, extended},
		{"eclass", "3.1.6", letters + "_", base + ".-"},
		{"license", "3.1.7", base, common},
		{"keyword", "3.1.8", base, extended},
		{"eapi", "3.1.9", base, common},
	} {
		for b := range 128 {
			c := string(rune(b))
			for _, pos := range []struct{ s, alphabet string }{{c + "qX", g.first}, {"m" + c + "Y", g.rest}, {"eZ" + c, g.rest}} {
				rows = append(rows, vector{g.section, g.op, []string{pos.s}, strconv.FormatBool(strings.Contains(pos.alphabet, c))})
			}
		}
		rows = append(rows, vector{g.section, g.op, []string{strings.Repeat("x", 65537)}, "true"})
	}
	for _, prefix := range []string{"", "1.", "1_alpha", "1-r", "1" + strings.Repeat(".0", 4096) + ".", "1" + strings.Repeat("_rc", 4096)} {
		small := prefix + strings.Repeat("9", 5000)
		large := prefix + "1" + strings.Repeat("0", 5000)
		rows = append(rows, vector{"3.2", "version", []string{small}, "true"}, vector{"3.3", "compare", []string{small, large}, "-1"})
	}
	return rows
}
