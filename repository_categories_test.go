package gentooling

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestRepositoryCategoryScope(t *testing.T) {
	repo, master := t.TempDir(), t.TempDir()
	c, err := ReadRepositoryCategories(repo)
	if err != nil || !c.AllowsPackage("cat", "probe") || c.Contains("metadata") || c.AllowsPackage("cat", "CVS") || c.AllowsPackage("cat", "pkg-2") {
		t.Fatalf("implicit categories: %+v, %v", c, err)
	}
	write := func(root, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(root, "profiles"), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "profiles/categories"), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write(repo, "# empty\n")
	c, err = ReadRepositoryCategories(repo)
	if err != nil || c.Contains("cat") {
		t.Fatalf("empty categories: %+v, %v", c, err)
	}
	write(master, "cat\n")
	write(repo, "local\n\n# comment\n")
	c, err = ReadRepositoryCategories(repo, master)
	if err != nil || !c.Contains("cat") || !c.Contains("local") || c.Contains("other") {
		t.Fatalf("master categories: %+v, %v", c, err)
	}
	write(master, "../outside\n")
	if _, err := ReadRepositoryCategories(repo, master); !errors.Is(err, ErrInvalidData) {
		t.Fatalf("invalid master: %v", err)
	}
}

func TestRepositoryCandidateLinks(t *testing.T) {
	root := t.TempDir()
	repos := []Repository{{Name: "test", Location: root}}
	link := func(target, path string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, path); err != nil {
			t.Fatal(err)
		}
	}
	link("../cache", filepath.Join(root, "metadata/md5-cache"))
	link("../category", filepath.Join(root, "cache/cat"))
	path := filepath.Join(root, "category/probe-1")
	link("../record", path)
	if err := os.WriteFile(filepath.Join(root, "record"), []byte("EAPI=8\nSLOT=0\n"), 0644); err != nil {
		t.Fatal(err)
	}
	options := CandidateOptions{Integrity: RequireComplete}
	if _, err := ReadRepositoryCandidates(context.Background(), repos, options); err == nil {
		t.Fatal("unexpected link traversal by default")
	}
	options.FollowRepositoryLinks = true
	result, err := ReadRepositoryCandidates(context.Background(), repos, options)
	if err != nil || len(result.Candidates) != 1 || result.Candidates[0].ID.CPV() != "cat/probe-1" || result.Candidates[0].MetadataPath != filepath.Join(root, "metadata/md5-cache/cat/probe-1") {
		t.Fatalf("%+v %v", result, err)
	}
	if err := os.WriteFile(filepath.Join(root, "other"), []byte("EAPI=8\nSLOT=1\n"), 0644); err != nil {
		t.Fatal(err)
	}
	next := filepath.Join(root, "next")
	link("../other", next)
	options.afterMetadataRead = func(string) {
		if err := os.Rename(next, path); err != nil {
			t.Error(err)
		}
	}
	result, err = ReadRepositoryCandidates(context.Background(), repos, options)
	if err == nil || len(result.Candidates) != 0 || len(result.Issues) != 1 || result.Issues[0].Code != IssueConcurrentMutation {
		t.Fatalf("retarget: %+v %v", result, err)
	}
	options.afterMetadataRead = nil
	link("../category", next)
	if err := os.Rename(next, path); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadRepositoryCandidates(context.Background(), repos, options); err == nil {
		t.Fatal("accepted a directory as a cache file")
	}
}
