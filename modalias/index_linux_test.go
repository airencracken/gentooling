package modalias_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/airencracken/gentooling/modalias"
)

func put(t *testing.T, root, file, text string) {
	t.Helper()
	p := filepath.Join(root, file)
	if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0644); err != nil {
		t.Fatal(err)
	}
}
func TestIndex(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "modules.alias", `alias usb:v000[1-9]p* new_driver
alias usb:v0001p* new-driver
alias usb:v0001p* missing
alias pci:* helper
alias pci:* fallback
alias platform:* fallback
alias usb:v0001p* unknown
`)
	put(t, dir, "modules.dep", "kernel/new-driver.ko.zst: kernel/helper.ko\nkernel/helper.ko:\nkernel/missing.ko.xz:\nkernel/fallback.ko.gz:\n")
	put(t, dir, "modules.builtin.modinfo", "builtin.alias=pci:v1234*\x00builtin.description=test\x00")
	for _, name := range []string{"new-driver.ko.zst", "helper.ko", "fallback.ko.gz"} {
		put(t, dir, "kernel/"+name, "module")
	}
	x, err := modalias.Load(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	got := x.Match("usb:v0001pABCD")
	if len(got) != 3 || got[0].State != "present" || got[0].Name != "new_driver" || got[1].State != "missing" || got[2].State != "unknown" {
		t.Fatal(got)
	}
	if pci := x.Match("pci:v1234"); len(pci) != 3 || pci[2].State != "builtin" {
		t.Fatal(pci)
	}
	if len(x.Leaves(nil, nil)) != 1 || len(x.Leaves([]string{"usb:v0002pABC"}, nil)) != 0 || len(x.Leaves(nil, []string{"new-driver"})) != 0 {
		t.Fatal(x.Leaves(nil, nil))
	}
}
func TestIncomplete(t *testing.T) {
	dir := t.TempDir()
	x, err := modalias.Load(t.Context(), dir)
	if err != nil || len(x.Missing) != 3 {
		t.Fatal(x, err)
	}
	for _, bad := range []string{"alias usb:[] usb", "alias pci:v*", "alias usb:v* ../foo"} {
		put(t, dir, "modules.alias", bad)
		if _, err := modalias.Load(t.Context(), dir); err == nil {
			t.Fatal(bad)
		}
	}
	put(t, dir, "modules.dep", "../driver.ko:\n")
	if _, err := modalias.Load(t.Context(), dir); err == nil {
		t.Fatal("escape")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := modalias.Load(ctx, dir); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
