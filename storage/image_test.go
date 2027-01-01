package storage

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

const linuxGUID = "0fc63daf-8483-4772-8e79-3d69d8477de4"

func TestCreatePartitionImage(t *testing.T) {
	for _, format := range []string{"mbr", "gpt"} {
		for _, sector := range []int64{512, 4096} {
			kind := "0x83"
			if format == "gpt" {
				kind = linuxGUID
			}
			p := Partition{Number: 3, Type: kind, First: 2048, Last: 6143, Active: format == "mbr", LegacyBIOS: format == "gpt"}
			tab, err := NewPartitionTable(format, 32<<20, sector, []Partition{p})
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "image.raw")
			if err = CreatePartitionImage(path, tab); err != nil {
				t.Fatal(err)
			}
			f, err := os.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			actual, err := ReadPartitionTable(f, 32<<20, sector)
			f.Close()
			if err != nil || !slices.Equal(actual.Partitions, []Partition{p}) || len(actual.Gaps) != 2 {
				t.Fatal(actual, err)
			}
			t.Run("sfdisk-"+format+"-"+map[int64]string{512: "512", 4096: "4096"}[sector], func(t *testing.T) {
				if _, err := exec.LookPath("sfdisk"); err != nil {
					t.Skip("optional interoperability")
				}
				args := []string{"--json", path}
				if sector == 4096 {
					help, err := exec.Command("sfdisk", "--help").Output()
					if err != nil {
						t.Fatal(err)
					}
					if !bytes.Contains(help, []byte("--sector-size")) {
						t.Skip("old sfdisk")
					}
					args = append([]string{"--sector-size", "4096"}, args...)
				}
				raw, err := exec.Command("sfdisk", args...).Output()
				var out struct {
					PartitionTable struct {
						Partitions []struct {
							Start, Size uint64
							Bootable    bool
							Attrs       string
						}
					}
				}
				if err != nil || json.Unmarshal(raw, &out) != nil || len(out.PartitionTable.Partitions) != 1 {
					t.Fatal(err, string(raw))
				}
				entry := out.PartitionTable.Partitions[0]
				if entry.Start != 2048 || entry.Size != 4096 || entry.Bootable != p.Active || (entry.Attrs == "LegacyBIOSBootable") != p.LegacyBIOS {
					t.Fatal(string(raw))
				}
			})
		}
	}
}

func TestImageNoClobber(t *testing.T) {
	p := Partition{Number: 1, Type: "0x83", First: 2048, Last: 4095}
	tab, err := NewPartitionTable("mbr", 8<<20, 512, []Partition{p})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "existing")
	if err = os.WriteFile(path, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(path, path+".link"); err != nil {
		t.Fatal(err)
	}
	for _, dest := range []string{path, path + ".link"} {
		if err = CreatePartitionImage(dest, tab); !errors.Is(err, os.ErrExist) {
			t.Fatal(err)
		}
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "keep" {
		t.Fatal(err)
	}
	tab.Partitions[0].Type = "0xee"
	if err = CreatePartitionImage(path+".bad", tab); err == nil {
		t.Fatal("accepted modified draft")
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 2 {
		t.Fatal(entries, err)
	}
}

func TestDraftValidation(t *testing.T) {
	one := Partition{Number: 1, Type: "0x83", First: 2048, Last: 4095, Active: true}
	for _, p := range []Partition{
		{Number: 1, Type: "0x83", First: 4096, Last: 4097},
		{Number: 2, Type: "0x83", First: 4095, Last: 4097},
		{Number: 5, Type: "0x83", First: 4096, Last: 4097},
		{Number: 2, Type: "0x83", First: 4096, Last: 4097, Active: true},
		{Number: 2, Type: "0x05", First: 4096, Last: 4097},
		{Number: 2, Type: "0x83", First: 4096, Last: 4097, LegacyBIOS: true},
		{Number: 2, Type: "0x83", First: 4096, Last: 16384},
	} {
		if _, err := NewPartitionTable("mbr", 8<<20, 512, []Partition{one, p}); err == nil {
			t.Fatal(p)
		}
	}
	for _, p := range []Partition{
		{Number: 1, Type: linuxGUID, First: 33, Last: 8192},
		{Number: 1, Type: linuxGUID, First: 34, Last: 16351},
		{Number: 1, Type: "00000000-0000-0000-0000-000000000000", First: 34, Last: 8192},
		{Number: 1, Type: "0x83", First: 34, Last: 8192},
	} {
		if _, err := NewPartitionTable("gpt", 8<<20, 512, []Partition{p}); err == nil {
			t.Fatal(p)
		}
	}
	if _, err := NewPartitionTable("mbr", (2<<40)+512, 512, nil); err == nil {
		t.Fatal("oversized MBR")
	}
}
