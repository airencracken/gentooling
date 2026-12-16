package gentooling

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"iter"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

var ErrProfileCycle = errors.New("gentooling: profile parent cycle")

type PolicySource struct {
	Path string
	Line int
}

type PackageFlagRule struct {
	Atom   string
	Flags  []string
	Source PolicySource
}

type ProfileLayer struct {
	Path                  string
	Parents               []string
	MakeDefaults          map[string]string
	System                []string
	PackageProvided       []string
	UseForce              []string
	UseMask               []string
	UseStableForce        []string
	UseStableMask         []string
	PackageUse            []PackageFlagRule
	PackageUseForce       []PackageFlagRule
	PackageUseMask        []PackageFlagRule
	PackageUseStableForce []PackageFlagRule
	PackageUseStableMask  []PackageFlagRule
	useSources            map[string][]PolicySource
	useStable             []FlagChange
	packageUseStable      []PackageFlagRule
}

type Profile struct {
	ActivePath            string
	Directories           []string
	Layers                []ProfileLayer
	MakeDefaults          map[string]string
	System                []string
	PackageProvided       []string
	UseForce              []string
	UseMask               []string
	UseStableForce        []string
	UseStableMask         []string
	PackageUse            []PackageFlagRule
	PackageUseForce       []PackageFlagRule
	PackageUseMask        []PackageFlagRule
	PackageUseStableForce []PackageFlagRule
	PackageUseStableMask  []PackageFlagRule
}

// ReadProfile loads the active Portage profile in root-to-leaf order. All
// cross-repository parents are resolved from explicit repository paths.
func ReadProfile(ctx context.Context, paths SystemPaths) (Profile, error) {
	return readActiveProfile(ctx, paths, false)
}

func readActiveProfile(ctx context.Context, paths SystemPaths, effective bool) (Profile, error) {
	if err := ctx.Err(); err != nil {
		return Profile{}, err
	}
	if paths.ActiveProfile == "" {
		return Profile{}, fmt.Errorf("%w: active profile path is empty", ErrInvalidData)
	}
	target, err := os.Readlink(paths.ActiveProfile)
	if err != nil {
		return Profile{}, fmt.Errorf("read active profile %q: %w", paths.ActiveProfile, err)
	}
	if !filepath.IsAbs(target) {
		target = filepath.Dir(paths.ActiveProfile) + string(filepath.Separator) + target
	}
	repositories, err := profileRepositories(target, paths.Repositories)
	if err != nil {
		return Profile{}, err
	}
	var root string
	for _, candidate := range repositories {
		if len(candidate) > len(root) && (withinRoot(target, candidate) || strings.HasPrefix(target, candidate+string(filepath.Separator))) {
			root = candidate
		}
	}
	if root == "" {
		return Profile{}, fmt.Errorf("%w: active profile %q escapes configured repositories", ErrInvalidData, target)
	}
	resolved, err := ResolveProfileDirectory(root, target)
	if err != nil {
		return Profile{}, err
	}
	return readProfileDirectory(ctx, paths, resolved, effective)
}

// ReadProfileDirectory loads a specific profile without changing the active
// selection or creating temporary filesystem adapters. Repositories are explicit.
func ReadProfileDirectory(ctx context.Context, paths SystemPaths, target string) (Profile, error) {
	return readProfileDirectory(ctx, paths, target, false)
}

func readProfileDirectory(ctx context.Context, paths SystemPaths, target string, effective bool) (Profile, error) {
	if err := ctx.Err(); err != nil {
		return Profile{}, err
	}
	if !filepath.IsAbs(target) {
		return Profile{}, fmt.Errorf("%w: profile directory must be absolute", ErrInvalidData)
	}
	target = filepath.Clean(target)
	repositories, err := profileRepositories(target, paths.Repositories)
	if err != nil {
		return Profile{}, err
	}
	if !withinAnyProfileRoot(target, repositories) {
		return Profile{}, fmt.Errorf("%w: active profile %q escapes configured repositories", ErrInvalidData, target)
	}

	var order []string
	layers := make(map[string]ProfileLayer)
	stack := make(map[string]bool)
	if err := collectProfile(ctx, target, repositories, effective, stack, &order, layers); err != nil {
		return Profile{}, err
	}
	result := Profile{ActivePath: target, Directories: append([]string(nil), order...), MakeDefaults: make(map[string]string)}
	for _, directory := range order {
		layer := layers[directory]
		result.Layers = append(result.Layers, cloneProfileLayer(layer))
		mergeProfileLayer(&result, layer)
	}
	return result, nil
}

