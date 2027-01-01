// Package storage traces Linux mounts and inventories block devices from
// caller-supplied sysfs, procfs and optional udev metadata.
package storage

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
)

// Trace lists each device once. Parents refer to backing devices by major:minor.
type Trace struct {
	Mount      string `json:"mount"`
	Filesystem string `json:"filesystem"`
	Device     string `json:"device"`
	Nodes      []Node `json:"nodes"`
}

type Node struct {
	Device  string   `json:"device"`
	Name    string   `json:"name"`
	Kind    string   `json:"kind"`
	Mapping string   `json:"mapping,omitempty"`
	Model   string   `json:"model,omitempty"`
	Driver  string   `json:"driver,omitempty"`
	PCI     string   `json:"pci,omitempty"`
	Parents []string `json:"parents"`
}

var devNumber = regexp.MustCompile(`^[0-9]+:[0-9]+$`)
var unescape = strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, "\\")

// Mount requires an exact, unambiguous mountpoint. Never substitute the
// containing filesystem if a target mount is missing.
func Mount(ctx context.Context, sys *os.Root, mountinfo io.Reader, mount string) (Trace, error) {
	if !filepath.IsAbs(mount) {
		return Trace{}, errors.New("expected an absolute mountpoint")
	}
	t := Trace{Mount: filepath.Clean(mount)}
	sc := bufio.NewScanner(mountinfo)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		if err := ctx.Err(); err != nil {
			return Trace{}, err
		}
		fields := strings.Fields(sc.Text())
		if len(fields) < 10 || unescape.Replace(fields[4]) != t.Mount {
			continue
		}
		sep := slices.Index(fields, "-")
		if sep < 6 || sep+3 >= len(fields) || !devNumber.MatchString(fields[2]) {
			return Trace{}, errors.New("invalid mountinfo record")
		}
		if t.Device != "" {
			return Trace{}, fmt.Errorf("multiple mounts at %q", mount)
		}
		t.Device, t.Filesystem = fields[2], fields[sep+1]
	}
	if err := sc.Err(); err != nil {
		return Trace{}, err
	}
	if t.Device == "" {
		return Trace{}, fmt.Errorf("%q is not an exact mountpoint", mount)
	}
	if strings.HasPrefix(t.Device, "0:") {
		return Trace{}, fmt.Errorf("%s mount %q has no direct block device in mountinfo (%s)", t.Filesystem, mount, t.Device)
	}
	seen := map[string]bool{}
	var walk func(string) error
	walk = func(dev string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if done, ok := seen[dev]; ok {
			if !done {
				return fmt.Errorf("cycle at block device %s", dev)
			}
			return nil
		}
		if len(seen) >= 256 {
			return errors.New("storage trace exceeds 256 devices")
		}
		seen[dev] = false
		n, err := readNode(sys, dev, nil)
		if err != nil {
			return fmt.Errorf("trace %s: %w", dev, err)
		}
		t.Nodes = append(t.Nodes, n)
		for _, parent := range n.Parents {
			if err := walk(parent); err != nil {
				return err
			}
		}
		seen[dev] = true
		return nil
	}
	if err := walk(t.Device); err != nil {
		return Trace{}, err
	}
	return t, nil
}

func read(sys *os.Root, path string) (string, error) {
	f, err := sys.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOCTTY, 0)
	if err != nil {
		return "", err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return "", err
	}
	if !st.Mode().IsRegular() {
		return "", fmt.Errorf("invalid attribute %s", path)
	}
	b, err := io.ReadAll(io.LimitReader(f, 65537))
	if err != nil {
		return "", err
	}
	if len(b) > 65536 {
		return "", fmt.Errorf("oversized attribute %s", path)
	}
	return strings.TrimSpace(string(b)), nil
}

func field(text, name string) string {
	for _, line := range strings.Split(text, "\n") {
		if v, ok := strings.CutPrefix(line, name+"="); ok {
			return v
		}
	}
	return ""
}

