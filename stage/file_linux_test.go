package stage

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha512"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestInspectFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "-stage")
	data := archive(t, member{"var/db/pkg/sys-apps/coreutils-9/CONTENTS", "", tar.TypeReg})
	var compressed bytes.Buffer
	gz := gzip.NewWriter(&compressed)
	if _, err := gz.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	for _, payload := range [][]byte{data, compressed.Bytes()} {
		if err := os.WriteFile(path, payload, 0600); err != nil {
			t.Fatal(err)
		}
		hash := fmt.Sprintf("%X", sha512.Sum512(payload))
		inv, err := InspectFile(t.Context(), path, hash)
		if err != nil || inv.PackageRecords != 1 {
			t.Fatal(inv, err)
		}
		for _, bad := range []string{"short", strings.Repeat("0", 128)} {
			if _, err := InspectFile(t.Context(), path, bad); err == nil {
				t.Fatal("accepted bad digest")
			}
		}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := InspectFile(ctx, path, hash); err != context.Canceled {
			t.Fatal(err)
		}
	}
	if _, err := InspectFile(t.Context(), filepath.Dir(path), ""); err == nil {
		t.Fatal("accepted directory")
	}
}

func TestCompressedFileInterop(t *testing.T) {
	data := archive(t, member{"var/db/pkg/app-misc/demo-1/CONTENTS", "", tar.TypeReg})
	for _, codec := range []string{"gzip", "bzip2", "xz", "zstd"} {
		t.Run(codec, func(t *testing.T) {
			tool, err := exec.LookPath(codec)
			if err != nil {
				t.Skipf("fixture encoder unavailable: %v", err)
			}
			cmd := exec.CommandContext(t.Context(), tool, "-c")
			cmd.Stdin = bytes.NewReader(data)
			compressed, err := cmd.Output()
			if err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(t.TempDir(), "archive")
			if err := os.WriteFile(file, compressed, 0600); err != nil {
				t.Fatal(err)
			}
			if codec == "gzip" || codec == "bzip2" {
				t.Setenv("PATH", t.TempDir())
			}
			inv, err := InspectFile(t.Context(), file, fmt.Sprintf("%x", sha512.Sum512(compressed)))
			if err != nil || inv.PackageRecords != 1 {
				t.Fatal(inv, err)
			}
			if err := os.WriteFile(file, compressed[:len(compressed)-3], 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := InspectFile(t.Context(), file, ""); err == nil {
				t.Fatal("accepted truncated compressed archive")
			}
		})
	}
}
