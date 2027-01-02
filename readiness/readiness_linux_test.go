package readiness

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(t *testing.T) (*os.Root, func(string, string)) {
	t.Helper()
	dir := t.TempDir()
	root, err := OpenTarget(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	return root, func(name, data string) {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0700); err != nil {
			t.Fatal(err)
		}
	}
}
func check(t *testing.T, r Report, id, status string) {
	t.Helper()
	for _, c := range r.Checks {
		if c.ID == id && c.Status == status {
			if status != OK && c.Next == "" {
				t.Fatal(c)
			}
			return
		}
	}
	t.Fatalf("missing %s %s in %s", id, status, r.Text())
}

func TestInterruptedInstall(t *testing.T) {
	root, put := fixture(t)
	m, err := mounted(strings.NewReader("2 1 8:1 / /mnt/new\\040root rw - xfs /dev/a rw\n3 1 8:2 / /mnt/new\\040root2/boot rw - ext4 /dev/b rw\n"), "/mnt/new root")
	if err != nil || len(m) != 1 {
		t.Fatal(err, m)
	}
	inspect := func() Report { r := Report{Scope: "resume"}; r.install(root, m); return r }
	check(t, inspect(), "stage", Blocked)
	put("etc/gentoo-release", "Gentoo")
	put("var/db/pkg/sys-apps/foo-1/SLOT", "0")
	put("etc/fstab", "UUID=root / xfs defaults 0 1\nUUID=boot /boot ext4 defaults 0 2")
	put("boot/loader/entries/gentoo.conf", "linux /kernel\ninitrd /ramfs\noptions root=UUID=wrong")
	put("boot/kernel", "kernel")
	put("etc/shadow", "root:!PRIVATE:1::::::")
	put("sbin/init", "openrc")
	r := inspect()
	check(t, r, "mount", Blocked)
	check(t, r, "login", Review)
	check(t, r, "profile", Review)
	if !strings.Contains(r.Next, "/boot") || strings.Contains(r.Text(), "/kernel") {
		t.Fatal(r.Text())
	}
	m["/boot"] = []mount{{"8:2", "ext4", "/dev/b"}}
	r = inspect()
	check(t, r, "kernel", OK)
	check(t, r, "initramfs", Blocked)
	check(t, r, "root-uuid", Blocked)
	put("boot/loader/entries/gentoo.conf", "linux /kernel\ninitrd /ramfs\noptions root=UUID=root")
	put("boot/ramfs", "initramfs")
	put("etc/shadow", "root:PRIVATE:1::::::")
	r = inspect()
	check(t, r, "login", OK)
	check(t, r, "initramfs", OK)
	data, err := json.Marshal(r)
	if err != nil || strings.Contains(string(data)+r.Text(), "PRIVATE") || r.Blocked {
		t.Fatal(err, r.Text())
	}
	m["/boot"] = append(m["/boot"], mount{})
	check(t, inspect(), "mount", Blocked)
}

func TestBootVariants(t *testing.T) {
	for _, tc := range []struct{ file, text, kind, status string }{
		{"boot/extlinux/extlinux.conf", "KERNEL /vmlinuz\nAPPEND initrd=/microcode,/ramfs root=UUID=a", "initramfs", Blocked},
		{"boot/grub/grub.cfg", "linux /vmlinuz\nlinux /old", "kernel", Review},
		{"boot/grub/grub.cfg", "linux /$kernel", "kernel", Review},
		{"boot/grub/grub.cfg", "linux /../vmlinuz", "kernel", Review},
		{"boot/awaken-a/grub.cfg", "linux /awaken-a/linux root=UUID=a\ninitrd /awaken-a/initramfs", "kernel", OK},
	} {
		root, put := fixture(t)
		put(tc.file, tc.text)
		put("boot/vmlinuz", "v")
		put("boot/awaken-a/linux", "v")
		var r Report
		r.boot(root, mounts{"/boot": {{}}}, nil, "UUID=a")
		check(t, r, tc.kind, tc.status)
	}
}

func TestConfined(t *testing.T) {
	root, put := fixture(t)
	for _, p := range []string{"/", "relative", root.Name() + "/../"} {
		if f, err := OpenTarget(p); err == nil {
			f.Close()
			t.Fatal(p)
		}
	}
	put("etc/hostname", "target")
	if err := os.Symlink("/etc/resolv.conf", filepath.Join(root.Name(), "etc/resolv.conf")); err != nil {
		t.Fatal(err)
	}
	r, err := Diagnose(root, "network")
	if err != nil {
		t.Fatal(err)
	}
	check(t, r, "resolver", Review)
	if _, err := Compare(t.Context(), root, root, "../etc"); err == nil {
		t.Fatal("release traversal")
	}
}

