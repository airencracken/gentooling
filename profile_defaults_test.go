package gentooling

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestProfileSubstitutionAndGroupHistory(t *testing.T) {
	config, base, leaf := profileInspectionFixture(t)
	paths := profileInspectionTestPaths(config)
	writeProfileFixture(t, filepath.Join(base, "make.defaults"), `USE="a b"
ENV_UNSET="A B"
CONFIG_PROTECT="/etc /usr"
USE_EXPAND="OLD CPU"
USE_EXPAND_UNPREFIXED="ARCH LANGS"
ARCH="amd64"
OLD="a b"
LANGS="en de"
CPU="a b"
LATE="one two"
`)
	writeProfileFixture(t, filepath.Join(leaf, "make.defaults"), `USE="-a c"
ENV_UNSET="-A C"
CONFIG_PROTECT="-* /opt"
CPU="-* d"
LANGS="-de nl"
LATE="-one three"
USE_EXPAND="-OLD LATE"
OLD="replacement"
ENABLED="${USE}"
REMOVED="$ENV_UNSET"
PATHS="${CONFIG_PROTECT}"
GROUPS_SEEN="$CPU,$LANGS,${LATE},${OLD}"
FUTURE="$AFTER"
AFTER="late"
`)
	cfg, err := ReadEffectiveConfig(t.Context(), paths, ConfigOptions{})
	if err != nil {
		t.Fatal(err)
	}
	report, err := InspectProfile(t.Context(), paths, "active")
	if err != nil {
		t.Fatal(err)
	}
	for _, values := range []map[string]string{cfg.Variables, report.Config.Variables} {
		for name, want := range map[string]string{"ENV_UNSET": "B C", "REMOVED": "B C", "ENABLED": "b c", "PATHS": "/opt", "CPU": "d", "LANGS": "en nl", "LATE": "two three", "OLD": "replacement", "GROUPS_SEEN": "d,en nl,two three,replacement", "FUTURE": ""} {
			if got, ok := values[name]; !ok || got != want {
				t.Errorf("%s = %q, want %q", name, got, want)
			}
		}
	}
	if steps, ok := report.ExplainVariable("LANGS"); !ok || len(steps.Steps) != 2 || !steps.Steps[1].Incremental || steps.Steps[1].After != "en nl" {
		t.Errorf("unprefixed history %+v", steps)
	}
}

func TestProfileGroupResetScope(t *testing.T) {
	config, base, leaf := profileInspectionFixture(t)
	paths := profileInspectionTestPaths(config)
	writeProfileFixture(t, filepath.Join(base, "make.defaults"), `USE="ssl"
USE_EXPAND="CPU"
USE_EXPAND_UNPREFIXED="ARCH LANGS"
ARCH="amd64"
CPU="a b"
LANGS="nl de"
`)
	writeProfileFixture(t, filepath.Join(leaf, "make.defaults"), `CPU="a -* x -* d"
LANGS="-* en"
`)
	cfg, err := ReadEffectiveConfig(t.Context(), paths, ConfigOptions{})
	if err != nil {
		t.Fatal(err)
	}
	report, err := InspectProfile(t.Context(), paths, "active")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []EffectiveConfig{cfg, report.Config} {
		if got := strings.Join(changeNames(c.ProfileUse), " "); got != "ssl amd64 cpu_d en" {
			t.Errorf("profile USE = %q", got)
		}
	}
}
