package gentooling

import "slices"

// KeywordHistory compares successive recipes of each package in each
// repository and main slot. Feed recipes oldest first, before filtering
// to a particular version. The zero value is ready to use.
type KeywordHistory struct {
	latest map[PackageID]keywordRecord
}

type keywordRecord struct {
	id       PackageID
	keywords []string
}

// KeywordDelta reports changes in declared KEYWORDS tokens, including
// negative declarations. Previous is zero for the first recipe in a group.
type KeywordDelta struct {
	Previous       PackageID
	Added, Removed []string
}

// Add records one recipe, ignoring subslot changes for grouping. Additions
// follow the new declaration order, removals the old. Repeated declarations
// appear once. Call EffectiveKeywords separately to evaluate a declaration.
func (h *KeywordHistory) Add(id PackageID, keywords []string) KeywordDelta {
	if h.latest == nil {
		h.latest = make(map[PackageID]keywordRecord)
	}
	key := id
	key.Version, key.Subslot = "", ""
	old, found := h.latest[key]
	h.latest[key] = keywordRecord{id, slices.Clone(keywords)}
	if !found {
		return KeywordDelta{}
	}
	return KeywordDelta{
		Previous: old.id,
		Added:    keywordDifference(keywords, old.keywords),
		Removed:  keywordDifference(old.keywords, keywords),
	}
}

func keywordDifference(a, b []string) []string {
	seen := make(map[string]bool, len(b))
	for _, kw := range b {
		seen[kw] = true
	}
	var changes []string
	for _, kw := range a {
		if !seen[kw] {
			changes = append(changes, kw)
			seen[kw] = true
		}
	}
	return changes
}
