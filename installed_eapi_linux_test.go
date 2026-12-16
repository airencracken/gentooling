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