// ParseMapping classifies a Linux dm/uuid value. For LUKS it also returns
// the canonical header UUID when present. Never infer it from the alias.
func ParseMapping(id string) (kind, header string) {
	switch {
	case strings.HasPrefix(id, "LVM-"):
		return "lvm", ""
	case strings.HasPrefix(id, "CRYPT-LUKS2-"):
		kind = "luks2"
	case strings.HasPrefix(id, "CRYPT-LUKS1-"):
		kind = "luks1"
	case strings.HasPrefix(id, "CRYPT-"):
		return "dm-crypt", ""
	default:
		return "device-mapper", ""
	}
	h, _, ok := strings.Cut(id[len("CRYPT-LUKS2-"):], "-")
	if !ok || len(h) != 32 || strings.Trim(h, "0123456789abcdefABCDEF") != "" {
		return kind, ""
	}
	return kind, strings.ToLower(h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:])
}

func readNode(sys *os.Root, dev string, sequence *string) (Node, error) {
	n := Node{Device: dev, Kind: "disk", Parents: []string{}}
	if !devNumber.MatchString(dev) {
		return n, errors.New("invalid block number")
	}
	dir := "dev/block/" + dev + "/"
	ev, err := read(sys, dir+"uevent")
	if err != nil {
		return n, err
	}
	if sequence != nil {
		*sequence = field(ev, "DISKSEQ")
	}
	n.Name = field(ev, "DEVNAME")
	if n.Name == "" || field(ev, "MAJOR")+":"+field(ev, "MINOR") != dev {
		return n, errors.New("missing or inconsistent block identity")
	}
	if field(ev, "DEVTYPE") == "partition" {
		n.Kind = "partition"
		// Resolve '..' after following the sysfs link. Never infer a parent
		// by stripping digits from an NVMe or MMC device name.
		parent, err := read(sys, dir+"../dev")
		if err != nil {
			return n, err
		}
		n.Parents = append(n.Parents, parent)
		return n, nil
	}
	if field(ev, "DEVTYPE") != "disk" {
		return n, errors.New("unsupported device type")
	}
	if name, err := read(sys, dir+"dm/name"); err == nil {
		n.Mapping, n.Kind = name, "device-mapper"
		id, err := read(sys, dir+"dm/uuid")
		if err != nil {
			return n, err
		}
		n.Kind, _ = ParseMapping(id)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return n, err
	}
	if level, err := read(sys, dir+"md/level"); err == nil {
		n.Kind = "md-" + level
	} else if !errors.Is(err, fs.ErrNotExist) {
		return n, err
	}
	children, err := sys.OpenFile(dir+"slaves", os.O_RDONLY|syscall.O_DIRECTORY, 0)
	if err != nil {
		return n, err
	}
	defer children.Close()
	names, err := children.Readdirnames(257)
	if err != nil && !errors.Is(err, io.EOF) {
		return n, err
	}
	if len(names) > 256 {
		return n, errors.New("too many backing devices")
	}
	slices.Sort(names)
	for _, name := range names {
		parent, err := read(sys, dir+"slaves/"+name+"/dev")
		if err != nil {
			return n, err
		}
		n.Parents = append(n.Parents, parent)
	}
	if len(names) > 0 {
		if n.Kind == "disk" {
			n.Kind = "stacked"
		}
		return n, nil
	}
	if n.Kind != "disk" {
		return n, errors.New("mapping has no visible backing devices")
	}
	n.Model, err = read(sys, dir+"device/model")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return n, err
	}
	for _, path := range []string{"device/uevent", "device/device/uevent"} {
		info, err := read(sys, dir+path)
		// On VirtIO the nested "device" is a numeric attribute.
		// Only the optional parent probe may cross that non-directory.
		if errors.Is(err, fs.ErrNotExist) || path == "device/device/uevent" && errors.Is(err, syscall.ENOTDIR) {
			continue
		}
		if err != nil {
			return n, err
		}
		if n.Driver == "" {
			n.Driver = field(info, "DRIVER")
		}
		if n.PCI = field(info, "PCI_SLOT_NAME"); n.PCI != "" {
			break
		}
	}
	return n, nil
}
