package gentooling

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestTreeCacheScope(t *testing.T) {
	for _, variant := range []string{"valid", "unsupported", "hidden", "cvs", "unrelated"} {
		t.Run(variant, func(t *testing.T) {
			root := t.TempDir()
			write := func(path, data string) {
				path = filepath.Join(root, path)
				if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(data), 0644); err != nil {
					t.Fatal(err)
				}
			}
			write("metadata/md5-cache/cat/pkg-1", "EAPI=8\nSLOT=0\n")
			want := 1
			switch variant {
			case "unsupported":
				write("profiles/eapi", "unknown\n")
				want = 0
			case "hidden":
				write("metadata/md5-cache/cat/.tmp", "invalid\n")
			case "cvs":
				write("metadata/md5-cache/cat/CVS-1", "EAPI=8\nSLOT=0\n")
			case "unrelated":
				write("metadata/md5-cache/.git/obj-1", "EAPI=8\nSLOT=0\n")
			}
			options := CandidateOptions{Integrity: AllowPartial, FollowRepositoryLinks: true, AcceptEAPI: func(api string) bool { return api == "8" }}
			result, err := ReadRepositoryCandidates(t.Context(), []Repository{{Name: "repo", Location: root}}, options)
			if err != nil || len(result.Candidates) != want || (len(result.Issues) > 0) != (variant == "unsupported") {
				t.Fatalf("candidates=%d issues=%v error=%v", len(result.Candidates), result.Issues, err)
			}
		})
	}
}

func TestRecipeTreeBoundaries(t *testing.T) {
	base := t.TempDir()
	mount := filepath.Join(base, "mount")
	repo := filepath.Join(mount, "repo")
	pkg := filepath.Join(repo, "cat/pkg")
	if err := os.MkdirAll(pkg, 0755); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(mount)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	files := RepositoryFiles{Root: root}
	tree, err := files.OpenRecipeTree(repo)
	if err != nil {
		t.Fatal(err)
	}
	visit := func(Recipe) error { return errors.New("unexpected recipe") }
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := tree.Walk(ctx, visit); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	out := filepath.Join(base, "outside")
	if err := os.WriteFile(out, []byte("EAPI=9\n"), 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(pkg, "pkg-1.ebuild")
	for _, target := range []string{out, "../../../../outside", "pkg-1.ebuild"} {
		if err := os.Symlink(target, path); err != nil {
			t.Fatal(err)
		}
		for _, walk := range []func(func(Recipe) error) error{
			func(fn func(Recipe) error) error { return tree.Walk(t.Context(), fn) },
			func(fn func(Recipe) error) error { return tree.WalkPackage(t.Context(), "cat", "pkg", fn) },
		} {
			called := false
			if err := walk(func(Recipe) error { called = true; return nil }); err == nil || called {
				t.Errorf("accepted link %q", target)
			}
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(repo, "cat", "pipe"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := tree.WalkPackage(t.Context(), "cat", "pipe", visit); err != nil {
		t.Fatal(err)
	}
	stop := errors.New("stop")
	if err := tree.Walk(t.Context(), func(Recipe) error { return stop }); !errors.Is(err, stop) {
		t.Fatal(err)
	}
	if err := tree.WalkPackage(t.Context(), "cat", "../pkg", visit); err != nil {
		t.Fatal(err)
	}
}

func TestRepositoryMasters(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "metadata")
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "layout.conf")
	files := RepositoryFiles{}
	if err := os.WriteFile(path, []byte("masters = a b # comment\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if got, err := files.Masters(root); err != nil || strings.Join(got, " ") != "a b" {
		t.Fatalf("got %q %v", got, err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(path, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := files.Masters(root); !errors.Is(err, ErrInvalidData) {
		t.Fatalf("fifo: %v", err)
	}
}
