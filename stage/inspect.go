// Package stage inventories uncompressed Gentoo root tar streams without
// extracting files, following links, or executing any of their contents.
package stage

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/airencracken/gentooling"
)

var awakenKernel = regexp.MustCompile(`^boot/awaken-[0-9a-f]{24}/linux$`)

type Finding struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Advice   string `json:"advice"`
}

type Inventory struct {
	Entries        int       `json:"entries"`
	FileBytes      int64     `json:"file_bytes"`
	PackageRecords int       `json:"package_records"`
	WorldPresent   bool      `json:"world_present"`
	WorldEntries   int       `json:"world_entries"`
	NamedSets      int       `json:"named_sets"`
	Profile        string    `json:"profile,omitempty"`
	KernelImages   int       `json:"kernel_images"`
	Mounts         []Mount   `json:"mounts"`
	Findings       []Finding `json:"findings"`
}

type Mount struct {
	Path               string `json:"path"`
	Filesystem         string `json:"filesystem"`
	SourceType         string `json:"source_type"`
	NoArchivedChildren bool   `json:"no_archived_children,omitempty"`
}

const (
	maxEntries  = 2_000_000
	maxNames    = 128 << 20
	maxMetadata = 1 << 20
	maxSize     = 1 << 40
)

type scan struct {
	Inventory
	seen    map[string]byte
	parents map[string]bool
	found   map[string]bool
	names   int
	logical int64
}

func (s *scan) flag(code, severity, advice string) {
	if !s.found[code] {
		s.Findings = append(s.Findings, Finding{code, severity, advice})
		s.found[code] = true
	}
}

// Inspect accepts a single tar archive. Findings describe migration work,
// never authorize extraction. Counts are evidence, not a full VDB validation.
func Inspect(ctx context.Context, r io.Reader) (Inventory, error) {
	s := scan{seen: make(map[string]byte), parents: make(map[string]bool), found: make(map[string]bool)}
	s.Mounts = []Mount{}
	s.Findings = []Finding{}
	input := &boundedReader{ctx: ctx, r: r}
	tr := tar.NewReader(input)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return Inventory{}, errors.New("invalid or incomplete tar header")
		}
		s.Entries++
		if err := s.member(h, tr); err != nil {
			return Inventory{}, fmt.Errorf("member %d: %w", s.Entries, err)
		}
		if _, err := io.Copy(io.Discard, tr); err != nil {
			return Inventory{}, errors.New("incomplete tar payload")
		}
		// A final EOF at a file boundary is ambiguous without end blocks.
		input.afterFile = 0
	}
	if s.Entries == 0 || input.afterFile < 1024 {
		return Inventory{}, errors.New("empty archive or missing tar end blocks")
	}
	// Finish decoding, including compression checksums. Reject hidden extra archives.
	var buf [32768]byte
	for {
		n, err := input.Read(buf[:])
		if bytes.Count(buf[:n], []byte{0}) != n {
			return Inventory{}, errors.New("nonzero data follows the tar archive")
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return Inventory{}, errors.New("could not verify the end of the archive")
		}
	}
	if s.PackageRecords == 0 {
		s.flag("missing_vdb", "block", "No installed package CONTENTS records found. Check the archive root and backup exclusions.")
	}
	if !s.WorldPresent {
		s.flag("missing_world", "review", "No world file found. Recover package selections before planning updates.")
	}
	if s.Profile == "" {
		s.flag("profile", "review", "Check the target profile. No recognizable make.profile link was found.")
	}
	if !s.found["root"] {
		s.flag("root_mount", "review", "Plan the target root mount. No active root entry was found in fstab.")
	}
	unescape := strings.NewReplacer(`\040`, " ", `\011`, "\t", `\134`, "\\")
	for n := range s.Mounts {
		m := &s.Mounts[n]
		if m.SourceType == "other" || m.Path == "/" || m.Filesystem == "swap" {
			continue
		}
		if !s.parents[strings.TrimPrefix(unescape.Replace(m.Path), "/")] {
			m.NoArchivedChildren = true
			s.flag("separate_mount", "review", "Some separate volumes have no archived contents. Locate their backups or plan to recreate them.")
		}
	}
	if s.KernelImages == 0 {
		s.flag("boot", "review", "No kernel image recognized under /boot or /efi. Check separate boot backups or build a new kernel.")
	}
	return s.Inventory, nil
}

