package gentooling

import (
	"context"
	"fmt"
	"iter"
	"slices"
	"sort"
	"strings"
)

// PackageContext is the package-specific evidence required for USE policy
// evaluation. Stable is explicit because keyword acceptance is consumer policy.
type PackageContext struct {
	ID          PackageID
	DeclaredUse []UseDeclaration
	Stable      bool
}

// UseEvidence records one ordered input to an effective USE decision.
type UseEvidence struct {
	Enabled bool
	Kind    string
	Source  PolicySource
	Layer   string
}

// UseDecision is the effective state and provenance for one declared flag.
type UseDecision struct {
	Name     string
	Enabled  bool
	Default  UseDefault
	Forced   bool
	Masked   bool
	Evidence []UseEvidence
}

// UseEvaluation contains deterministic package-specific USE decisions.
type UseEvaluation struct {
	Package   PackageID
	Decisions []UseDecision
}

// Decision returns a flag decision by name.
func (evaluation UseEvaluation) Decision(name string) (UseDecision, bool) {
	index := sort.Search(len(evaluation.Decisions), func(index int) bool {
		return evaluation.Decisions[index].Name >= name
	})
	if index < len(evaluation.Decisions) && evaluation.Decisions[index].Name == name {
		return evaluation.Decisions[index], true
	}
	return UseDecision{}, false
}

// EvaluateUse computes effective USE for one package. It only returns flags
// declared by IUSE and retains every applied policy input in precedence order.
func (config EffectiveConfig) EvaluateUse(ctx context.Context, packageContext PackageContext) (UseEvaluation, error) {
	if err := ctx.Err(); err != nil {
		return UseEvaluation{}, err
	}
	if _, err := ParsePackageID(packageContext.ID.CPV()); err != nil {
		return UseEvaluation{}, err
	}
	decisions := make(map[string]*UseDecision, len(packageContext.DeclaredUse))
	declared := make(map[string]bool, len(packageContext.DeclaredUse))
	for _, declaration := range packageContext.DeclaredUse {
		if !ValidUseName(declaration.Name) || declaration.Default > UseDefaultDisabled {
			return UseEvaluation{}, fmt.Errorf("%w: invalid IUSE declaration %q", ErrInvalidData, declaration.Name)
		}
		// Eclasses and the ebuild can declare the same flag. A bare
		// declaration adds membership without clearing an explicit default.
		decision := decisions[declaration.Name]
		if decision == nil {
			decision = &UseDecision{Name: declaration.Name}
			decisions[declaration.Name] = decision
			declared[declaration.Name] = true
		}
		if declaration.Default != UseDefaultUnspecified {
			decision.Default = declaration.Default
			decision.Enabled = declaration.Default == UseDefaultEnabled
			decision.Evidence = append(decision.Evidence, UseEvidence{
				Enabled: decision.Enabled, Kind: "iuse-default", Layer: "package",
			})
		}
	}
	applyChange := func(change FlagChange, kind string) {
		if change.Name == "*" && !change.Enabled {
			for _, decision := range decisions {
				decision.Enabled = false
				decision.Evidence = append(decision.Evidence, UseEvidence{
					Kind: kind, Source: change.Source, Layer: change.Layer,
				})
			}
			return
		}
		if decision := decisions[change.Name]; decision != nil {
			decision.Enabled = change.Enabled
			decision.Evidence = append(decision.Evidence, UseEvidence{
				Enabled: change.Enabled, Kind: kind, Source: change.Source, Layer: change.Layer,
			})
		}
	}
	for _, change := range config.ProfileUse {
		applyChange(change, "profile-use")
	}
	if config.Profile != nil {
		if err := config.Profile.applyDefaults(ctx, packageContext, declared, applyChange); err != nil {
			return UseEvaluation{}, err
		}
	}
	// An explicit group assignment replaces the inherited choices, even
	// if it has no tokens. Preserve evidence for the superseded defaults.
	resetGroups := func(groups map[string]PolicySource, layer string) {
		if len(groups) == 0 {
			return
		}
		for _, group := range config.UseExpand {
			prefix := strings.ToLower(group) + "_"
			source, ok := groups[prefix]
			if !ok {
				continue
			}
			for name, d := range decisions {
				if d.Enabled && strings.HasPrefix(name, prefix) {
					applyChange(FlagChange{Name: name, Layer: layer, Source: source}, layer+"-expand-reset")
				}
			}
		}
	}
	resetGroups(config.userExpandReset, "user")
	for _, change := range config.UserUse {
		applyChange(change, "user-use")
	}
	if err := applyMatchingRules(ctx, config.UserPackageUse, packageContext.ID, declared, false, func(change FlagChange) {
		applyChange(change, "user-package-use")
	}); err != nil {
		return UseEvaluation{}, err
	}
	resetGroups(config.commandExpandReset, "command")
	for _, change := range config.CommandUse {
		applyChange(change, "command-use")
	}

	if config.Profile != nil {
		for _, layer := range config.Profile.Layers {
			if err := applyForceMaskLayer(ctx, layer, packageContext, declared, decisions); err != nil {
				return UseEvaluation{}, err
			}
		}
	}
	result := UseEvaluation{Package: packageContext.ID, Decisions: make([]UseDecision, 0, len(decisions))}
	for _, decision := range decisions {
		// Force and mask are incremental sets. Apply their final membership
		// after all layers so removing a policy restores the ordinary USE value.
		if decision.Forced {
			decision.Enabled = true
		}
		if decision.Masked {
			decision.Enabled = false
		}
		result.Decisions = append(result.Decisions, *decision)
	}
	sort.Slice(result.Decisions, func(left, right int) bool {
		return result.Decisions[left].Name < result.Decisions[right].Name
	})
	return result, nil
}

