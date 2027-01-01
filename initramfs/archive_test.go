package initramfs

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestNewc(t *testing.T) {
	var buf bytes.Buffer
	a := New(&buf)
	for _, name := range []string{"init", "etc/a", "etc/bb", "bin/x/ccc"} {
		if err := a.File(name, 0755, int64(len(name)), strings.NewReader(name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.Finish(); err != nil {
		t.Fatal(err)
	}
	if a.Finish() == nil {
		t.Fatal("double finish")
	}
	if _, err := exec.LookPath("cpio"); err != nil {
		t.Skip("optional cpio interoperability")
	}
	cmd := exec.Command("cpio", "-id")
	cmd.Dir = t.TempDir()
	cmd.Stdin = &buf
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(string(b), err)
	}
	for _, name := range []string{"init", "etc/a", "etc/bb", "bin/x/ccc"} {
		if b, err := os.ReadFile(filepath.Join(cmd.Dir, name)); err != nil || string(b) != name {
			t.Fatal(name, err)
		}
	}
}

func TestReject(t *testing.T) {
	for _, name := range []string{"../escape", "/init", "a//b", "a/./b", "TRAILER!!!", "foo\x00bar", "."} {
		if New(io.Discard).File(name, 0600, 0, nil) == nil {
			t.Error(name)
		}
	}
	a := New(io.Discard)
	if err := a.File("bin", 0600, 0, nil); err != nil {
		t.Fatal(err)
	}
	if a.File("bin/init", 0, 0, nil) == nil || a.File("bin", 0, 0, nil) == nil || a.File("short", 0, 9, strings.NewReader("x")) == nil {
		t.Fatal("bad entry accepted")
	}
}

func TestTool(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("requires a Linux ELF test executable")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	a := New(io.Discard)
	if err = a.Tool("bin/program", self, []string{"/lib64", "/usr/lib64", "/lib/x86_64-linux-gnu", "/usr/lib/x86_64-linux-gnu", "/lib/aarch64-linux-gnu", "/usr/lib/aarch64-linux-gnu", "/lib", "/usr/lib"}); err != nil {
		t.Fatal(err)
	}
	if err = a.Tool("bin/program", self, nil); err == nil {
		t.Fatal("duplicate tool accepted")
	}
	path := filepath.Join(t.TempDir(), "tool")
	if err = os.WriteFile(path, []byte("#!/bin/sh\nexit 0\n"), 0755); err != nil {
		t.Fatal(err)
	}
	if New(io.Discard).Tool("bin/tool", path, nil) == nil {
		t.Fatal("non-ELF tool accepted")
	}
}
