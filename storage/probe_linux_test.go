package storage

import (
	"os"
	"strings"
	"testing"
)

func TestProbeRejectsSubstitution(t *testing.T) {
	sys, put := topology(t)
	unexpected := func(*os.File, int64, *os.Root, string) error { t.Fatal("read substituted node"); return nil }
	dev, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer dev.Close()
	put("dev/block/253:1/size", "1024")
	if err = os.WriteFile(dev.Name()+"/dm-1", make([]byte, 1024*512), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		id    string
		prior *Block
		want  string
	}{
		{"../253:1", nil, "invalid device"},
		{"253:1", &Block{Node: Node{Name: "dm-1", Device: "253:1"}, Bytes: 1024 * 512, sequence: "42"}, "changed since"},
		{"253:1", nil, "expected a block device"},
	} {
		if err = inspectDevice(sys, dev, tc.id, tc.prior, unexpected); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatal(tc, err)
		}
	}
	if err = os.Symlink("dm-1", dev.Name()+"/dm-0"); err != nil {
		t.Fatal(err)
	}
	put("dev/block/253:0/size", "1024")
	if err = inspectDevice(sys, dev, "253:0", nil, unexpected); err == nil || !strings.Contains(err.Error(), "expected a block device") {
		t.Fatal(err)
	}
	put("dev/block/253:1/size", "18014398509481984")
	if err = inspectDevice(sys, dev, "253:1", nil, unexpected); err == nil || !strings.Contains(err.Error(), "size") {
		t.Fatal(err)
	}
}
