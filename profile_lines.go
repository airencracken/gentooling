package gentooling

import (
	"slices"
	"strings"
)

// StackProfileLines applies PMS 5.2.5 to one simple list in inheritance
// order. A leading minus removes every earlier equal line, including repeats
// of the same parent. Keep the layer boundaries for algorithm 5.1. Callers
// supply comment-free lines and must treat shared result slices as read-only.
// Use this for whole-line removals, not the -flag syntax inside a rule.
func StackProfileLines[T any](layers [][]T, text func(T) string) [][]T {
	// Only the final removal of each line matters. Positions span
	// repeated layers, even when those layers share the same storage.
	var last map[string]int
	position := 0
	for _, lines := range layers {
		for _, line := range lines {
			position++
			if target, ok := strings.CutPrefix(text(line), "-"); ok {
				if last == nil {
					last = make(map[string]int)
				}
				last[target] = position
			}
		}
	}
	if last == nil {
		return layers
	}
	out := slices.Clone(layers)
	position = 0
	for i, lines := range layers {
		var kept []T
		for j, line := range lines {
			position++
			value := text(line)
			if strings.HasPrefix(value, "-") || position < last[value] {
				if kept == nil {
					kept = make([]T, j, len(lines))
					copy(kept, lines[:j])
				}
			} else if kept != nil {
				kept = append(kept, line)
			}
		}
		if kept != nil {
			out[i] = kept
		}
	}
	return out
}

func contributionText(line ProfileContribution) string { return line.Value }

// Preserve original spacing until subtraction. Tokenising a package rule
// earlier would make "cat/pkg a b" indistinguishable from "cat/pkg  a b".
func (profile *Profile) compilePackageRules() error {
	for _, policy := range []struct {
		name  string
		all   *[]PackageFlagRule
		layer func(*ProfileLayer) *[]PackageFlagRule
	}{
		{"package.use", &profile.PackageUse, func(l *ProfileLayer) *[]PackageFlagRule { return &l.PackageUse }},
		{"package.use.mask", &profile.PackageUseMask, func(l *ProfileLayer) *[]PackageFlagRule { return &l.PackageUseMask }},
		{"package.use.force", &profile.PackageUseForce, func(l *ProfileLayer) *[]PackageFlagRule { return &l.PackageUseForce }},
		{"package.use.stable.mask", &profile.PackageUseStableMask, func(l *ProfileLayer) *[]PackageFlagRule { return &l.PackageUseStableMask }},
		{"package.use.stable.force", &profile.PackageUseStableForce, func(l *ProfileLayer) *[]PackageFlagRule { return &l.PackageUseStableForce }},
		{"package.use.stable", nil, func(l *ProfileLayer) *[]PackageFlagRule { return &l.packageUseStable }},
	} {
		if policy.all != nil {
			*policy.all = nil
		}
		layers := make([][]ProfileContribution, len(profile.Layers))
		for i, layer := range profile.Layers {
			layers[i] = layer.packageLines[policy.name]
		}
		for i, lines := range StackProfileLines(layers, contributionText) {
			rules, err := parsePackageRules(lines)
			if err != nil {
				return err
			}
			*policy.layer(&profile.Layers[i]) = rules
			if policy.all != nil {
				*policy.all = append(*policy.all, cloneRules(rules)...)
			}
		}
	}
	return nil
}