func collectProfile(ctx context.Context, path string, repositories map[string]string, effective bool, stack map[string]bool, order *[]string, layers map[string]ProfileLayer) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	path = filepath.Clean(path)
	if stack[path] {
		return fmt.Errorf("%w: %s", ErrProfileCycle, path)
	}
	layer, cached := layers[path]
	// A graph inspection visits each directory once. Effective settings
	// reapply the cached layer and its parents at every occurrence (PMS 5.2.1).
	if cached && !effective {
		return nil
	}
	if effective && len(*order)+len(stack) >= 4096 {
		return fmt.Errorf("%w: profile inheritance exceeds 4096 layers at %q", ErrInvalidData, path)
	}
	if !cached {
		if !withinAnyProfileRoot(path, repositories) {
			return fmt.Errorf("%w: profile %q escapes configured repositories", ErrInvalidData, path)
		}
		if err := validateProfileAncestors(path, repositories); err != nil {
			return err
		}
		level := ""
		var err error
		if effective {
			level, err = effectiveProfileEAPI(path, repositories)
			if err != nil {
				return err
			}
		}
		layer, err = readProfileLayer(ctx, path, level, false)
		if err != nil {
			return err
		}
		if LookupEAPI(level).StableDefaults {
			if err := layer.readStableDefaults(ctx); err != nil {
				return err
			}
		}
		layers[path] = layer
	}
	stack[path] = true
	for _, parent := range layer.Parents {
		resolved, err := resolveProfileParent(path, parent, repositories, effective)
		if err != nil {
			return err
		}
		if err := collectProfile(ctx, resolved, repositories, effective, stack, order, layers); err != nil {
			return err
		}
	}
	delete(stack, path)
	*order = append(*order, path)
	return nil
}

// A regular leaf reached through a symlinked ancestor can still escape the
// repository. Validate each directory below the most specific configured root.
func validateProfileAncestors(path string, repositories map[string]string) error {
	root := containingProfileRoot(path, repositories)
	relative, err := filepath.Rel(root, path)
	if err != nil {
		return err
	}
	current := root
	components := append([]string{""}, strings.Split(relative, string(filepath.Separator))...)
	for _, component := range components {
		current = filepath.Join(current, component)
		info, err := os.Lstat(current)
		if err != nil {
			return err
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: profile directory component %q is not a regular directory", ErrInvalidData, current)
		}
	}
	return nil
}

func readProfileLayer(ctx context.Context, path, level string, local bool) (ProfileLayer, error) {
	// An empty level requests raw inspection including historical files.
	features := LookupEAPI(level)
	layer := ProfileLayer{Path: path, MakeDefaults: make(map[string]string), useSources: make(map[string][]PolicySource)}
	var err error
	if !local {
		if layer.Parents, err = readPolicyLines(ctx, filepath.Join(path, "parent"), false); err != nil {
			return ProfileLayer{}, err
		}
	}
	if layer.MakeDefaults, err = readAssignments(ctx, filepath.Join(path, "make.defaults")); err != nil {
		return ProfileLayer{}, err
	}
	if layer.System, err = readSystem(ctx, filepath.Join(path, "packages")); err != nil {
		return ProfileLayer{}, err
	}
	if local {
		provided, err := readProfileContributions(ctx, filepath.Join(path, "package.provided"))
		if err != nil {
			return ProfileLayer{}, err
		}
		for _, entry := range provided {
			layer.PackageProvided = append(layer.PackageProvided, entry.Value)
		}
	} else if level == "" || features.PackageProvided {
		if layer.PackageProvided, err = readPolicyLines(ctx, filepath.Join(path, "package.provided"), false); err != nil {
			return ProfileLayer{}, err
		}
	}
	for file, destination := range map[string]*[]string{
		"use.force": &layer.UseForce, "use.mask": &layer.UseMask,
		"use.stable.force": &layer.UseStableForce, "use.stable.mask": &layer.UseStableMask,
	} {
		if level != "" && !features.StableMasks && strings.Contains(file, ".stable.") {
			continue
		}
		entries, readErr := readProfileContributions(ctx, filepath.Join(path, file))
		if readErr != nil {
			return ProfileLayer{}, readErr
		}
		for _, entry := range entries {
			*destination = append(*destination, entry.Value)
			layer.useSources[file] = append(layer.useSources[file], entry.Source)
		}
	}
	for file, destination := range map[string]*[]PackageFlagRule{
		"package.use": &layer.PackageUse, "package.use.force": &layer.PackageUseForce,
		"package.use.mask":         &layer.PackageUseMask,
		"package.use.stable.force": &layer.PackageUseStableForce,
		"package.use.stable.mask":  &layer.PackageUseStableMask,
	} {
		if level != "" && !features.StableMasks && strings.Contains(file, ".stable.") {
			continue
		}
		if *destination, err = readPackageRules(ctx, filepath.Join(path, file)); err != nil {
			return ProfileLayer{}, err
		}
	}
	return layer, nil
}

