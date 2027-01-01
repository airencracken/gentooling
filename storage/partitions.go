package storage

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"slices"
)

// PartitionTable reports inclusive on-disk sector ranges. It deliberately
// omits disk and partition identifiers, names and boot code.
type PartitionTable struct {
	Sectors    uint64        `json:"sectors"`
	Gaps       []SectorRange `json:"gaps"`
	Format     string        `json:"format"`
	SectorSize int64         `json:"logical_sector_bytes"`
	Partitions []Partition   `json:"partitions"`
}

// SectorRange is an inclusive top-level gap. It can contain boot code
// or other data. Extended containers are treated as fully occupied.
type SectorRange struct {
	First uint64 `json:"first_lba"`
	Last  uint64 `json:"last_lba"`
}

type Partition struct {
	Number     int    `json:"number"`
	Type       string `json:"type"`
	First      uint64 `json:"first_lba"`
	Last       uint64 `json:"last_lba"`
	Active     bool   `json:"active,omitempty"`
	LegacyBIOS bool   `json:"legacy_bios_bootable,omitempty"`
}

var ErrNoTable = errors.New("no recognized partition table")

type media struct {
	io.ReaderAt
	sector, total uint64
}

func (d media) at(lba, n uint64) ([]byte, error) {
	if lba >= d.total || n > (d.total-lba)*d.sector || n > 4<<20 {
		return nil, errors.New("partition metadata exceeds disk or read limit")
	}
	buf := make([]byte, n)
	if _, err := d.ReadAt(buf, int64(lba*d.sector)); err != nil {
		return nil, err
	}
	return buf, nil
}

// ReadPartitionTable checks an MBR (including extended chains) or both
// GPT copies. It supports 512 and 4096 byte logical sectors. A hybrid,
// damaged or ambiguous table is an error, never evidence of free space.
func ReadPartitionTable(r io.ReaderAt, size, sector int64) (PartitionTable, error) {
	t := PartitionTable{SectorSize: sector, Partitions: []Partition{}}
	if (sector != 512 && sector != 4096) || size < sector*3 || size%sector != 0 {
		return t, errors.New("invalid disk size or logical sector size")
	}
	d := media{r, uint64(sector), uint64(size / sector)}
	m, err := d.at(0, 512)
	if err != nil {
		return t, err
	}
	a, err := d.at(1, d.sector)
	if err != nil {
		return t, err
	}
	b, err := d.at(d.total-1, d.sector)
	if err != nil {
		return t, err
	}
	gpt := string(a[:8]) == "EFI PART" || string(b[:8]) == "EFI PART"
	entries := m[446:510]
	if !bytes.Equal(m[510:], []byte{0x55, 0xaa}) {
		if gpt {
			return t, errors.New("GPT lacks a protective MBR")
		}
		return t, ErrNoTable
	}
	for i := 0; i < 64; i += 16 {
		if entries[i+4] == 0xee {
			gpt = true
		}
	}
	if gpt {
		t.Format = "gpt"
		if entries[0] != 0 || entries[4] != 0xee || u32(entries, 8) != 1 || u32(entries, 12) != min(d.total-1, 0xffffffff) || !allZero(entries[16:]) {
			return t, errors.New("hybrid or invalid protective MBR")
		}
		t.Partitions, err = d.gpt(a, b)
	} else {
		if allZero(entries) {
			return t, ErrNoTable
		}
		t.Format = "mbr"
		t.Partitions, err = d.mbr(entries)
	}
	if err != nil {
		return PartitionTable{}, err
	}
	t.Sectors = d.total
	first, last := uint64(1), d.total-1
	if gpt {
		first, last = u64(a, 40), u64(a, 48)
	}
	t.findGaps(first, last)
	return t, nil
}

func (t *PartitionTable) findGaps(first, last uint64) {
	t.Gaps = []SectorRange{}
	for _, p := range byStart(t.Partitions) {
		if t.Format == "mbr" && p.Number > 4 {
			continue
		}
		if first < p.First {
			t.Gaps = append(t.Gaps, SectorRange{first, p.First - 1})
		}
		first = p.Last + 1
	}
	if first <= last {
		t.Gaps = append(t.Gaps, SectorRange{first, last})
	}
}

func u32(b []byte, off int) uint64 { return uint64(binary.LittleEndian.Uint32(b[off:])) }
func u64(b []byte, off int) uint64 { return binary.LittleEndian.Uint64(b[off:]) }

func byStart(parts []Partition) []Partition {
	ordered := slices.Clone(parts)
	slices.SortFunc(ordered, func(a, b Partition) int {
		if a.First < b.First {
			return -1
		}
		if a.First > b.First {
			return 1
		}
		return 0
	})
	return ordered
}

func disjoint(parts []Partition) error {
	ordered := byStart(parts)
	for i := 1; i < len(ordered); i++ {
		if ordered[i].First <= ordered[i-1].Last {
			return fmt.Errorf("partitions %d and %d overlap", ordered[i-1].Number, ordered[i].Number)
		}
	}
	return nil
}

