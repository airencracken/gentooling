package gentooling

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
)

// ProfileCandidate is repository-advertised metadata, not a migration assessment.
type ProfileCandidate struct {
	Selector     string       `json:"selector"`
	Path         string       `json:"path"`
	Architecture string       `json:"architecture"`
	Status       string       `json:"status"`
	Deprecated   bool         `json:"deprecated"`
	Selected     bool         `json:"selected"`
	Source       PolicySource `json:"source"`
}

// ProfileCatalog records candidate discovery and the architecture filter used.
type ProfileCatalog struct {
	ActivePath       string             `json:"active_path"`
	Architecture     string             `json:"architecture"`
	AllArchitectures bool               `json:"all_architectures"`
	Profiles         []ProfileCandidate `json:"profiles"`
}

// ProfileListOptions controls candidate discovery. An explicit Architecture
// allows discovery without an active profile. AllArchitectures removes filtering.
type ProfileListOptions struct {
	Architecture     string
	AllArchitectures bool
}

// ListProfiles discovers repository-advertised profiles. Matching architecture
// is a discovery filter, not a prediction that a profile transition is safe.
func ListProfiles(ctx context.Context, paths SystemPaths, options ProfileListOptions) (ProfileCatalog, error) {
	paths, err := profileInspectionPaths(ctx, paths)
	if err != nil {
		return ProfileCatalog{}, err
	}
	var active ProfileInspection
	if paths.ActiveProfile != "" {
		active, err = InspectProfile(ctx, paths, "active")
		if err != nil {
			return ProfileCatalog{}, err
		}
	}
	arch := options.Architecture
	if arch == "" {
		arch = profileArchitecture(active)
	}
	all := options.AllArchitectures
	if arch == "" && !all {
		return ProfileCatalog{}, fmt.Errorf("%w: no profile architecture; specify an architecture or request all architectures", ErrInvalidData)
	}
	result := ProfileCatalog{ActivePath: active.ActivePath, Architecture: arch, AllArchitectures: all, Profiles: []ProfileCandidate{}}
	for _, repository := range paths.Repositories {
		entries, err := profileCatalogEntries(ctx, filepath.Join(repository.Path, "profiles"))
		if err != nil {
			return ProfileCatalog{}, err
		}
		for _, entry := range entries {
			text, _, _ := strings.Cut(entry.Value, "#")
			fields := strings.Fields(text)
			if len(fields) != 3 {
				return ProfileCatalog{}, fmt.Errorf("%w: malformed profile description at %s:%d", ErrInvalidData, entry.Source.Path, entry.Source.Line)
			}
			if !all && fields[0] != arch {
				continue
			}
			path, err := resolveRepositoryProfile(repository, fields[1])
			if err != nil {
				return ProfileCatalog{}, fmt.Errorf("%s:%d: %w", entry.Source.Path, entry.Source.Line, err)
			}
			_, deprecatedErr := os.Lstat(filepath.Join(path, "deprecated"))
			if deprecatedErr != nil && !os.IsNotExist(deprecatedErr) {
				return ProfileCatalog{}, deprecatedErr
			}
			result.Profiles = append(result.Profiles, ProfileCandidate{
				Selector: repository.Name + ":" + fields[1], Path: path, Architecture: fields[0], Status: fields[2],
				Deprecated: deprecatedErr == nil, Selected: path == active.ActivePath, Source: entry.Source,
			})
		}
	}
	sort.SliceStable(result.Profiles, func(i, j int) bool {
		if result.Profiles[i].Selector == result.Profiles[j].Selector {
			return result.Profiles[i].Architecture < result.Profiles[j].Architecture
		}
		return result.Profiles[i].Selector < result.Profiles[j].Selector
	})
	return result, nil
}

func profileArchitecture(report ProfileInspection) string {
	for _, value := range report.Defaults {
		if value.Name == "ARCH" {
			return value.Value
		}
	}
	return ""
}

func resolveRepositoryProfile(repository RepositoryPath, name string) (string, error) {
	if name == "" || filepath.IsAbs(name) {
		return "", fmt.Errorf("%w: require a relative profile path in repository %s", ErrInvalidData, repository.Name)
	}
	for _, component := range strings.Split(filepath.ToSlash(name), "/") {
		if component == ".." {
			return "", fmt.Errorf("%w: profile path %q contains parent traversal", ErrInvalidData, name)
		}
	}
	root := filepath.Join(repository.Path, "profiles")
	return ResolveProfileDirectory(root, filepath.Join(root, name))
}

