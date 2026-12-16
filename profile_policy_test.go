package gentooling

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/airencracken/gentooling/pmscheck"
)

func TestProfilePolicyInspection(t *testing.T) {
	for _, api := range []string{"7", "8", "9"} {
		for _, tc := range pmscheck.PolicyCases(api) {
			if tc.Want != "reject" {
				continue
			}
			t.Run(api+"/"+tc.Name, func(t *testing.T) {
				root, err := pmscheck.MakePolicy(api, tc.Args)
				if err != nil {
					t.Fatal(err)
				}
				defer os.RemoveAll(root)
				for _, selector := range []string{"active", "gentoo:leaf"} {
					if _, err := InspectProfile(t.Context(), DefaultSystemPaths(root), selector); !errors.Is(err, ErrUnsupportedProfileEAPI) {
						t.Errorf("%s accepted unsupported profile or gave wrong error: %v", selector, err)
					}
				}
			})
		}
	}
}

func TestProfilePolicyKeywords(t *testing.T) {
	for _, tc := range []struct {
		keywords, allow string
		visible, stable bool
	}{
		{"amd64 -*", "amd64", true, true},
		{"amd64 -amd64", "amd64", false, false},
		{"amd64 ~arm64", "amd64 ~arm64", true, false},
		{"amd64", "amd64 ~amd64", true, false},
		{"arm64", "amd64 arm64", true, true},
		{"amd64", "amd64 ~*", true, false},
		{"amd64", "amd64 **", true, false},
		{"amd64", "amd64 ~arm64", true, true},
		{"", "amd64 **", true, false},
	} {
		cfg := EffectiveConfig{Variables: map[string]string{"ARCH": "amd64"}}
		for _, kw := range strings.Fields(tc.allow) {
			cfg.AcceptKeywords = append(cfg.AcceptKeywords, KeywordChange{Keyword: kw, Enabled: true})
		}
		got, err := cfg.EvaluateVisibility(t.Context(), PackageVisibilityContext{ID: PackageID{Category: "cat", Name: "pkg", Version: "1"}, Keywords: strings.Fields(tc.keywords)})
		if err != nil || got.Visible != tc.visible || got.Stable != tc.stable {
			t.Errorf("%+v got %+v %v", tc, got, err)
		}
	}
}

func TestProfilePolicyRejectsInjectedPaths(t *testing.T) {
	args := pmscheck.PolicyCases("7")[0].Args
	outside := filepath.Join(t.TempDir(), "marker")
	args = append(args, "file:"+outside+":bad")
	if root, err := pmscheck.MakePolicy("7", args); err == nil {
		os.RemoveAll(root)
		t.Fatal("unrecognized policy accepted")
	}
	if _, err := os.Stat(outside); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
