package gentooling

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
)

var pkgcoreMarker = regexp.MustCompile(`^pkgcore [0-9]+(\.[0-9]+)+$`)

// ReadPkgcoreIdentity checks an installed pkgcore record. pkgcore normally
// stores the CPV only in its directory and recipe name. A repository move
// may add both explicit fields. Never fill a partial or contrary identity.
// This checks consistency within a trusted VDB, not the origin of the files.
func ReadPkgcoreIdentity(dir string) (PackageID, error) {
	dir = filepath.Clean(dir)
	pf := filepath.Base(dir)
	category := filepath.Base(filepath.Dir(dir))
	id, err := ParsePackageID(category + "/" + pf)
	if err != nil || id.CPV() != category+"/"+pf {
		return PackageID{}, fmt.Errorf("%w: invalid installed CPV %q", ErrInvalidData, dir)
	}
	for _, path := range []string{filepath.Dir(dir), dir} {
		info, err := os.Lstat(path)
		if err != nil || !info.IsDir() {
			return PackageID{}, fmt.Errorf("%w: expected VDB directory %q", ErrInvalidData, path)
		}
	}
	marker, err := pkgcoreField(dir, "PKGMANAGER")
	if err != nil {
		return PackageID{}, err
	}
	if !pkgcoreMarker.MatchString(marker) {
		return PackageID{}, fmt.Errorf("%w: expected pkgcore PKGMANAGER", ErrInvalidData)
	}
	cat, catErr := pkgcoreField(dir, "CATEGORY")
	name, nameErr := pkgcoreField(dir, "PF")
	if !(os.IsNotExist(catErr) && os.IsNotExist(nameErr)) &&
		(catErr != nil || nameErr != nil || cat != category || name != pf) {
		return PackageID{}, fmt.Errorf("%w: inconsistent pkgcore identity for %s", ErrInvalidData, id.CPV())
	}
	info, err := os.Lstat(filepath.Join(dir, pf+".ebuild"))
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return PackageID{}, fmt.Errorf("%w: missing or invalid stored recipe for %s", ErrInvalidData, id.CPV())
	}
	return id, nil
}

func pkgcoreField(dir, key string) (string, error) {
	f, err := os.OpenFile(filepath.Join(dir, key), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("%w: invalid %s", ErrInvalidData, key)
	}
	data, err := io.ReadAll(io.LimitReader(f, 4097))
	if err != nil || len(data) > 4096 {
		return "", fmt.Errorf("%w: unreadable or oversized %s", ErrInvalidData, key)
	}
	return strings.TrimSuffix(string(data), "\n"), nil
}
