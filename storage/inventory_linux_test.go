package storage

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
)

const swapHeader = "Filename Type Size Used Priority\n"

func disks(t *testing.T) (*os.Root, func(string, string)) {
	t.Helper()
	sys, put := topology(t)
	for _, p := range []string{"devices/disk", "devices/disk/partition", "dev/block/253:0", "dev/block/253:1"} {
		put(p+"/size", "4096")
		put(p+"/ro", "0")
		put(p+"/removable", "0")
	}
	put("devices/disk/size", "8192")
	put("devices/disk/partition/start", "2048")
	put("devices/disk/queue/logical_block_size", "4096")
	put("b259:0", "E:ID_PART_TABLE_TYPE=gpt\nE:ID_SERIAL=private")
	put("b259:3", "E:ID_FS_TYPE=crypto_LUKS\nE:ID_FS_UUID=private")
	return sys, put
}

func TestInventoryConsumers(t *testing.T) {
	sys, _ := disks(t)
	data := mount + "12 9 0:43 /@ /sub ro - btrfs /dev/mapper/vg-root ro\n"
	r, err := Inspect(t.Context(), sys, strings.NewReader(data), strings.NewReader(swapHeader+"/dev/dm-1 partition 256 0 1\n"), sys)
	if err != nil {
		t.Fatal(err)
	}
	a := r.Consumers("259:0")
	if len(a) != 4 || !a[0].DeviceBacked || a[0].Bytes != 4<<20 || a[0].Table != "gpt" || a[1].Start != 1<<20 || a[1].Signature != "crypto_LUKS" || a[2].Kind != "luks2" || a[3].Depth != 3 || a[3].Kind != "lvm" || !a[3].Swap || len(a[3].Mounts) != 2 || a[3].Mounts[0].Path != "/mnt/my root" || a[3].Mounts[1].Path != "/sub" {
		t.Fatalf("%+v", a)
	}
	if len(r.Warnings) != 0 || len(r.Consumers("8:7")) != 0 {
		t.Fatal(r)
	}
}
func TestPartialInventory(t *testing.T) {
	sys, _ := disks(t)
	r, err := Inspect(t.Context(), sys, strings.NewReader(strings.Replace(mount, "253:1", "5:9", 1)), strings.NewReader(swapHeader+"/dev/other partition 128 0 1\n"), nil)
	if err != nil || len(r.Warnings) != 3 || r.Consumers("259:0")[1].Signature != "" {
		t.Fatal(r, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Inspect(ctx, sys, nil, nil, nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

type onRead struct{ fn func() }

func (r onRead) Read(p []byte) (int, error) { r.fn(); return 0, io.EOF }

func TestInventoryRejectsChanges(t *testing.T) {
	sys, put := disks(t)
	hotplug := onRead{func() { put("devices/disk/uevent", "MAJOR=259\nMINOR=0\nDEVNAME=nvme0n1\nDEVTYPE=disk\nDISKSEQ=9") }}
	if _, err := Inspect(t.Context(), sys, hotplug, strings.NewReader(swapHeader), nil); err == nil || !strings.Contains(err.Error(), "changed") {
		t.Fatal(err)
	}
	for _, entry := range []struct{ path, text string }{
		{"devices/disk/size", "36028797018963968"},
		{"devices/disk/ro", "2"},
		{"dev/block/253:0/slaves/disk/dev", "253:1"},
		{"dev/block/253:0/slaves/disk/dev", "8:99"},
	} {
		sys, put := disks(t)
		put(entry.path, entry.text)
		if _, err := Inspect(t.Context(), sys, strings.NewReader(""), strings.NewReader(swapHeader), sys); err == nil {
			t.Fatal(entry)
		}
	}
}
func TestParseMapping(t *testing.T) {
	for _, v := range []struct{ raw, kind, id string }{
		{"CRYPT-LUKS2-EB8809511bad412c8da350e549ee5ca2-outer", "luks2", "eb880951-1bad-412c-8da3-50e549ee5ca2"},
		{"CRYPT-LUKS1-short-outer", "luks1", ""},
		{"CRYPT-LUKS2-xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx-alias", "luks2", ""},
		{"LVM-test", "lvm", ""},
	} {
		if kind, id := ParseMapping(v.raw); kind != v.kind || id != v.id {
			t.Fatal(v)
		}
	}
}
