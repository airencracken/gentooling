package storage

import (
	"bytes"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSeedFormats(t *testing.T) {
	payload := bytes.Repeat([]byte("multi-sector"), 100)
	files := map[string][]byte{"meta-data": payload, "user-data": nil, "network-config": []byte("example"), strings.Repeat("x", 13): payload, strings.Repeat("y", 26): payload}
	img, err := FATSeed("CIDATA", 0x12345678, files)
	if err != nil || len(img) != 8<<20 {
		t.Fatal(err)
	}
	r := bytes.NewReader(img)
	if name, err := FATLabel(r, r.Size()); err != nil || name != "CIDATA" {
		t.Fatal(name, err)
	}
	p, err := Probe(r, r.Size())
	if err != nil {
		t.Fatal(err)
	}
	if id, err := p.Identity("vfat"); err != nil || id != "1234-5678" {
		t.Fatal(id, err)
	}
	same, err := FATSeed("CIDATA", 0x12345678, files)
	if err != nil || !bytes.Equal(same, img) {
		t.Fatal("image depends on map iteration", err)
	}
	path := filepath.Join(t.TempDir(), "seed.img")
	if err := os.WriteFile(path, img, 0600); err != nil {
		t.Fatal(err)
	}
	t.Run("fsck", func(t *testing.T) {
		if _, err := exec.LookPath("fsck.fat"); err != nil {
			t.Skip("fsck.fat unavailable")
		}
		if b, err := exec.Command("fsck.fat", "-n", path).CombinedOutput(); err != nil {
			t.Fatal(err, string(b))
		}
	})
	t.Run("mtools", func(t *testing.T) {
		if _, err := exec.LookPath("mcopy"); err != nil {
			t.Skip("mcopy unavailable")
		}
		for name, want := range files {
			b, err := exec.Command("mcopy", "-i", path, "::/"+name, "-").Output()
			if err != nil || !bytes.Equal(b, want) {
				t.Fatal(name, err)
			}
		}
	})
}

func TestFATRejectsUnsafeInputs(t *testing.T) {
	for _, name := range []string{"", "../meta", "path/name", "META", strings.Repeat("a", 27), "a.b", "data\n"} {
		if _, err := FATSeed("CIDATA", 1, map[string][]byte{name: nil}); err == nil {
			t.Fatal(name)
		}
	}
	for _, label := range []string{"", "cidata", "x/../y", "TOOLONGTOFIT"} {
		if _, err := FATSeed(label, 1, map[string][]byte{"meta": nil}); err == nil {
			t.Fatal(label)
		}
	}
	if _, err := FATSeed("CIDATA", 1, map[string][]byte{"meta": make([]byte, 8<<20)}); err == nil {
		t.Fatal("accepted oversized data")
	}
	img, err := FATSeed("CIDATA", 1, map[string][]byte{"meta-data": nil})
	if err != nil {
		t.Fatal(err)
	}
	root := (1 + 2*int(binary.LittleEndian.Uint16(img[22:]))) * 512
	for _, change := range []func([]byte){
		func(b []byte) { b[13] = 0 }, func(b []byte) { b[11] = 3 }, func(b []byte) { b[510] = 0 },
		func(b []byte) { b[43] = 'X' }, func(b []byte) { b[root] = 0xe5 },
		func(b []byte) { copy(b[root+32:], b[root:root+32]) },
		func(b []byte) { b[17] = 0xff; b[18] = 0xff },
		func(b []byte) { b[22] = 0xff; b[23] = 0xff },
	} {
		b := bytes.Clone(img)
		change(b)
		if _, err := FATLabel(bytes.NewReader(b), int64(len(b))); err == nil {
			t.Fatal("accepted damaged image")
		}
	}
	if _, err := FATLabel(bytes.NewReader(img), int64(len(img))-1); err == nil {
		t.Fatal("truncated volume")
	}
}

func TestExistingFATLabels(t *testing.T) {
	if _, err := exec.LookPath("mkfs.fat"); err != nil {
		t.Skip("mkfs.fat unavailable")
	}
	for bits, size := range map[string]string{"12": "4096", "16": "32768", "32": "131072"} {
		path := filepath.Join(t.TempDir(), "legacy.img")
		if b, err := exec.Command("mkfs.fat", "-C", "-F", bits, "-n", "CIDATA", path, size).CombinedOutput(); err != nil {
			t.Fatal(err, string(b))
		}
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		st, err := f.Stat()
		if err != nil {
			t.Fatal(err)
		}
		got, err := FATLabel(f, st.Size())
		f.Close()
		if got != "CIDATA" || err != nil {
			t.Fatal(bits, got, err)
		}
	}
}
