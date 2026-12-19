package gentooling_test

import (
	"slices"
	"testing"

	"github.com/airencracken/gentooling"
)

func TestCompareBuilds(t *testing.T) {
	local := gentooling.BuildProfile{USE: []string{"foo", "bar", "-bar", "foo", "-off"}, Settings: map[string]string{
		"CFLAGS": " -march=native -O2 ", "CHOST": "target", "ABI": "amd64", "LDFLAGS": "-la -lb",
	}}
	candidate := gentooling.BuildProfile{USE: []string{"+bar", "foo", "-foo", "baz", "-off"}, Settings: map[string]string{
		"CFLAGS": "-march=x86-64 -O2", "CHOST": "target", "RUSTFLAGS": "", "LDFLAGS": "-lb -la",
	}}
	diff := gentooling.CompareBuilds(local, candidate)
	if !slices.Equal(diff.USEChanges, []string{"+bar", "+baz", "-foo"}) {
		t.Fatal(diff.USEChanges)
	}
	want := []gentooling.BuildDifference{
		{Name: "ABI", Local: "amd64", Status: gentooling.BuildUnknown},
		{Name: "CFLAGS", Local: "-march=native -O2", Candidate: "-march=x86-64 -O2", Status: gentooling.BuildChanged},
		{Name: "CHOST", Local: "target", Candidate: "target", Status: gentooling.BuildEqual},
		{Name: "LDFLAGS", Local: "-la -lb", Candidate: "-lb -la", Status: gentooling.BuildChanged},
		{Name: "RUSTFLAGS", Status: gentooling.BuildUnknown},
	}
	if !slices.Equal(diff.Settings, want) {
		t.Fatal(diff.Settings)
	}
	if local.Settings["CFLAGS"] != " -march=native -O2 " || local.USE[0] != "foo" {
		t.Fatal("changed input")
	}
	if again := gentooling.CompareBuilds(local, local); len(again.USEChanges) != 0 {
		t.Fatal(again)
	}
}
