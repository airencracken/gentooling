package pmscheck

import (
	"slices"
	"testing"
)

func TestPhaseVariableCases(t *testing.T) {
	for _, api := range []string{"", "6", "10"} {
		if len(PhaseVariableCases(api)) != 0 {
			t.Fatalf("unexpected cases for %q", api)
		}
	}
	for api, counts := range map[string][2]int{"7": {313, 0}, "8": {316, 0}, "9": {57, 269}} {
		t.Run(api, func(t *testing.T) {
			seen := map[string]bool{}
			var got [2]int
			for _, tc := range PhaseVariableCases(api) {
				if tc.EAPI != api || tc.Phase == "" || seen[tc.Phase] {
					t.Fatalf("bad phase %+v", tc)
				}
				seen[tc.Phase] = true
				got[0] += len(tc.Exported)
				got[1] += len(tc.ShellOnly)
				names := map[string]bool{}
				for _, group := range [][]string{tc.Exported, tc.ShellOnly, tc.Optional, tc.Inaccessible} {
					for _, name := range group {
						if name == "" || names[name] {
							t.Fatalf("%s duplicate or empty %q", tc.Phase, name)
						}
						names[name] = true
					}
				}
				if !slices.Contains(tc.Exported, "HOME") || !slices.Contains(tc.Inaccessible, "DESTTREE") ||
					slices.Contains(tc.Optional, "REPLACING_VERSIONS") != (tc.Phase == "pkg_setup" || tc.Phase == "pkg_pretend") {
					t.Errorf("unexpected scope %+v", tc)
				}
				switch tc.Phase {
				case "pkg_postinst":
					if names["ED"] != (api != "9") || !names["REPLACING_VERSIONS"] {
						t.Errorf("bad postinst %+v", tc)
					}
				case "src_prepare":
					if names["D"] != (api == "9") || !names["A"] || !slices.Contains(tc.Exported, "BROOT") {
						t.Errorf("bad prepare %+v", tc)
					}
				case "pkg_setup":
					if names["SYSROOT"] != (api != "7") {
						t.Errorf("bad setup %+v", tc)
					}
				}
			}
			if len(seen) != 16 || got != counts {
				t.Fatalf("%d phases, counts %v, want 16 and %v", len(seen), got, counts)
			}
		})
	}
}
