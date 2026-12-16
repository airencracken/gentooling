package main

import (
	"regexp"
	"strings"

	"github.com/airencracken/gentooling"
	"github.com/airencracken/gentooling/pmscheck"
)

func profileVectors() []vector {
	var rows []vector
	for _, tc := range pmscheck.ProfileCases() {
		mode := "tokens"
		if tc.Literal {
			mode = "literal"
		}
		args := append([]string{mode, tc.Key}, tc.Layers...)
		rows = append(rows, vector{"5.3.1", "profile-stack", args, pmscheck.ProfileAnswer(tc.Literal, tc.Want)})
	}
	return rows
}

var profileName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)

func validProfileVector(row vector) bool {
	if len(row.Args) < 3 || (row.Args[0] != "tokens" && row.Args[0] != "literal") ||
		!profileName.MatchString(row.Args[1]) || !strings.HasPrefix(row.Want, "value=") {
		return false
	}
	for _, layer := range row.Args[2:] {
		name, _, ok := strings.Cut(layer, "=")
		if !ok || !profileName.MatchString(name) {
			return false
		}
	}
	return true
}

func profileAnswer(args []string) string {
	d := gentooling.NewProfileDefaults(map[string]string{})
	for _, layer := range args[2:] {
		name, value, _ := strings.Cut(layer, "=")
		d.Assign(name, value)
	}
	return pmscheck.ProfileAnswer(args[0] == "literal", d.Assign("OBSERVED", "$"+args[1]))
}
