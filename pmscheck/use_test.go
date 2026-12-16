package pmscheck

import "testing"

func TestUseChoicePairs(t *testing.T) {
	wrapped := make(map[string]UseChoice)
	for _, tc := range UseChoices() {
		if tc.Expression[2:] == " ( ( a? ( b ) ) c )" {
			wrapped[tc.Expression[:2]+tc.Use] = tc
		}
	}
	direct := DirectUseChoices()
	if len(wrapped) != 96 || len(direct) != 24 {
		t.Fatalf("wrapped=%d direct=%d", len(wrapped), len(direct))
	}
	// Only the inactive child changes its contribution under a wrapper.
	for _, tc := range direct {
		key := tc.Expression[:2] + tc.Use
		pair, ok := wrapped[key]
		delta := 1
		if len(tc.Use) > 0 && tc.Use[0] == 'a' {
			delta = 0
		}
		if !ok || pair.Matched-tc.Matched != delta || pair.IUSE != tc.IUSE || pair.Section != tc.Section {
			t.Errorf("direct %+v, wrapped %+v", tc, pair)
		}
		delete(wrapped, key)
	}
}