func readOptionalRegular(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("inspect profile policy %q: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: profile policy %q is not a regular file", ErrInvalidData, path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read profile policy %q: %w", path, err)
	}
	return data, nil
}

func readPolicyLines(ctx context.Context, path string, keepComments bool) ([]string, error) {
	data, err := readOptionalRegular(path)
	if err != nil {
		return nil, err
	}
	var result []string
	for _, raw := range strings.Split(string(data), "\n") {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		line := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		if line == "" || !keepComments && strings.HasPrefix(line, "#") {
			continue
		}
		result = append(result, line)
	}
	return result, nil
}

func readAssignments(ctx context.Context, path string) (map[string]string, error) {
	lines, err := readPolicyLines(ctx, path, false)
	if err != nil {
		return nil, err
	}
	result := make(map[string]string)
	for _, line := range lines {
		name, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		name, value = strings.TrimSpace(name), stripProfileQuotes(strings.TrimSpace(value))
		if name != "" {
			result[name] = value
		}
	}
	return result, nil
}

func readSystem(ctx context.Context, path string) ([]string, error) {
	lines, err := readPolicyLines(ctx, path, false)
	if err != nil {
		return nil, err
	}
	var result []string
	for _, line := range lines {
		switch {
		case strings.HasPrefix(line, "-*"):
			result = append(result, "-"+strings.TrimPrefix(line, "-*"))
		case strings.HasPrefix(line, "*"):
			result = append(result, strings.TrimPrefix(line, "*"))
		}
	}
	return result, nil
}

func readPackageRules(ctx context.Context, path string) ([]PackageFlagRule, error) {
	lines, err := readProfileContributions(ctx, path)
	if err != nil {
		return nil, err
	}
	var rules []PackageFlagRule
	for _, line := range lines {
		fields := strings.Fields(line.Value)
		if len(fields) < 2 {
			return nil, fmt.Errorf("%w: malformed package flag rule at %s:%d", ErrInvalidData, line.Source.Path, line.Source.Line)
		}
		rules = append(rules, PackageFlagRule{Atom: fields[0], Flags: fields[1:], Source: line.Source})
	}
	return rules, nil
}

func resolveProfileParent(current, parent string, repositories map[string]string, effective bool) (string, error) {
	parent = strings.TrimSpace(parent)
	if parent == "" || filepath.IsAbs(parent) {
		return "", fmt.Errorf("%w: invalid profile parent %q in %s", ErrInvalidData, parent, current)
	}
	if repository, subpath, found := strings.Cut(parent, ":"); found {
		root := repositories[repository]
		if root == "" || subpath == "" || filepath.IsAbs(subpath) {
			return "", fmt.Errorf("%w: invalid cross-repository profile parent %q", ErrInvalidData, parent)
		}
		resolved := filepath.Clean(filepath.Join(root, subpath))
		if !withinRoot(resolved, root) {
			return "", fmt.Errorf("%w: profile parent %q escapes %s", ErrInvalidData, parent, root)
		}
		if effective {
			return ResolveProfileDirectory(root, root+string(filepath.Separator)+subpath)
		}
		return resolved, nil
	}
	if effective {
		// Do not collapse alias/.. or missing/.. before filesystem lookup.
		return ResolveProfileDirectory(containingProfileRoot(current, repositories), current+string(filepath.Separator)+parent)
	}
	resolved := filepath.Clean(filepath.Join(current, parent))
	if !withinAnyProfileRoot(resolved, repositories) {
		return "", fmt.Errorf("%w: profile parent %q escapes configured repositories", ErrInvalidData, parent)
	}
	return resolved, nil
}

func profileRepositories(active string, configured []RepositoryPath) (map[string]string, error) {
	result := make(map[string]string)
	for _, repository := range configured {
		if !ValidRepositoryName(repository.Name) || repository.Path == "" {
			return nil, fmt.Errorf("%w: valid repository name and path are required", ErrInvalidData)
		}
		if _, exists := result[repository.Name]; exists {
			return nil, fmt.Errorf("%w: duplicate repository %q", ErrInvalidData, repository.Name)
		}
		result[repository.Name] = filepath.Join(filepath.Clean(repository.Path), "profiles")
	}
	if len(result) > 0 {
		return result, nil
	}
	clean := filepath.Clean(active)
	marker := string(filepath.Separator) + "profiles" + string(filepath.Separator)
	index := strings.Index(clean, marker)
	if index < 0 {
		return nil, fmt.Errorf("%w: active profile %q is outside a repository profiles directory", ErrInvalidData, active)
	}
	repositoryRoot := clean[:index]
	result[filepath.Base(repositoryRoot)] = filepath.Join(repositoryRoot, "profiles")
	return result, nil
}

