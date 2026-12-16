package pmscheck

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRemovalToolCases(t *testing.T) {
	cases := RemovalToolCases()
	seen := make(map[string]bool)
	for _, tc := range cases {
		raw, err := json.Marshal(tc)
		if err != nil {
			t.Fatal(err)
		}
		var out map[string]json.RawMessage
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
		key := tc.EAPI + "/" + tc.Name
		if seen[key] || (tc.EAPI != "8" && tc.EAPI != "9") || (tc.Name != "present" && tc.Name != "absent") {
			t.Fatalf("bad case %s", key)
		}
		seen[key] = true
		for _, file := range []string{"app-misc/pms-tool/pms-tool-1.ebuild", "app-misc/pms-client/pms-client-1.ebuild"} {
			var text string
			if err := json.Unmarshal(out[file], &text); err != nil || !strings.HasPrefix(text, "EAPI="+tc.EAPI+"\n") {
				t.Fatalf("%s: %s: %v", key, file, err)
			}
		}
		var trace string
		if err := json.Unmarshal(out["var/tmp/pms-removal-trace"], &trace); err != nil || strings.Count(trace, "\n") != 4 || strings.Contains(trace, "absent") != tc.RemoveTool {
			t.Fatalf("%s trace %q: %v", key, trace, err)
		}
	}
	if len(seen) != 4 {
		t.Fatalf("incomplete coverage %v", seen)
	}
}
