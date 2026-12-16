package gentooling

import (
	"maps"
	"slices"
	"strings"
)

// ImplicitIUSE lists concrete profile declarations, including disabled flags.
// An implicit expansion declares only the values listed for that group.
func (config EffectiveConfig) ImplicitIUSE() []string {
	names := config.implicitIUSE()
	return slices.Sorted(maps.Keys(names))
}

func (config EffectiveConfig) implicitIUSE() map[string]bool {
	names := make(map[string]bool)
	for _, name := range strings.Fields(config.Variables["IUSE_IMPLICIT"]) {
		names[name] = false
	}
	unprefixed := strings.Fields(config.Variables["USE_EXPAND_UNPREFIXED"])
	for _, group := range config.UseExpandImplicit {
		plain := slices.Contains(unprefixed, group)
		expand := slices.Contains(config.UseExpand, group)
		prefix := strings.ToLower(group) + "_"
		for _, value := range strings.Fields(config.Variables["USE_EXPAND_VALUES_"+group]) {
			if plain {
				names[value] = false
			}
			if expand {
				names[prefix+value] = false
			}
		}
	}
	return names
}

// Include only referenced implicit flags in the decision trace. The candidate's
// own IUSE stays intact, even when constraint parsing fails.
func (config EffectiveConfig) candidateUse(c *RepositoryCandidate) ([]UseDeclaration, RequiredUse, error) {
	if c.RequiredUse == "" || (c.EAPI != "7" && c.EAPI != "8" && c.EAPI != "9") {
		return c.DeclaredUse, RequiredUse{}, nil
	}
	// Map values track which declarations already have a USE decision.
	declared := config.implicitIUSE()
	for _, flag := range c.DeclaredUse {
		declared[flag.Name] = true
	}
	expr, err := ParseRequiredUse(c.RequiredUse, declared)
	if err != nil {
		return c.DeclaredUse, RequiredUse{}, err
	}
	flags := slices.Clone(c.DeclaredUse)
	for _, op := range expr.code {
		if op.name != "" && !declared[op.name] {
			flags = append(flags, UseDeclaration{Name: op.name})
			declared[op.name] = true
		}
	}
	return flags, expr, nil
}

func (result *VisibilityResult) checkRequiredUse(c *RepositoryCandidate, use UseEvaluation, expr RequiredUse, err error) {
	status := VisibilityRequiredUseMasked
	reason := "effective USE does not satisfy REQUIRED_USE"
	if err != nil {
		status = VisibilityInvalidRequiredUse
		reason = err.Error()
	} else {
		if len(expr.code) == 0 {
			return
		}
		enabled := make(map[string]bool, len(use.Decisions))
		for _, flag := range use.Decisions {
			enabled[flag.Name] = flag.Enabled
		}
		if expr.Matches(enabled) {
			return
		}
	}
	if result.Visible {
		result.Visible = false
		result.Status = status
	}
	result.Evidence = append(result.Evidence, VisibilityEvidence{Kind: "required-use", Value: c.RequiredUse, Source: PolicySource{Path: c.MetadataPath}, Layer: "metadata", Reason: reason})
}