func withinAnyProfileRoot(path string, repositories map[string]string) bool {
	for _, root := range repositories {
		if withinRoot(path, root) {
			return true
		}
	}
	return false
}

func withinRoot(path, root string) bool {
	relative, err := filepath.Rel(filepath.Clean(root), filepath.Clean(path))
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) && !filepath.IsAbs(relative)
}

func mergeProfileLayer(result *Profile, layer ProfileLayer) {
	for name, value := range layer.MakeDefaults {
		result.MakeDefaults[name] = value
	}
	result.System = applyProfileChanges(result.System, slices.All(layer.System))
	result.PackageProvided = applyProfileChanges(result.PackageProvided, slices.All(layer.PackageProvided))
	result.UseForce = applyProfileChanges(result.UseForce, restrictionFlags(layer.UseForce))
	result.UseMask = applyProfileChanges(result.UseMask, restrictionFlags(layer.UseMask))
	result.UseStableForce = applyProfileChanges(result.UseStableForce, restrictionFlags(layer.UseStableForce))
	result.UseStableMask = applyProfileChanges(result.UseStableMask, restrictionFlags(layer.UseStableMask))
	result.PackageUse = append(result.PackageUse, cloneRules(layer.PackageUse)...)
	result.PackageUseForce = append(result.PackageUseForce, cloneRules(layer.PackageUseForce)...)
	result.PackageUseMask = append(result.PackageUseMask, cloneRules(layer.PackageUseMask)...)
	result.PackageUseStableForce = append(result.PackageUseStableForce, cloneRules(layer.PackageUseStableForce)...)
	result.PackageUseStableMask = append(result.PackageUseStableMask, cloneRules(layer.PackageUseStableMask)...)
}

func applyProfileChanges(previous []string, changes iter.Seq2[int, string]) []string {
	result := append([]string(nil), previous...)
	for _, change := range changes {
		if name, remove := strings.CutPrefix(change, "-"); remove {
			filtered := result[:0]
			for _, existing := range result {
				if existing != name {
					filtered = append(filtered, existing)
				}
			}
			result = filtered
			continue
		}
		found := false
		for _, existing := range result {
			found = found || existing == change
		}
		if !found {
			result = append(result, change)
		}
	}
	return result
}

func cloneProfileLayer(layer ProfileLayer) ProfileLayer {
	sources := make(map[string][]PolicySource, len(layer.useSources))
	for name, entries := range layer.useSources {
		sources[name] = append([]PolicySource(nil), entries...)
	}
	layer.useSources = sources
	layer.useStable = append([]FlagChange(nil), layer.useStable...)
	layer.packageUseStable = cloneRules(layer.packageUseStable)
	layer.Parents = append([]string(nil), layer.Parents...)
	layer.MakeDefaults = cloneStringMap(layer.MakeDefaults)
	layer.System = append([]string(nil), layer.System...)
	layer.PackageProvided = append([]string(nil), layer.PackageProvided...)
	layer.UseForce = append([]string(nil), layer.UseForce...)
	layer.UseMask = append([]string(nil), layer.UseMask...)
	layer.UseStableForce = append([]string(nil), layer.UseStableForce...)
	layer.UseStableMask = append([]string(nil), layer.UseStableMask...)
	layer.PackageUse = cloneRules(layer.PackageUse)
	layer.PackageUseForce = cloneRules(layer.PackageUseForce)
	layer.PackageUseMask = cloneRules(layer.PackageUseMask)
	layer.PackageUseStableForce = cloneRules(layer.PackageUseStableForce)
	layer.PackageUseStableMask = cloneRules(layer.PackageUseStableMask)
	return layer
}

func cloneRules(rules []PackageFlagRule) []PackageFlagRule {
	result := make([]PackageFlagRule, len(rules))
	for index, rule := range rules {
		result[index] = rule
		result[index].Flags = append([]string(nil), rule.Flags...)
	}
	return result
}

func cloneStringMap(values map[string]string) map[string]string {
	result := make(map[string]string, len(values))
	for name, value := range values {
		result[name] = value
	}
	return result
}

func stripProfileQuotes(value string) string {
	for len(value) >= 2 && (value[0] == '"' && value[len(value)-1] == '"' || value[0] == '\'' && value[len(value)-1] == '\'') {
		value = value[1 : len(value)-1]
	}
	return value
}

// SortedRepositoryNames provides deterministic diagnostics for configured
// repository maps.
func SortedRepositoryNames(repositories []RepositoryPath) []string {
	names := make([]string, 0, len(repositories))
	for _, repository := range repositories {
		names = append(names, repository.Name)
	}
	sort.Strings(names)
	return names
}
