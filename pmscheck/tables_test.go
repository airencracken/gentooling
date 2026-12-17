package pmscheck

import (
	"strings"
	"testing"
)

func TestTableValues(t *testing.T) {
	const header = "EAPI\tTable\tRow\tColumn\tValue\tEvidence\n"
	const row = "8\t12.3\tEAPI\thasq\tYes\treject\n"
	v, err := ReadTableValues(strings.NewReader(header + row))
	if err != nil {
		t.Fatal(err)
	}
	ok := Observation{Cell{"8", "12.3", "EAPI", "hasq"}, "Yes", "observed"}
	if err := v.Verify([]Observation{ok}); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{header, header + row + row, row, header + "8\t12.3\n", header + strings.Replace(row, "Yes", "", 1)} {
		if _, err := ReadTableValues(strings.NewReader(text)); err == nil {
			t.Errorf("accepted %q", text)
		}
	}
	for _, bad := range [][]Observation{nil, {ok, ok}, {{ok.Cell, "No", "observed"}}, {{ok.Cell, "Yes", "skip"}}, {{Cell{"7", "12.3", "EAPI", "hasq"}, "Yes", "observed"}}} {
		if v.Verify(bad) == nil {
			t.Errorf("accepted %v", bad)
		}
	}
}
