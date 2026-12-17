package gentooling

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/airencracken/gentooling/pmscheck"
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

func TestProfileStackCorpus(t *testing.T) {
	for _, tc := range pmscheck.ProfileCases() {
		t.Run(tc.Name, func(t *testing.T) {
			d := NewProfileDefaults(map[string]string{})
			for _, layer := range tc.Layers {
				name, value, _ := strings.Cut(layer, "=")
				d.Assign(name, value)
			}
			value := d.Assign("OBSERVED", "$"+tc.Key)
			if got, want := pmscheck.ProfileAnswer(tc.Literal, value), pmscheck.ProfileAnswer(tc.Literal, tc.Want); got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}
}

// Enumerate 5^5 histories over two flags. Compute the oracle by deleting
// earlier tokens from a forward list, independently of the evaluator.
func TestProfileTokenHistories(t *testing.T) {
	choices := []string{"a", "b", "-a", "-b", "-*"}
	for i := 0; i < 3125; i++ {
		d := NewProfileDefaults(map[string]string{})
		var history, want []string
		n := i
		for range 5 {
			token := choices[n%len(choices)]
			n /= len(choices)
			history = append(history, token)
			switch token {
			case "-*":
				want = nil
			case "-a", "-b":
				want = slices.DeleteFunc(want, func(s string) bool { return s == token[1:] })
			default:
				want = append(want, token)
			}
			d.Assign("IUSE_IMPLICIT", token)
		}
		got := strings.Fields(d.Assign("OBSERVED", "$IUSE_IMPLICIT"))
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Fatalf("history %q gives %q, want %q", history, got, want)
		}
	}
}

func TestProfileSelfReferenceHistory(t *testing.T) {
	values := map[string]string{}
	d := NewProfileDefaults(values)
	d.Assign("USE", "a a -off")
	for i := 0; i < 64; i++ {
		if got := d.Assign("USE", "  ${USE}\t-x"); got != "  a a\t-x" {
			t.Fatalf("step %d, expanded %q", i, got)
		}
		if got := d.Assign("OBSERVED", "$USE"); got != "a a" {
			t.Fatalf("step %d, inherited %q", i, got)
		}
		if got := values["USE"]; got != "a -off -x" {
			t.Fatalf("step %d, decisions %q", i, got)
		}
	}
	d.Assign("USE", "$USE $USE")
	if got := d.Assign("OBSERVED", "$USE"); got != "a a a a" {
		t.Fatalf("two explicit references: %q", got)
	}
	d.Assign("USE", "-* b ${USE}")
	if got := d.Assign("OBSERVED", "$USE"); got != "b a a a a" {
		t.Fatalf("reset then substitute: %q", got)
	}
	d.Assign("USE_EXTRA", "xx")
	d.Assign("USE", "$USE_EXTRA")
	if got := d.Assign("OBSERVED", "$USE"); got != "b a a a a xx" {
		t.Fatalf("longer name: %q", got)
	}
}
