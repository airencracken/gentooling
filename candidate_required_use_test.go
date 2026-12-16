package gentooling

import (
	"path/filepath"
	"testing"
)

func TestCandidateUseConstraints(t *testing.T) {
	paths, base, leaf := profileFixture(t)
	writeProfileFile(t, base, "make.defaults", `ARCH="amd64"
IUSE_IMPLICIT="hidden retired"
USE_EXPAND_IMPLICIT="ARCH ABI_X86"
USE_EXPAND_UNPREFIXED="ARCH"
USE_EXPAND_VALUES_ARCH="amd64 arm64"
USE_EXPAND="ABI_X86"
USE_EXPAND_VALUES_ABI_X86="32 64"
NATIVE="64"
ABI_X86="${NATIVE}"
`)
	writeProfileFile(t, leaf, "make.defaults", "IUSE_IMPLICIT=\"-retired added\"\n")
	writeProfileFile(t, leaf, "use.force", "hidden\n")
	writeProfileFile(t, leaf, "use.mask", "added\n")
	config, err := ReadEffectiveConfig(t.Context(), paths, ConfigOptions{})
	if err != nil {
		t.Fatal(err)
	}
	id := PackageID{Category: "app-misc", Name: "example", Version: "1"}
	item := RepositoryCandidate{ID: id, DeclaredUse: []UseDeclaration{{Name: "foo", Default: UseDefaultEnabled}}, Keywords: []string{"amd64"}, MetadataPath: filepath.Join(base, "cache")}
	snapshot := SystemSnapshot{Config: config, Candidates: CandidateInventory{Candidates: []RepositoryCandidate{item}}}
	for _, api := range []string{"7", "8", "9"} {
		t.Run(api, func(t *testing.T) {
			for _, tc := range []struct{ expr, status string }{
				{"hidden !added foo amd64 !arm64 abi_x86_64 !abi_x86_32", "visible"},
				{"!hidden", "required_use_masked"},
				{"^^ ( foo hidden )", "required_use_masked"},
				{"abi_x86_32? ( removed )", "invalid_required_use"},
				{"!retired", "invalid_required_use"},
				{"abi_x86_999", "invalid_required_use"},
				{"foo? (", "invalid_required_use"},
				{"foo", "visible"},
			} {
				c := &snapshot.Candidates.Candidates[0]
				c.EAPI, c.RequiredUse = api, tc.expr
				eval, err := snapshot.EvaluateCandidate(t.Context(), id)
				if err != nil {
					t.Fatal(err)
				}
				if got := eval.Visibility; string(got.Status) != tc.status || got.Visible != (tc.status == "visible") {
					t.Errorf("%s: got %s, want %s", tc.expr, got.Status, tc.status)
				}
				if len(eval.Candidate.DeclaredUse) != 1 || len(c.DeclaredUse) != 1 {
					t.Error("changed explicit IUSE")
				}
				if tc.expr == "foo" && len(eval.Use.Decisions) != 1 {
					t.Error("reported unrelated implicit flags")
				}
			}
		})
	}
	snapshot.Candidates.Candidates[0].RequiredUse = "!foo"
	snapshot.Candidates.Candidates[0].Keywords = []string{"~amd64"}
	got, err := snapshot.EvaluateCandidate(t.Context(), id)
	if err != nil || got.Visibility.Status != VisibilityKeywordMasked {
		t.Errorf("lost keyword mask: %+v %v", got.Visibility, err)
	}
}