type boundedReader struct {
	ctx              context.Context
	r                io.Reader
	total, afterFile int64
}

func (r *boundedReader) Read(b []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := r.r.Read(b)
	r.total += int64(n)
	r.afterFile += int64(n)
	if r.total > maxSize {
		return 0, errors.New("archive exceeds 1 TiB")
	}
	return n, err
}

func cleanName(raw string) (string, error) {
	if len(raw) > 4096 || raw == "" || path.IsAbs(raw) || !utf8.ValidString(raw) || strings.IndexFunc(raw, unicode.IsControl) != -1 || strings.Contains("/"+raw+"/", "/../") {
		return "", errors.New("unsafe archive member path")
	}
	return path.Clean(raw), nil
}

func (s *scan) member(h *tar.Header, r io.Reader) error {
	name, err := cleanName(h.Name)
	if err != nil {
		return err
	}
	s.names += len(name)
	if s.Entries > maxEntries || s.names > maxNames || h.Size < 0 || h.Size > maxSize-s.logical {
		return errors.New("archive inventory exceeds review limits")
	}
	s.logical += h.Size
	if name == "." && h.Typeflag != tar.TypeDir {
		return errors.New("archive root must be a directory")
	}
	if old, ok := s.seen[name]; ok && (old != tar.TypeDir || h.Typeflag != tar.TypeDir) {
		return errors.New("duplicate or conflicting path")
	}
	if s.parents[name] && h.Typeflag != tar.TypeDir {
		return errors.New("file or link replaces a directory")
	}
	for parent := path.Dir(name); parent != "."; parent = path.Dir(parent) {
		if t, ok := s.seen[parent]; ok && t != tar.TypeDir {
			return errors.New("member below a file or link")
		}
		if s.parents[parent] {
			break
		}
		if len(s.parents) >= maxEntries {
			return errors.New("too many implied directories")
		}
		s.parents[parent] = true
	}
	s.seen[name] = h.Typeflag
	switch h.Typeflag {
	case tar.TypeDir:
		return nil
	case tar.TypeSymlink:
		if name == "etc/portage/make.profile" {
			_, profile, ok := strings.Cut(h.Linkname, "/profiles/")
			if ok && len(profile) <= 256 && strings.IndexFunc(profile, func(c rune) bool {
				return !strings.ContainsRune("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-._+/", c)
			}) < 0 {
				if clean, err := cleanName(profile); err == nil && clean != "." {
					s.Profile = clean
				}
			}
		}
		return nil
	case tar.TypeLink:
		link, err := cleanName(h.Linkname)
		if err != nil || s.seen[link] != tar.TypeReg {
			return errors.New("hard link requires an earlier regular archive member")
		}
		s.sensitive(name)
		return nil
	case tar.TypeReg:
		s.FileBytes += h.Size
	default:
		s.flag("special_files", "review", "Review special files before restoring. Recreate device nodes and runtime mounts on the target.")
		return nil
	}
	s.sensitive(name)
	if cpv, ok := strings.CutPrefix(name, "var/db/pkg/"); ok && strings.HasSuffix(cpv, "/CONTENTS") {
		if _, err := gentooling.ParsePackageID(strings.TrimSuffix(cpv, "/CONTENTS")); err != nil {
			s.flag("vdb_name", "block", "An installed package record has an invalid name. Inspect the VDB before relying on it.")
		} else {
			s.PackageRecords++
		}
	}
	base := path.Base(name)
	if (strings.HasPrefix(name, "boot/") || strings.HasPrefix(name, "efi/")) && h.Size > 0 &&
		(awakenKernel.MatchString(name) || strings.HasPrefix(base, "vmlinuz") || strings.HasPrefix(base, "kernel-") || strings.HasPrefix(base, "bzImage") || strings.Contains(name, "/EFI/Linux/") && strings.HasSuffix(base, ".efi")) {
		s.KernelImages++
	}
	switch name {
	case "var/lib/portage/world", "var/lib/portage/world_sets", "etc/fstab":
		if h.Size > maxMetadata {
			return errors.New("review metadata exceeds 1 MiB")
		}
		b, err := io.ReadAll(r)
		if err != nil {
			return errors.New("could not read review metadata")
		}
		if name == "var/lib/portage/world" {
			s.WorldPresent = true
		}
		for _, line := range strings.Split(string(b), "\n") {
			line, _, _ = strings.Cut(line, "#")
			fields := strings.Fields(line)
			if len(fields) == 0 {
				continue
			}
			switch name {
			case "etc/fstab":
				s.mount(fields)
			case "var/lib/portage/world_sets":
				s.NamedSets++
			default:
				if strings.HasPrefix(fields[0], "@") {
					s.NamedSets++
				} else {
					s.WorldEntries++
				}
			}
		}
	}
	return nil
}

