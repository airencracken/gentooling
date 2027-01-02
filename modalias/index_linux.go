// Package modalias matches Linux PCI and USB modaliases to recorded drivers.
// Matches are candidates. It never loads modules or executes configuration.
package modalias

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"syscall"
)

type Driver struct {
	Name  string `json:"name"`
	State string `json:"state"` // present, missing, builtin, or unknown
	Path  string `json:"path,omitempty"`
}

type rule struct{ prefix, pattern, name string }

type Index struct {
	Missing  []string
	rules    []rule
	drivers  map[string]Driver
	excluded map[string]bool
	firmware map[string][]string
}

func normalize(name string) string { return strings.ReplaceAll(name, "-", "_") }

func module(file string) (string, error) {
	if !fs.ValidPath(file) {
		return "", fmt.Errorf("invalid module path %q", file)
	}
	name := path.Base(file)
	switch ext := path.Ext(name); ext {
	case ".zst", ".xz", ".gz":
		name = strings.TrimSuffix(name, ext)
	}
	base, ok := strings.CutSuffix(name, ".ko")
	if !ok || base == "" {
		return "", fmt.Errorf("invalid module filename %q", file)
	}
	return normalize(base), nil
}

// Load reads depmod's text files and the kernel's NUL-separated built-in
// metadata for one release. Missing inputs are reported separately so a
// caller can still consult a reference index on a stripped-down system.
func Load(ctx context.Context, dir string) (*Index, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return LoadRoot(ctx, root)
}

// LoadRoot reads one already confined module tree. The caller owns root.
func LoadRoot(ctx context.Context, root *os.Root) (*Index, error) {
	x := &Index{drivers: map[string]Driver{}, excluded: map[string]bool{}, firmware: map[string][]string{}}
	for _, file := range []string{"modules.dep", "modules.alias", "modules.builtin.modinfo"} {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := x.read(ctx, root, file); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
	}
	return x, nil
}

func (x *Index) read(ctx context.Context, root *os.Root, file string) error {
	f, err := root.OpenFile(file, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOCTTY, 0)
	if errors.Is(err, fs.ErrNotExist) {
		x.Missing = append(x.Missing, file)
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() || st.Size() > 64<<20 {
		return errors.New("expected a regular index up to 64 MiB")
	}
	limit := &io.LimitedReader{R: f, N: 64<<20 + 1}
	sc := bufio.NewScanner(limit)
	sc.Buffer(nil, 1<<20)
	if file == "modules.builtin.modinfo" {
		sc.Split(func(b []byte, eof bool) (int, []byte, error) {
			for i, c := range b {
				if c == 0 {
					return i + 1, b[:i], nil
				}
			}
			if eof && len(b) > 0 {
				return len(b), b, nil
			}
			return 0, nil, nil
		})
	}
	for sc.Scan() {
		if err := ctx.Err(); err != nil {
			return err
		}
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		var name, pattern string
		switch file {
		case "modules.dep":
			p, deps, ok := strings.Cut(line, ":")
			if !ok {
				return errors.New("invalid dependency record")
			}
			n, err := module(p)
			if err != nil {
				return err
			}
			if _, ok := x.drivers[n]; ok {
				x.excluded[n] = true
			}
			x.drivers[n] = Driver{Name: n, State: "unknown", Path: p}
			for _, dep := range strings.Fields(deps) {
				key, err := module(dep)
				if err != nil {
					return err
				}
				x.excluded[key] = true
			}
			continue
		case "modules.alias":
			parts := strings.Fields(line)
			if len(parts) < 2 || parts[0] != "alias" {
				return errors.New("invalid alias record")
			}
			if len(parts) != 3 && (strings.HasPrefix(parts[1], "pci:") || strings.HasPrefix(parts[1], "usb:")) {
				return errors.New("invalid device alias record")
			}
			pattern, name = parts[1], normalize(parts[len(parts)-1])
		default:
			if n, value, ok := strings.Cut(line, ".firmware="); ok {
				if n != "" && len(value) <= 4096 && fs.ValidPath(value) && value != "." && !strings.ContainsAny(value, "\\*?[\r\n") {
					key := normalize(n)
					x.firmware[key] = append(x.firmware[key], value)
				}
				continue
			}
			n, value, ok := strings.Cut(line, ".alias=")
			if !ok {
				continue
			}
			pattern, name = value, normalize(n)
			x.drivers[name] = Driver{Name: name, State: "builtin"}
			x.excluded[name] = true
		}
		if !strings.HasPrefix(pattern, "pci:") && !strings.HasPrefix(pattern, "usb:") {
			x.excluded[name] = true
			continue
		}
		if name == "" || strings.ContainsAny(name, " /\t\n") || len(pattern) > 2048 || strings.Contains(pattern, "\\") {
			return errors.New("invalid device alias")
		}
		if _, err := path.Match(pattern, ""); err != nil {
			return err
		}
		d := x.drivers[name]
		if d.Name == "" {
			d = Driver{Name: name, State: "unknown"}
		}
		if d.State == "unknown" && d.Path != "" {
			info, e := root.Stat(d.Path)
			switch {
			case errors.Is(e, fs.ErrNotExist):
				d.State = "missing"
			case e != nil:
				return e
			case info.Mode().IsRegular() && info.Size() > 0:
				d.State = "present"
			default:
				d.State = "missing"
			}
		}
		x.drivers[name] = d
		prefix := pattern
		if i := strings.IndexAny(pattern, "*?["); i >= 0 {
			prefix = pattern[:i]
		}
		x.rules = append(x.rules, rule{prefix, pattern, name})
	}
	if limit.N == 0 {
		return errors.New("index exceeds 64 MiB")
	}
	return sc.Err()
}

// BuiltinFirmware returns literal firmware names from modules.builtin.modinfo.
// Drivers can support multiple boards with different firmware requirements.
func (x *Index) BuiltinFirmware(name string) []string {
	names := slices.Clone(x.firmware[normalize(name)])
	slices.Sort(names)
	return slices.Compact(names)
}

// Match preserves competing aliases. Built-in entries do not need .ko files.
func (x *Index) Match(alias string) []Driver {
	var out []Driver
	for _, r := range x.rules {
		if !strings.HasPrefix(alias, r.prefix) {
			continue
		}
		if ok, _ := path.Match(r.pattern, alias); ok && !slices.Contains(out, x.drivers[r.name]) {
			out = append(out, x.drivers[r.name])
		}
	}
	return out
}

// Leaves returns present driver modules with only PCI/USB aliases, no
// recorded hard dependents, and no match in the supplied observations.
// The caller must account for boot needs, policy, and unplugged devices.
func (x *Index) Leaves(aliases, modules []string) []Driver {
	blocked := map[string]bool{}
	for _, n := range modules {
		blocked[normalize(n)] = true
	}
	for _, a := range aliases {
		for _, d := range x.Match(a) {
			blocked[d.Name] = true
		}
	}
	var out []Driver
	for n, d := range x.drivers {
		if d.State == "present" && !blocked[n] && !x.excluded[n] {
			out = append(out, d)
		}
	}
	slices.SortFunc(out, func(a, b Driver) int { return strings.Compare(a.Name, b.Name) })
	return out
}
