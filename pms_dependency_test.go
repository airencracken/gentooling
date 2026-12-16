package gentooling

import (
	"errors"
	"testing"
)

func TestPMSProviderConstraints(t *testing.T) {
	for _, tc := range []struct {
		input, slot, subslot            string
		caller, declared, enabled, want bool
	}{
		{"cat/pkg:2/2", "2", "", false, false, false, true},
		{"cat/pkg:2/2=", "2", "", false, false, false, true},
		{"cat/pkg:2/2=", "2", "3", false, false, false, false},
		{"cat/pkg:2", "", "", false, false, false, false},
		{"cat/pkg[!x?]", "", "", false, true, false, true},
		{"cat/pkg[!x?]", "", "", false, true, true, false},
		{"cat/pkg[!x(-)?]", "", "", false, false, true, true},
		{"cat/pkg[!x(+)?]", "", "", false, false, false, false},
		{"cat/pkg[x?,!x?]", "", "", false, true, true, false},
		{"cat/pkg[x?,!x?]", "", "", true, true, true, true},
		{"cat/pkg[x,-x]", "", "", true, true, true, false},
	} {
		a, err := ParseAtom(tc.input)
		if err != nil || a.String() != tc.input {
			t.Errorf("%s: %v (%v)", tc.input, a, err)
			continue
		}
		id := PackageID{Category: "cat", Name: "pkg", Version: "1", Slot: tc.slot, Subslot: tc.subslot}
		state := UseState{Declared: map[string]bool{"x": tc.declared}, Enabled: map[string]bool{"x": tc.enabled}, Caller: map[string]bool{"x": tc.caller}}
		if got, err := a.Matches(id, state); err != nil || got != tc.want {
			t.Errorf("%+v got %v (%v)", tc, got, err)
		}
	}
	for _, bad := range []string{"cat/pkg[x,x(+)?]", "cat/pkg[x(-),!x(+)?]"} {
		if _, err := ParseAtom(bad); !errors.Is(err, ErrInvalidData) {
			t.Errorf("%s: %v", bad, err)
		}
	}
}

func TestPMSSourceAtomContext(t *testing.T) {
	for _, raw := range []string{"cat/pkg:0/1=", "cat/pkg::gentoo", "cat/pkg:0/1=::gentoo[x]"} {
		if _, err := ParseSourceAtom(raw); !errors.Is(err, ErrInvalidData) {
			t.Errorf("source %s: %v", raw, err)
		}
		if _, err := ParseAtom(raw); err != nil {
			t.Errorf("query %s: %v", raw, err)
		}
	}
	for _, raw := range []string{"cat/pkg:0/1[x,x]", "cat/pkg:0=[x(+),x(+)]", "cat/pkg:=[x?,!x?]"} {
		if a, err := ParseSourceAtom(raw); err != nil || a.String() != raw {
			t.Errorf("%s: %v %v", raw, a, err)
		}
	}
}
