package pmscheck

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestRetryCases(t *testing.T) {
	seen := map[string]bool{}
	for _, tc := range RetryCases() {
		key := tc.EAPI + "/" + tc.StopAfter
		if seen[key] || len(tc.Phases) != 12 || !strings.Contains(tc.Incoming+tc.Previous, tc.StopAfter+"()") {
			t.Fatalf("invalid probe %s", key)
		}
		seen[key] = true
		raw, err := json.Marshal(tc)
		if err != nil {
			t.Fatal(err)
		}
		var back RetryCase
		if err := json.Unmarshal(raw, &back); err != nil || !reflect.DeepEqual(tc, back) {
			t.Fatalf("round trip %s: %v", key, err)
		}
	}
	if len(seen) != 36 {
		t.Fatalf("incomplete cases: %d", len(seen))
	}
}
