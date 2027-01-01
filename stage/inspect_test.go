package stage

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
)

type member struct {
	name, data string
	kind       byte
}

func archive(t *testing.T, files ...member) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := tar.NewWriter(&buf)
	for _, m := range files {
		h := tar.Header{Name: m.name, Typeflag: m.kind, Mode: 0600}
		if m.kind == tar.TypeReg {
			h.Size = int64(len(m.data))
		} else {
			h.Linkname = m.data
		}
		if err := w.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
		if h.Size > 0 {
			if _, err := w.Write([]byte(m.data)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestReview(t *testing.T) {
	b := archive(t,
		member{"./var/db/pkg/sys-apps/busybox-1.36.1/CONTENTS", "", tar.TypeReg},
		member{"var/lib/portage/world", "sys-apps/busybox\n# comment\n@rescue\n", tar.TypeReg},
		member{"var/lib/portage/world_sets", "@editors\n", tar.TypeReg},
		member{"etc/portage/make.profile", "../../var/db/repos/gentoo/profiles/default/linux/amd64/23.0/split-usr/desktop", tar.TypeSymlink},
		member{"etc/ssh/ssh_host_ed25519_key", "private-example", tar.TypeReg},
		member{"etc/machine-id", "private-example", tar.TypeReg},
		member{"etc/shadow", "private-example", tar.TypeReg},
		member{"etc/crypttab", "private-example", tar.TypeReg},
		member{"etc/fstab", "UUID=private-example / xfs defaults 0 0\n//private-example /net cifs password=private-example 0 0", tar.TypeReg},
		member{"boot/vmlinuz-test", "fixture", tar.TypeReg})
	i, err := Inspect(context.Background(), bytes.NewReader(b))
	if err != nil || i.PackageRecords != 1 || i.NamedSets != 2 || i.WorldEntries != 1 || i.KernelImages != 1 || i.Profile != "default/linux/amd64/23.0/split-usr/desktop" || len(i.Mounts) != 2 || i.Mounts[0].SourceType != "UUID" {
		t.Fatal(i, err)
	}
	data, err := json.Marshal(i)
	if err != nil || bytes.Contains(data, []byte("private-example")) {
		t.Fatal("report exposed a secret", err)
	}
	want := map[string]bool{"ssh_host_keys": true, "identity": true, "credentials": true, "encryption": true, "storage": true}
	for _, f := range i.Findings {
		if !want[f.Code] {
			t.Fatal(f)
		}
		delete(want, f.Code)
	}
	if len(want) != 0 {
		t.Fatal(want)
	}
}

func TestEmptyWorldIsPresent(t *testing.T) {
	i, err := Inspect(context.Background(), bytes.NewReader(archive(t, member{"var/lib/portage/world", "", tar.TypeReg})))
	if err != nil {
		t.Fatal(err)
	}
	blocked := false
	for _, f := range i.Findings {
		if f.Code == "missing_world" {
			t.Fatal("empty world treated as missing")
		}
		if f.Code == "missing_vdb" && f.Severity == "block" {
			blocked = true
		}
	}
	if !i.WorldPresent {
		t.Fatal("empty world file not recorded")
	}
	if !blocked {
		t.Fatal("accepted missing VDB")
	}
}

func TestArchiveBoundaries(t *testing.T) {
	valid := archive(t, member{"etc/fstab", "test", tar.TypeReg})
	for name, b := range map[string][]byte{
		"empty": nil, "truncated": valid[:513], "missing trailer": valid[:len(valid)-1024],
		"concatenated":     append(bytes.Clone(valid), valid...),
		"absolute":         archive(t, member{"/etc/shadow", "", tar.TypeReg}),
		"parent":           archive(t, member{"a/../etc", "", tar.TypeDir}),
		"duplicate":        archive(t, member{"etc/a", "", tar.TypeReg}, member{"./etc/a", "", tar.TypeReg}),
		"symlink ancestor": archive(t, member{"etc", "/outside", tar.TypeSymlink}, member{"etc/file", "", tar.TypeReg}),
		"late ancestor":    archive(t, member{"etc/file", "", tar.TypeReg}, member{"etc", "/outside", tar.TypeSymlink}),
		"unsafe hardlink":  archive(t, member{"file", "../secret", tar.TypeLink}),
		"large metadata":   archive(t, member{"etc/fstab", strings.Repeat("a", maxMetadata+1), tar.TypeReg}),
	} {
		if _, err := Inspect(context.Background(), bytes.NewReader(b)); err == nil {
			t.Error(name)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Inspect(ctx, bytes.NewReader(valid)); err == nil {
		t.Fatal("ignored cancellation")
	}
}

func TestSeparateVolumes(t *testing.T) {
	b := archive(t,
		member{"boot/vmlinuz", "fixture", tar.TypeReg},
		member{"etc/fstab", "UUID=redacted / xfs defaults\n/dev/sda1 /boot ext4 defaults\nLABEL=data /home btrfs defaults\nUUID=other /data\\040volume ext4 defaults\n/dev/sda3 none swap sw\n", tar.TypeReg},
		member{"home/", "", tar.TypeDir},
		member{"data volume/a", "fixture", tar.TypeReg})
	i, err := Inspect(context.Background(), bytes.NewReader(b))
	if err != nil || len(i.Mounts) != 5 || i.WorldPresent {
		t.Fatal(i, err)
	}
	for _, m := range i.Mounts {
		if m.NoArchivedChildren != (m.Path == "/home") {
			t.Errorf("incorrect coverage for %q", m.Path)
		}
	}
	for _, f := range i.Findings {
		if f.Code == "separate_mount" && f.Severity == "review" {
			return
		}
	}
	t.Fatal("missing advice about separate volumes")
}

func TestMalformedMount(t *testing.T) {
	b := archive(t, member{"etc/fstab", "UUID=example /data password=private-example defaults\n/dev/sda private-example xfs defaults", tar.TypeReg})
	i, err := Inspect(context.Background(), bytes.NewReader(b))
	if err != nil || len(i.Mounts) != 0 {
		t.Fatal(i, err)
	}
	for _, f := range i.Findings {
		if f.Code == "fstab" && f.Severity == "block" {
			return
		}
	}
	t.Fatal("invalid mount fields were ignored")
}

func TestAwakenBootLayout(t *testing.T) {
	const dir = "boot/awaken-e1732ca2e3157f179ce577fd/"
	for _, tc := range []struct {
		name, data string
		want       int
	}{
		{"./" + dir + "linux", "image", 1},
		{dir + "linux", "", 0},
		{dir + "initramfs", "init", 0},
		{dir + "backup/linux", "image", 0},
		{"boot/awaken-not-a-bundle/linux", "image", 0},
		{"var/tmp/" + dir + "linux", "image", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			i, err := Inspect(t.Context(), bytes.NewReader(archive(t, member{tc.name, tc.data, tar.TypeReg})))
			if err != nil || i.KernelImages != tc.want {
				t.Fatal(err, i.KernelImages)
			}
			missing := false
			for _, f := range i.Findings {
				if f.Code == "boot" {
					missing = true
				}
			}
			if missing != (tc.want == 0) {
				t.Fatal(i.Findings)
			}
		})
	}
}
