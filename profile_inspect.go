package gentooling

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ProfileInspection describes profile contributions only. Local configuration,
// make.globals, the command environment and package IUSE are not inputs.
type ProfileInspection struct {
	ActivePath  string                   `json:"active_path"`
	Layers      []ProfileInspectionLayer `json:"layers"`
	Defaults    []ProfileDefault         `json:"defaults"`
	Policies    []ProfilePolicy          `json:"policies"`
	Unsupported []string                 `json:"unsupported_files"`
	Trace       []ProfileVariableStep    `json:"trace"`
	Config      EffectiveConfig          `json:"-"`
}

// ProfileInspectionLayer identifies a layer and its original parent references.
type ProfileInspectionLayer struct {
	Path    string   `json:"path"`
	Parents []string `json:"parent_references"`
}

// ProfileContribution is an ordered policy input with its original source line.
type ProfileContribution struct {
	Value  string       `json:"value"`
	Source PolicySource `json:"source"`
}

// ProfileDefault is an evaluated assignment with every contributing expression.
type ProfileDefault struct {
	Name          string                `json:"name"`
	Value         string                `json:"value"`
	Contributions []ProfileContribution `json:"contributions"`
}

// ProfilePolicy contains effective set entries or ordered package rules. Kind
// is "effective" or "ordered_rules"; contributions retain overridden inputs.
type ProfilePolicy struct {
	Name          string                `json:"name"`
	Kind          string                `json:"kind"`
	Values        []string              `json:"values"`
	Contributions []ProfileContribution `json:"contributions"`
}

// InspectProfile evaluates the selected profile using the configuration
// evaluator and retains assignment provenance. An empty selector or "active"
// uses ActiveProfile; other selectors name configured repository profiles.
func InspectProfile(ctx context.Context, paths SystemPaths, selector string) (ProfileInspection, error) {
	paths, err := profileInspectionPaths(ctx, paths)
	if err != nil {
		return ProfileInspection{}, err
	}
	var profile Profile
	if selector == "" || selector == "active" {
		profile, err = ReadProfile(ctx, paths)
	} else {
		var path string
		path, err = resolveProfileSelector(paths, selector)
		if err != nil {
			return ProfileInspection{}, err
		}
		profile, err = ReadProfileDirectory(ctx, paths, path)
	}
	if err != nil {
		return ProfileInspection{}, err
	}
	// Keep inspection's one entry per directory and raw contributions.
	// Validate every owner before interpreting the selected policy.
	roots, err := profileRepositories(profile.ActivePath, paths.Repositories)
	if err != nil {
		return ProfileInspection{}, err
	}
	for _, dir := range profile.Directories {
		if _, err := effectiveProfileEAPI(dir, roots); err != nil {
			return ProfileInspection{}, err
		}
	}
	return inspectLoadedProfile(ctx, profile)
}

func profileInspectionPaths(ctx context.Context, paths SystemPaths) (SystemPaths, error) {
	if err := ctx.Err(); err != nil {
		return SystemPaths{}, err
	}
	paths.Repositories = append([]RepositoryPath(nil), paths.Repositories...)
	if len(paths.Repositories) == 0 && paths.ReposConf != "" {
		repositories, err := ReadRepositories(ctx, paths)
		if err != nil {
			return SystemPaths{}, err
		}
		for _, repository := range repositories {
			paths.Repositories = append(paths.Repositories, RepositoryPath{Name: repository.Name, Path: repository.Location})
		}
	}
	return paths, nil
}

func inspectLoadedProfile(ctx context.Context, profile Profile) (ProfileInspection, error) {
	report := ProfileInspection{
		ActivePath: profile.ActivePath,
		Layers:     []ProfileInspectionLayer{}, Defaults: []ProfileDefault{},
		Policies: []ProfilePolicy{}, Unsupported: []string{},
		Trace: []ProfileVariableStep{}, Config: EffectiveConfig{Profile: &profile},
	}
	for _, layer := range profile.Layers {
		report.Layers = append(report.Layers, ProfileInspectionLayer{
			Path: layer.Path, Parents: append([]string{}, layer.Parents...),
		})
	}
	if err := report.loadDefaults(ctx); err != nil {
		return ProfileInspection{}, err
	}
	if err := report.loadPolicies(ctx, profile); err != nil {
		return ProfileInspection{}, err
	}
	if err := report.findUnsupported(ctx); err != nil {
		return ProfileInspection{}, err
	}
	return report, nil
}

