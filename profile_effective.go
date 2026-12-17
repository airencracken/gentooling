package gentooling

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// ErrUnsupportedProfileEAPI distinguishes unsupported levels from unreadable
// files and other invalid profile metadata.
var ErrUnsupportedProfileEAPI = fmt.Errorf("%w: unsupported EAPI", ErrInvalidData)

// A profile inherits no EAPI from a parent or an intermediate directory.
// Only the top-level EAPI 9 supplies a nonzero default (PMS 5.2.2).
func effectiveProfileEAPI(path string, repositories map[string]string) (string, error) {
	root := containingProfileRoot(path, repositories)

	if root == "" {
		return "", fmt.Errorf("%w: no repository for profile %q", ErrInvalidData, path)
	}
	top, err := readProfileEAPI(root, "0")
	if err != nil {
		return "", err
	}
	if !LookupEAPI(top).InheritProfileEAPI {
		top = "0"
	}
	return readProfileEAPI(path, top)
}

func readProfileEAPI(dir, fallback string) (string, error) {
	return RepositoryFiles{}.readProfileEAPI(dir, fallback)
}

func (f RepositoryFiles) readProfileEAPI(dir, fallback string) (string, error) {
	path := filepath.Join(dir, "eapi")
	info, err := f.Lstat(path)
	if os.IsNotExist(err) {
		return fallback, nil
	}
	if err != nil {
		return "", err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		info, err = f.Stat(path)
		if err != nil {
			return "", err
		}
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%w: invalid profile EAPI file %q", ErrInvalidData, path)
	}
	data, err := f.ReadFile(path)
	if err != nil {
		return "", err
	}
	level := strings.TrimSuffix(string(data), "\n")
	if KnownEAPI(level) {
		return level, nil
	}
	return "", fmt.Errorf("%w %q at %s", ErrUnsupportedProfileEAPI, level, path)
}

func (layer *ProfileLayer) readStableDefaults(ctx context.Context) error {
	lines, err := readProfileContributions(ctx, filepath.Join(layer.Path, "use.stable"))
	if err != nil {
		return err
	}
	for _, line := range lines {
		if !ValidUseName(strings.TrimPrefix(line.Value, "-")) {
			return fmt.Errorf("%w: invalid stable flag at %s:%d", ErrInvalidData, line.Source.Path, line.Source.Line)
		}
		layer.useStable = append(layer.useStable, flagChange(line.Value, line.Source, "profile"))
	}
	layer.packageLines["package.use.stable"], err = readProfileContributions(ctx, filepath.Join(layer.Path, "package.use.stable"))
	return err
}

// Apply the three sources in order within each profile before user settings.
func (profile *Profile) applyDefaults(ctx context.Context, pkg PackageContext, declared map[string]bool, apply func(FlagChange, string)) error {
	rules := func(changes []PackageFlagRule, kind string) error {
		return applyMatchingRules(ctx, changes, pkg.ID, declared, false, func(change FlagChange) { apply(change, kind) })
	}
	if !pkg.Stable || !slices.ContainsFunc(profile.Layers, func(layer ProfileLayer) bool {
		return len(layer.useStable) > 0 || len(layer.packageUseStable) > 0
	}) {
		return rules(profile.PackageUse, "profile-package-use")
	}
	for _, layer := range profile.Layers {
		for _, change := range layer.useStable {
			apply(change, "profile-stable-use")
		}
		if err := rules(layer.PackageUse, "profile-package-use"); err != nil {
			return err
		}
		if err := rules(layer.packageUseStable, "profile-package-stable-use"); err != nil {
			return err
		}
	}
	return nil
}

func containingProfileRoot(path string, repositories map[string]string) string {
	root := ""
	for _, dir := range repositories {
		if len(dir) > len(root) && withinRoot(path, dir) {
			root = dir
		}
	}
	return root
}
