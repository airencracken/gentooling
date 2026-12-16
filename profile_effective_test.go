package gentooling

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestLocalProfileUse(t *testing.T) {
	paths, _, leaf := profileFixture(t)
	paths.ConfigRoot = filepath.Dir(paths.ActiveProfile)
	local := filepath.Join(paths.ConfigRoot, "profile")
	writeProfileFile(t, leaf, "use.mask", "static-libs\n")
	writeProfileFile(t, local, "use.mask", "-static-libs\n")
	writeProfileFile(t, local, "make.defaults", "LOCAL=\"yes\"\n")
	writeProfileFile(t, local, "package.use.mask", "cat/pkg minizip\n")
	force := filepath.Join(local, "package.use.force")
	writeProfileFile(t, force, "10", "# first\ncat/pkg static-libs\n")
	writeProfileFile(t, force, "20", "cat/pkg -static-libs\n")
	writeProfileFile(t, force, "30", "# last\ncat/pkg static-libs\n")
	writeProfileFile(t, force, ".ignored", "malformed\n")
	writeProfileFile(t, filepath.Join(force, "subdir"), "ignored", "malformed\n")
	writeProfileFile(t, paths.ConfigRoot, "package.use", "cat/pkg minizip -static-libs\n")
	cfg, err := ReadEffectiveConfig(t.Context(), paths, ConfigOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Variables["LOCAL"] != "yes" || cfg.Profile.ActivePath != leaf {
		t.Errorf("effective defaults or active profile lost")
	}
	eval, err := cfg.EvaluateUse(t.Context(), PackageContext{ID: PackageID{Category: "cat", Name: "pkg", Version: "1"}, DeclaredUse: []UseDeclaration{{Name: "static-libs"}, {Name: "minizip"}}})
	if err != nil {
		t.Fatal(err)
	}
	minizip, _ := eval.Decision("minizip")
	static, _ := eval.Decision("static-libs")
	if minizip.Enabled || !minizip.Masked || !static.Enabled || !static.Forced || static.Masked {
		t.Fatalf("minizip=%+v static=%+v", minizip, static)
	}
	last := static.Evidence[len(static.Evidence)-1].Source
	if last.Path != filepath.Join(force, "30") || last.Line != 2 {
		t.Errorf("wrong override source %+v", last)
	}
	if report, err := InspectProfile(t.Context(), paths, "active"); err != nil || len(report.Layers) != 2 {
		t.Fatalf("local policy leaked into repository inspection: %v %v", report.Layers, err)
	}
	writeProfileFile(t, force, "40", "bad\n")
	if _, err := ReadEffectiveConfig(t.Context(), paths, ConfigOptions{}); !errors.Is(err, ErrInvalidData) {
		t.Errorf("malformed fragment was ignored: %v", err)
	}
}

func TestProfileRestrictionConflicts(t *testing.T) {
	for _, kind := range []string{"mask", "force"} {
		for _, scope := range []string{"use.", "use.stable.", "package.use.", "package.use.stable."} {
			t.Run(scope+kind, func(t *testing.T) {
				paths, _, leaf := profileFixture(t)
				writeProfileFile(t, leaf, "eapi", "9\n")
				body := "flag\n-flag\n"
				if scope == "package.use." || scope == "package.use.stable." {
					body = "cat/pkg flag -flag order\ncat/pkg -order\n"
				}
				writeProfileFile(t, leaf, scope+kind, body)
				cfg, err := ReadEffectiveConfig(t.Context(), paths, ConfigOptions{})
				if err != nil {
					t.Fatal(err)
				}
				eval, err := cfg.EvaluateUse(t.Context(), PackageContext{ID: PackageID{Category: "cat", Name: "pkg", Version: "1"}, DeclaredUse: []UseDeclaration{{Name: "flag"}, {Name: "order"}}, Stable: true})
				if err != nil {
					t.Fatal(err)
				}
				flag, _ := eval.Decision("flag")
				order, _ := eval.Decision("order")
				if flag.Masked != (kind == "mask") || flag.Forced != (kind == "force") || order.Masked || order.Forced {
					t.Errorf("flag=%+v order=%+v", flag, order)
				}
			})
		}
	}
}

func TestLocalProfileNoRedirect(t *testing.T) {
	paths, _, _ := profileFixture(t)
	paths.ConfigRoot = filepath.Dir(paths.ActiveProfile)
	if err := os.Symlink(t.TempDir(), filepath.Join(paths.ConfigRoot, "profile")); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadEffectiveConfig(t.Context(), paths, ConfigOptions{}); !errors.Is(err, ErrInvalidData) {
		t.Fatalf("redirected local profile: %v", err)
	}
}

func TestEffectiveProfileRepeatedParents(t *testing.T) {
	paths, base, leaf := profileFixture(t)
	right := filepath.Join(filepath.Dir(base), "right")
	writeProfileFile(t, base, "use.mask", "probe\n")
	writeProfileFile(t, right, "parent", "../base\n")
	writeProfileFile(t, right, "use.mask", "-probe\n")
	writeProfileFile(t, leaf, "parent", "../../../right\n../../../base\n")
	cfg, err := ReadEffectiveConfig(t.Context(), paths, ConfigOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Profile.Directories) != 4 || cfg.Profile.Directories[2] != base {
		t.Errorf("lost repeated base in %v", cfg.Profile.Directories)
	}
	evaluation, err := cfg.EvaluateUse(t.Context(), PackageContext{ID: PackageID{Category: "cat", Name: "pkg", Version: "1"}, DeclaredUse: []UseDeclaration{{Name: "probe"}}})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := evaluation.Decision("probe"); !got.Masked {
		t.Errorf("second visit did not restore mask: %+v", got)
	}
}

func TestEffectiveProfileDialects(t *testing.T) {
	for _, level := range []string{"7", "8", "9"} {
		t.Run(level, func(t *testing.T) {
			paths, base, leaf := profileFixture(t)
			root := filepath.Dir(base)
			writeProfileFile(t, root, "eapi", level+"\n")
			writeProfileFile(t, base, "eapi", level+"\n")
			writeProfileFile(t, base, "use.stable", "only\n-regular\n")
			writeProfileFile(t, base, "package.use", "cat/pkg regular -specific\n")
			writeProfileFile(t, base, "package.use.stable", "cat/pkg specific\n")
			writeProfileFile(t, leaf, "package.use.stable", "cat/pkg inherited\n")
			check := func(inherit bool) {
				t.Helper()
				cfg, err := ReadEffectiveConfig(t.Context(), paths, ConfigOptions{})
				if err != nil {
					t.Fatal(err)
				}
				for _, stable := range []bool{false, true} {
					eval, err := cfg.EvaluateUse(t.Context(), PackageContext{ID: PackageID{Category: "cat", Name: "pkg", Version: "1"}, DeclaredUse: []UseDeclaration{{Name: "only"}, {Name: "regular"}, {Name: "specific"}, {Name: "inherited"}}, Stable: stable})
					if err != nil {
						t.Fatal(err)
					}
					for key, want := range map[string]bool{"regular": true, "only": level == "9" && stable, "specific": level == "9" && stable, "inherited": inherit && stable} {
						if f, ok := eval.Decision(key); !ok || f.Enabled != want {
							t.Errorf("stable %v %s=%v, want %v", stable, key, f.Enabled, want)
						}
					}
				}
			}
			check(level == "9")
			writeProfileFile(t, leaf, "eapi", "9\n")
			check(true)
			writeProfileFile(t, root, "eapi", "09\n")
			if _, err := ReadEffectiveConfig(t.Context(), paths, ConfigOptions{}); !errors.Is(err, ErrInvalidData) {
				t.Errorf("ignored unknown repository EAPI: %v", err)
			}
		})
	}
}

func TestEffectiveProfileFeatures(t *testing.T) {
	for _, tc := range []struct {
		level            string
		provided, stable bool
	}{
		{"0", true, false}, {"1", true, false}, {"2", true, false}, {"3", true, false}, {"4", true, false},
		{"5", true, true}, {"6", true, true}, {"7", false, true}, {"8", false, true}, {"9", false, true},
	} {
		level := tc.level
		t.Run(level, func(t *testing.T) {
			paths, _, leaf := profileFixture(t)
			writeProfileFile(t, leaf, "eapi", level+"\n")
			writeProfileFile(t, leaf, "package.provided", "cat/pkg-1\n")
			writeProfileFile(t, leaf, "use.stable.force", "stable\n-stable\n")
			writeProfileFile(t, leaf, "package.use.stable.mask", "cat/pkg restricted\n")
			cfg, err := ReadEffectiveConfig(t.Context(), paths, ConfigOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if slices.Contains(cfg.Profile.PackageProvided, "cat/pkg-1") != tc.provided {
				t.Errorf("provided %v", cfg.Profile.PackageProvided)
			}
			if slices.Contains(cfg.Profile.UseStableForce, "stable") != tc.stable {
				t.Errorf("stable force %v", cfg.Profile.UseStableForce)
			}
			if (len(cfg.Profile.PackageUseStableMask) > 0) != tc.stable {
				t.Errorf("stable mask %v", cfg.Profile.PackageUseStableMask)
			}
		})
	}
}

func TestEffectiveProfileParentAliases(t *testing.T) {
	paths, base, leaf := profileFixture(t)
	root := filepath.Dir(base)
	writeProfileFile(t, filepath.Join(base, "inner"), "eapi", "9\n")
	writeProfileFile(t, filepath.Join(root, "fake"), "eapi", "9\n")
	if err := os.Symlink("base/inner", filepath.Join(root, "alias")); err != nil {
		t.Fatal(err)
	}
	for _, prefix := range []string{"../../../", "gentoo:"} {
		writeProfileFile(t, leaf, "parent", prefix+"alias/..\n")
		cfg, err := ReadEffectiveConfig(t.Context(), paths, ConfigOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if got := cfg.Profile.Directories[0]; got != base {
			t.Errorf("expected %s, got %s", base, got)
		}
		writeProfileFile(t, leaf, "parent", prefix+"missing/../fake\n")
		if _, err := ReadEffectiveConfig(t.Context(), paths, ConfigOptions{}); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("skipped missing component: %v", err)
		}
	}
}
