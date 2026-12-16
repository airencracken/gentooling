package gentooling

import (
	"errors"
	"path/filepath"
	"syscall"
	"testing"
)

// Watch the files themselves. A filtered result alone would not prove
// that the library checked the EAPI before opening package metadata.
func TestInstalledEAPIFilterReadOrder(t *testing.T) {
	root := t.TempDir()
	dir := writeInstalled(t, root, "cat/pkg-1", nil)
	fd, err := syscall.InotifyInit1(syscall.IN_NONBLOCK | syscall.IN_CLOEXEC)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.Close(fd)
	for _, name := range []string{"SLOT", "repository", "CONTENTS", "USE", "IUSE", "DEPEND", "COUNTER"} {
		if _, err := syscall.InotifyAddWatch(fd, filepath.Join(dir, name), syscall.IN_OPEN); err != nil {
			t.Fatal(err)
		}
	}
	var buf [4096]byte
	for _, accept := range []bool{false, true} {
		got, err := ReadInstalled(t.Context(), SystemPaths{VDB: root}, InstalledOptions{
			IncludeContents: true, AcceptEAPI: func(string) bool { return accept },
		})
		if err != nil || (len(got.Packages) == 1) != accept {
			t.Fatalf("accept %t: %+v, %v", accept, got, err)
		}
		n, err := syscall.Read(fd, buf[:])
		if accept && (err != nil || n <= 0) || !accept && !errors.Is(err, syscall.EAGAIN) {
			t.Fatalf("accept %t: %d event bytes, %v", accept, n, err)
		}
	}
}

// Reverse dependency queries need the full inventory, but only a selected
// package can contribute module paths to the final report.
func TestInstalledSelectiveContents(t *testing.T) {
	root := t.TempDir()
	writeInstalled(t, root, "cat/target-1", nil)
	consumer := writeInstalled(t, root, "cat/consumer-1", map[string]string{"RDEPEND": "cat/target"})
	fd, err := syscall.InotifyInit1(syscall.IN_NONBLOCK | syscall.IN_CLOEXEC)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.Close(fd)
	if _, err := syscall.InotifyAddWatch(fd, filepath.Join(consumer, "CONTENTS"), syscall.IN_OPEN); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ enabled, all bool }{{false, false}, {true, false}, {true, true}} {
		opts := InstalledOptions{Integrity: RequireComplete, IncludeContents: tc.enabled}
		if !tc.all {
			opts.ContentsFor = func(id PackageID) bool {
				return id.CP() == "cat/target" && id.Repository == "gentoo" && id.Slot == "0" && id.Subslot == "1"
			}
		}
		got, err := ReadInstalled(t.Context(), SystemPaths{VDB: root}, opts)
		if err != nil || len(got.Packages) != 2 {
			t.Fatalf("inventory: %v, %v", got, err)
		}
		a, b := got.Packages[0], got.Packages[1]
		if a.Dependencies.RDepend != "cat/target" || (a.Contents != "") != tc.all || (b.Contents != "") != tc.enabled {
			t.Errorf("wrong projection for %+v: %+v", tc, got.Packages)
		}
		var buf [4096]byte
		n, err := syscall.Read(fd, buf[:])
		if tc.all && (err != nil || n <= 0) || !tc.all && !errors.Is(err, syscall.EAGAIN) {
			t.Errorf("consumer CONTENTS open for %+v: %d, %v", tc, n, err)
		}
	}
}
