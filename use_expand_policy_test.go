package gentooling

import (
	"path/filepath"
	"testing"
)

func TestUseExpandReplacements(t *testing.T) {
	for _, tc := range []struct {
		name, conf, local string
		env               []string
		want              string
	}{
		{"profile", "", "", nil, "old new fallback"},
		{"replacement", "VIDEO_CARDS=\"new\"\n", "", nil, "new"},
		{"empty", "VIDEO_CARDS=\"\"\n", "", nil, ""},
		{"last", "VIDEO_CARDS=other\nVIDEO_CARDS=new\n", "", nil, "new"},
		{"append", "VIDEO_CARDS=\"${VIDEO_CARDS} other\"\n", "", nil, "old new other"},
		{"package", "VIDEO_CARDS=new\n", "cat/pkg video_cards_old\n", nil, "old new"},
		{"environment", "VIDEO_CARDS=new\n", "cat/pkg video_cards_old\n", []string{"VIDEO_CARDS=other"}, "other"},
		{"empty environment", "", "", []string{"VIDEO_CARDS="}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			paths, base, leaf := profileFixture(t)
			paths.ConfigRoot = filepath.Dir(paths.ActiveProfile)
			writeProfileFile(t, base, "make.defaults", "USE_EXPAND=VIDEO_CARDS\nVIDEO_CARDS=old\n")
			writeProfileFile(t, leaf, "make.defaults", "VIDEO_CARDS=new\n")
			writeProfileFile(t, paths.ConfigRoot, "make.conf", tc.conf)
			writeProfileFile(t, paths.ConfigRoot, "package.use", tc.local)
			cfg, err := ReadEffectiveConfig(t.Context(), paths, ConfigOptions{Environment: tc.env})
			if err != nil {
				t.Fatal(err)
			}
			pkg := PackageContext{ID: PackageID{Category: "cat", Name: "pkg", Version: "1"}, DeclaredUse: []UseDeclaration{{Name: "video_cards_old"}, {Name: "video_cards_new"}, {Name: "video_cards_other"}, {Name: "video_cards_fallback", Default: UseDefaultEnabled}, {Name: "unchanged", Default: UseDefaultEnabled}}}
			eval, err := cfg.EvaluateUse(t.Context(), pkg)
			if err != nil {
				t.Fatal(err)
			}
			if flag, _ := eval.Decision("unchanged"); !flag.Enabled {
				t.Error("unrelated flag was cleared")
			}
			var got string
			for _, suffix := range []string{"old", "new", "other", "fallback"} {
				if f, _ := eval.Decision("video_cards_" + suffix); f.Enabled {
					if got != "" {
						got += " "
					}
					got += suffix
				}
			}
			if got != tc.want {
				t.Errorf("got %q want %q", got, tc.want)
			}
		})
	}
}
