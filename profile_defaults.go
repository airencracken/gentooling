package gentooling

import (
	"regexp"
	"slices"
	"strings"
)

// ProfileDefaults evaluates make.defaults in parent-first assignment order
// (PMS 5.2.4 and 5.3). It performs variable substitution, never shell evaluation.
type ProfileDefaults struct {
	values  map[string]string
	use     string // enabled list used by make.defaults references, including repetitions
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
	d.use = stackProfileTokens(values["USE"])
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

// A standalone self-reference already carries the inherited list into
// the assignment. Keep explicit repeats and embedded substitutions intact.
// Detect the reference in the expression, never by comparing token values.
func profileListInput(name, previous, expression, expanded string) string {
	if strings.Contains(expression, "$") {
		for _, field := range strings.Fields(expression) {
			if field == "$"+name || field == "${"+name+"}" {
				return expanded
			}
		}
	}
	return previous + " " + expanded
}

// Assign returns the expanded right-hand side for provenance. The effective
// USE value retains explicit disables for IUSE defaults. A reference to USE
// sees only the enabled flags.
func (d *ProfileDefaults) Assign(name, expression string) string {
	expanded := profileReference.ReplaceAllStringFunc(expression, func(ref string) string {
		key := strings.Trim(ref, "${}")
		if key == "USE" {
			return d.use
		}
		return d.values[key]
	})
	if incrementalConfigVariable(name) {
		if name == "USE" {
			d.use = stackProfileTokens(profileListInput(name, d.use, expression, expanded))
		}
		// The decision map also carries explicit disables absent from $USE.
		switch name {
		case "USE", "ACCEPT_LICENSE", "ACCEPT_KEYWORDS", "FEATURES":
			d.values[name] = profileEffectiveValue(name, d.values[name]+" "+expanded)
		default:
			d.values[name] = stackProfileTokens(profileListInput(name, d.values[name], expression, expanded))
		}
		if name == "USE_EXPAND" || name == "USE_EXPAND_UNPREFIXED" {
			d.refreshGroups()
		}
	} else {
		group := d.history[name]
		group.last = expanded
		if d.groups[name] {
			group.stacked = stackProfileTokens(profileListInput(name, group.stacked, expression, expanded))
		} else {
			group.stacked = stackProfileTokens(group.stacked + " " + expanded)
		}
		d.history[name] = group
		d.values[name] = expanded
		if d.groups[name] {
			d.values[name] = group.stacked
		}
	}
	return expanded
}

// PMS 5.3.1 removes every earlier matching token. Walk backwards so a
// removal cannot affect a later addition and a reset stops the scan.
// Repeated positive tokens survive until explicitly removed.
func stackProfileTokens(value string) string {
	tokens := strings.Fields(value)
	removed := make(map[string]bool)
	var result []string
	for i := len(tokens) - 1; i >= 0; i-- {
		token := tokens[i]
		if token == "-*" {
			break
		}
		if name, negative := strings.CutPrefix(token, "-"); negative {
			removed[name] = true
		} else if !removed[token] {
			result = append(result, token)
		}
	}
	slices.Reverse(result)
	return strings.Join(result, " ")
}
