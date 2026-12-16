package gentooling

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProfileVariableTraceExplainsIntroductionsReferencesAndResets(t *testing.T) {
	paths, base, leaf := profileFixture(t)
	writeProfileFile(t, base, "make.defaults", "ARCH=amd64\nUSE=\"ssl gui\"\nCFLAGS=-O1\n")
	writeProfileFile(t, leaf, "make.defaults", "USE=\"${USE} -ssl\"\nUSE=\"-* final\"\nCFLAGS=\"${CFLAGS} -O2\"\nEMPTY=\"\"\n")
	inspection, err := InspectProfile(t.Context(), paths, "active")
	if err != nil {
		t.Fatal(err)
	}
	use, found := inspection.ExplainVariable("USE")
	if !found || use.Value != "final" || len(use.Steps) != 3 {
		t.Fatalf("USE explanation = %+v", use)
	}
	if first := use.Steps[0]; first.WasDefined || first.Before != "" || first.After != "ssl gui" || first.Source.Path != filepath.Join(base, "make.defaults") || first.Source.Line != 2 {
		t.Fatalf("introduction evidence = %+v", first)
	}
	if modified := use.Steps[1]; !modified.WasDefined || !modified.Incremental || modified.Before != "ssl gui" || modified.After != "-ssl gui" || modified.Expression != "${USE} -ssl" || modified.Expanded != "ssl gui -ssl" {
		t.Fatalf("reference and removal evidence = %+v", modified)
	}
	if reset := use.Steps[2]; reset.Before != "-ssl gui" || reset.After != "final" || reset.Source.Line != 2 || reset.Expression != "-* final" {
		t.Fatalf("reset evidence = %+v", reset)
	}
	flags, found := inspection.ExplainVariable("CFLAGS")
	if !found || flags.Value != "-O1 -O2" || len(flags.Steps) != 2 || flags.Steps[1].Incremental {
		t.Fatalf("scalar reference evidence = %+v", flags)
	}
	if empty, found := inspection.ExplainVariable("EMPTY"); !found || empty.Value != "" {
		t.Fatalf("empty assignment lost: %+v, %v", empty, found)
	}
	if _, found := inspection.ExplainVariable("UNASSIGNED"); found {
		t.Fatal("unassigned variable reported as defined")
	}
	use.Steps[0].Expression = "tampered"
	again, _ := inspection.ExplainVariable("USE")
	if again.Steps[0].Expression == "tampered" {
		t.Fatal("explanation returned borrowed trace storage")
	}
	evaluation, err := inspection.Config.EvaluateUse(t.Context(), PackageContext{
		ID:          PackageID{Category: "cat", Name: "pkg", Version: "1"},
		DeclaredUse: []UseDeclaration{{Name: "ssl"}, {Name: "gui"}, {Name: "final"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"ssl", "gui", "final"} {
		decision, found := evaluation.Decision(name)
		if !found || decision.Enabled != (name == "final") {
			t.Fatalf("trace and package evaluation disagree for %s: %+v", name, decision)
		}
	}
}

func TestInspectedProfileExplainsUseForcesAndPackageMaskReasons(t *testing.T) {
	paths, base, _ := profileFixture(t)
	writeProfileFile(t, base, "use.force", "# required by profile\n\nssl\n")
	writeProfileFile(t, base, "package.mask", "# upstream regression\n=cat/pkg-1\n")
	inspection, err := InspectProfile(t.Context(), paths, "active")
	if err != nil {
		t.Fatal(err)
	}
	packageID := PackageID{Category: "cat", Name: "pkg", Version: "1"}
	use, err := inspection.Config.EvaluateUse(t.Context(), PackageContext{ID: packageID, DeclaredUse: []UseDeclaration{{Name: "ssl"}}})
	if err != nil {
		t.Fatal(err)
	}
	decision, _ := use.Decision("ssl")
	if !decision.Enabled || !decision.Forced {
		t.Fatalf("force not applied: %+v", decision)
	}
	force := decision.Evidence[len(decision.Evidence)-1]
	if force.Kind != "profile-force" || force.Source.Path != filepath.Join(base, "use.force") || force.Source.Line != 3 {
		t.Fatalf("force origin missing physical line: %+v", force)
	}
	visibility, err := inspection.Config.EvaluateVisibility(t.Context(), PackageVisibilityContext{ID: packageID, Keywords: []string{"amd64"}})
	if err != nil {
		t.Fatal(err)
	}
	if visibility.Visible || visibility.Status != VisibilityPackageMasked || len(visibility.Evidence) == 0 {
		t.Fatalf("mask not applied: %+v", visibility)
	}
	mask := visibility.Evidence[0]
	if mask.Source.Line != 2 || mask.Source.Path != filepath.Join(base, "package.mask") || !strings.Contains(mask.Reason, "upstream regression") {
		t.Fatalf("package mask rationale missing: %+v", mask)
	}
	policy, found := inspection.ExplainPolicy("use.force")
	if !found || len(policy.Contributions) == 0 {
		t.Fatalf("policy explanation missing: %+v", policy)
	}
	policy.Values[0] = "tampered"
	again, _ := inspection.ExplainPolicy("use.force")
	if again.Values[0] == "tampered" {
		t.Fatal("policy explanation returned borrowed storage")
	}
}

func TestReadProfileDirectoryAndInspectionDoNotRequireTemporaryWrites(t *testing.T) {
	paths, _, leaf := profileFixture(t)
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "not-created"))
	if err := os.Remove(paths.ActiveProfile); err != nil {
		t.Fatal(err)
	}
	loaded, err := ReadProfileDirectory(t.Context(), paths, leaf)
	if err != nil || loaded.ActivePath != leaf {
		t.Fatalf("direct profile load = %+v, %v", loaded, err)
	}
	inspection, err := InspectProfile(t.Context(), paths, leaf)
	if err != nil || inspection.ActivePath != leaf {
		t.Fatalf("direct profile inspection = %+v, %v", inspection, err)
	}
	if _, err := ReadProfileDirectory(t.Context(), paths, "relative"); !errors.Is(err, ErrInvalidData) {
		t.Fatalf("relative path error = %v", err)
	}
}

func TestProfileInspectionSharesConfigurationAssignmentSemantics(t *testing.T) {
	paths, base, leaf := profileFixture(t)
	writeProfileFile(t, base, "make.defaults", "ARCH=amd64\nCFLAGS=-O1\nCONFIG_PROTECT=/etc\n")
	writeProfileFile(t, leaf, "make.defaults", "CFLAGS=\"${CFLAGS} -O2\"\nCONFIG_PROTECT=/opt/config\n")
	inspection, err := InspectProfile(t.Context(), paths, "active")
	if err != nil {
		t.Fatal(err)
	}
	config, err := ReadEffectiveConfig(t.Context(), paths, ConfigOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"CFLAGS", "CONFIG_PROTECT"} {
		if inspection.Config.Variables[name] != config.Variables[name] {
			t.Fatalf("inspection/config disagree for %s: %q versus %q", name, inspection.Config.Variables[name], config.Variables[name])
		}
	}
}

func TestReadProfileDirectoryRejectsAncestorSymlinkEscape(t *testing.T) {
	paths, base, _ := profileFixture(t)
	outside := filepath.Join(t.TempDir(), "outside")
	writeProfileFile(t, outside, "make.defaults", "ARCH=amd64\n")
	alias := filepath.Join(filepath.Dir(base), "alias")
	if err := os.Symlink(filepath.Dir(outside), alias); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadProfileDirectory(t.Context(), paths, filepath.Join(alias, "outside")); !errors.Is(err, ErrInvalidData) {
		t.Fatalf("ancestor symlink escaped repository: %v", err)
	}
}