func (d media) gpt(a, b []byte) ([]Partition, error) {
	last := d.total - 1
	for i, h := range [][]byte{a, b} {
		sz := u32(h, 12)
		if string(h[:8]) != "EFI PART" || u32(h, 8) != 0x10000 || sz < 92 || sz > d.sector || u32(h, 20) != 0 ||
			u64(h, 24) != []uint64{1, last}[i] || u64(h, 32) != []uint64{last, 1}[i] {
			return nil, errors.New("invalid GPT header or backup location")
		}
		want := u32(h, 16)
		clear(h[16:20])
		if uint64(crc32.ChecksumIEEE(h[:sz])) != want {
			return nil, errors.New("GPT header checksum mismatch")
		}
	}
	if !bytes.Equal(a[40:72], b[40:72]) || !bytes.Equal(a[80:92], b[80:92]) || allZero(a[56:72]) {
		return nil, errors.New("inconsistent GPT headers")
	}
	first, end, count, stride := u64(a, 40), u64(a, 48), u32(a, 80), u32(a, 84)
	if count == 0 || count > 16384 || stride < 128 || stride&(stride-1) != 0 || stride*count > 4<<20 {
		return nil, errors.New("unsupported GPT entry count or size")
	}
	n := stride * count
	blocks := (max(n, 16384) + d.sector - 1) / d.sector
	p, q := u64(a, 72), u64(b, 72)
	if first > end || end >= last || p < 2 || p > first || first-p < blocks || q <= end || q >= last || last-q < blocks {
		return nil, errors.New("GPT metadata overlaps usable space or exceeds disk")
	}
	data, err := d.at(p, n)
	if err != nil {
		return nil, err
	}
	backup, err := d.at(q, n)
	if err != nil {
		return nil, err
	}
	if uint64(crc32.ChecksumIEEE(data)) != u32(a, 88) || !bytes.Equal(data, backup) {
		return nil, errors.New("GPT partition arrays differ or fail checksum")
	}
	parts := []Partition{}
	seen := map[[16]byte]bool{}
	for i := 0; len(data) > 0; i++ {
		e := data[:stride]
		data = data[stride:]
		if allZero(e[:16]) {
			continue
		}
		id := [16]byte(e[16:32])
		from, to := u64(e, 32), u64(e, 40)
		if from < first || to > end || from > to || seen[id] || allZero(id[:]) {
			return nil, fmt.Errorf("invalid GPT range or identifier in entry %d", i+1)
		}
		seen[id] = true
		kind := fmt.Sprintf("%08x-%04x-%04x-%x-%x", u32(e, 0), binary.LittleEndian.Uint16(e[4:]), binary.LittleEndian.Uint16(e[6:]), e[8:10], e[10:16])
		parts = append(parts, Partition{Number: i + 1, Type: kind, First: from, Last: to, LegacyBIOS: e[48]&4 != 0})
	}
	return parts, disjoint(parts)
}

func extended(t byte) bool { return t == 5 || t == 0xf || t == 0x85 }

func mbrEntry(e []byte, num int, base, limit uint64) (Partition, error) {
	start, n := base+u32(e, 8), u32(e, 12)
	if e[0] != 0 && e[0] != 0x80 || e[4] == 0 || e[4] == 0xee || start <= base || n == 0 || start+n > limit {
		return Partition{}, fmt.Errorf("invalid MBR partition or link %d", num)
	}
	return Partition{Number: num, First: start, Last: start + n - 1, Type: fmt.Sprintf("0x%02x", e[4]), Active: e[0] == 0x80}, nil
}

func (d media) mbr(entries []byte) ([]Partition, error) {
	parts := []Partition{}
	var ext Partition
	for i := 0; i < 4; i++ {
		e := entries[i*16:][:16]
		if allZero(e) {
			continue
		}
		p, err := mbrEntry(e, i+1, 0, d.total)
		if err != nil {
			return nil, err
		}
		parts = append(parts, p)
		if extended(e[4]) {
			if ext.Number != 0 {
				return nil, errors.New("multiple extended MBR containers")
			}
			ext = p
		}
	}
	if err := disjoint(parts); err != nil || ext.Number == 0 {
		return parts, err
	}
	// Data entries are relative to their own EBR. Links are relative
	// to the initial extended partition. Protect every EBR sector.
	occupied := []Partition{}
	seen := map[uint64]bool{}
	at := ext.First
	for num := 5; ; num++ {
		if seen[at] || len(seen) >= 256 {
			return nil, errors.New("cyclic or excessive extended partition chain")
		}
		seen[at] = true
		raw, err := d.at(at, 512)
		if err != nil {
			return nil, err
		}
		e := raw[446:510]
		if raw[510] != 0x55 || raw[511] != 0xaa || extended(e[4]) || !allZero(e[32:]) {
			return nil, errors.New("invalid extended boot record")
		}
		p, err := mbrEntry(e, num, at, ext.Last+1)
		if err != nil {
			return nil, err
		}
		parts = append(parts, p)
		occupied = append(occupied, Partition{First: at, Last: at, Number: ext.Number}, p)
		if allZero(e[16:32]) {
			break
		}
		link, err := mbrEntry(e[16:], num+1, ext.First, ext.Last+1)
		if err != nil || !extended(e[20]) {
			return nil, errors.New("invalid extended partition link")
		}
		at = link.First
	}
	return parts, disjoint(occupied)
}
