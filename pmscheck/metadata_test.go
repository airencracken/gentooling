package pmscheck

import "testing"

func TestMetadataCases(t *testing.T) {
	if MetadataCases("6") != nil {
		t.Fatal("unsupported EAPI")
	}
	for _, api := range []string{"7", "8", "9"} {
		cases := MetadataCases(api)
		if len(cases) != 3 {
			t.Fatal(api, len(cases))
		}
		seen := map[string]bool{}
		for _, tc := range cases {
			if tc.EAPI != api || tc.Want["EAPI"] != api || seen[tc.Name] || tc.Eclasses["inner"] == "" || tc.Want["DEFINED_PHASES"] == "" {
				t.Fatalf("invalid probe: %+v", tc)
			}
			seen[tc.Name] = true
			delete(tc.Want, "EAPI")
			delete(tc.Eclasses, "inner")
		}
	}
}
