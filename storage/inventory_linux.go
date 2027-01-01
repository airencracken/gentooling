package storage

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"
	"syscall"
)

// Inventory is a point-in-time view of a single Linux mount namespace.
// Missing filesystem metadata is never evidence that a disk is blank.
type Inventory struct {
	Blocks   []Block  `json:"blocks"`
	Warnings []string `json:"warnings"`
}

// Block links to backing devices via Parents and consumers via Children.
// Both use kernel major:minor numbers. Start is a byte offset for partitions.
type Block struct {
	Node
	Bytes        uint64       `json:"bytes"`
	Start        uint64       `json:"start_bytes,omitempty"`
	ReadOnly     bool         `json:"read_only"`
	Removable    bool         `json:"removable"`
	DeviceBacked bool         `json:"device_backed"`
	Table        string       `json:"partition_table,omitempty"`
	Signature    string       `json:"signature,omitempty"`
	Mounts       []MountPoint `json:"mounts"`
	Swap         bool         `json:"swap"`
	sequence     string
	Children     []string `json:"children"`
}

type MountPoint struct {
	Path       string `json:"path"`
	Filesystem string `json:"filesystem"`
}

// Live inspects the current Linux mount namespace. Use Inspect instead
// for snapshots or explicit roots.
func Live(ctx context.Context) (Inventory, error) {
	sys, err := os.OpenRoot("/sys")
	if err != nil {
		return Inventory{}, err
	}
	defer sys.Close()
	mounts, err := os.Open("/proc/self/mountinfo")
	if err != nil {
		return Inventory{}, err
	}
	defer mounts.Close()
	var swaps io.Reader = strings.NewReader("Filename\n")
	f, err := os.Open("/proc/swaps")
	if err == nil {
		defer f.Close()
		swaps = f
	} else if !errors.Is(err, fs.ErrNotExist) {
		return Inventory{}, err
	}
	u, err := os.OpenRoot("/run/udev/data")
	if err == nil {
		defer u.Close()
	} else if !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, fs.ErrPermission) {
		return Inventory{}, err
	}
	r, err := Inspect(ctx, sys, mounts, swaps, u)
	if err == nil && f == nil {
		r.Warnings = append(r.Warnings, "No /proc/swaps. Swap activity is unknown.")
	}
	return r, err
}

// Inspect reads /sys, /proc/self/mountinfo and /proc/swaps. An optional
// /run/udev/data root supplies cached signature types only. All inputs must
// describe the same system. No /dev nodes are opened or host paths inferred.
func Inspect(ctx context.Context, sys *os.Root, mountinfo, swaps io.Reader, udev *os.Root) (Inventory, error) {
	if err := ctx.Err(); err != nil {
		return Inventory{}, err
	}
	ids, err := numbers(sys)
	if err != nil {
		return Inventory{}, err
	}
	r := Inventory{Blocks: make([]Block, 0, len(ids)), Warnings: []string{}}
	if udev == nil {
		r.Warnings = append(r.Warnings, "No udev database. Unmounted filesystem types may be unknown.")
	}
	byID, byPath := map[string]*Block{}, map[string]*Block{}
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return Inventory{}, err
		}
		b, err := readBlock(sys, udev, id)
		if err != nil {
			return Inventory{}, fmt.Errorf("inspect %s: %w", id, err)
		}
		r.Blocks = append(r.Blocks, b)
	}
	for i := range r.Blocks {
		b := &r.Blocks[i]
		byID[b.Device] = b
		for _, path := range []string{"/dev/" + b.Name, "/dev/mapper/" + b.Mapping} {
			if path == "/dev/mapper/" {
				continue
			}
			if byPath[path] != nil {
				return Inventory{}, fmt.Errorf("duplicate block path %q", path)
			}
			byPath[path] = b
		}
	}
	for i := range r.Blocks {
		b := &r.Blocks[i]
		for _, id := range b.Parents {
			p := byID[id]
			if p == nil {
				return Inventory{}, fmt.Errorf("%s has an unknown backing device %q", b.Name, id)
			}
			p.Children = append(p.Children, b.Device)
		}
	}
	// A disappearing or inconsistent sysfs graph must never look like an
	// unused disk. Reject cycles before making the graph available.
	seen := map[string]bool{}
	var visit func(*Block) error
	visit = func(b *Block) error {
		if done, ok := seen[b.Device]; ok {
			if !done {
				return fmt.Errorf("cycle at block device %s", b.Device)
			}
			return nil
		}
		seen[b.Device] = false
		for _, id := range b.Parents {
			if err := visit(byID[id]); err != nil {
				return err
			}
		}
		seen[b.Device] = true
		return nil
	}
	for _, b := range byID {
		if err := visit(b); err != nil {
			return Inventory{}, err
		}
		slices.SortFunc(b.Children, func(x, y string) int {
			a, d := byID[x], byID[y]
			if a.Start < d.Start {
				return -1
			}
			if a.Start > d.Start {
				return 1
			}
			return strings.Compare(a.Name, d.Name)
		})
	}
	if err := r.activity(ctx, mountinfo, swaps, byID, byPath); err != nil {
		return Inventory{}, err
	}
	// Hotplug can reuse a major:minor pair. Check both the set of devices
	// and the disk sequence numbers provided by newer kernels.
	after, err := numbers(sys)
	if err != nil {
		return Inventory{}, err
	}
	if !slices.Equal(after, ids) {
		return Inventory{}, errors.New("block devices changed during inspection. Retry the scan")
	}
	for _, b := range r.Blocks {
		if err := ctx.Err(); err != nil {
			return Inventory{}, err
		}
		ev, err := read(sys, "dev/block/"+b.Device+"/uevent")
		if err != nil {
			return Inventory{}, err
		}
		if field(ev, "DISKSEQ") != b.sequence || field(ev, "DEVNAME") != b.Name {
			return Inventory{}, fmt.Errorf("device %s changed during inspection", b.Device)
		}
	}
	return r, nil
}

