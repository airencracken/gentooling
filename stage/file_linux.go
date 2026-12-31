package stage

import (
	"compress/bzip2"
	"compress/gzip"
	"context"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

// InspectFile reads a regular tar file, optionally compressed with gzip,
// bzip2, XZ, or Zstandard. It verifies a nonempty expected SHA-512 before
// decoding the archive from the same descriptor. Authenticate that digest
// separately. XZ and Zstandard require trusted host tools in PATH.
func InspectFile(ctx context.Context, name, expected string) (Inventory, error) {
	var none Inventory
	f, err := os.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOCTTY, 0)
	if err != nil {
		return none, err
	}
	defer f.Close()
	before, err := f.Stat()
	if err != nil {
		return none, err
	}
	if !before.Mode().IsRegular() || before.Size() == 0 {
		return none, errors.New("expected a nonempty regular archive file")
	}
	if expected != "" {
		want, err := hex.DecodeString(expected)
		if err != nil || len(want) != sha512.Size {
			return none, errors.New("--sha512 requires 128 hex digits")
		}
		hash := sha512.New()
		buf := make([]byte, 128<<10)
		for ctx.Err() == nil {
			n, err := f.Read(buf)
			hash.Write(buf[:n])
			if err == io.EOF {
				break
			}
			if err != nil {
				return none, err
			}
		}
		if ctx.Err() != nil {
			return none, ctx.Err()
		}
		if !strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), expected) {
			return none, errors.New("SHA-512 mismatch. Verify the backup source and expected digest")
		}
		if _, err = f.Seek(0, io.SeekStart); err != nil {
			return none, err
		}
	}
	var magic [6]byte
	if _, err = f.ReadAt(magic[:], 0); err != nil {
		return none, errors.New("truncated archive")
	}
	var reader io.Reader = f
	var cmd *exec.Cmd
	switch {
	case string(magic[:2]) == "\x1f\x8b":
		gz, err := gzip.NewReader(f)
		if err != nil {
			return none, errors.New("invalid gzip header")
		}
		defer gz.Close()
		reader = gz
	case string(magic[:3]) == "BZh":
		reader = bzip2.NewReader(f)
	case string(magic[:]) == "\xfd7zXZ\x00":
		cmd = exec.CommandContext(ctx, "xz", "--decompress", "--stdout", "--memlimit-decompress=256MiB")
	case string(magic[:4]) == "\x28\xb5\x2f\xfd":
		cmd = exec.CommandContext(ctx, "zstd", "-q", "-d", "-c", "-M256MB")
	}
	if cmd != nil {
		cmd.Stdin = f
		cmd.Env = []string{"LC_ALL=C"}
		reader, err = cmd.StdoutPipe()
		if err != nil {
			return none, err
		}
		if err = cmd.Start(); err != nil {
			return none, err
		}
	}
	inv, err := Inspect(ctx, reader)
	if cmd != nil {
		if err != nil {
			_ = cmd.Process.Kill()
		}
		if waitErr := cmd.Wait(); waitErr != nil && err == nil {
			err = errors.New("archive decoder failed. Verify compression, memory requirements, and checksum")
		}
	}
	if ctx.Err() != nil {
		return none, ctx.Err()
	}
	if err != nil {
		return none, err
	}
	after, err := f.Stat()
	if err != nil {
		return none, err
	}
	if before.Size() != after.Size() || before.ModTime() != after.ModTime() {
		return none, errors.New("archive changed during inspection")
	}
	return inv, nil
}
