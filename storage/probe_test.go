package storage

import (
	"bytes"
	"strings"
	"testing"
)

func TestProbeFormats(t *testing.T) {
	const id = "30313233-3435-3637-3839-616263646566"
	const raw = "0123456789abcdef"
	const size = 128 << 10
	for _, c := range []struct {
		name, kind, uuid string
		data             map[int]string
	}{
		{"luks1", "crypto_LUKS", id, map[int]string{0: "LUKS\xba\xbe\x00\x01", 168: id}},
		{"luks2", "crypto_LUKS", id, map[int]string{0: "LUKS\xba\xbe\x00\x02", 168: strings.ToUpper(id)}},
		{"bad-header", "crypto_LUKS", "", map[int]string{0: "LUKS\xba\xbe\x00\x02", 168: "invalid"}},
		{"xfs", "xfs", id, map[int]string{0: "XFSB", 32: raw}},
		{"ext4", "ext", id, map[int]string{1080: "\x53\xef", 1128: raw}},
		{"btrfs", "btrfs", id, map[int]string{65600: "_BHRfS_M", 65568: raw}},
		{"fat12", "vfat", "ABCD-1234", map[int]string{38: "\x29\x34\x12\xcd\xab", 54: "FAT12   ", 510: "\x55\xaa"}},
		{"fat32", "vfat", "ABCD-1234", map[int]string{66: "\x29\x34\x12\xcd\xab", 82: "FAT32   ", 510: "\x55\xaa"}},
		{"lvm", "LVM2_member", "", map[int]string{512: "LABELONE", 536: "LVM2 001"}},
		{"swap", "swap", "", map[int]string{4096 - 10: "SWAPSPACE2"}},
		{"mbr", "mbr", "", map[int]string{450: "\x83", 510: "\x55\xaa"}},
		{"protective-mbr", "gpt", "", map[int]string{450: "\xee", 510: "\x55\xaa", 512: "EFI PART", size - 512: "EFI PART"}},
		{"backup-only", "gpt", "", map[int]string{size - 4096: "EFI PART"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			data := make([]byte, size)
			for off, v := range c.data {
				copy(data[off:], v)
			}
			r, err := Probe(bytes.NewReader(data), size)
			if err != nil || !r.Nonzero || len(r.Signatures) != 1 || r.Signatures[0] != (Signature{c.kind, c.uuid}) {
				t.Fatal(r, err)
			}
			kind := c.kind
			if kind == "ext" {
				kind = "ext4"
			}
			if got, err := r.Identity(kind); got != c.uuid || (err != nil) != (c.uuid == "") {
				t.Fatal(got, err)
			}
			if _, err := r.Identity("other"); err == nil {
				t.Fatal("accepted mismatched format")
			}
		})
	}
}

func TestProbeBoundaries(t *testing.T) {
	data := make([]byte, 128<<10)
	for _, size := range []int64{-1, 511, int64(len(data)) + 1, 1<<63 - 1} {
		if _, err := Probe(bytes.NewReader(data), size); err == nil {
			t.Fatal(size)
		}
	}
	data[70<<10] = 1
	for _, n := range []int{512, 1024, 2048, 65536, 68 << 10, len(data)} {
		r, err := Probe(bytes.NewReader(data), int64(n))
		if err != nil || r.Nonzero || len(r.Signatures) > 0 {
			t.Fatal(n, r, err)
		}
	}
	data[len(data)-1] = 1
	r, err := Probe(bytes.NewReader(data), int64(len(data)))
	if err != nil || !r.Nonzero || len(r.Signatures) != 0 {
		t.Fatal(r, err)
	}
	copy(data, "XFSB")
	data[32] = 1
	copy(data[1080:], "\x53\xef")
	r, err = Probe(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(r.Signatures) != 2 {
		t.Fatal(r, err)
	}
	if _, err = r.Identity("xfs"); err == nil {
		t.Fatal("accepted ambiguous signatures")
	}
}
