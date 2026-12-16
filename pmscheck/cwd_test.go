package pmscheck

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestWorkingDirectoryCases(t *testing.T) {
	if len(WorkingDirectoryCases("future")) != 0 {
		t.Fatal("unsupported EAPI produced fixtures")
	}
	for _, api := range []string{"7", "8", "9"} {
		seen := map[string]bool{}
		counts := map[string]int{}
		for _, tc := range WorkingDirectoryCases(api) {
			if tc.Name == "" || seen[tc.Name] || tc.EAPI != api || !strings.HasPrefix(tc.Ebuild, "EAPI="+api+"\n") {
				t.Fatalf("bad case %s/%s", api, tc.Name)
			}
			seen[tc.Name] = true
			counts[tc.Want]++
			buf, err := json.Marshal(tc)
			if err != nil {
				t.Fatal(err)
			}
			var decoded WorkingDirectoryCase
			if err := json.Unmarshal(buf, &decoded); err != nil || !reflect.DeepEqual(tc, decoded) {
				t.Fatalf("round trip %s/%s: %v", api, tc.Name, err)
			}
		}
		if !reflect.DeepEqual(counts, map[string]int{"WORKDIR": 3, "S": 2, "reject": 8}) {
			t.Fatalf("EAPI %s coverage %v", api, counts)
		}
	}
}
