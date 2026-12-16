package gentooling

import (
	"regexp"
	"strings"
)

// ProfileDefaults evaluates make.defaults in parent-first assignment order
// (PMS 5.2.4 and 5.3). It performs variable substitution, never shell evaluation.
type ProfileDefaults struct {
	values  map[string]string
	groups  map[string]bool
	history map[string]profileGroup
}

// A group may enter or leave an expansion list after it was first assigned.
type profileGroup struct {
	last    string
	stacked string
}

// NewProfileDefaults updates values in place. Supply a non-nil map initialized
// with any defaults that precede the profile stack.
func NewProfileDefaults(values map[string]string) *ProfileDefaults {
	d := &ProfileDefaults{values: values, history: make(map[string]profileGroup)}
	d.refreshGroups()
	return d
}

func (d *ProfileDefaults) refreshGroups() {
	groups := make(map[string]bool)
	for _, name := range []string{"USE_EXPAND", "USE_EXPAND_UNPREFIXED"} {
		for _, group := range strings.Fields(d.values[name]) {
			groups[group] = true
		}
	}
	for name, history := range d.history {
		if groups[name] != d.groups[name] {
			d.values[name] = history.last
			if groups[name] {
				d.values[name] = history.stacked
			}
		}
	}
	d.groups = groups
}

// Incremental reports how the current profile treats name.
func (d *ProfileDefaults) Incremental(name string) bool {
	return incrementalConfigVariable(name) || d.groups[name]
}

var profileReference = regexp.MustCompile(`\$(?:[a-zA-Z][a-zA-Z0-9_]*|\{[a-zA-Z][a-zA-Z0-9_]*\})`)

// Assign returns the expanded right-hand side for provenance. The effective
// USE value retains explicit disables for IUSE defaults. A reference to USE
// sees only the enabled flags.
func (d *ProfileDefaults) Assign(name, expression string) string {
	expanded := profileReference.ReplaceAllStringFunc(expression, func(ref string) string {
		key := strings.Trim(ref, "${}")
		if key == "USE" {
			return profileTokens(d.values[key], false)
		}
		return d.values[key]
	})
	if incrementalConfigVariable(name) {
		d.values[name] = profileEffectiveValue(name, d.values[name]+" "+expanded)
		if name == "USE_EXPAND" || name == "USE_EXPAND_UNPREFIXED" {
			d.refreshGroups()
		}
	} else {
		group := d.history[name]
		group.last = expanded
		group.stacked = profileTokens(group.stacked+" "+expanded, false)
		d.history[name] = group
		d.values[name] = expanded
		if d.groups[name] {
			d.values[name] = group.stacked
		}
	}
	return expanded
}
