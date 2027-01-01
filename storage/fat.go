package storage

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// FATSeed builds a fresh 8 MiB FAT16 volume in memory. It never formats a
// device. Supply an uppercase alphanumeric label and flat lowercase names
// (letters, digits, underscores and hyphens, up to 26 bytes).
func FATSeed(label string, serial uint32, files map[string][]byte) ([]byte, error) {
	// 512-byte sectors and one sector per cluster. Each FAT has room
	// for 16384 entries, including the two reserved entries.
	const sector = 512
	const total = 16384
	const fatSize = 64
	const entries = 512
	const root = 1 + 2*fatSize
	const data = root + entries*32/sector
	if !regexp.MustCompile("^[A-Z0-9]{1,11}$").MatchString(label) || serial == 0 || len(files) == 0 || len(files) > (entries-1)/3 {
		return nil, errors.New("invalid FAT seed label, serial, or file count")
	}
	valid := regexp.MustCompile("^[a-z0-9][a-z0-9_-]{0,25}$")
	left := total - data
	for name, b := range files {
		if !valid.MatchString(name) || len(b) > left*sector {
			return nil, errors.New("invalid name or insufficient space on FAT seed")
		}
		left -= (len(b) + sector - 1) / sector
	}
	le := binary.LittleEndian
	img := make([]byte, total*sector)
	copy(img, "\xeb\x3c\x90MSDOS5.0")
	le.PutUint16(img[11:], sector)
	img[13] = 1
	le.PutUint16(img[14:], 1)
	img[16] = 2
	le.PutUint16(img[17:], entries)
	le.PutUint16(img[19:], total)
	img[21] = 0xf8
	le.PutUint16(img[22:], fatSize)
	le.PutUint16(img[24:], 32)
	le.PutUint16(img[26:], 64)
	img[36], img[38] = 0x80, 0x29
	le.PutUint32(img[39:], serial)
	copy(img[43:], fmt.Sprintf("%-11sFAT16   ", label))
	copy(img[62:], "\xcd\x18") // BIOS fallback if selected as a boot disk.
	img[510], img[511] = 0x55, 0xaa
	fat := img[sector : (1+fatSize)*sector]
	copy(fat, "\xf8\xff\xff\xff")
	dir := img[root*sector : data*sector]
	copy(dir, img[43:54])
	dir[11] = 8
	dir = dir[32:]
	next := 2
	for i, name := range slices.Sorted(maps.Keys(files)) {
		alias := fmt.Sprintf("SEED%04dDAT", i+1)
		dir = longName(dir, name, alias)
		copy(dir, alias)
		dir[11] = 0x20
		// Set all three dates to 1980-01-01 for reproducible images.
		for _, off := range []int{16, 18, 24} {
			le.PutUint16(dir[off:], 33)
		}
		b := files[name]
		le.PutUint32(dir[28:], uint32(len(b)))
		if len(b) > 0 {
			le.PutUint16(dir[26:], uint16(next))
			copy(img[(data+next-2)*sector:], b)
			end := next + (len(b)+sector-1)/sector
			for ; next < end; next++ {
				link := uint16(next + 1)
				if next+1 == end {
					link = 0xffff
				}
				le.PutUint16(fat[2*next:], link)
			}
		}
		dir = dir[32:]
	}
	copy(img[(1+fatSize)*sector:], fat)
	return img, nil
}

// VFAT stores consecutive groups of 13 UTF-16 units in reverse order
// immediately before their short alias. Names were restricted to ASCII.
func longName(dir []byte, name, alias string) []byte {
	var sum byte
	for i := range alias {
		sum = (sum>>1 | sum<<7) + alias[i]
	}
	count := (len(name) + 12) / 13
	for n := count; n > 0; n-- {
		dir[0], dir[11], dir[13] = byte(n), 15, sum
		if n == count {
			dir[0] |= 0x40
		}
		for j, off := range [...]int{1, 3, 5, 7, 9, 14, 16, 18, 20, 22, 24, 28, 30} {
			i := (n-1)*13 + j
			if i < len(name) {
				dir[off] = name[i]
			} else if i > len(name) {
				dir[off], dir[off+1] = 255, 255
			}
		}
		dir = dir[32:]
	}
	return dir
}

// FATLabel checks a seed volume's root directory label. It accepts the
// fixed FAT12/16 root or a FAT32 root ending in its first cluster. Never
// follow a chain or trust a boot-sector label alone on untrusted media.
func FATLabel(r io.ReaderAt, size int64) (string, error) {
	var boot [512]byte
	if size < 512 {
		return "", errors.New("short FAT image")
	}
	if _, err := r.ReadAt(boot[:], 0); err != nil {
		return "", err
	}
	le := binary.LittleEndian
	u16 := func(off int) int64 { return int64(le.Uint16(boot[off:])) }
	u32 := func(off int) int64 { return int64(le.Uint32(boot[off:])) }
	sector, spc, reserved, fats, entries, total, fat := u16(11), int64(boot[13]), u16(14), int64(boot[16]), u16(17), u16(19), u16(22)
	if total == 0 {
		total = u32(32)
	}
	if u16(510) != 0xaa55 || sector < 512 || sector > 4096 || sector&(sector-1) != 0 ||
		spc == 0 || spc > 128 || spc&(spc-1) != 0 || reserved == 0 ||
		fats < 1 || fats > 2 || total*sector > size {
		return "", errors.New("invalid FAT geometry")
	}
	labelOff := 43
	if entries == 0 {
		if fat != 0 || u32(44) < 2 {
			return "", errors.New("invalid FAT32 root")
		}
		fat = u32(36)
		labelOff = 71
	}
	start := reserved + fats*fat
	length := entries * 32
	if entries == 0 {
		start += (u32(44) - 2) * spc
		length = spc * sector
	}
	// FAT12/16 have a fixed root before the data clusters. FAT32 stores
	// its root in the data area. Reject a BPB interpreted two ways.
	data := reserved + fats*fat + (entries*32+sector-1)/sector
	clusters := (total - data) / spc
	if clusters < 1 || (entries == 0) != (clusters >= 65525) {
		return "", errors.New("inconsistent FAT cluster count")
	}
	if fat == 0 || length > 128<<10 || start*sector+length > total*sector {
		return "", errors.New("invalid FAT directory bounds")
	}
	dir := make([]byte, length)
	if _, err := r.ReadAt(dir, start*sector); err != nil {
		return "", err
	}
	var label string
	for len(dir) > 0 {
		if dir[0] == 0 {
			break
		}
		if dir[0] != 0xe5 && dir[11] == 8 {
			if label != "" || le.Uint16(dir[20:]) != 0 || le.Uint16(dir[26:]) != 0 || le.Uint32(dir[28:]) != 0 {
				return "", errors.New("ambiguous FAT volume label")
			}
			label = strings.TrimRight(string(dir[:11]), " ")
			if label == "" {
				return "", errors.New("empty FAT volume label")
			}
		}
		dir = dir[32:]
	}
	if label == "" || (entries == 0 && len(dir) == 0) {
		return "", errors.New("missing or incomplete FAT volume label")
	}
	if boot[labelOff-5] == 0x29 {
		if b := strings.TrimRight(string(boot[labelOff:labelOff+11]), " "); b != "" && b != "NO NAME" && b != label {
			return "", errors.New("conflicting FAT labels")
		}
	}
	return label, nil
}