// ResolveProfileDirectory follows links and parent traversals in filesystem
// order. The result stays under the logical profiles root so a linked root
// retains its configured repository identity. Pass the original path without
// cleaning components such as alias/.. before this call.
func ResolveProfileDirectory(root, path string) (string, error) {
	resolved, info, err := resolveProfileEntry(root, path)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%w: profile %q is not a directory", ErrInvalidData, path)
	}
	return resolved, nil
}

func resolveProfileEntry(root, path string) (string, os.FileInfo, error) {
	if !filepath.IsAbs(root) || !filepath.IsAbs(path) {
		return "", nil, fmt.Errorf("%w: absolute profiles root and path required", ErrInvalidData)
	}
	base, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", nil, err
	}
	target, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", nil, err
	}
	rel, err := filepath.Rel(base, target)
	if err != nil || !filepath.IsLocal(rel) {
		return "", nil, fmt.Errorf("%w: profile entry %q escapes %q", ErrInvalidData, path, root)
	}
	info, err := os.Lstat(target)
	if err != nil {
		return "", nil, err
	}
	return filepath.Join(root, rel), info, nil
}

func profileCatalogEntries(ctx context.Context, root string) ([]ProfileContribution, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	path := filepath.Join(root, "profiles.desc")
	if _, err := os.Lstat(path); os.IsNotExist(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	resolved, info, err := resolveProfileEntry(root, path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: profile catalog %q is not a regular file", ErrInvalidData, path)
	}
	data, err := os.ReadFile(resolved)
	if err != nil {
		return nil, err
	}
	return profileContributionLines(ctx, path, string(data))
}

func resolveProfileSelector(paths SystemPaths, selector string) (string, error) {
	if repositoryName, name, qualified := strings.Cut(selector, ":"); qualified && !filepath.IsAbs(selector) {
		for _, repository := range paths.Repositories {
			if repository.Name == repositoryName {
				return resolveRepositoryProfile(repository, name)
			}
		}
		return "", fmt.Errorf("%w: unknown profile repository %q", ErrInvalidData, repositoryName)
	}
	var matches []string
	for _, repository := range paths.Repositories {
		name := selector
		if filepath.IsAbs(selector) {
			var err error
			name, err = filepath.Rel(filepath.Join(repository.Path, "profiles"), selector)
			if err != nil {
				continue
			}
		}
		path, err := resolveRepositoryProfile(repository, name)
		if err == nil {
			matches = append(matches, path)
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	if len(matches) > 1 {
		return "", fmt.Errorf("%w: ambiguous profile %q; use REPOSITORY:PROFILE", ErrInvalidData, selector)
	}
	return "", fmt.Errorf("%w: profile %q is not a readable profile directory in a configured repository", fs.ErrNotExist, selector)
}

// ProfileComparisonSide identifies an evaluated profile and its layer order.
type ProfileComparisonSide struct {
	Path         string   `json:"path"`
	Architecture string   `json:"architecture"`
	Layers       []string `json:"layers"`
	Unsupported  []string `json:"unsupported_files"`
}

// ProfileDefaultChange distinguishes absent (nil) and empty assignments. Kind is
// "tokens" for order-independent incremental values, otherwise "value".
type ProfileDefaultChange struct {
	Name   string          `json:"name"`
	Kind   string          `json:"kind"`
	Before *ProfileDefault `json:"before"`
	After  *ProfileDefault `json:"after"`
}

// ProfilePolicyChange retains full before/after sequences and source inputs.
type ProfilePolicyChange struct {
	Name          string                `json:"name"`
	Kind          string                `json:"kind"`
	Before        []string              `json:"before"`
	After         []string              `json:"after"`
	BeforeSources []ProfileContribution `json:"before_contributions"`
	AfterSources  []ProfileContribution `json:"after_contributions"`
}

// ProfileComparison describes profile configuration changes, independently of
// local configuration, package dependency solving or execution plans.
type ProfileComparison struct {
	Before   ProfileComparisonSide  `json:"before"`
	After    ProfileComparisonSide  `json:"after"`
	Defaults []ProfileDefaultChange `json:"defaults"`
	Policies []ProfilePolicyChange  `json:"policies"`
}

// CompareProfiles evaluates both selectors through InspectProfile and compares
// effective values while preserving order-sensitive package rules.
func CompareProfiles(ctx context.Context, paths SystemPaths, before, after string) (ProfileComparison, error) {
	paths, err := profileInspectionPaths(ctx, paths)
	if err != nil {
		return ProfileComparison{}, err
	}
	left, err := InspectProfile(ctx, paths, before)
	if err != nil {
		return ProfileComparison{}, fmt.Errorf("before profile: %w", err)
	}
	right, err := InspectProfile(ctx, paths, after)
	if err != nil {
		return ProfileComparison{}, fmt.Errorf("after profile: %w", err)
	}
	return compareProfileReports(left, right), nil
}

func compareProfileReports(before, after ProfileInspection) ProfileComparison {
	result := ProfileComparison{
		Before: profileDiffSide(before), After: profileDiffSide(after),
		Defaults: []ProfileDefaultChange{}, Policies: []ProfilePolicyChange{},
	}
	left, right := make(map[string]ProfileDefault), make(map[string]ProfileDefault)
	names := make(map[string]bool)
	for _, value := range before.Defaults {
		left[value.Name], names[value.Name] = value, true
	}
	for _, value := range after.Defaults {
		right[value.Name], names[value.Name] = value, true
	}
	for name := range names {
		old, wasSet := left[name]
		value, isSet := right[name]
		kind := "value"
		oldValue, newValue := old.Value, value.Value
		// License wildcards and exclusions are order-sensitive even though
		// assignments accumulate. Preserve their complete expression.
		if incrementalConfigVariable(name) && name != "ACCEPT_LICENSE" && name != "ACCEPT_KEYWORDS" {
			kind = "tokens"
			oldTokens, newTokens := strings.Fields(oldValue), strings.Fields(newValue)
			sort.Strings(oldTokens)
			sort.Strings(newTokens)
			oldValue, newValue = strings.Join(oldTokens, " "), strings.Join(newTokens, " ")
		}
		if wasSet && isSet && oldValue == newValue {
			continue
		}
		change := ProfileDefaultChange{Name: name, Kind: kind}
		if wasSet {
			change.Before = &old
		}
		if isSet {
			change.After = &value
		}
		result.Defaults = append(result.Defaults, change)
	}
	sort.Slice(result.Defaults, func(i, j int) bool { return result.Defaults[i].Name < result.Defaults[j].Name })
	previous := make(map[string]ProfilePolicy)
	for _, policy := range before.Policies {
		previous[policy.Name] = policy
	}
	for _, policy := range after.Policies {
		old := previous[policy.Name]
		left, right := normalizedProfilePolicy(old), normalizedProfilePolicy(policy)
		if !reflect.DeepEqual(left, right) {
			result.Policies = append(result.Policies, ProfilePolicyChange{
				Name: policy.Name, Kind: policy.Kind, Before: left, After: right,
				BeforeSources: append([]ProfileContribution{}, old.Contributions...),
				AfterSources:  append([]ProfileContribution{}, policy.Contributions...),
			})
		}
	}
	return result
}

func normalizedProfilePolicy(policy ProfilePolicy) []string {
	values := []string{}
	seen := make(map[string]bool)
	for _, value := range policy.Values {
		if policy.Kind == "ordered_rules" {
			values = append(values, strings.Join(strings.Fields(value), " "))
		} else if !seen[value] {
			values = append(values, value)
			seen[value] = true
		}
	}
	if policy.Kind != "ordered_rules" {
		sort.Strings(values)
	}
	return values
}

func profileDiffSide(report ProfileInspection) ProfileComparisonSide {
	result := ProfileComparisonSide{Path: report.ActivePath, Architecture: profileArchitecture(report), Layers: []string{}, Unsupported: append([]string{}, report.Unsupported...)}
	for _, layer := range report.Layers {
		result.Layers = append(result.Layers, layer.Path)
	}
	return result
}
