package pmscheck

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestInstalledStateCases(t *testing.T) {
	cases := InstalledStateCases()
	var apis []string
	for _, tc := range cases {
		apis = append(apis, tc.EAPI)
		data, err := json.Marshal(tc)
		if err != nil {
			t.Fatal(err)
		}
		var file map[string]json.RawMessage
		if err := json.Unmarshal(data, &file); err != nil {
			t.Fatal(err)
		}
		for _, path := range []string{"app-misc/probe/probe-1.ebuild", "app-misc/probe/probe-2.ebuild", "eclass/savedstate.eclass", "var/tmp/state-trace", "info_line"} {
			var text string
			if err := json.Unmarshal(file[path], &text); err != nil || text == "" {
				t.Fatalf("EAPI %s missing %s: %v", tc.EAPI, path, err)
			}
			if strings.HasSuffix(path, ".ebuild") && !strings.HasPrefix(text, "EAPI="+tc.EAPI+"\n") {
				t.Fatalf("wrong EAPI for %s", path)
			}
		}
		var settings map[string]string
		if err := json.Unmarshal(file["current_only"], &settings); err != nil || len(settings) == 0 {
			t.Fatalf("no configuration change: %v", err)
		}
		for key := range settings {
			if !strings.Contains(tc.Eclass, key) {
				t.Fatalf("%s is not tested by the saved eclass", key)
			}
		}
	}
	if !reflect.DeepEqual(apis, []string{"7", "8", "9"}) {
		t.Fatalf("covered %v", apis)
	}
}
