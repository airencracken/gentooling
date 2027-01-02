// Package readiness inspects a Linux installation without running target programs.
// All target files are read through an explicitly opened root.
package readiness

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"unicode"
)

const (
	OK      = "observed"
	Review  = "review"
	Blocked = "blocked"
)

type Check struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Detail string `json:"detail"`
	Next   string `json:"next,omitempty"`
}

type Report struct {
	Schema        string       `json:"schema"`
	Target        string       `json:"target"`
	Scope         string       `json:"scope"`
	Blocked       bool         `json:"blocked"`
	Next          string       `json:"next,omitempty"`
	Checks        []Check      `json:"checks"`
	ModuleRelease string       `json:"module_release,omitempty"`
	Devices       []Comparison `json:"devices,omitempty"`
}

func (r *Report) add(id, status, detail, next string) {
	r.Checks = append(r.Checks, Check{id, status, detail, next})
	if status == Blocked && !r.Blocked {
		r.Next = next
		r.Blocked = true
	} else if r.Next == "" {
		r.Next = next
	}
}

// Text uses only observed facts. An empty blocker list is not a boot guarantee.
func (r Report) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s  |  %q  |  read-only\n", r.Scope, r.Target)
	if r.Next != "" {
		fmt.Fprintf(&b, "\nNext step  %s\n", r.Next)
	}
	for _, c := range r.Checks {
		fmt.Fprintf(&b, "\n%-9s %s  %s\n", c.Status, c.ID, c.Detail)
		if c.Next != "" && c.Next != r.Next {
			fmt.Fprintf(&b, "          %s\n", c.Next)
		}
	}
	return strings.Map(func(c rune) rune {
		if c != '\n' && !unicode.IsPrint(c) {
			return '?'
		}
		return c
	}, b.String())
}

func read(root *os.Root, name string) (string, error) {
	const limit = 2 << 20
	f, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOCTTY, 0)
	if err != nil {
		return "", err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return "", err
	}
	if !st.Mode().IsRegular() || st.Size() > limit {
		return "", errors.New("expected a small regular file")
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return "", err
	}
	if len(data) > limit {
		return "", errors.New("file too large")
	}
	return string(data), nil
}

func directory(root *os.Root, path string) bool {
	st, err := root.Stat(path)
	return err == nil && st.IsDir()
}
func file(root *os.Root, path string) bool {
	st, err := root.Stat(path)
	return err == nil && st.Mode().IsRegular() && st.Size() > 0
}
func names(root *os.Root, dir string) ([]string, error) {
	f, err := root.OpenFile(dir, os.O_RDONLY|syscall.O_DIRECTORY, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	ns, err := f.Readdirnames(8193)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if len(ns) > 8192 {
		return nil, errors.New("too many directory entries")
	}
	slices.Sort(ns)
	return ns, nil
}

// OpenTarget rejects the running system and aliases of it for installer checks.
func OpenTarget(path string) (*os.Root, error) {
	if !filepath.IsAbs(path) || strings.Contains(path+"/", "/../") {
		return nil, errors.New("use an absolute target without .. components")
	}
	path = filepath.Clean(path)
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, err
	}
	if real != path {
		return nil, fmt.Errorf("review the actual mountpoint %q instead of a symlink", real)
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, err
	}
	here, err := root.Stat(".")
	if err == nil {
		var live os.FileInfo
		live, err = os.Stat("/")
		if err == nil && os.SameFile(here, live) {
			err = errors.New("refusing the running root or a bind mount of it")
		}
	}
	if err != nil {
		root.Close()
		return nil, err
	}
	return root, nil
}
