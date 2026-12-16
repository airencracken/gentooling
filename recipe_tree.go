package gentooling

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// RecipeTree describes the source layout of one repository for one query.
// Reopen it after changing the master chain, category lists or profile EAPIs.
type RecipeTree struct {
	files      RepositoryFiles
	root       string
	categories RepositoryCategories
	EAPI       string
}

// Recipe is a regular ebuild file with a valid identity. Discovery does not
// evaluate its contents, determine visibility or consult a metadata cache.
type Recipe struct {
	ID   PackageID
	Path string
}

// OpenRecipeTree validates the selected repository and its resolved masters
// before listing any recipes. A master contributes categories, never an EAPI.
func (f RepositoryFiles) OpenRecipeTree(repo string, masters ...string) (*RecipeTree, error) {
	info, err := f.Stat(repo)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, &os.PathError{Op: "open", Path: repo, Err: syscall.ENOTDIR}
	}
	api, err := f.RepositoryEAPI(repo)
	if err != nil {
		return nil, err
	}
	for _, root := range masters {
		if _, err := f.RepositoryEAPI(root); err != nil {
			return nil, err
		}
	}
	categories, err := f.Categories(append([]string{repo}, masters...)...)
	if err != nil {
		return nil, err
	}
	return &RecipeTree{f, repo, categories, api}, nil
}

// Walk visits exactly three levels, in filename order. Never recurse through
// files/ or support directories, even if a link points back into the tree.
func (r *RecipeTree) Walk(ctx context.Context, visit func(Recipe) error) error {
	return r.directories(ctx, r.root, r.categories.Contains, func(cat string) error {
		return r.directories(ctx, filepath.Join(r.root, cat), func(pn string) bool {
			return r.categories.AllowsPackage(cat, pn)
		}, func(pn string) error {
			return r.recipes(ctx, cat, pn, visit, false)
		})
	})
}

func (r *RecipeTree) directories(ctx context.Context, dir string, accept func(string) bool, visit func(string) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	entries, err := r.files.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !accept(entry.Name()) {
			continue
		}
		mode, err := r.mode(dir, entry)
		if err != nil {
			return err
		}
		if mode.IsDir() {
			if err := visit(entry.Name()); err != nil {
				return err
			}
		}
	}
	return nil
}

// WalkPackage applies the same rules to a direct lookup. An absent category,
// a non-directory package and a package with no valid versions yield no calls.
func (r *RecipeTree) WalkPackage(ctx context.Context, category, name string, visit func(Recipe) error) error {
	if !r.categories.AllowsPackage(category, name) {
		return ctx.Err()
	}
	return r.recipes(ctx, category, name, visit, true)
}

func (r *RecipeTree) recipes(ctx context.Context, category, name string, visit func(Recipe) error, lookup bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	dir := filepath.Join(r.root, category, name)
	entries, err := r.files.ReadDir(dir)
	if lookup && (os.IsNotExist(err) || errors.Is(err, syscall.ENOTDIR)) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		stem, ok := strings.CutSuffix(entry.Name(), ".ebuild")
		if !ok || !strings.HasPrefix(stem, name+"-") {
			continue
		}
		pn, v := splitVersion(stem)
		if pn != name || v == "" {
			continue
		}
		mode, err := r.mode(dir, entry)
		if err != nil {
			return err
		}
		if mode.IsRegular() {
			id := PackageID{Category: category, Name: name, Version: v}
			if err := visit(Recipe{id, filepath.Join(dir, entry.Name())}); err != nil {
				return err
			}
		}
	}
	return nil
}

// A dangling link supplies no file. Preserve other errors so a partial scan
// cannot silently replace a complete index.
func (r *RecipeTree) mode(dir string, entry fs.DirEntry) (fs.FileMode, error) {
	if entry.Type()&fs.ModeSymlink == 0 {
		return entry.Type(), nil
	}
	info, err := r.files.Stat(filepath.Join(dir, entry.Name()))
	if os.IsNotExist(err) || errors.Is(err, syscall.ENOTDIR) {
		return fs.ModeIrregular, nil
	}
	if err != nil {
		return 0, err
	}
	return info.Mode(), nil
}
