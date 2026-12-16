package gentooling

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

// RepositoryFiles uses native filesystem semantics by default. For a detached
// target, supply an open Root for the entire target (not each repository).
// Paths still include Root.Name(). Relative links may reach a sibling tree
// inside Root. Absolute links and paths escaping Root fail closed. The caller
// keeps Root open for the lifetime of the query.
type RepositoryFiles struct {
	Root *os.Root
}

func (f RepositoryFiles) Stat(path string) (os.FileInfo, error) {
	if f.Root == nil {
		return os.Stat(path)
	}
	name, err := filepath.Rel(f.Root.Name(), path)
	if err != nil {
		return nil, err
	}
	return f.Root.Stat(name)
}

func (f RepositoryFiles) Lstat(path string) (os.FileInfo, error) {
	if f.Root == nil {
		return os.Lstat(path)
	}
	name, err := filepath.Rel(f.Root.Name(), path)
	if err != nil {
		return nil, err
	}
	return f.Root.Lstat(name)
}

func (f RepositoryFiles) Open(path string) (*os.File, error) {
	if f.Root == nil {
		return os.Open(path)
	}
	name, err := filepath.Rel(f.Root.Name(), path)
	if err != nil {
		return nil, err
	}
	return f.Root.Open(name)
}

func (f RepositoryFiles) ReadFile(path string) ([]byte, error) {
	if f.Root == nil {
		return os.ReadFile(path)
	}
	file, err := f.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(file)
}

func (f RepositoryFiles) ReadDir(path string) ([]os.DirEntry, error) {
	if f.Root == nil {
		return os.ReadDir(path)
	}
	// Root.Open can block on a named pipe, unlike os.ReadDir.
	info, err := f.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, &os.PathError{Op: "readdir", Path: path, Err: syscall.ENOTDIR}
	}
	dir, err := f.Open(path)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	entries, err := dir.ReadDir(-1)
	slices.SortFunc(entries, func(a, b os.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return entries, err
}

// RepositoryEAPI reads the top-level profiles/eapi. A missing file means
// EAPI 0 even in an overlay with a newer master (PMS 4.4).
func (f RepositoryFiles) RepositoryEAPI(repo string) (string, error) {
	return f.readProfileEAPI(filepath.Join(repo, "profiles"), "0")
}

// ReadRegular follows links and rejects directories and special files
// before opening a repository input such as metadata/layout.conf.
func (f RepositoryFiles) ReadRegular(path string) ([]byte, error) {
	info, err := f.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: expected regular file %q", ErrInvalidData, path)
	}
	return f.ReadFile(path)
}