// PMS algorithm 5.1 checks for the positive flag first. Global
// restrictions do this per file and package restrictions per matching
// line. An entry in a subsequent layer or rule still overrides this one.
func restrictionFlags(flags []string) iter.Seq2[int, string] {
	return func(yield func(int, string) bool) {
		var positives map[string]bool
		for i, flag := range flags {
			if name, negative := strings.CutPrefix(flag, "-"); negative {
				if len(flags) <= 16 {
					if slices.Contains(flags, name) {
						continue
					}
				} else {
					if positives == nil {
						positives = make(map[string]bool, len(flags))
						for _, value := range flags {
							positives[value] = true
						}
					}
					if positives[name] {
						continue
					}
				}
			}
			if !yield(i, flag) {
				return
			}
		}
	}
}

func applyMatchingRules(ctx context.Context, rules []PackageFlagRule, packageID PackageID, declared map[string]bool, restriction bool, apply func(FlagChange)) error {
	for _, rule := range rules {
		if err := ctx.Err(); err != nil {
			return err
		}
		rawAtom := strings.TrimPrefix(rule.Atom, "-")
		parsed, err := ParseAtom(rawAtom)
		if err != nil {
			return fmt.Errorf("%w: package policy atom %q at %s:%d: %v", ErrInvalidData, rule.Atom, rule.Source.Path, rule.Source.Line, err)
		}
		matched, err := parsed.Matches(packageID, UseState{Declared: declared})
		if err != nil {
			return err
		}
		if !matched {
			continue
		}
		entries := slices.All(rule.Flags)
		if restriction {
			entries = restrictionFlags(rule.Flags)
		}
		for _, raw := range entries {
			apply(flagChange(raw, rule.Source, "package"))
		}
	}
	return nil
}

func applyForceMaskLayer(ctx context.Context, layer ProfileLayer, packageContext PackageContext, declared map[string]bool, decisions map[string]*UseDecision) error {
	source := func(name string, index int) PolicySource {
		if entries := layer.useSources[name]; index < len(entries) {
			return entries[index]
		}
		return PolicySource{Path: layer.Path + "/" + name}
	}
	apply := func(raw, kind string, enabled, forced, masked bool, policySource PolicySource) {
		name := strings.TrimPrefix(raw, "-")
		decision := decisions[name]
		if decision == nil {
			return
		}
		present := !strings.HasPrefix(raw, "-")
		if forced {
			decision.Forced = present
		}
		if masked {
			decision.Masked = present
		}
		decision.Evidence = append(decision.Evidence, UseEvidence{
			Enabled: present == enabled, Kind: kind, Source: policySource, Layer: "profile",
		})
	}
	for index, raw := range restrictionFlags(layer.UseForce) {
		apply(raw, "profile-force", true, true, false, source("use.force", index))
	}
	for index, raw := range restrictionFlags(layer.UseMask) {
		apply(raw, "profile-mask", false, false, true, source("use.mask", index))
	}
	if packageContext.Stable {
		for index, raw := range restrictionFlags(layer.UseStableForce) {
			apply(raw, "profile-stable-force", true, true, false, source("use.stable.force", index))
		}
		for index, raw := range restrictionFlags(layer.UseStableMask) {
			apply(raw, "profile-stable-mask", false, false, true, source("use.stable.mask", index))
		}
	}
	ruleSets := []struct {
		rules      []PackageFlagRule
		kind       string
		enabled    bool
		forced     bool
		masked     bool
		stableOnly bool
	}{
		{layer.PackageUseForce, "package-force", true, true, false, false},
		{layer.PackageUseMask, "package-mask", false, false, true, false},
		{layer.PackageUseStableForce, "package-stable-force", true, true, false, true},
		{layer.PackageUseStableMask, "package-stable-mask", false, false, true, true},
	}
	for _, set := range ruleSets {
		if set.stableOnly && !packageContext.Stable {
			continue
		}
		err := applyMatchingRules(ctx, set.rules, packageContext.ID, declared, true, func(change FlagChange) {
			raw := change.Name
			if !change.Enabled {
				raw = "-" + raw
			}
			apply(raw, set.kind, set.enabled, set.forced, set.masked, change.Source)
		})
		if err != nil {
			return err
		}
	}
	return nil
}
