package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/airencracken/gentooling"
	"github.com/airencracken/gentooling/pmscheck"
)

func treeAnswer(r request) (string, error) {
	dir, err := pmscheck.MakeTree(r.EAPI, r.Args)
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	var masters []string
	if _, err := root.Stat("master"); err == nil {
		masters = append(masters, filepath.Join(dir, "master"))
	} else if !os.IsNotExist(err) {
		return "", err
	}
	tree, err := (gentooling.RepositoryFiles{Root: root}).OpenRecipeTree(filepath.Join(dir, "repo"), masters...)
	if errors.Is(err, gentooling.ErrUnsupportedProfileEAPI) {
		return "unsupported", nil
	}
	if err != nil {
		return "", err
	}
	var all, direct []string
	ctx := context.Background()
	if err := tree.Walk(ctx, func(x gentooling.Recipe) error { all = append(all, x.ID.CPV()); return nil }); err != nil {
		return "", err
	}
	if err := tree.WalkPackage(ctx, "cat", "pkg", func(x gentooling.Recipe) error { direct = append(direct, x.ID.CPV()); return nil }); err != nil {
		return "", err
	}
	slices.Sort(all)
	slices.Sort(direct)
	if !slices.Equal(all, direct) {
		return "", fmt.Errorf("walk %q disagrees with lookup %q", all, direct)
	}
	return strings.Join(append([]string{"eapi=" + tree.EAPI}, all...), " "), nil
}
