package gentooling

import "slices"

// ValidPackageKeyword checks one KEYWORDS token, including the unlisted
// architecture marker. ACCEPT_KEYWORDS has a different grammar.
func ValidPackageKeyword(name string) bool {
	if name == "-*" {
		return true
	}
	if len(name) > 0 && (name[0] == '-' || name[0] == '~') {
		name = name[1:]
	}
	return ValidKeywordName(name)
}

// EvaluateKeywords reports visibility and whether stable-only profile
// rules apply. accepted is the final acceptance list after all policy
// changes. PMS 5.2 tests visibility again with every stable keyword
// replaced by its testing counterpart. Compute both in one pass.
func EvaluateKeywords(keywords, accepted []string) (visible, stable bool) {
	anyStable := slices.Contains(accepted, "*")
	anyTesting := slices.Contains(accepted, "~*")
	visible = slices.Contains(accepted, "**")
	testingVisible := visible
	// A named negative removes earlier declarations of that architecture.
	// Walk backwards so a later explicit addition still wins.
	var removed map[string]bool
	for _, kw := range slices.Backward(keywords) {
		if kw == "-*" {
			continue
		}
		if !ValidPackageKeyword(kw) {
			return false, false
		}
		if kw[0] == '-' {
			if removed == nil {
				removed = make(map[string]bool)
			}
			removed[kw[1:]] = true
			continue
		}
		if removed[kw] {
			continue
		}
		if kw[0] == '~' {
			testing := anyTesting || slices.Contains(accepted, kw)
			testingVisible = testingVisible || testing
			visible = visible || testing
		} else {
			testingVisible = testingVisible || anyTesting || slices.Contains(accepted, "~"+kw)
			visible = visible || anyStable || slices.Contains(accepted, kw)
		}
	}
	return visible, visible && !testingVisible
}
