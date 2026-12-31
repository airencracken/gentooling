package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha512"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/airencracken/gentooling/stage"
)

func fixture(t *testing.T) []byte {
	var b bytes.Buffer
	tw := tar.NewWriter(&b)
	for _, name := range []string{"etc/shadow", "var/db/pkg/sys-apps/test-1/CONTENTS", "var/lib/portage/world"} {
		if err := tw.WriteHeader(&tar.Header{Name: name, Size: 0, Mode: 0644}); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	var c bytes.Buffer
	w := gzip.NewWriter(&c)
	if _, err := w.Write(b.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return c.Bytes()
}

func TestReviewCommand(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "sample without extension")
	data := fixture(t)
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	hash := fmt.Sprintf("%x", sha512.Sum512(data))
	var out, stderr bytes.Buffer
	if rc := run(context.Background(), []string{"--sha512", hash, "--json", file}, &out, &stderr); rc != 0 {
		t.Fatal(rc, stderr.String())
	}
	var doc report
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil || doc.Schema != "stageplan.review/v1" || !doc.DigestMatched || doc.Inventory.PackageRecords != 1 || doc.Blocked {
		t.Fatal(doc, err)
	}
	out.Reset()
	if rc := run(context.Background(), []string{"--target", dir, file}, &out, &stderr); rc != 1 || !strings.Contains(out.String(), "Restore blocked") || !strings.Contains(out.String(), "Existing entries") {
		t.Fatal(rc, out.String(), stderr.String())
	}
	if names, err := os.ReadDir(dir); err != nil || len(names) != 1 {
		t.Fatal(names, err)
	}
	if _, err := review(context.Background(), file, "", strings.Repeat("0", 128)); err == nil {
		t.Fatal("accepted digest mismatch")
	}
	data[len(data)-6] ^= 0x80
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := review(context.Background(), file, "", ""); err == nil {
		t.Fatal("accepted damaged gzip trailer")
	}
}

func TestMountTable(t *testing.T) {
	info := targetInfo{Path: "/mnt/old system"}
	line := "36 25 8:1 / /mnt/old\\040system rw,relatime shared:1 - xfs /dev/sda1 ro,attr2\n"
	if err := mountInfo(strings.NewReader(line), &info); err != nil || !info.Mounted || !info.ReadOnly || info.Filesystem != "xfs" {
		t.Fatal(info, err)
	}
	if err := mountInfo(strings.NewReader(line), &info); err == nil {
		t.Fatal("accepted stacked mounts")
	}
	name := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink("/", name); err != nil {
		t.Fatal(err)
	}
	if _, err := destination(name); err == nil {
		t.Fatal("accepted live root")
	}
}

func TestRenderVolumeAndWorld(t *testing.T) {
	var r report
	r.Inventory.Mounts = []stage.Mount{{Path: "/home", Filesystem: "xfs", SourceType: "UUID", NoArchivedChildren: true}}
	if text := render(r, 0); !strings.Contains(text, "world file missing") || !strings.Contains(text, `"/home"  "xfs"  (UUID)  No archived contents`) {
		t.Fatal(text)
	}
	r.Inventory.WorldPresent = true
	r.Inventory.PackageRecords = 1
	if text := render(r, 1); !strings.Contains(text, "1 package record  |  0 world entries") || strings.Contains(text, "world file missing") {
		t.Fatal(text)
	}
}

func TestStorageReview(t *testing.T) {
	file := filepath.Join(t.TempDir(), "stage.tar.gz")
	if err := os.WriteFile(file, fixture(t), 0600); err != nil {
		t.Fatal(err)
	}
	args := []string{"--btrfs-report", "../../snapshots/testdata/btrfs.txt", "--lvm-report", "../../snapshots/testdata/thin.json", "--zfs-report", "../../snapshots/testdata/zfs.txt", file}
	var out, stderr bytes.Buffer
	if rc := run(t.Context(), append([]string{"--json"}, args...), &out, &stderr); rc != 0 {
		t.Fatal(rc, stderr.String())
	}
	var doc report
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil || len(doc.Storage) != 3 {
		t.Fatal(err, doc)
	}
	out.Reset()
	if rc := run(t.Context(), args, &out, &stderr); rc != 0 {
		t.Fatal(rc, stderr.String())
	}
	for _, want := range []string{`from "@live"`, `pool "vg/pool"`, "metadata 12.21%", `from "tank/root@before"`, "independent of the archive"} {
		if !strings.Contains(out.String(), want) || !strings.Contains(render(doc, 2), want) {
			t.Fatal(want, out.String())
		}
	}
	out.Reset()
	if rc := run(t.Context(), []string{"--zfs-report", file, file}, &out, &stderr); rc == 0 || out.Len() != 0 {
		t.Fatal("accepted bad listing")
	}
}
