package pmscheck

import (
	"os/exec"
	"strings"
	"testing"
)

func TestCommandStatusCases(t *testing.T) {
	cases := CommandStatusCases()
	if len(cases) != 3 {
		t.Fatal("missing EAPI")
	}
	for i, api := range []string{"7", "8", "9"} {
		tc := cases[i]
		if tc.EAPI != api || !strings.HasPrefix(tc.Recipe, "EAPI="+api+"\n") {
			t.Fatalf("wrong fixture for %s", api)
		}
		if out, err := exec.Command("bash", "--noprofile", "--norc", "-n", "-c", tc.Recipe).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v %s", api, err, out)
		}
		if strings.Contains(tc.Recipe, "assert") != (api != "9") || strings.Contains(tc.Recipe, "pipestatus") != (api == "9") {
			t.Fatalf("wrong pipeline helper for %s", api)
		}
		if !strings.HasPrefix(tc.Want, "37\nentered\n42\nvia xargs\n") || !strings.HasSuffix(tc.Want, "\n") {
			t.Fatal(tc.Want)
		}
	}
}
