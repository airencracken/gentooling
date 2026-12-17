package pmscheck_test

import (
	"testing"

	"github.com/airencracken/gentooling"
	"github.com/airencracken/gentooling/pmscheck"
)

func TestUseDependencyCases(t *testing.T) {
	if pmscheck.UseDependencyCases("10") != nil {
		t.Fatal("unsupported EAPI")
	}
	id := gentooling.PackageID{Category: "cat", Name: "pkg", Version: "1", Slot: "0"}
	for _, api := range []string{"7", "8", "9"} {
		cases := pmscheck.UseDependencyCases(api)
		if len(cases) != 126 {
			t.Fatalf("EAPI %s: %d probes", api, len(cases))
		}
		for _, tc := range cases {
			a, err := gentooling.ParseSourceAtom(tc.Atom)
			if err != nil {
				t.Fatal(err)
			}
			got, err := a.Matches(id, gentooling.UseState{
				Declared: map[string]bool{"x": tc.Provider != "absent"},
				Enabled:  map[string]bool{"x": tc.Provider == "on"},
				Caller:   map[string]bool{"x": tc.Caller},
			})
			if err != nil || got != tc.Want {
				t.Errorf("%+v: got %v, %v", tc, got, err)
			}
		}
	}
}