func TestDriverEvidence(t *testing.T) {
	sys, attr := fixture(t)
	const pci = "bus/pci/devices/0000:03:00.0/"
	attr(pci+"vendor", "0x1234")
	attr(pci+"device", "0xabcd")
	attr(pci+"class", "0x020000")
	attr(pci+"uevent", "DRIVER=wifi\nMODALIAS=pci:test")
	const usb = "bus/usb/devices/2-2"
	for k, v := range map[string]string{"/idVendor": "1234", "/idProduct": "abcd", "/busnum": "2", "/devnum": "5", ":1.0/uevent": "DRIVER=cam\nMODALIAS=usb:test", "/serial": "PRIVATE"} {
		attr(usb+k, v)
	}
	root, put := fixture(t)
	const tree = "lib/modules/custom/"
	run := func(release string) Report {
		r, err := Compare(t.Context(), root, sys, release)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	check(t, run(""), "modules", Blocked)
	check(t, run("missing"), "modules", Blocked)
	put(tree+"modules.dep", "kernel/wifi.ko.zst:\n")
	put(tree+"modules.alias", "alias pci:test wifi\n")
	check(t, run(""), "modules", Review)
	put(tree+"modules.builtin.modinfo", "cam.alias=usb:test\x00")
	r := run("")
	check(t, r, "driver", Blocked)
	if len(r.Devices) != 2 || r.Devices[1].Candidates[0].State != "builtin" {
		t.Fatal(r)
	}
	put(tree+"kernel/wifi.ko.zst", "driver")
	put("lib/modules/old/modules.dep", "")
	check(t, run(""), "modules", Blocked)
	r = run("custom")
	if r.Blocked || r.Devices[0].Status != OK || strings.Contains(r.Text(), "PRIVATE") {
		t.Fatal(r.Text())
	}
}

func TestTargetServices(t *testing.T) {
	root, put := fixture(t)
	inspect := func(area string) Report {
		r, err := Diagnose(root, area)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	put("etc/resolv.conf", "nameserver 127.0.0.53")
	check(t, inspect("network"), "resolver", Review)
	put("etc/resolv.conf", "nameserver 2001:db8::1")
	put("etc/runlevels/default/net.eth0", "x")
	check(t, inspect("network"), "resolver", OK)
	check(t, inspect("network"), "network-service", OK)
	put("var/log/Xorg.0.log", "PRIVATE no screens found")
	r := inspect("graphics")
	check(t, r, "xorg-log", Review)
	if strings.Contains(r.Text(), "PRIVATE") {
		t.Fatal("log leaked")
	}
	put("usr/lib/systemd/system/systemd-logind.service", "x")
	check(t, inspect("session"), "services", OK)
}

func TestMountIdentity(t *testing.T) {
	for _, tc := range []struct{ device, fs, id, status string }{
		{"8:1", "xfs", "8:1", OK}, {"8:2", "xfs", "8:1", Blocked}, {"8:2", "xfs", "", Review}, {"0:30", "btrfs", "8:1", Review},
	} {
		var r Report
		r.checkIdentity("/", "UUID=dead-beef", mount{device: tc.device, fs: tc.fs}, func(p string) string {
			if p != "/dev/disk/by-uuid/dead-beef" {
				t.Fatal(p)
			}
			return tc.id
		})
		check(t, r, "identity", tc.status)
	}
}
func TestSessionScope(t *testing.T) {
	root, put := fixture(t)
	put("run/user/1000/marker", "x")
	t.Setenv("XDG_RUNTIME_DIR", "/run/user/1000")
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "PRIVATE")
	r, err := Diagnose(root, "session")
	if err != nil || strings.Contains(r.Text(), "runtime") {
		t.Fatal(err, r.Text())
	}
	check(t, r, "session", Review)
	r.live(root)
	check(t, r, "runtime", Review)
	if err := os.Chmod(filepath.Join(root.Name(), "run/user/1000"), 0700); err != nil {
		t.Fatal(err)
	}
	r.live(root)
	check(t, r, "runtime", OK)
	check(t, r, "bus", OK)
	if strings.Contains(r.Text(), "PRIVATE") {
		t.Fatal("bus address disclosed")
	}
}

func TestEmptyESP(t *testing.T) {
	root, put := fixture(t)
	put("boot/efi/EFI/BOOT/BOOTX64.EFI", "")
	put("boot/EFI/BOOT/BOOTX64.EFI", "wrong volume")
	put("boot/efi/EFI/BOOT/BOOTX64.EFI.saved", "backup")
	scan := func() Report {
		var r Report
		r.boot(root, mounts{"/boot/efi": {{fs: "vfat"}}}, nil, "")
		return r
	}
	broken := scan()
	check(t, broken, "efi", Review)
	for _, c := range broken.Checks {
		if c.ID == "efi" && c.Status == OK {
			t.Fatal(c)
		}
	}
	put("boot/efi/EFI/BOOT/BOOTX64.EFI", "nonempty")
	repaired := scan()
	check(t, repaired, "efi", OK)
	for _, c := range repaired.Checks {
		if c.ID == "efi" && c.Status == Review {
			t.Fatal(c)
		}
	}
}

func TestBoundFirmware(t *testing.T) {
	sys, attr := fixture(t)
	const pci = "bus/pci/devices/0000:03:00.0/"
	attr(pci+"vendor", "0x1234")
	attr(pci+"device", "0xabcd")
	attr(pci+"class", "0x020000")
	attr(pci+"uevent", "DRIVER=wifi\nMODALIAS=pci:test")
	root, put := fixture(t)
	const tree = "lib/modules/custom/"
	put(tree+"modules.builtin.modinfo", "net-card.firmware=vendor/wifi.bin\x00net_card.alias=pci:test\x00net_card.firmware=vendor/wifi.bin\x00other.firmware=hidden.bin\x00net_card.firmware=../escape\x00")
	scan := func() Report {
		r, err := Compare(t.Context(), root, sys, "custom")
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	r := scan()
	check(t, r, "driver-firmware", Review)
	if r.Blocked || strings.Contains(r.Text(), "hidden.bin") || strings.Contains(r.Text(), "../escape") || strings.Count(r.Text(), "vendor/wifi.bin") != 1 {
		t.Fatal(r.Text())
	}
	put("lib/firmware/vendor/wifi.bin", "")
	check(t, scan(), "driver-firmware", Review)
	put("lib/firmware/custom/vendor/wifi.bin.zst", "nonempty")
	check(t, scan(), "driver-firmware", OK)
}
