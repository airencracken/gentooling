package gentooling

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadPkgcoreIdentity(t *testing.T) {
	for _, mode := range []string{"absent", "moved", "partial", "wrong", "empty", "foreign", "missing", "symlink", "recipe", "dangling", "empty-recipe"} {
		t.Run(mode, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "app-misc", "some-pkg-1.0-r2")
			if err := os.MkdirAll(dir, 0755); err != nil {
				t.Fatal(err)
			}
			write := func(key, value string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(dir, key), []byte(value), 0644); err != nil {
					t.Fatal(err)
				}
			}
			symlink := func(key string) {
				if err := os.Symlink("unknown", filepath.Join(dir, key)); err != nil {
					t.Fatal(err)
				}
			}
			recipe := filepath.Base(dir) + ".ebuild"
			if mode != "recipe" && mode != "empty-recipe" {
				write(recipe, "EAPI=9\n")
			}
			if mode != "missing" && mode != "symlink" {
				write("PKGMANAGER", "pkgcore 0.12.51\n")
			}
			switch mode {
			case "moved":
				write("CATEGORY", "app-misc")
				write("PF", filepath.Base(dir))
			case "partial":
				write("CATEGORY", "app-misc")
			case "wrong":
				write("CATEGORY", "other")
				write("PF", filepath.Base(dir))
			case "empty":
				write("CATEGORY", "")
				write("PF", "")
			case "foreign":
				write("PKGMANAGER", "pkgcore 0.12.51x")
			case "symlink":
				symlink("PKGMANAGER")
			case "dangling":
				symlink("PF")
			case "empty-recipe":
				write(recipe, "")
			}
			id, err := ReadPkgcoreIdentity(dir)
			if mode == "absent" || mode == "moved" {
				if err != nil || id.CPV() != "app-misc/some-pkg-1.0-r2" {
					t.Fatalf("%v %v", id, err)
				}
			} else if err == nil {
				t.Fatalf("accepted %s", mode)
			}
		})
	}
}
