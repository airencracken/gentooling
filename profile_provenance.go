package gentooling

import "strings"

// ProfileVariableStep records an assignment at the moment the shared
// configuration evaluator applies it. Before and After are effective values;
// Expression and Expanded preserve the input and reference expansion.
type ProfileVariableStep struct {
	Name        string
	Source      PolicySource
	Expression  string
	Expanded    string
	Before      string
	After       string
	WasDefined  bool
	Incremental bool
}

// ProfileVariableExplanation retains all introductions, overrides, removals
// and resets for a variable, in profile evaluation order.
type ProfileVariableExplanation struct {
	Name  string
	Value string
	Steps []ProfileVariableStep
}

// ExplainVariable returns owned evidence. A false result means the variable
// was never assigned, distinct from an assignment of an empty string.
func (inspection ProfileInspection) ExplainVariable(name string) (ProfileVariableExplanation, bool) {
	result := ProfileVariableExplanation{Name: name, Steps: []ProfileVariableStep{}}
	found := false
	for _, value := range inspection.Defaults {
		if value.Name == name {
			result.Value, found = value.Value, true
			break
		}
	}
	for _, step := range inspection.Trace {
		if step.Name == name {
			result.Steps = append(result.Steps, step)
		}
	}
	return result, found
}

// ExplainPolicy retains ordered inputs even when later layers remove their
// effects. Package USE Values remain rules requiring a package context.
func (inspection ProfileInspection) ExplainPolicy(name string) (ProfilePolicy, bool) {
	for _, policy := range inspection.Policies {
		if policy.Name == name {
			policy.Values = append([]string{}, policy.Values...)
			policy.Contributions = append([]ProfileContribution{}, policy.Contributions...)
			return policy, true
		}
	}
	return ProfilePolicy{}, false
}

func profileEffectiveValue(name, value string) string {
	if !incrementalConfigVariable(name) {
		return value
	}
	switch name {
	case "USE", "ACCEPT_LICENSE", "ACCEPT_KEYWORDS", "FEATURES":
		// Policy consumers need one final decision per name.
	default:
		return stackProfileTokens(value)
	}
	var order []string
	values := make(map[string]string)
	for _, token := range strings.Fields(value) {
		if token == "-*" {
			order, values = nil, make(map[string]string)
			continue
		}
		key := strings.TrimPrefix(token, "-")
		if key == "" {
			continue
		}
		if _, exists := values[key]; !exists {
			order = append(order, key)
		}
		values[key] = token
	}
	var result []string
	for _, key := range order {
		token := values[key]
		if strings.HasPrefix(token, "-") && name == "FEATURES" {
			continue
		}
		result = append(result, token)
	}
	return strings.Join(result, " ")
}
