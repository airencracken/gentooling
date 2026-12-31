package hardware_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/airencracken/gentooling/hardware"
)

func sysfs(t *testing.T) (*os.Root, func(string, string)) {
	t.Helper()
	dir := t.TempDir()
	sys, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sys.Close() })
	return sys, func(path, value string) {
		t.Helper()
		p := filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPCILabelsAndUnknowns(t *testing.T) {
	names, err := hardware.ReadIDs(strings.NewReader("# vendors\n1234  Example\n\tabcd  Video card\n\t\t1234 abcd  Other\nC 01  Storage\n\tabcd  Wrong\n"))
	if err != nil {
		t.Fatal(err)
	}
	sys, put := sysfs(t)
	const addr = "0000:03:00.0"
	put("devices/card/vendor", "0x1234\n")
	put("devices/card/device", "0xABCD\n")
	put("devices/card/class", "0x030000\n")
	put("devices/card/uevent", "DRIVER=graphics\nMODALIAS=pci:test\n")
	put("bus/pci/devices/0000:04:00.0/vendor", "0xabcd")
	put("bus/pci/devices/0000:04:00.0/device", "0x0001")
	if err := os.Symlink("../../../devices/card", filepath.Join(sys.Name(), "bus/pci/devices", addr)); err != nil {
		t.Fatal(err)
	}
	all, err := hardware.ReadPCI(t.Context(), sys, names)
	if err != nil || len(all) != 2 {
		t.Fatal(all, err)
	}
	d := all[0]
	if d.Address != addr || d.Vendor != "Example" || d.Product != "Video card" || d.ProductID != "abcd" || d.Driver != "graphics" || d.Class != "030000" || d.Modalias != "pci:test" || all[1].Vendor != "" || all[1].ProductID != "0001" {
		t.Fatal(all)
	}
	put("devices/card/vendor", "0x1234junk")
	if partial, err := hardware.ReadPCI(t.Context(), sys, names); err == nil || partial != nil {
		t.Fatal(partial, err)
	}
}

func TestUSBInterfaces(t *testing.T) {
	sys, put := sysfs(t)
	const prefix = "bus/usb/devices/"
	for id, num := range map[string]string{"usb2": "1", "2-2": "10", "2-1": "7"} {
		p := prefix + id + "/"
		put(p+"idVendor", "1234")
		put(p+"idProduct", "abcd")
		put(p+"busnum", "2")
		put(p+"devnum", num)
		put(p+"product", "Camera")
		put(p+"serial", "do not read")
	}
	put(prefix+"2-0:1.0/uevent", "DRIVER=hub")
	put(prefix+"2-2:1.0/uevent", "DRIVER=uvcvideo\nMODALIAS=usb:test")
	put(prefix+"2-2:1.1/uevent", "DRIVER=snd-usb-audio")
	all, err := hardware.ReadUSB(t.Context(), sys, hardware.Names{})
	if err != nil || len(all) != 3 || all[1].Number != 7 || len(all[0].Interfaces) != 1 || all[0].Interfaces[0].Driver != "hub" || all[2].Product != "Camera" || len(all[2].Interfaces) != 2 || all[2].Interfaces[0].Modalias != "usb:test" {
		t.Fatal(all, err)
	}
	data, err := json.Marshal(all)
	if err != nil || strings.Contains(string(data), "do not read") {
		t.Fatal(string(data), err)
	}
	put(prefix+"2-7:1.0/uevent", "DRIVER=gone")
	if partial, err := hardware.ReadUSB(t.Context(), sys, hardware.Names{}); err == nil || partial != nil {
		t.Fatal(partial, err)
	}
}

func TestSystem(t *testing.T) {
	sys, put := sysfs(t)
	put("class/dmi/id/sys_vendor", "Example")
	put("class/dmi/id/product_name", "Notebook")
	put("class/dmi/id/product_serial", "private")
	put("class/net/wlan0/device/uevent", "DRIVER=wifi\nPCI_SLOT_NAME=0000:03:00.0")
	put("class/net/wlan0/address", "private")
	put("class/net/lo/uevent", "")
	put("class/block/nvme0n1/device/model", "  Solid State  \n")
	put("class/block/nvme0n1/size", "1024")
	put("class/block/nvme0n1p1/partition", "1")
	put("class/block/nvme0n1p1/device/model", "ignore")
	put("class/block/loop0/size", "0")
	r, err := hardware.ReadSystem(t.Context(), sys)
	if err != nil || r.Product != "Notebook" || len(r.Disks) != 1 || r.Disks[0].Bytes != 524288 || r.Disks[0].Model != "Solid State" || len(r.Network) != 1 || r.Network[0].PCIAddress != "0000:03:00.0" {
		t.Fatal(r, err)
	}
	b, err := json.Marshal(r)
	if err != nil || strings.Contains(string(b), "private") {
		t.Fatal(string(b), err)
	}
	put("class/block/nvme0n1/size", "36028797018963968")
	if _, err := hardware.ReadSystem(t.Context(), sys); err == nil {
		t.Fatal("disk capacity overflow accepted")
	}
}

func TestBoundaries(t *testing.T) {
	sys, put := sysfs(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := hardware.ReadUSB(ctx, sys, hardware.Names{}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := hardware.ReadPCI(t.Context(), sys, hardware.Names{}); err == nil {
		t.Fatal("missing bus accepted")
	}
	put("bus/pci/devices/card/vendor", "1234")
	put("bus/pci/devices/card/device", "abcd")
	put("bus/pci/devices/card/class", strings.Repeat("a", 65537))
	if _, err := hardware.ReadPCI(t.Context(), sys, hardware.Names{}); err == nil {
		t.Fatal("oversized attribute accepted")
	}
	put("bus/pci/devices/card/class", "030000")
	if err := os.Symlink("/proc/version", filepath.Join(sys.Name(), "bus/pci/devices/card/uevent")); err != nil {
		t.Fatal(err)
	}
	if _, err := hardware.ReadPCI(t.Context(), sys, hardware.Names{}); err == nil {
		t.Fatal("external attribute accepted")
	}
}
