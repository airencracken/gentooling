package gentooling_test

import (
	"slices"
	"testing"

	"github.com/airencracken/gentooling"
)

func TestRecordedSlotBindings(t *testing.T) {
	for suffix, want := range map[string]bool{":=": false, ":*": false, ":0=": false, ":0/1": false, ":0/1=": true, ":0/0=[ssl]": true} {
		a, err := gentooling.ParseAtom("dev-libs/example" + suffix)
		if err != nil || a.BindsSubslot() != want {
			t.Errorf("%s: %+v, %v", suffix, a, err)
		}
	}
}

func TestCompareSlots(t *testing.T) {
	candidate := gentooling.PackageID{Category: "cat", Name: "lib", Slot: "0", Version: "2", Repository: "gentoo"}
	same, moved, old, other, unrelated := candidate, candidate, candidate, candidate, candidate
	same.Subslot = "0"
	moved.Repository = "overlay"
	old.Subslot = "1"
	old.Version = "1"
	other.Slot = "2"
	unrelated.Category = "other"
	for _, tc := range []struct {
		matches []gentooling.PackageID
		want    gentooling.SlotEffect
	}{
		{nil, gentooling.SlotNew},
		{[]gentooling.PackageID{same}, gentooling.SlotInstalled},
		{[]gentooling.PackageID{moved, same}, gentooling.SlotReplacement},
		{[]gentooling.PackageID{old, moved, same}, gentooling.SubslotChange},
		{[]gentooling.PackageID{same, moved, old}, gentooling.SubslotChange},
	} {
		effect, got := gentooling.CompareSlots(candidate, append([]gentooling.PackageID{other, unrelated}, tc.matches...))
		if effect != tc.want || !slices.Equal(got, tc.matches) {
			t.Errorf("got %s, %v; want %s, %v", effect, got, tc.want, tc.matches)
		}
	}
}
