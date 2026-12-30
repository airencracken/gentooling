package gentooling

// BindsSubslot reports whether an installed dependency explicitly records
// a subslot binding. A source := or :slot= has no recorded subslot yet.
func (a Atom) BindsSubslot() bool {
	return a.SlotOp == SlotOpEq && a.Subslot != ""
}

// SlotEffect describes a candidate relative to installed package identities.
type SlotEffect string

const (
	SlotNew         SlotEffect = "new slot"
	SlotInstalled   SlotEffect = "installed"
	SlotReplacement SlotEffect = "same slot"
	SubslotChange   SlotEffect = "subslot change"
)

// CompareSlots returns the candidate's effect and all installed records with
// the same package and slot, in input order. Repositories do not isolate slots.
// If records disagree, a subslot change takes precedence over a replacement,
// which takes precedence over an exact match. No rebuild decision is implied.
func CompareSlots(candidate PackageID, installed []PackageID) (SlotEffect, []PackageID) {
	effect := SlotNew
	var matches []PackageID
	for _, old := range installed {
		if candidate.Category != old.Category || candidate.Name != old.Name || candidate.Slot != old.Slot {
			continue
		}
		matches = append(matches, old)
		if old.EffectiveSubslot() != candidate.EffectiveSubslot() {
			effect = SubslotChange
		} else if effect != SubslotChange && (candidate.Version != old.Version || candidate.Repository != old.Repository) {
			effect = SlotReplacement
		} else if effect == SlotNew {
			effect = SlotInstalled
		}
	}
	return effect, matches
}
