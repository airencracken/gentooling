package gentooling

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestRepositoryNamesAcrossReaders(t *testing.T) {
	for _, tc := range []struct {
		name  string
		valid bool
	}{{"repo-", true}, {"_alt", true}, {"gentoo", true}, {"-repo", false}, {"foo-1", false}, {"foo-1-r2", false}, {"bad.repo", false}} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			paths := DefaultSystemPaths(root)
			writeProfileFile(t, filepath.Dir(paths.ReposConf), "repos.conf", "["+tc.name+"]\nlocation = /repo\n")
			writeCandidate(t, root, "cat", "pkg-1", "EAPI=8\nSLOT=0\n")
			_, repoErr := ReadRepositories(t.Context(), paths)
			_, candidateErr := ReadRepositoryCandidates(t.Context(), []Repository{{Name: tc.name, Location: root}}, CandidateOptions{})
			_, profileErr := profileRepositories(root, []RepositoryPath{{Name: tc.name, Path: root}})
			for reader, err := range map[string]error{"configuration": repoErr, "candidate": candidateErr, "profile": profileErr} {
				if tc.valid && err != nil || !tc.valid && !errors.Is(err, ErrInvalidData) {
					t.Errorf("%s accepted=%v, error %v", reader, tc.valid, err)
				}
			}
			writeInstalled(t, paths.VDB, "cat/pkg-1", map[string]string{"repository": tc.name})
			got, err := ReadInstalled(t.Context(), paths, InstalledOptions{Integrity: RequireComplete})
			if (len(got.Packages) == 1) != tc.valid || (err == nil) != tc.valid {
				t.Errorf("installed evidence: %d packages, %v", len(got.Packages), err)
			}
		})
	}
}

func TestInventorySlotNames(t *testing.T) {
	for _, tc := range []struct {
		slot  string
		valid bool
	}{{"0", true}, {"foo+./_abi-1", true}, {"0/", false}, {"0/.abi", false}, {"0/-1", false}, {"0/+1", false}, {"0/a/b", false}, {"/0", false}, {"-1", false}, {"s p", false}} {
		root := t.TempDir()
		paths := DefaultSystemPaths(root)
		writeInstalled(t, paths.VDB, "cat/pkg-1", map[string]string{"SLOT": tc.slot})
		got, err := ReadInstalled(t.Context(), paths, InstalledOptions{Integrity: RequireComplete})
		if (len(got.Packages) == 1) != tc.valid || (err == nil) != tc.valid {
			t.Errorf("installed SLOT %q: %d records, %v", tc.slot, len(got.Packages), err)
		}
		writeCandidate(t, root, "cat", "pkg-1", "EAPI=9\nSLOT="+tc.slot+"\n")
		repo, err := ReadRepositoryCandidates(t.Context(), []Repository{{Name: "repo", Location: root}}, CandidateOptions{Integrity: RequireComplete})
		if (len(repo.Candidates) == 1) != tc.valid || (err == nil) != tc.valid {
			t.Errorf("cached SLOT %q: %d records, %v", tc.slot, len(repo.Candidates), err)
		}
	}
}
