package snapshots

import (
	"os"
	"strings"
	"testing"
)

func TestListings(t *testing.T) {
	for _, tc := range []struct {
		backend, file string
		size          int
		kind, origin  string
	}{
		{"btrfs", "btrfs.txt", 5, "snapshot", "@saved"},
		{"lvm", "lvm.json", 2, "classic snapshot", "vg/root"},
		{"lvm", "thin.json", 3, "thin snapshot", "vg/root"},
		{"zfs", "zfs.txt", 5, "filesystem clone", "tank/root@before"},
	} {
		input, err := os.ReadFile("testdata/" + tc.file)
		if err != nil {
			t.Fatal(err)
		}
		got, err := Read(tc.backend, strings.NewReader(string(input)))
		if err != nil || len(got.Volumes) != tc.size {
			t.Fatal(tc.file, err, got)
		}
		v := got.Volumes[tc.size-1]
		switch tc.backend {
		case "zfs":
			v = got.Volumes[3]
			if v.Mountpoint != "/mnt/Trial Root" {
				t.Fatal(v)
			}
		case "btrfs":
			if got.Volumes[1].Parent != "@live" || got.Volumes[2].Origin != "@live" {
				t.Fatal(got)
			}
		case "lvm":
			if tc.file == "thin.json" && v.Pool != "vg/pool" {
				t.Fatal(v)
			}
		}
		if v.Kind != tc.kind || v.Origin != tc.origin {
			t.Fatal(v)
		}
		if _, err := Read(tc.backend, strings.NewReader(string(input)+"bad")); err == nil {
			t.Fatal("accepted trailing corruption", tc.file)
		}
	}
}

func TestStorageBoundaries(t *testing.T) {
	for _, tc := range [][2]string{
		{"zfs", "tank\tfilesystem\t-\t/\ntank\tfilesystem\t-\t/"},
		{"zfs", "tank\tfilesystem\t-\t/\x1b[31m"},
		{"zfs", "tank@\tsnapshot\t-\t-"},
		{"zfs", strings.Repeat("x", 4<<20+1)},
		{"btrfs", "ID 256 path @root"},
		{"lvm", `{"report":[{"lv":[{"vg_name":"vg"}]}]}`},
		{"lvm", `{"report":[]}`},
	} {
		if _, err := Read(tc[0], strings.NewReader(tc[1])); err == nil {
			t.Fatal("accepted malformed", tc[0])
		}
	}
	data, err := os.ReadFile("testdata/thin.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"100.01", "NaN", "90.00"} {
		inv, err := Read("lvm", strings.NewReader(strings.Replace(string(data), "12.21", value, 1)))
		if value == "90.00" {
			if err != nil || !strings.Contains(strings.Join(inv.Advice, " "), "vg/pool") {
				t.Fatal(err, inv)
			}
		} else if err == nil {
			t.Fatal("accepted invalid metadata usage", value)
		}
	}
}

func TestMissingAndInvalidSources(t *testing.T) {
	data, err := os.ReadFile("testdata/lvm.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, state := range []string{"I", "S", "m", "M"} {
		raw := strings.Replace(string(data), "swi-aos---", "swi-"+state+"os---", 1)
		inv, err := Read("lvm", strings.NewReader(raw))
		if err != nil || !strings.Contains(strings.Join(inv.Advice, " "), "Do not rely") {
			t.Fatal(err, inv)
		}
	}
	for _, sample := range []struct{ backend, line string }{
		{"zfs", "tank/trial\tfilesystem\ttank/main@original\t/trial\n"},
		{"btrfs", "ID 259 gen 12 parent 5 top level 5 parent_uuid b1b47ca8-6c8e-0641-a7b3-0552365c4326 uuid 1105c793-76de-c649-928a-125d8da1b97d path @saved with spaces"},
	} {
		got, err := Read(sample.backend, strings.NewReader(sample.line))
		if err != nil || !strings.Contains(strings.Join(got.Advice, " "), "absent") {
			t.Fatal(err, got)
		}
	}
}
