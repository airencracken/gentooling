package gentooling_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/airencracken/gentooling"
)

func TestPublicProfileExplanationDiscoveryAndComparison(t *testing.T) {
	root := t.TempDir()
	repository := filepath.Join(root, "repository")
	base := filepath.Join(repository, "profiles", "base")
	selected := filepath.Join(repository, "profiles", "selected")
	alternate := filepath.Join(repository, "profiles", "alternate")
	active := filepath.Join(root, "etc", "portage", "make.profile")
	for path, value := range map[string]string{
		filepath.Join(base, "make.defaults"):                   "ARCH=amd64\nUSE=\"ssl gui\"\n",
		filepath.Join(base, "use.force"):                       "# profile constraint\nssl\n",
		filepath.Join(selected, "parent"):                      "../base\n",
		filepath.Join(selected, "make.defaults"):               "USE=\"-gui\"\n",
		filepath.Join(alternate, "make.defaults"):              "ARCH=amd64\nUSE=\"ssl gui X\"\n",
		filepath.Join(repository, "profiles", "profiles.desc"): "amd64 selected stable\namd64 alternate dev\n",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(value), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Dir(active), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(selected, active); err != nil {
		t.Fatal(err)
	}
	paths := gentooling.SystemPaths{Root: root, ActiveProfile: active, Repositories: []gentooling.RepositoryPath{{Name: "fixture", Path: repository}}}
	inspection, err := gentooling.InspectProfile(t.Context(), paths, "active")
	if err != nil {
		t.Fatal(err)
	}
	variable, found := inspection.ExplainVariable("USE")
	if !found || variable.Value != "ssl -gui" || len(variable.Steps) != 2 || variable.Steps[1].Before != "ssl gui" || variable.Steps[1].After != "ssl -gui" {
		t.Fatalf("public variable trace = %+v", variable)
	}
	if policy, found := inspection.ExplainPolicy("use.force"); !found || len(policy.Values) != 1 || policy.Values[0] != "ssl" {
		t.Fatalf("public policy explanation = %+v", policy)
	}
	use, err := inspection.Config.EvaluateUse(t.Context(), gentooling.PackageContext{
		ID:          gentooling.PackageID{Category: "cat", Name: "pkg", Version: "1"},
		DeclaredUse: []gentooling.UseDeclaration{{Name: "ssl"}, {Name: "gui"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	decision, _ := use.Decision("ssl")
	if !decision.Forced || !decision.Enabled || decision.Evidence[len(decision.Evidence)-1].Source.Line != 2 {
		t.Fatalf("public USE explanation = %+v", decision)
	}
	catalog, err := gentooling.ListProfiles(t.Context(), paths, gentooling.ProfileListOptions{})
	if err != nil || catalog.Architecture != "amd64" || len(catalog.Profiles) != 2 {
		t.Fatalf("public catalog = %+v, %v", catalog, err)
	}
	diff, err := gentooling.CompareProfiles(t.Context(), paths, "active", "fixture:alternate")
	if err != nil || diff.Before.Path != selected || diff.After.Path != alternate || len(diff.Defaults) == 0 {
		t.Fatalf("public comparison = %+v, %v", diff, err)
	}
	paths.ActiveProfile = ""
	catalog, err = gentooling.ListProfiles(t.Context(), paths, gentooling.ProfileListOptions{Architecture: "amd64"})
	if err != nil || len(catalog.Profiles) != 2 {
		t.Fatalf("explicit architecture discovery = %+v, %v", catalog, err)
	}
	if _, err := gentooling.ReadProfileDirectory(t.Context(), paths, alternate); err != nil {
		t.Fatal(err)
	}
	if _, err := gentooling.InspectProfile(t.Context(), paths, "missing:profile"); !errors.Is(err, gentooling.ErrInvalidData) {
		t.Fatalf("selector error is not typed: %v", err)
	}
	if target, err := os.Readlink(active); err != nil || target != selected {
		t.Fatalf("library changed active selection: %q, %v", target, err)
	}
}

func TestPublicProfileDirectoryResolution(t *testing.T) {
	root := t.TempDir()
	real := filepath.Join(root, "data")
	profiles := filepath.Join(root, "profiles")
	if err := os.MkdirAll(filepath.Join(real, "arch", "desktop"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("data", profiles); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("arch/desktop", filepath.Join(real, "alias")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(root, filepath.Join(real, "outside")); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{"/alias": "arch/desktop", "/alias/..": "arch", "/alias/../..": "."} {
		got, err := gentooling.ResolveProfileDirectory(profiles, profiles+path)
		if err != nil || got != filepath.Join(profiles, want) {
			t.Errorf("resolve %q = %q, %v", path, got, err)
		}
	}
	for _, path := range []string{"relative", profiles + "/outside", profiles + "/alias/../../.."} {
		if _, err := gentooling.ResolveProfileDirectory(profiles, path); !errors.Is(err, gentooling.ErrInvalidData) {
			t.Errorf("accepted %q: %v", path, err)
		}
	}
	if _, err := gentooling.ResolveProfileDirectory(profiles, profiles+"/missing/.."); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing component: %v", err)
	}
}
