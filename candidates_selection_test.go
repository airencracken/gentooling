package gentooling

import (
	"errors"
	"sync/atomic"
	"testing"
)

func TestCandidateSelection(t *testing.T) {
	root := t.TempDir()
	repos := []Repository{{Name: "test", Location: root}}
	for _, category := range []string{"a", "b"} {
		for _, pf := range []string{"pkg-1", "pkg-2", "pkg-extra-1", "pkg--1", "other-1"} {
			writeCandidate(t, root, category, pf, "EAPI=8\nSLOT=0\n")
		}
	}
	writeCandidate(t, root, "a", "pkg-extra-2", "broken")
	for _, tc := range []struct {
		cat, pkg string
		count    int
	}{{"", "pkg", 4}, {"a", "pkg", 2}, {"a", "pkg-", 1}, {"b", "", 5}, {"c", "pkg", 0}, {"a", "none", 0}} {
		var reads atomic.Int32
		got, err := ReadRepositoryCandidates(t.Context(), repos, CandidateOptions{Integrity: RequireComplete, Category: tc.cat, Package: tc.pkg, afterMetadataRead: func(string) { reads.Add(1) }})
		if err != nil || len(got.Candidates) != tc.count || int(reads.Load()) != tc.count {
			t.Errorf("%s/%s candidates %d, reads %d, issues %v: %v", tc.cat, tc.pkg, len(got.Candidates), reads.Load(), got.Issues, err)
		}
		for _, c := range got.Candidates {
			if tc.cat != "" && tc.cat != c.ID.Category || tc.pkg != "" && tc.pkg != c.ID.Name {
				t.Errorf("unrelated candidate %s", c.ID.CPV())
			}
		}
	}
	for _, opts := range []CandidateOptions{{Category: "../bad"}, {Package: "pkg-1"}, {Category: "+bad"}, {Package: "x/y"}} {
		if _, err := ReadRepositoryCandidates(t.Context(), repos, opts); !errors.Is(err, ErrInvalidData) {
			t.Errorf("accepted invalid selection %+v: %v", opts, err)
		}
	}
}

func TestCandidateEAPI(t *testing.T) {
	for _, api := range []string{"7", "8", "9"} {
		t.Run(api, func(t *testing.T) {
			root := t.TempDir()
			repo := []Repository{{Name: "test", Location: root}}
			writeCandidate(t, root, "cat", "pkg-1", "SLOT=0\nEAPI="+api)
			for _, raw := range []string{"0" + api, api + " ", " " + api, api + "\r", "future\nEAPI=" + api, api + "\nEAPI=" + api} {
				file := writeCandidate(t, root, "cat", "pkg-2", "EAPI="+raw+"\nSLOT=bad\nRDEPEND=cat/poison\n")
				for _, mode := range []IntegrityMode{AllowPartial, RequireComplete} {
					got, err := ReadRepositoryCandidates(t.Context(), repo, CandidateOptions{Integrity: mode, AcceptEAPI: func(s string) bool { return s == api }})
					if mode == AllowPartial && err != nil || mode == RequireComplete && !errors.Is(err, ErrIncompleteEvidence) {
						t.Errorf("%q mode %v: %v", raw, mode, err)
					}
					if len(got.Candidates) != 1 || got.Candidates[0].ID.Version != "1" || len(got.Issues) != 1 || got.Issues[0].Path != file || got.Issues[0].Code != IssueInvalidMetadata || got.Issues[0].Package == nil || got.Issues[0].Package.Slot != "" {
						t.Errorf("%q candidates %d issues %v", raw, len(got.Candidates), got.Issues)
					}
				}
			}
		})
	}
}

func TestSnapshotSelectionAndEAPI(t *testing.T) {
	paths := snapshotFixture(t)
	repo := paths.Repositories[0].Path
	writeCandidate(t, repo, "app-misc", "example-2", "EAPI=8\nSLOT=0\n")
	writeCandidate(t, repo, "app-misc", "example-3", "EAPI=08\nSLOT=0\n")
	writeCandidate(t, repo, "app-misc", "example-extra-2", "EAPI=8\nSLOT=0\n")
	writeInstalled(t, paths.VDB, "app-misc/example-3", map[string]string{"EAPI": "08\n"})
	accept := func(id string) bool { return id == "8" }
	got, err := ReadSystemSnapshot(t.Context(), paths, SnapshotOptions{Consistency: StabilizedLockless,
		Installed: InstalledOptions{AcceptEAPI: accept}, IncludeCandidates: true,
		Candidates: CandidateOptions{Category: "app-misc", Package: "example", AcceptEAPI: accept},
	})
	if err != nil || len(got.Installed.Packages) != 1 || len(got.Installed.Issues) != 1 || len(got.Candidates.Candidates) != 1 || len(got.Candidates.Issues) != 1 {
		t.Fatalf("installed %d %v, candidates %d %v: %v", len(got.Installed.Packages), got.Installed.Issues, len(got.Candidates.Candidates), got.Candidates.Issues, err)
	}
	if got.Installed.Packages[0].ID.Version != "1" || got.Candidates.Candidates[0].ID.Version != "2" {
		t.Fatal("retained the wrong versions")
	}
}
