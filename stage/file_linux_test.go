package stage

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha512"
	"fmt"
	"os"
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
