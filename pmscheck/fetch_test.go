package pmscheck

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestFetchCases(t *testing.T) {
	seen := map[string]bool{}
	for _, tc := range FetchCases() {
		id := tc.EAPI + "/" + tc.Name
		if seen[id] || !strings.Contains(tc.Mirror, "{server}") {
			t.Fatal(id)
		}
		seen[id] = true
		raw, err := json.Marshal(tc)
		if err != nil {
			t.Fatal(err)
		}
		var back FetchCase
		if err := json.Unmarshal(raw, &back); err != nil || !reflect.DeepEqual(tc, back) {
			t.Fatalf("%s round trip: %v", id, err)
		}
		got := map[string]bool{}
		for _, path := range tc.Requests {
			if !strings.HasPrefix(path, "/") || strings.Contains(path, "forbidden") {
				t.Fatal(id, path)
			}
			if content, ok := tc.Responses[path]; ok {
				got[content] = true
			}
		}
		for name, body := range tc.Files {
			if tc.Manifest[name] != body || (!got[body] && tc.Initial[name] != body) {
				t.Fatal(id, name)
			}
		}
		switch tc.Outcome {
		case "ok":
			if len(tc.Files) == 0 {
				t.Fatal(id)
			}
		case "failure":
			if len(tc.Requests) == 0 || len(tc.Files) > 0 {
				t.Fatal(id)
			}
		case "invalid", "manual":
			if len(tc.Requests) > 0 || len(tc.Files) > 0 {
				t.Fatal(id)
			}
		default:
			t.Fatal(id)
		}
	}
	if len(seen) != 42 {
		t.Fatal(len(seen))
	}
}
