package pmscheck

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestBlockCases(t *testing.T) {
	if BlockCases("unknown") != nil {
		t.Fatal("unknown EAPI generated fixtures")
	}
	for _, api := range []string{"7", "8", "9"} {
		seen := map[string]bool{}
		for _, tc := range BlockCases(api) {
			if tc.EAPI != api || seen[tc.Name] || tc.Name == "" || tc.Field == "IDEPEND" && api == "7" {
				t.Fatalf("invalid fixture %+v", tc)
			}
			seen[tc.Name] = true
			if tc.Before != "" && (!strings.Contains(tc.Expression, "!!") || tc.Expect != "upgrade" && tc.Expect != "remove") {
				t.Fatalf("unexpected barrier %+v", tc)
			}
			b, err := json.Marshal(tc)
			if err != nil {
				t.Fatal(err)
			}
			var decoded BlockCase
			if err = json.Unmarshal(b, &decoded); err != nil || !reflect.DeepEqual(tc, decoded) {
				t.Fatalf("round trip %+v: %v", tc, err)
			}
		}
		want := 15
		if api == "7" {
			want = 14
		}
		if len(seen) != want {
			t.Fatalf("EAPI %s: %d cases", api, len(seen))
		}
	}
}