func (report *ProfileInspection) loadDefaults(ctx context.Context) error {
	values := make(map[string]string)
	defaults := NewProfileDefaults(values)
	history := make(map[string][]ProfileContribution)
	var evaluated []configValue
	for _, layer := range report.Layers {
		if err := ctx.Err(); err != nil {
			return err
		}
		assignments, err := readConfigAssignments(ctx, filepath.Join(layer.Path, "make.defaults"), false)
		if err != nil {
			return err
		}
		for _, assignment := range assignments {
			assignment.layer = "profile"
			before, defined := values[assignment.name]
			expanded := defaults.Assign(assignment.name, assignment.value)
			history[assignment.name] = append(history[assignment.name], ProfileContribution{
				Value:  assignment.value,
				Source: PolicySource{Path: assignment.source.Path, Line: assignment.source.Line},
			})
			report.Trace = append(report.Trace, ProfileVariableStep{
				Name: assignment.name, Source: assignment.source, Expression: assignment.value,
				Expanded: expanded, Before: before,
				After:      values[assignment.name],
				WasDefined: defined, Incremental: defaults.Incremental(assignment.name),
			})
			assignment.value = expanded
			evaluated = append(evaluated, assignment)
		}
	}
	report.Config.Variables = make(map[string]string)
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		value := values[name]
		report.Defaults = append(report.Defaults, ProfileDefault{
			Name: name, Value: value, Contributions: history[name],
		})
		report.Config.Variables[name] = value
	}
	report.Config.UseExpand = strings.Fields(report.Config.Variables["USE_EXPAND"])
	report.Config.UseExpandHidden = strings.Fields(report.Config.Variables["USE_EXPAND_HIDDEN"])
	report.Config.UseExpandImplicit = strings.Fields(report.Config.Variables["USE_EXPAND_IMPLICIT"])
	report.Config.ProfileUse, _ = configUseChanges(evaluated, report.Config.UseExpand, strings.Fields(report.Config.Variables["USE_EXPAND_UNPREFIXED"]))
	report.Config.AcceptKeywords = configKeywordChanges(evaluated)
	return nil
}

func (report *ProfileInspection) loadPolicies(ctx context.Context, profile Profile) error {
	for _, policy := range []struct {
		name   string
		values []string
	}{
		{"packages", profile.System}, {"package.provided", profile.PackageProvided},
		{"use.force", profile.UseForce}, {"use.mask", profile.UseMask},
		{"use.stable.force", profile.UseStableForce}, {"use.stable.mask", profile.UseStableMask},
		{"package.mask", nil}, {"package.unmask", nil},
		{"package.use", nil}, {"package.use.force", nil}, {"package.use.mask", nil},
		{"package.use.stable.force", nil}, {"package.use.stable.mask", nil},
	} {
		entry := ProfilePolicy{
			Name: policy.name, Kind: "effective", Values: append([]string{}, policy.values...),
			Contributions: []ProfileContribution{},
		}
		if strings.HasPrefix(policy.name, "package.use") {
			entry.Kind = "ordered_rules"
		}
		for _, layer := range report.Layers {
			changes, err := readProfileContributions(ctx, filepath.Join(layer.Path, policy.name))
			if err != nil {
				return err
			}
			entry.Contributions = append(entry.Contributions, changes...)
		}
		if entry.Kind == "ordered_rules" {
			for _, change := range StackProfileLines([][]ProfileContribution{entry.Contributions}, contributionText)[0] {
				entry.Values = append(entry.Values, change.Value)
			}
		}
		report.Policies = append(report.Policies, entry)
	}
	for _, layer := range report.Layers {
		for name, destination := range map[string]*[]PackageMaskRule{
			"package.mask": &report.Config.PackageMasks, "package.unmask": &report.Config.PackageUnmasks,
		} {
			changes, err := readPackageMaskRules(ctx, filepath.Join(layer.Path, name))
			if err != nil {
				return err
			}
			*destination = applyPackageMaskChanges(*destination, changes)
		}
	}
	for index := range report.Policies {
		policy := &report.Policies[index]
		var rules []PackageMaskRule
		if policy.Name == "package.mask" {
			rules = report.Config.PackageMasks
		} else if policy.Name == "package.unmask" {
			rules = report.Config.PackageUnmasks
		}
		for _, rule := range rules {
			policy.Values = append(policy.Values, rule.Atom)
		}
	}
	return nil
}

// Record the actual physical line numbers, including in policy directories.
// Reject nonregular files so inspection cannot block on a FIFO or read a device.
func readProfileContributions(ctx context.Context, path string) ([]ProfileContribution, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		entries, err := os.ReadDir(path)
		if err != nil {
			return nil, err
		}
		var result []ProfileContribution
		for _, entry := range entries {
			if entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
				continue
			}
			lines, err := readProfileContributions(ctx, filepath.Join(path, entry.Name()))
			if err != nil {
				return nil, err
			}
			result = append(result, lines...)
		}
		return result, nil
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: profile policy %q is not a regular file", ErrInvalidData, path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return profileContributionLines(ctx, path, string(data))
}

func profileContributionLines(ctx context.Context, path, data string) ([]ProfileContribution, error) {
	var result []ProfileContribution
	for index, raw := range strings.Split(data, "\n") {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		text := strings.TrimSpace(raw)
		if text != "" && !strings.HasPrefix(text, "#") {
			result = append(result, ProfileContribution{
				Value: text, Source: PolicySource{Path: path, Line: index + 1},
			})
		}
	}
	return result, nil
}

func (report *ProfileInspection) findUnsupported(ctx context.Context) error {
	supported := map[string]bool{"parent": true, "make.defaults": true, "eapi": true, "deprecated": true}
	for _, policy := range report.Policies {
		supported[policy.Name] = true
	}
	for _, layer := range report.Layers {
		if err := ctx.Err(); err != nil {
			return err
		}
		entries, err := os.ReadDir(layer.Path)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if !entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") && !supported[entry.Name()] {
				report.Unsupported = append(report.Unsupported, filepath.Join(layer.Path, entry.Name()))
			}
		}
	}
	return nil
}
