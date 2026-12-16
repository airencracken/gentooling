package gentooling

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// RepositoryCategories describes one repository and its resolved master chain.
// The zero value represents a tree without a profiles/categories file.
type RepositoryCategories struct{ listed map[string]bool }

// ReadRepositoryCategories merges the categories provided by the selected
// repository and its masters (PMS 4.4). Pass the resolved roots, not every
// configured repository. An empty file explicitly supplies no categories.
func ReadRepositoryCategories(roots ...string) (RepositoryCategories, error) {
	var categories RepositoryCategories
	for _, root := range roots {
		path := filepath.Join(root, "profiles", "categories")
		info, err := os.Stat(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return RepositoryCategories{}, err
		}
		if !info.Mode().IsRegular() {
			return RepositoryCategories{}, fmt.Errorf("%w: invalid categories file %q", ErrInvalidData, path)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return RepositoryCategories{}, err
		}
		if categories.listed == nil {
			categories.listed = make(map[string]bool)
		}
		for raw := range strings.SplitSeq(string(data), "\n") {
			name := strings.TrimSpace(raw)
			if name == "" || strings.HasPrefix(name, "#") {
				continue
			}
			if !ValidCategoryName(name) {
				return RepositoryCategories{}, fmt.Errorf("%w: invalid category %q in %s", ErrInvalidData, name, path)
			}
			categories.listed[name] = true
		}
	}
	return categories, nil
}

// Contains checks a top-level directory before discovery or direct lookup.
// When no list is available, exclude repository support directories.
func (c RepositoryCategories) Contains(name string) bool {
	if name == "CVS" || !ValidCategoryName(name) {
		return false
	}
	if c.listed != nil {
		return c.listed[name]
	}
	switch name {
	case "profiles", "licenses", "metadata", "eclass", "scripts":
		return false
	}
	return true
}

// AllowsPackage applies the PMS 4.2 directory exclusions as well as the
// package name grammar. It does not test whether any versions exist.
func (c RepositoryCategories) AllowsPackage(category, name string) bool {
	return c.Contains(category) && name != "CVS" && ValidPackageName(name)
}