func (s *scan) sensitive(name string) {
	switch {
	case name == "etc/machine-id" || name == "var/lib/dbus/machine-id" || name == "etc/hostname" || name == "etc/conf.d/hostname":
		s.flag("identity", "review", "Decide whether to keep the machine ID and hostname. Use a distinct identity for a clone.")
	case strings.HasPrefix(name, "etc/ssh/ssh_host_") && strings.HasSuffix(name, "_key"):
		s.flag("ssh_host_keys", "review", "SSH host keys are present. Decide whether this is the same host before bringing up networking.")
	case name == "etc/shadow" || name == "etc/gshadow" || strings.Contains(name, "/.ssh/") || strings.HasPrefix(name, "etc/ssl/private/"):
		s.flag("credentials", "review", "Protect the archive and review account access and private keys before first boot.")
	case name == "etc/crypttab" || name == "etc/conf.d/dmcrypt":
		s.flag("encryption", "review", "Review encrypted device mappings, key availability, and early unlock support.")
	}
}

func (s *scan) mount(f []string) {
	if len(f) < 4 || len(s.Mounts) >= 256 || len(f[1]) > 512 || len(f[2]) > 64 ||
		!utf8.ValidString(f[1]) || strings.IndexFunc(f[1], unicode.IsControl) >= 0 ||
		(!path.IsAbs(f[1]) && !(f[2] == "swap" && (f[1] == "none" || f[1] == "swap"))) ||
		strings.Contains("/"+f[1]+"/", "/../") ||
		strings.IndexFunc(f[2], func(c rune) bool {
			return !strings.ContainsRune("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-._+,", c)
		}) >= 0 {
		s.flag("fstab", "block", "Some fstab entries could not be reviewed. Inspect the original mount table.")
		return
	}
	kind := "other"
	switch {
	case strings.HasPrefix(f[0], "UUID="):
		kind = "UUID"
	case strings.HasPrefix(f[0], "PARTUUID="):
		kind = "PARTUUID"
	case strings.HasPrefix(f[0], "LABEL="):
		kind = "label"
	case strings.HasPrefix(f[0], "/dev/"):
		kind = "device"
	}
	mountpoint := path.Clean(f[1])
	if mountpoint == "/" {
		s.found["root"] = true
	}
	if kind != "other" {
		s.flag("storage", "review", "Check disk identifiers and mount points against the destination. Verify any separate boot and data volumes.")
	}
	s.Mounts = append(s.Mounts, Mount{Path: mountpoint, Filesystem: f[2], SourceType: kind})
}
