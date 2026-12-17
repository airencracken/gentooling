package pmscheck

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestTransitionCases(t *testing.T) {
	want := map[string]string{
		"category": "app-test/probe-1.2-r3",
		"name":     "app-misc/new-probe-1.2-r3",
		"chain":    "app-test/new-probe-1.2-r3",
	}
	seen := map[string]bool{}
	for _, tc := range TransitionCases() {
		key := tc.EAPI + "/" + tc.Name
		if seen[key] || !strings.Contains("789", tc.EAPI) || len(tc.EAPI) != 1 || tc.Result != want[tc.Name] || tc.CPV != "app-misc/probe-1.2-r3" {
			t.Fatalf("unexpected %s: %s", key, tc.Result)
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
		if !strings.HasPrefix(row["ebuild"], "EAPI="+tc.EAPI+"\n") || !strings.HasSuffix(row["trace_prefix"], " 1.2 r3 1.2-r3 "+tc.CPV) {
			t.Fatalf("bad recipe or trace %s", key)
		}
		cp := "app-misc/probe"
		for line := range strings.Lines(row["profiles/updates/1Q-2026"]) {
			fields := strings.Fields(line)
			if len(fields) != 3 || fields[0] != "move" || fields[1] != cp {
				t.Fatalf("unexpected move %q", line)
			}
			cp = fields[2]
		}
		if cp+"-1.2-r3" != row["result_cpv"] {
			t.Fatalf("wrong update result %s", key)
		}
	}
	if len(seen) != 9 {
		t.Fatal(seen)
	}
	for _, tc := range InstalledStateCases() {
		if strings.Count(tc.Recipe, "STATE_ID ") != 2 {
			t.Fatalf("missing install or info identity in EAPI %s", tc.EAPI)
		}
	}
}
