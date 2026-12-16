package pmscheck

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestEnvironmentCases(t *testing.T) {
	if len(EnvironmentCases("future")) != 0 {
		t.Fatal("unknown EAPI generated executable fixtures")
	}
	for _, api := range []string{"7", "8", "9"} {
		cases := EnvironmentCases(api)
		seen := map[string]bool{}
		for _, tc := range cases {
			if tc.Name == "" || seen[tc.Name] || tc.EAPI != api || tc.ProfileEAPI == api || tc.Section == "" || !strings.HasPrefix(tc.Ebuild, "EAPI="+api+"\n") || !strings.Contains(tc.Ebuild, "PMS_ENV_OK") {
				t.Fatalf("invalid %s fixture %q", api, tc.Name)
			}
			seen[tc.Name] = true
			b, err := json.Marshal(tc)
			if err != nil {
				t.Fatal(err)
			}
			var decoded EnvironmentCase
			if err := json.Unmarshal(b, &decoded); err != nil || !reflect.DeepEqual(tc, decoded) {
				t.Fatalf("round trip %s: %v", tc.Name, err)
			}
			for key := range tc.Eclasses {
				tc.Eclasses[key] = "changed"
			}
		}
		if len(seen) != 8 {
			t.Errorf("EAPI %s: %d fixtures", api, len(seen))
		}
		for _, tc := range EnvironmentCases(api) {
			for _, v := range tc.Eclasses {
				if v == "changed" {
					t.Fatal("fixtures share mutable eclass state")
				}
			}
		}
	}
}
