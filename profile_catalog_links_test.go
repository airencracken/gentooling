package gentooling

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestProfileCatalogLinks(t *testing.T) {
	for _, mode := range []string{"leaf", "ancestor", "manifest", "escape", "missing", "loop", "file", "manifest-escape", "manifest-missing"} {
		t.Run(mode, func(t *testing.T) {
			paths, base, leaf := profileFixture(t)
			root := filepath.Dir(base)
			link := func(target, name string) {
				t.Helper()
				if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
					t.Fatal(err)
				}
			}
			expected := "default/linux/amd64"
			var failure error
			switch mode {
			case "leaf":
				link(expected, "current")
				expected = "current"
			case "ancestor":
				link("default", "arch")
				expected = "arch/linux/amd64"
			case "escape":
				link(t.TempDir(), "current")
				expected = "current"
				failure = ErrInvalidData
			case "missing":
				link("missing", "current")
				expected = "current"
				failure = os.ErrNotExist
			case "loop":
				link("current", "current")
				expected = "current"
			case "file":
				link("base/packages", "current")
				expected = "current"
				failure = ErrInvalidData
			}
			line := "# active\namd64 " + expected + " stable\n"
			switch mode {
			case "manifest":
				writeProfileFile(t, root, "catalog", line)
				link("catalog", "profiles.desc")
			case "manifest-escape":
				dir := t.TempDir()
				writeProfileFile(t, dir, "catalog", line)
				link(filepath.Join(dir, "catalog"), "profiles.desc")
				failure = ErrInvalidData
			case "manifest-missing":
				link("missing", "profiles.desc")
				failure = os.ErrNotExist
			default:
				writeProfileFile(t, root, "profiles.desc", line)
			}
			catalog, err := ListProfiles(t.Context(), paths, ProfileListOptions{})
			if failure != nil || mode == "loop" {
				if err == nil || failure != nil && !errors.Is(err, failure) || len(catalog.Profiles) != 0 {
					t.Fatalf("invalid catalog returned %+v, %v", catalog, err)
				}
				return
			}
			if err != nil || len(catalog.Profiles) != 1 {
				t.Fatalf("catalog %+v, %v", catalog, err)
			}
			selected := catalog.Profiles[0]
			if selected.Selector != "gentoo:"+expected || selected.Path != leaf || !selected.Selected || selected.Source.Path != filepath.Join(root, "profiles.desc") || selected.Source.Line != 2 {
				t.Fatalf("wrong candidate %+v", selected)
			}
			report, err := InspectProfile(t.Context(), paths, selected.Selector)
			if err != nil || report.ActivePath != leaf || len(report.Layers) != 2 || report.Layers[0].Path != base {
				t.Fatalf("alias inspection: %+v %v", report.Layers, err)
			}
		})
	}
}

func TestActiveCatalogAlias(t *testing.T) {
	paths, base, leaf := profileFixture(t)
	root := filepath.Dir(base)
	writeProfileFile(t, root, "profiles.desc", "amd64 default/linux/amd64 stable\n")
	if err := os.Symlink("default/linux/amd64", filepath.Join(root, "alias")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(paths.ActiveProfile, paths.ActiveProfile+".old"); err != nil {
		t.Fatal(err)
	}
	rel, err := filepath.Rel(filepath.Dir(paths.ActiveProfile), root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(rel+"/alias", paths.ActiveProfile); err != nil {
		t.Fatal(err)
	}
	catalog, err := ListProfiles(t.Context(), paths, ProfileListOptions{})
	if err != nil || catalog.ActivePath != leaf || len(catalog.Profiles) != 1 || !catalog.Profiles[0].Selected {
		t.Fatalf("active alias: %+v %v", catalog, err)
	}
}
