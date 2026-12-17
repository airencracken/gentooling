package pmscheck

import (
	"strings"
	"testing"
)

func TestPhaseOrderCases(t *testing.T) {
	for _, api := range []string{"7", "8", "9"} {
		cases := PhaseOrderCases(api)
		if len(cases) != 3 {
			t.Fatal("incomplete test policies")
		}
		for _, tc := range cases {
			test := tc.Tests && !strings.Contains(tc.Recipe, "RESTRICT=test")
			n := strings.Count(strings.Join(tc.Trace, "\n"), " src_test")
			if !strings.HasPrefix(tc.Recipe, "EAPI="+api+"\n") || (test && n != 4) || (!test && n != 0) {
				t.Fatalf("bad test policy %s/%s", api, tc.Name)
			}
			for _, part := range [][]string{
				{"2 pkg_preinst", "1-r1 pkg_prerm", "1-r1 pkg_postrm", "2 pkg_postinst"},
				{"2 pkg_preinst", "2 pkg_prerm", "2 pkg_postrm", "2 pkg_postinst"},
				{"1-r1 pkg_preinst", "2 pkg_prerm", "2 pkg_postrm", "1-r1 pkg_postinst", "1-r1 pkg_prerm", "1-r1 pkg_postrm"},
			} {
				if !strings.Contains(strings.Join(tc.Trace, "\n"), strings.Join(part, "\n")) {
					t.Errorf("missing %v in %v", part, tc.Trace)
				}
			}
		}
	}
}
