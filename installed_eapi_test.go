package gentooling

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestInstalledEAPIFilter(t *testing.T) {
	for _, level := range []string{"7", "8", "9"} {
		t.Run(level, func(t *testing.T) {
			for _, bad := range []string{"0" + level + "\n", level + " ", " " + level + "\n", level + "\n\n", level + "\r\n", "future"} {
				root := t.TempDir()
				writeInstalled(t, root, "cat/good-1", map[string]string{"EAPI": level + "\n"})
				writeInstalled(t, root, "cat/good-2", map[string]string{"EAPI": level})
				dir := writeInstalled(t, root, "cat/bad-1", map[string]string{"EAPI": bad, "SLOT": "", "COUNTER": "bad"})
				for _, mode := range []IntegrityMode{AllowPartial, RequireComplete} {
					opts := InstalledOptions{Integrity: mode, IncludeContents: true, AcceptEAPI: func(id string) bool { return id == level }}
					got, err := ReadInstalled(t.Context(), SystemPaths{VDB: root}, opts)
					if mode == AllowPartial && err != nil || mode == RequireComplete && !errors.Is(err, ErrIncompleteEvidence) {
						t.Fatalf("%q mode %v: %v", bad, mode, err)
					}
					if len(got.Packages) != 2 || got.Packages[0].ID.CPV() != "cat/good-1" || got.Packages[1].ID.CPV() != "cat/good-2" ||
						len(got.Issues) != 1 || got.Issues[0].Path != filepath.Join(dir, "EAPI") || got.Issues[0].Code != IssueInvalidMetadata || !errors.Is(got.Issues[0], ErrInvalidData) {
						t.Fatalf("%q mode %v: %+v", bad, mode, got)
					}
				}
			}
		})
	}
}

func TestInstalledEAPIFilterOptional(t *testing.T) {
	root := t.TempDir()
	dir := writeInstalled(t, root, "cat/new-1", map[string]string{"EAPI": "future\n", "repository": "<absent>"})
	if err := os.Symlink("missing", filepath.Join(dir, "repository")); err != nil {
		t.Fatal(err)
	}
	read := func(accept func(string) bool) InstalledInventory {
		t.Helper()
		got, err := ReadInstalled(t.Context(), SystemPaths{VDB: root}, InstalledOptions{AcceptEAPI: accept})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := read(func(string) bool { return false }); len(got.Issues) != 1 || got.Issues[0].Path != filepath.Join(dir, "EAPI") {
		t.Fatalf("filtered: %+v", got)
	}
	if got := read(nil); len(got.Issues) != 1 || got.Issues[0].Path != filepath.Join(dir, "repository") {
		t.Fatalf("unfiltered: %+v", got)
	}
	if err := os.Remove(filepath.Join(dir, "repository")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "repository"), []byte("test"), 0644); err != nil {
		t.Fatal(err)
	}
	if got := read(nil); len(got.Packages) != 1 || got.Packages[0].EAPI != "future" {
		t.Fatalf("raw inventory: %+v", got)
	}
}

func TestInstalledEAPISelectionMutation(t *testing.T) {
	root := t.TempDir()
	dir := writeInstalled(t, root, "cat/changed-1", nil)
	path := filepath.Join(dir, "EAPI")
	got, err := ReadInstalled(t.Context(), SystemPaths{VDB: root}, InstalledOptions{
		Integrity:  RequireComplete,
		AcceptEAPI: func(id string) bool { return id == "8" },
		afterRequiredSnapshot: func(string) {
			if err := os.WriteFile(path, []byte("future\n"), 0644); err != nil {
				t.Error(err)
			}
		},
	})
	if !errors.Is(err, ErrIncompleteEvidence) || len(got.Packages) != 0 || len(got.Issues) != 1 ||
		got.Issues[0].Path != path || !errors.Is(got.Issues[0], ErrConcurrentMutation) {
		t.Fatalf("changed EAPI: %+v %v", got, err)
	}
}
