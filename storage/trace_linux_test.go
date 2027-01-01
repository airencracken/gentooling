package storage

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const mount = "9 8 253:1 / /mnt/my\\040root rw - xfs /dev/mapper/vg-root rw\n"

func topology(t *testing.T) (*os.Root, func(string, string)) {
	t.Helper()
	dir := t.TempDir()
	put := func(path, value string) {
		t.Helper()
		p := filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(value), 0644); err != nil {
			t.Fatal(err)
		}
	}
	put("dev/block/253:1/uevent", "DEVNAME=dm-1\nMAJOR=253\nMINOR=1\nDEVTYPE=disk")
	put("dev/block/253:1/dm/name", "vg-root")
	put("dev/block/253:1/dm/uuid", "LVM-private")
	put("dev/block/253:1/slaves/dm-0/dev", "253:0")
	put("dev/block/253:0/uevent", "DEVNAME=dm-0\nMAJOR=253\nMINOR=0\nDEVTYPE=disk")
	put("dev/block/253:0/dm/name", "crypt")
	put("dev/block/253:0/dm/uuid", "CRYPT-LUKS2-private")
	put("dev/block/253:0/slaves/disk/dev", "259:3")
	put("devices/disk/dev", "259:0")
	put("devices/disk/partition/uevent", "DEVNAME=nvme0n1p3\nMAJOR=259\nMINOR=3\nDEVTYPE=partition")
	put("devices/disk/uevent", "DEVNAME=nvme0n1\nMAJOR=259\nMINOR=0\nDEVTYPE=disk")
	put("devices/disk/device/model", "Storage")
	put("devices/disk/device/device/uevent", "DRIVER=nvme\nPCI_SLOT_NAME=0000:01:00.0")
	if err := os.Mkdir(filepath.Join(dir, "devices/disk/slaves"), 0755); err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{"259:0": "../../devices/disk", "259:3": "../../devices/disk/partition"} {
		if err := os.Symlink(v, filepath.Join(dir, "dev/block", k)); err != nil {
			t.Fatal(err)
		}
	}
	sys, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sys.Close() })
	return sys, put
}

func TestMount(t *testing.T) {
	sys, put := topology(t)
	put("dev/block/253:1/slaves/extra/dev", "259:0")
	r, err := Mount(t.Context(), sys, strings.NewReader(mount), "/mnt/my root/")
	if err != nil || r.Filesystem != "xfs" || len(r.Nodes) != 4 || r.Nodes[0].Kind != "lvm" || len(r.Nodes[0].Parents) != 2 || r.Nodes[1].Kind != "luks2" || r.Nodes[2].Parents[0] != "259:0" || r.Nodes[3].Driver != "nvme" || r.Nodes[3].Model != "Storage" {
		t.Fatal(r, err)
	}
}

func TestIncompleteAndAmbiguous(t *testing.T) {
	sys, put := topology(t)
	check := func(data string) {
		t.Helper()
		if r, err := Mount(t.Context(), sys, strings.NewReader(data), "/mnt/my root"); err == nil || len(r.Nodes) != 0 {
			t.Fatalf("accepted incomplete graph %+v", r)
		}
	}
	check(strings.Replace(mount, "253:1", "0:37", 1))
	check(mount + mount)
	check(strings.Replace(mount, "my", "their", 1))
	check(strings.Replace(mount, "253:1", "../../etc", 1))
	put("dev/block/253:0/slaves/disk/dev", "253:1")
	check(mount)
	put("dev/block/253:0/slaves/disk/dev", "../../escape")
	check(mount)
	put("dev/block/253:0/slaves/disk/dev", "259:0")
	put("devices/disk/uevent", "MAJOR=259\nMINOR=8\nDEVNAME=sda\nDEVTYPE=disk")
	check(mount)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Mount(ctx, sys, strings.NewReader(mount), "/"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestVirtioDeviceAttribute(t *testing.T) {
	sys, put := topology(t)
	if err := sys.Remove("devices/disk/device/device/uevent"); err != nil {
		t.Fatal(err)
	}
	if err := sys.Remove("devices/disk/device/device"); err != nil {
		t.Fatal(err)
	}
	put("devices/disk/device/uevent", "DRIVER=virtio_blk")
	// VirtIO exposes a numeric device attribute where NVMe has a link.
	put("devices/disk/device/device", "0x0002")
	r, err := Mount(t.Context(), sys, strings.NewReader(mount), "/mnt/my root")
	if err != nil || len(r.Nodes) != 4 || r.Nodes[3].Driver != "virtio_blk" {
		t.Fatal(r, err)
	}
}