func numbers(sys *os.Root) ([]string, error) {
	dir, err := sys.OpenFile("dev/block", os.O_RDONLY|syscall.O_DIRECTORY, 0)
	if err != nil {
		return nil, err
	}
	ids, err := dir.Readdirnames(8193)
	dir.Close()
	if err != nil && err != io.EOF {
		return nil, err
	}
	if len(ids) > 8192 {
		return nil, errors.New("block inventory exceeds 8192 devices")
	}
	slices.Sort(ids)
	return ids, nil
}

func readBlock(sys, udev *os.Root, id string) (Block, error) {
	var sequence string
	n, err := readNode(sys, id, &sequence)
	if err != nil {
		return Block{}, err
	}
	b := Block{Node: n, Children: []string{}, Mounts: []MountPoint{}}
	dir := "dev/block/" + id + "/"
	b.sequence = sequence
	number := func(key string, bits int) (uint64, error) {
		v, err := read(sys, dir+key)
		if err != nil {
			return 0, err
		}
		return strconv.ParseUint(v, 10, bits)
	}
	// Linux exports both size and start in units of 512 bytes, including
	// on disks advertising a 4096-byte logical block size.
	sectors, err := number("size", 55)
	if err != nil {
		return b, err
	}
	b.Bytes = sectors * 512
	ro, err := number("ro", 1)
	if err != nil {
		return b, err
	}
	b.ReadOnly = ro != 0
	if n.Kind == "partition" {
		start, err := number("start", 55)
		if err != nil {
			return b, err
		}
		b.Start = start * 512
	} else {
		rm, err := number("removable", 1)
		if err != nil {
			return b, err
		}
		b.Removable = rm != 0
		_, err = sys.Stat(dir + "device")
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return b, err
		}
		b.DeviceBacked = err == nil
	}
	if udev != nil {
		data, err := read(udev, "b"+id)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return b, err
		}
		b.Signature = field(data, "E:ID_FS_TYPE")
		if n.Kind != "partition" {
			b.Table = field(data, "E:ID_PART_TABLE_TYPE")
		}
	}
	return b, nil
}

func (r *Inventory) activity(ctx context.Context, mountinfo, swaps io.Reader, byID, byPath map[string]*Block) error {
	sc := bufio.NewScanner(mountinfo)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		if err := ctx.Err(); err != nil {
			return err
		}
		f := strings.Fields(sc.Text())
		sep := slices.Index(f, "-")
		if sep < 6 || sep+3 >= len(f) || !devNumber.MatchString(f[2]) {
			return errors.New("invalid mountinfo record")
		}
		source := unescape.Replace(f[sep+2])
		b := byID[f[2]]
		if strings.HasPrefix(f[2], "0:") {
			// Btrfs subvolumes can have anonymous mount numbers.
			b = byPath[source]
			if b == nil && !strings.HasPrefix(source, "/dev/") && f[sep+1] != "btrfs" {
				continue
			}
		}
		if b == nil {
			r.Warnings = append(r.Warnings, fmt.Sprintf("Could not match mount %q to a block device.", unescape.Replace(f[4])))
			continue
		}
		b.Mounts = append(b.Mounts, MountPoint{unescape.Replace(f[4]), f[sep+1]})
	}
	if err := sc.Err(); err != nil {
		return err
	}
	sc = bufio.NewScanner(swaps)
	if !sc.Scan() || !strings.HasPrefix(sc.Text(), "Filename") {
		return errors.New("missing /proc/swaps header")
	}
	for sc.Scan() {
		if err := ctx.Err(); err != nil {
			return err
		}
		f := strings.Fields(sc.Text())
		if len(f) < 5 {
			return errors.New("invalid swap record")
		}
		if f[1] == "file" {
			continue
		} // The enclosing filesystem is already mounted.
		if b := byPath[unescape.Replace(f[0])]; b != nil {
			b.Swap = true
		} else {
			r.Warnings = append(r.Warnings, "Could not match an active swap device.")
		}
	}
	return sc.Err()
}

// Layer is one step from a disk toward the filesystems using it.
type Layer struct {
	Block
	Depth int `json:"depth"`
}

// Consumers returns a device followed by partitions and mappings above it.
// A shared consumer appears once. Parents preserves every edge of the graph.
func (r Inventory) Consumers(id string) []Layer {
	index := make(map[string]*Block, len(r.Blocks))
	for i := range r.Blocks {
		index[r.Blocks[i].Device] = &r.Blocks[i]
	}
	var out []Layer
	var walk func(string, int)
	walk = func(id string, depth int) {
		b := index[id]
		if b == nil {
			return
		}
		delete(index, id)
		out = append(out, Layer{*b, depth})
		for _, child := range b.Children {
			walk(child, depth+1)
		}
	}
	walk(id, 0)
	return out
}
