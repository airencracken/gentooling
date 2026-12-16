package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/airencracken/gentooling"
	"github.com/airencracken/gentooling/pmscheck"
)

func policyAnswer(r request) (string, error) {
	root, err := pmscheck.MakePolicy(r.EAPI, r.Args)
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(root)
	ctx := context.Background()
	config, err := gentooling.ReadEffectiveConfig(ctx, gentooling.DefaultSystemPaths(root), gentooling.ConfigOptions{})
	if errors.Is(err, gentooling.ErrUnsupportedProfileEAPI) {
		return "reject", nil
	}
	if err != nil {
		return "", err
	}
	id := gentooling.PackageID{Category: "cat", Name: "pkg", Version: "1", Repository: "gentoo", Slot: "0"}
	v, err := config.EvaluateVisibility(ctx, gentooling.PackageVisibilityContext{ID: id, Keywords: strings.Fields(r.Args[1])})
	if err != nil {
		return "", err
	}
	if !v.Visible {
		return "hidden", nil
	}
	pkg := gentooling.PackageContext{ID: id, Stable: v.Stable}
	for _, flag := range strings.Fields(r.Args[2]) {
		pkg.DeclaredUse = append(pkg.DeclaredUse, gentooling.UseDeclaration{Name: flag})
	}
	use, err := config.EvaluateUse(ctx, pkg)
	if err != nil {
		return "", err
	}
	var flags []string
	for _, d := range use.Decisions {
		if d.Enabled {
			flags = append(flags, d.Name)
		}
	}
	return fmt.Sprintf("system=%s stable=%t use=%s", strings.Join(config.Profile.System, ","), v.Stable, strings.Join(flags, ",")), nil
}
