package pmscheck

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestHandoffCases(t *testing.T) {
	seen := map[string]bool{}
	for _, tc := range HandoffCases() {
		key := tc.EAPI + "/" + tc.First
		if seen[key] || !strings.HasPrefix(tc.Recipe, "EAPI="+tc.EAPI+"\n") {
			t.Fatalf("invalid or duplicate case %s", key)
		}
		seen[key] = true
		data, err := json.Marshal(tc)
		if err != nil {
			t.Fatal(err)
		}
		var row map[string]string
		if err := json.Unmarshal(data, &row); err != nil {
			t.Fatal(err)
		}
		if row["eapi"] != tc.EAPI || row["first"] != tc.First || row["ebuild"] != tc.Recipe ||
			row["second"] != (map[string]string{"arise": "emerge", "emerge": "arise"})[tc.First] ||
			row["profiles/updates/1Q-2026"] != "move app-misc/handoff app-test/moved-handoff\n" {
			t.Fatalf("bad export for %s", key)
		}
	}
	for _, key := range []string{"7/arise", "7/emerge", "8/arise", "8/emerge", "9/arise", "9/emerge"} {
		if !seen[key] {
			t.Errorf("missing %s", key)
		}
	}
	if len(seen) != 6 {
		t.Fatal("unexpected matrix size")
	}
}

func TestPkgcoreHandoffCases(t *testing.T) {
	got := PkgcoreHandoffCases()
	want := HandoffCases()
	if len(got) != len(want) {
		t.Fatal("incomplete pkgcore matrix")
	}
	for i, row := range want {
		if row.First == "emerge" {
			row.First = "pmerge"
		} else {
			row.Second = "pmerge"
		}
		if got[i] != row {
			t.Fatalf("unexpected fixture %d", i)
		}
	}
}
