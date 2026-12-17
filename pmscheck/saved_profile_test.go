package pmscheck

import (
	"strings"
	"testing"
)

func TestSavedProfileCases(t *testing.T) {
	cases := SavedProfileCases()
	if len(cases) != 3 {
		t.Fatal("missing EAPI")
	}
	for i, tc := range cases {
		api := []string{"7", "8", "9"}[i]
		if tc.EAPI != api || !strings.HasPrefix(tc.Recipe, "EAPI="+api+"\n") || strings.Contains(tc.CurrentDefaults, "PROFILE_PROBE") {
			t.Fatalf("invalid fixture %s", api)
		}
		want := "build exported original"
		if api == "9" {
			want = "build shell original"
		}
		lines := strings.Split(strings.TrimSpace(tc.Initial+tc.Trace), "\n")
		if len(lines) != 5 {
			t.Fatal(lines)
		}
		for j, phase := range []string{"install", "preinst", "postinst", "prerm", "postrm"} {
			if lines[j] != phase+" "+want {
				t.Errorf("%s: %s", api, lines[j])
			}
		}
	}
}
