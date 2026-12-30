package gentooling_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/airencracken/gentooling"
)

func TestKeywordHistory(t *testing.T) {
	var history gentooling.KeywordHistory
	first := gentooling.PackageID{Category: "cat", Name: "tool", Version: "1", Repository: "repo", Slot: "0", Subslot: "1"}
	raw := []string{"amd64", "~arm64", "amd64", "-*"}
	for _, id := range []gentooling.PackageID{first,
		{Category: "other", Name: "tool", Version: "1", Repository: "repo", Slot: "0"},
		{Category: "cat", Name: "other", Version: "1", Repository: "repo", Slot: "0"},
		{Category: "cat", Name: "tool", Version: "1", Repository: "other", Slot: "0"},
		{Category: "cat", Name: "tool", Version: "1", Repository: "repo", Slot: "1"},
	} {
		got := history.Add(id, raw)
		if got.Previous != (gentooling.PackageID{}) || got.Added != nil || got.Removed != nil {
			t.Fatal(got)
		}
	}
	raw[1] = "mutated"
	next := first
	next.Version, next.Subslot = "2-r1", "2"
	got := history.Add(next, []string{"-*", "arm64", "~amd64", "arm64"})
	if got.Previous != first || !slices.Equal(got.Added, []string{"arm64", "~amd64"}) || !slices.Equal(got.Removed, []string{"amd64", "~arm64"}) {
		t.Fatal(got)
	}
	got.Added[0] = "mutated"
	last := next
	last.Version = "3"
	if got := history.Add(last, []string{"~amd64", "arm64", "-*"}); got.Previous != next || len(got.Added)+len(got.Removed) != 0 {
		t.Fatal(got)
	}
}

func TestEffectiveKeywords(t *testing.T) {
	raw := []string{"amd64", "~arm64", "-amd64", "-*", "x86", "x86", "amd64"}
	original := slices.Clone(raw)
	got, err := gentooling.EffectiveKeywords(raw)
	if err != nil || !slices.Equal(got, []string{"~arm64", "x86", "amd64"}) {
		t.Fatal(got, err)
	}
	got[0] = "changed"
	if !slices.Equal(raw, original) {
		t.Fatal(raw)
	}
	for _, invalid := range []string{"", "~bad!", "**", "-~amd64"} {
		if got, err := gentooling.EffectiveKeywords([]string{"amd64", invalid}); got != nil || !errors.Is(err, gentooling.ErrInvalidData) {
			t.Fatal(got, err)
		}
	}
}
