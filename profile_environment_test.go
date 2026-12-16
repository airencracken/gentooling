package gentooling_test

import (
	"slices"
	"testing"

	"github.com/airencracken/gentooling"
)

func TestProfileShellVariables(t *testing.T) {
	profile := map[string]string{"USE_EXPAND": "CPU GPU CPU", "USE_EXPAND_UNPREFIXED": "ARCH PLATFORM HOME", "USE_EXPAND_IMPLICIT": "ARCH\nCPU TMPDIR"}
	for _, api := range []string{"7", "8", "9"} {
		got, err := gentooling.ProfileShellVariables(api, profile)
		if err != nil {
			t.Fatal(err)
		}
		var want []string
		if api == "9" {
			want = []string{"ARCH", "CONFIG_PROTECT", "CONFIG_PROTECT_MASK", "CPU", "ENV_UNSET", "GPU", "IUSE_IMPLICIT", "PLATFORM", "USE", "USE_EXPAND", "USE_EXPAND_HIDDEN", "USE_EXPAND_IMPLICIT", "USE_EXPAND_UNPREFIXED", "USE_EXPAND_VALUES_ARCH", "USE_EXPAND_VALUES_CPU", "USE_EXPAND_VALUES_TMPDIR"}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: %v", api, got)
		}
	}
	if _, err := gentooling.ProfileShellVariables("future", profile); err == nil {
		t.Error("accepted unknown EAPI")
	}
	for _, bad := range []string{"X[0]", "-option", "A=B", "9name"} {
		if _, err := gentooling.ProfileShellVariables("9", map[string]string{"USE_EXPAND": bad}); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestExcludePhaseVariable(t *testing.T) {
	for _, name := range []string{"GZIP", "BZIP", "BZIP2", "CDPATH", "GREP_OPTIONS", "GREP_COLOR", "GLOBIGNORE", "IUSE_EFFECTIVE", "IUSE_REFERENCEABLE", "DESTTREE", "INSDESTTREE"} {
		if !gentooling.ExcludePhaseVariable(name) {
			t.Errorf("allowed %s", name)
		}
	}
	for _, name := range []string{"GZIP_OPT", "MY_DESTTREE", "RUSTFLAGS", "INSDESTTREE_EXTRA", "IUSE"} {
		if gentooling.ExcludePhaseVariable(name) {
			t.Errorf("suppressed %s", name)
		}
	}
}
