// Package initramfs writes uncompressed newc archives for small Linux boot
// environments. Inputs must come from a trusted toolchain.
package initramfs

import (
	"debug/elf"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Archive streams a single initramfs to the caller. Discard the output
// after any error. Directories are created automatically with mode 0755.
type Archive struct {
	w    io.Writer
	seen map[string]uint32
	libs map[string]string
}

func New(w io.Writer) *Archive {
	return &Archive{w: w, seen: make(map[string]uint32), libs: make(map[string]string)}
}

func (a *Archive) entry(name string, mode uint32, size int64, r io.Reader) error {
	if a.w == nil {
		return errors.New("archive already finished")
	}
	if size < 0 || size > 0xffffffff {
		return fmt.Errorf("invalid newc size for %q", name)
	}
	if _, ok := a.seen[name]; ok {
		return fmt.Errorf("duplicate member %q", name)
	}
	a.seen[name] = mode
	if _, err := fmt.Fprintf(a.w, "070701%08x%08x%08x%08x%08x%08x%08x%08x%08x%08x%08x%08x%08x%s\x00",
		len(a.seen), mode, 0, 0, 1, 0, size, 0, 0, 0, 0, len(name)+1, 0, name); err != nil {
		return err
	}
	if err := a.pad(int64(110 + len(name) + 1)); err != nil {
		return err
	}
	if size > 0 {
		if _, err := io.CopyN(a.w, r, size); err != nil {
			return err
		}
	}
	return a.pad(size)
}

func (a *Archive) pad(n int64) error {
	_, err := a.w.Write([]byte{0, 0, 0}[:(-n)&3])
	return err
}

func (a *Archive) parents(name string) error {
	if !fs.ValidPath(name) || name == "." || strings.IndexByte(name, 0) >= 0 || len(name) > 4094 || strings.SplitN(name, "/", 2)[0] == "TRAILER!!!" {
		return fmt.Errorf("invalid archive path %q", name)
	}
	for i := range name {
		if name[i] != '/' {
			continue
		}
		dir := name[:i]
		if mode, ok := a.seen[dir]; ok {
			if mode&0040000 == 0 {
				return fmt.Errorf("member %q is not a directory", dir)
			}
		} else if err := a.entry(dir, 0040755, 0, nil); err != nil {
			return err
		}
	}
	return nil
}

// File adds a regular file with a relative name and Unix permission bits.
func (a *Archive) File(name string, perm fs.FileMode, size int64, r io.Reader) error {
	if err := a.parents(name); err != nil {
		return err
	}
	if size > 0 && r == nil {
		return errors.New("missing file data")
	}
	return a.entry(name, 0100000|uint32(perm.Perm()), size, r)
}

// Tool adds a trusted ELF executable, its interpreter and transitive
// DT_NEEDED libraries without executing them. Search only the supplied
// directories, in order. Plugins, RPATH and ld.so.cache are not resolved.
func (a *Archive) Tool(name, source string, dirs []string) error {
	return a.elfFile(name, source, dirs, true)
}

func (a *Archive) elfFile(name, source string, dirs []string, tool bool) error {
	f, err := os.Open(source)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() {
		return fmt.Errorf("expected a regular ELF file at %q", source)
	}
	e, err := elf.NewFile(f)
	if err != nil {
		return fmt.Errorf("read ELF %q: %w", source, err)
	}
	if e.Type != elf.ET_EXEC && e.Type != elf.ET_DYN {
		return fmt.Errorf("unsupported ELF type in %q", source)
	}
	if err = a.File(name, 0755, st.Size(), f); err != nil {
		return err
	}
	if tool {
		for _, p := range e.Progs {
			if p.Type != elf.PT_INTERP {
				continue
			}
			data, err := io.ReadAll(io.LimitReader(p.Open(), 4096))
			if err != nil {
				return err
			}
			if len(data) < 3 || data[0] != '/' || data[len(data)-1] != 0 {
				return errors.New("invalid ELF interpreter")
			}
			lib := string(data[:len(data)-1])
			if err = a.library(lib[1:], lib, dirs); err != nil {
				return err
			}
		}
	}
	needed, err := e.ImportedLibraries()
	if err != nil {
		return err
	}
	for _, lib := range needed {
		if !fs.ValidPath(lib) || path.Base(lib) != lib || lib == "." {
			return fmt.Errorf("invalid library name %q", lib)
		}
		found := ""
		for _, dir := range dirs {
			candidate := filepath.Join(dir, lib)
			if fi, err := os.Stat(candidate); err == nil && fi.Mode().IsRegular() {
				found = candidate
				break
			}
		}
		if found == "" {
			return fmt.Errorf("missing %q needed by %q", lib, source)
		}
		if err = a.library("lib/"+lib, found, dirs); err != nil {
			return err
		}
	}
	return nil
}

func (a *Archive) library(name, source string, dirs []string) error {
	if prev, ok := a.libs[name]; ok {
		if prev != source {
			return fmt.Errorf("conflicting sources for %q", name)
		}
		return nil
	}
	a.libs[name] = source
	return a.elfFile(name, source, dirs, false)
}

// Finish writes the trailer. The caller retains ownership of the writer.
func (a *Archive) Finish() error {
	err := a.entry("TRAILER!!!", 0, 0, nil)
	a.w = nil
	return err
}
