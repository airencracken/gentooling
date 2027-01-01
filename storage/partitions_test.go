package storage

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func record(b []byte, index int, kind byte, start, n uint32) {
	e := b[446+16*index:]
	e[4] = kind
	binary.LittleEndian.PutUint32(e[8:], start)
	binary.LittleEndian.PutUint32(e[12:], n)
	b[510], b[511] = 85, 170
}

func TestExtendedMBR(t *testing.T) {
	img := make([]byte, 512*128)
	record(img, 0, 0x83, 1, 9)
	img[446] = 128
	record(img, 2, 15, 10, 90)
	record(img[10*512:], 0, 0x83, 1, 10)
	record(img[10*512:], 1, 5, 15, 60)
	record(img[25*512:], 0, 0x8e, 1, 8)
	tab, err := ReadPartitionTable(bytes.NewReader(img), int64(len(img)), 512)
	if err != nil || len(tab.Partitions) != 4 || !tab.Partitions[0].Active || tab.Partitions[3] != (Partition{Number: 6, Type: "0x8e", First: 26, Last: 33}) {
		t.Fatal(tab, err)
	}
	if len(tab.Gaps) != 1 || tab.Gaps[0] != (SectorRange{100, 127}) {
		t.Fatal("extended container leaked gaps", tab.Gaps)
	}
	for name, mutate := range map[string]func([]byte){
		"loop":                func(b []byte) { record(b[25*512:], 1, 5, 15, 60) },
		"primary overlap":     func(b []byte) { record(b, 1, 0x83, 5, 8) },
		"logical crosses EBR": func(b []byte) { record(b[10*512:], 0, 0x83, 1, 15) },
		"out of bounds":       func(b []byte) { record(b[25*512:], 0, 0x83, 1, 75) },
		"bad signature":       func(b []byte) { b[10*512+510] = 0 },
		"duplicate container": func(b []byte) { record(b, 1, 5, 105, 10) },
		"bad flag":            func(b []byte) { b[446] = 1 },
	} {
		b := bytes.Clone(img)
		mutate(b)
		if _, err := ReadPartitionTable(bytes.NewReader(b), int64(len(b)), 512); err == nil || errors.Is(err, ErrNoTable) {
			t.Error(name, err)
		}
	}
}

func gptFixture(sector int) []byte {
	b := make([]byte, sector*128)
	record(b, 0, 0xee, 1, 127)
	put := binary.LittleEndian.PutUint64
	small := binary.LittleEndian.PutUint32
	block := func(n int) []byte { return b[n*sector:] }
	for _, d := range [][3]int{{1, 127, 2}, {127, 1, 127 - 16384/sector}} {
		h := block(d[0])
		copy(h, "EFI PART")
		small(h[8:], 65536)
		small(h[12:], 92)
		put(h[24:], uint64(d[0]))
		put(h[32:], uint64(d[1]))
		put(h[40:], 34)
		put(h[48:], 94)
		h[56] = 3
		put(h[72:], uint64(d[2]))
		small(h[80:], 128)
		small(h[84:], 128)
		arr := block(d[2])[:16384]
		e := arr[128:]
		e[0] = 1
		e[16] = 2
		put(e[32:], 40)
		put(e[40:], 48)
		e[48] = 4
		small(h[88:], crc32.ChecksumIEEE(arr))
		small(h[16:], crc32.ChecksumIEEE(h[:92]))
	}
	return b
}

func TestPartitionCopies(t *testing.T) {
	for _, sector := range []int{512, 4096} {
		img := gptFixture(sector)
		read := func(b []byte) (PartitionTable, error) {
			return ReadPartitionTable(bytes.NewReader(b), int64(len(img)), int64(sector))
		}
		tab, err := read(img)
		if err != nil || len(tab.Partitions) != 1 || tab.Partitions[0].Number != 2 || !tab.Partitions[0].LegacyBIOS || tab.Partitions[0].First != 40 {
			t.Fatal(tab, err)
		}
		if len(tab.Gaps) != 2 || tab.Gaps[0] != (SectorRange{34, 39}) || tab.Gaps[1] != (SectorRange{49, 94}) {
			t.Fatal("reported GPT metadata as gaps", tab.Gaps)
		}
		for _, at := range []int{450, 462, sector + 16, sector*2 + 128, sector*127 - 1, sector*127 + 16} {
			b := bytes.Clone(img)
			b[at] ^= 1
			if _, err := read(b); err == nil || errors.Is(err, ErrNoTable) {
				t.Error(at, err)
			}
		}
		if _, err := read(img[:len(img)-1]); err == nil {
			t.Error("short read")
		}
		if _, err := read(make([]byte, len(img))); !errors.Is(err, ErrNoTable) {
			t.Fatal(err)
		}
	}
}

func TestSfdiskTables(t *testing.T) {
	if _, err := exec.LookPath("sfdisk"); err != nil {
		t.Skip("optional sfdisk interoperability")
	}
	for _, sector := range []int64{512, 4096} {
		for _, format := range []string{"gpt", "dos"} {
			path := filepath.Join(t.TempDir(), "disk.raw")
			f, err := os.Create(path)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err = f.Truncate(64 << 20); err != nil {
				t.Fatal(err)
			}
			args := []string{"--no-reread", "--no-tell-kernel"}
			if sector != 512 {
				help, err := exec.Command("sfdisk", "--help").Output()
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Contains(help, []byte("--sector-size")) {
					t.Log("old sfdisk lacks --sector-size")
					continue
				}
				args = append(args, "--sector-size", "4096")
			}
			cmd := exec.Command("sfdisk", append(args, path)...)
			cmd.Stdin = strings.NewReader("label: " + format + "\nstart=2048,size=4096,type=L\n")
			if b, err := cmd.CombinedOutput(); err != nil {
				t.Fatal(err, string(b))
			}
			tab, err := ReadPartitionTable(f, 64<<20, sector)
			if err != nil || len(tab.Partitions) != 1 || tab.Partitions[0].First != 2048 || tab.Partitions[0].Last != 6143 {
				t.Fatal(format, sector, tab, err)
			}
			t.Log(fmt.Sprint(tab))
		}
	}
}
