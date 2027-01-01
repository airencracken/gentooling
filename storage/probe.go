package storage

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
)

// Signature is evidence of a format, not a filesystem consistency check.
// ext covers ext2/3/4, which share a superblock layout.
type Signature struct {
	Type string `json:"type"`
	UUID string `json:"uuid,omitempty"`
}

// ProbeResult describes bounded samples. Zero samples never prove a device is empty.
type ProbeResult struct {
	Signatures []Signature `json:"signatures"`
	Nonzero    bool        `json:"nonzero"`
}

var headerID = regexp.MustCompile(`^[a-fA-F0-9]{8}(-[a-fA-F0-9]{4}){3}-[a-fA-F0-9]{12}$`)

func binaryUUID(b []byte) string {
	if len(b) != 16 || allZero(b) {
		return ""
	}
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

func allZero(b []byte) bool {
	for _, v := range b {
		if v != 0 {
			return false
		}
	}
	return true
}

// Probe reads at most 68 KiB at the start and 4 KiB at the end. It accepts
// images as well as devices, never follows on-disk pointers, and never
// returns sampled bytes. The caller supplies the exact length in bytes.
func Probe(r io.ReaderAt, size int64) (ProbeResult, error) {
	if size < 512 {
		return ProbeResult{}, errors.New("need at least one 512-byte sector")
	}
	head := make([]byte, min(size, 68<<10))
	if _, err := io.ReadFull(io.NewSectionReader(r, 0, int64(len(head))), head); err != nil {
		return ProbeResult{}, err
	}
	tail := head
	if size > int64(len(head)) {
		tail = make([]byte, 4096)
		if _, err := io.ReadFull(io.NewSectionReader(r, size-4096, 4096), tail); err != nil {
			return ProbeResult{}, err
		}
	}
	result := ProbeResult{Signatures: []Signature{}, Nonzero: !allZero(head) || !allZero(tail)}
	add := func(kind, id string) { result.Signatures = append(result.Signatures, Signature{kind, id}) }
	match := func(offset int, magic string) bool {
		return offset >= 0 && offset+len(magic) <= len(head) && string(head[offset:offset+len(magic)]) == magic
	}
	le := binary.LittleEndian
	if match(0, "LUKS\xba\xbe") {
		id := string(head[168:204])
		if (head[6] != 0 || (head[7] != 1 && head[7] != 2)) || !headerID.MatchString(id) || head[204] != 0 {
			id = ""
		}
		add("crypto_LUKS", strings.ToLower(id))
	}
	if match(0, "XFSB") {
		add("xfs", binaryUUID(head[32:48]))
	}
	if len(head) >= 2048 && match(1024+56, "\x53\xef") {
		add("ext", binaryUUID(head[1024+104:1024+120]))
	}
	if match(65536+64, "_BHRfS_M") {
		add("btrfs", binaryUUID(head[65536+32:65536+48]))
	}
	for offset := 0; offset < 2048; offset += 512 {
		if match(offset, "LABELONE") && match(offset+24, "LVM2 001") {
			add("LVM2_member", "")
			break
		}
	}
	for page := 4096; page <= 65536; page *= 2 {
		if match(page-10, "SWAPSPACE2") || match(page-10, "SWAP-SPACE") {
			add("swap", "")
			break
		}
	}
	// The primary and backup GPT headers are at LBA 1 and the final LBA.
	gpt := false
	for _, sector := range []int{512, 4096} {
		if match(sector, "EFI PART") || len(tail) >= sector && bytes.HasPrefix(tail[len(tail)-sector:], []byte("EFI PART")) {
			add("gpt", "")
			gpt = true
			break
		}
	}
	if match(510, "\x55\xaa") {
		serial := 0
		switch {
		case match(82, "FAT32   "):
			serial = 67
		case match(54, "FAT16   "), match(54, "FAT12   "):
			serial = 39
		}
		if serial != 0 {
			id := ""
			if value := le.Uint32(head[serial:]); value != 0 && (head[serial-1] == 0x28 || head[serial-1] == 0x29) {
				id = fmt.Sprintf("%04X-%04X", value>>16, value&65535)
			}
			add("vfat", id)
		} else if !gpt && !allZero(head[446:510]) {
			add("mbr", "")
		}
	}
	return result, nil
}

// Identity requires a single matching signature and a usable volume ID.
// Never let a second stale signature silently pick the boot device.
func (r ProbeResult) Identity(kind string) (string, error) {
	if len(r.Signatures) != 1 {
		return "", fmt.Errorf("expected one %s signature, found %d", kind, len(r.Signatures))
	}
	s := r.Signatures[0]
	if kind == "ext2" || kind == "ext3" || kind == "ext4" {
		kind = "ext"
	}
	if kind != s.Type || s.UUID == "" || s.UUID == "00000000-0000-0000-0000-000000000000" {
		return "", fmt.Errorf("expected %s with a usable UUID, found %s", kind, s.Type)
	}
	return s.UUID, nil
}
