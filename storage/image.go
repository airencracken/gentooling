package storage

import (
	"cmp"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/crc32"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const gptSlots = 128
const gptArrayBytes = gptSlots * 128

// NewPartitionTable builds a validated draft for a new disk image. Sizes
// are in bytes. Slots remain stable across edits, including deletions.
// MBR creation is limited to primary partitions. Extended chains are read-only.
func NewPartitionTable(format string, size, sector int64, parts []Partition) (PartitionTable, error) {
	var empty PartitionTable
	if (sector != 512 && sector != 4096) || size < 1<<20 || size%sector != 0 {
		return empty, errors.New("choose a sector-aligned image of at least 1 MiB and 512 or 4096 byte sectors")
	}
	total := uint64(size / sector)
	first, last, slots := uint64(1), total-1, 4
	switch format {
	case "gpt":
		blocks := uint64(gptArrayBytes / sector)
		first, last, slots = blocks+2, total-blocks-2, gptSlots
	case "mbr":
		if total > 1<<32 {
			return empty, errors.New("MBR exceeds 32-bit sector addressing")
		}
	default:
		return empty, errors.New("choose gpt or mbr")
	}
	if len(parts) > slots {
		return empty, fmt.Errorf("%s allows at most %d partitions in a new image", format, slots)
	}
	t := PartitionTable{Format: format, SectorSize: sector, Sectors: total, Partitions: append([]Partition{}, parts...)}
	slices.SortFunc(t.Partitions, func(a, b Partition) int { return cmp.Compare(a.Number, b.Number) })
	boot, prev := false, 0
	for i, p := range t.Partitions {
		if p.Number <= prev || p.Number > slots || p.First < first || p.First > p.Last || p.Last > last {
			return empty, fmt.Errorf("invalid or duplicate slot or sector range for partition %d", p.Number)
		}
		prev = p.Number
		p.Type = strings.ToLower(p.Type)
		if format == "mbr" {
			if _, ok := primaryType(p.Type); !ok || p.LegacyBIOS {
				return empty, fmt.Errorf("invalid primary MBR type or flag in partition %d", p.Number)
			}
		} else if _, ok := guidBytes(p.Type); !ok || p.Active {
			return empty, fmt.Errorf("invalid GPT type or flag in partition %d", p.Number)
		}
		if p.Active || p.LegacyBIOS {
			if boot {
				return empty, errors.New("choose one bootable partition")
			}
			boot = true
		}
		t.Partitions[i] = p
	}
	if err := disjoint(t.Partitions); err != nil {
		return empty, err
	}
	t.findGaps(first, last)
	return t, nil
}

func primaryType(s string) (byte, bool) {
	if len(s) != 4 || !strings.HasPrefix(s, "0x") {
		return 0, false
	}
	v, err := strconv.ParseUint(s[2:], 16, 8)
	return byte(v), err == nil && v != 0 && v != 0xee && !extended(byte(v))
}

func guidBytes(s string) ([16]byte, bool) {
	var id [16]byte
	if len(s) != 36 || s[8] != '-' || s[13] != '-' || s[18] != '-' || s[23] != '-' {
		return id, false
	}
	b, err := hex.DecodeString(strings.ReplaceAll(s, "-", ""))
	if err != nil || len(b) != 16 || allZero(b) {
		return id, false
	}
	// The first three GUID fields are little endian on disk.
	slices.Reverse(b[:4])
	slices.Reverse(b[4:6])
	slices.Reverse(b[6:8])
	return [16]byte(b), true
}

func freshGUID(b []byte) {
	rand.Read(b[:16])
	b[7] = b[7]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
}

func chs(lba uint64) [3]byte {
	// Conventional translated geometry, saturating above cylinder 1023.
	c := lba / (255 * 63)
	if c > 1023 {
		return [3]byte{254, 255, 255}
	}
	return [3]byte{byte(lba / 63 % 255), byte(lba%63+1) | byte(c>>8)<<6, byte(c)}
}

func (t PartitionTable) writeMetadata(f *os.File) error {
	le := binary.LittleEndian
	m := make([]byte, 512)
	m[510], m[511] = 0x55, 0xaa
	if t.Format == "mbr" {
		rand.Read(m[440:444])
		for _, p := range t.Partitions {
			e := m[446+(p.Number-1)*16:]
			if p.Active {
				e[0] = 128
			}
			start, end := chs(p.First), chs(p.Last)
			copy(e[1:4], start[:])
			copy(e[5:8], end[:])
			e[4], _ = primaryType(p.Type)
			le.PutUint32(e[8:], uint32(p.First))
			le.PutUint32(e[12:], uint32(p.Last-p.First+1))
		}
	} else {
		last := t.Sectors - 1
		copy(m[447:], []byte{0, 2, 0, 0xee, 255, 255, 255})
		le.PutUint32(m[454:], 1)
		le.PutUint32(m[458:], uint32(min(last, math.MaxUint32)))
		array := make([]byte, gptArrayBytes)
		for _, p := range t.Partitions {
			e := array[(p.Number-1)*128:]
			id, _ := guidBytes(p.Type)
			copy(e, id[:])
			freshGUID(e[16:])
			le.PutUint64(e[32:], p.First)
			le.PutUint64(e[40:], p.Last)
			if p.LegacyBIOS {
				e[48] = 4
			}
		}
		h := make([]byte, t.SectorSize)
		blocks := uint64(len(array) / len(h))
		copy(h, "EFI PART")
		le.PutUint32(h[8:], 0x10000)
		le.PutUint32(h[12:], 92)
		le.PutUint64(h[40:], 2+blocks)
		le.PutUint64(h[48:], last-blocks-1)
		freshGUID(h[56:])
		le.PutUint32(h[80:], gptSlots)
		le.PutUint32(h[84:], 128)
		le.PutUint32(h[88:], crc32.ChecksumIEEE(array))
		for _, loc := range []struct{ self, other, entries uint64 }{{last, 1, last - blocks}, {1, last, 2}} {
			le.PutUint64(h[24:], loc.self)
			le.PutUint64(h[32:], loc.other)
			le.PutUint64(h[72:], loc.entries)
			clear(h[16:20])
			le.PutUint32(h[16:], crc32.ChecksumIEEE(h[:92]))
			if _, err := f.WriteAt(array, int64(loc.entries)*t.SectorSize); err != nil {
				return err
			}
			if _, err := f.WriteAt(h, int64(loc.self)*t.SectorSize); err != nil {
				return err
			}
		}
	}
	_, err := f.WriteAt(m, 0)
	return err
}

// CreatePartitionImage publishes a fresh sparse raw file in a trusted
// directory. It never opens the destination for writing or replaces it.
// Only the partition metadata is created. Boot code and filesystems are absent.
func CreatePartitionImage(path string, draft PartitionTable) error {
	if draft.SectorSize <= 0 || draft.Sectors > uint64(math.MaxInt64/draft.SectorSize) || len(draft.Partitions) == 0 {
		return errors.New("a valid image size and at least one partition are required")
	}
	size := int64(draft.Sectors) * draft.SectorSize
	want, err := NewPartitionTable(draft.Format, size, draft.SectorSize, draft.Partitions)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".partition-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if err = f.Truncate(size); err != nil {
		return err
	}
	if err = want.writeMetadata(f); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	got, err := ReadPartitionTable(f, size, want.SectorSize)
	if err != nil {
		return fmt.Errorf("verify partition image: %w", err)
	}
	if got.Format != want.Format || !slices.Equal(got.Partitions, want.Partitions) || !slices.Equal(got.Gaps, want.Gaps) {
		return errors.New("partition image differs from the draft")
	}
	if err = f.Close(); err != nil {
		return err
	}
	// A link publishes all bytes at once and fails if path already exists.
	return os.Link(f.Name(), path)
}
