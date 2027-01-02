package readiness

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"strings"
)

type config struct{ name, base string }

func (r *Report) boot(root *os.Root, m mounts, missing map[string]bool, want string) {
	var configs []config
	add := func(name, base string) {
		if file(root, name) {
			configs = append(configs, config{name, base})
		}
	}
	if !missing["/boot"] {
		base := ""
		if len(m["/boot"]) == 1 {
			base = "boot"
		}
		for _, name := range []string{"boot/grub/grub.cfg", "boot/grub2/grub.cfg", "boot/extlinux/extlinux.conf", "boot/extlinux.conf", "boot/syslinux/syslinux.cfg"} {
			add(name, base)
		}
		ns, _ := names(root, "boot")
		for _, n := range ns {
			if strings.HasPrefix(n, "awaken-") {
				add("boot/"+n+"/grub.cfg", "boot")
			}
		}
	}
	for _, base := range []string{"boot", "efi", "boot/efi"} {
		if missing["/"+base] || strings.HasPrefix(base, "boot/") && missing["/boot"] {
			continue
		}
		ns, _ := names(root, base+"/loader/entries")
		for _, n := range ns {
			if strings.HasSuffix(n, ".conf") {
				add(base+"/loader/entries/"+n, base)
			}
		}
		// An EFI file on a different volume cannot satisfy this mount.
		volume := m["/"+base]
		esp := len(volume) == 1 && (base != "boot" || volume[0].fs == "vfat")
		if !esp && (len(m["/boot/efi"]) > 0 || len(m["/efi"]) > 0 || missing["/boot/efi"] || missing["/efi"]) {
			continue
		}
		found := false
		dirs, _ := names(root, base+"/EFI")
		for _, dir := range dirs {
			files, _ := names(root, base+"/EFI/"+dir)
			for _, n := range files {
				p := base + "/EFI/" + dir + "/" + n
				if strings.HasSuffix(strings.ToLower(n), ".efi") && file(root, p) {
					found = true
					r.add("efi", OK, fmt.Sprintf("Found EFI file %q. Selection unverified.", "/"+p), "")
					break
				}
			}
		}
		if esp && !found {
			r.add("efi", Review, "No nonempty .efi file found in the subdirectories of /"+base+"/EFI.", "Confirm the intended EFI partition and restore its bootloader or unified kernel image before rebooting.")
		}
	}
	if len(configs) == 0 {
		r.add("loader", Review, "No recognized text boot entry found.", "Check GRUB, Extlinux, loader entries, or a directly booted EFI image on the intended volume.")
		return
	}
	if len(configs) > 128 {
		r.add("loader", Review, "Too many boot configurations to inspect.", "Check the active entry manually.")
		return
	}
	for _, c := range configs {
		text, err := read(root, c.name)
		if err != nil {
			r.add("loader", Review, fmt.Sprintf("Cannot read %q.", c.name), "Inspect the loader configuration manually.")
			continue
		}
		r.references(root, c, text, want, len(configs) == 1)
	}
}

func (r *Report) references(root *os.Root, c config, text, want string, single bool) {
	var entries int
	type ref struct{ kind, filename string }
	var refs []ref
	var roots []string
	for _, line := range strings.Split(text, "\n") {
		line, _, _ = strings.Cut(line, "#")
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		switch strings.ToLower(f[0]) {
		case "linux", "linuxefi", "linux16", "kernel", "efi":
			entries++
			refs = append(refs, ref{"kernel", f[1]})
		case "initrd", "initrdefi", "initrd16":
			for _, s := range f[1:] {
				for _, n := range strings.Split(s, ",") {
					refs = append(refs, ref{"initramfs", n})
				}
			}
		case "options", "append":
		default:
			continue
		}
		for _, s := range f[1:] {
			if v, ok := strings.CutPrefix(s, "root="); ok {
				roots = append(roots, v)
			}
			if v, ok := strings.CutPrefix(s, "initrd="); ok {
				for _, n := range strings.Split(v, ",") {
					refs = append(refs, ref{"initramfs", n})
				}
			}
		}
		if len(refs) > 512 || len(roots) > 512 {
			r.add("loader", Review, "Boot configuration exceeds the inspection limit.", "Review the selected entry manually.")
			return
		}
	}
	label := "/" + c.name
	// A stale fallback cannot establish that the active entry is broken.
	if entries != 1 || !single {
		r.add("loader", Review, fmt.Sprintf("Found %d image entries in %q.", entries, label), "Determine the selected boot entry before acting on alternative references.")
	}
	severity := Review
	if single && entries == 1 {
		severity = Blocked
	}
	for _, v := range refs {
		name := strings.Trim(v.filename, "'\"")
		rel := strings.TrimPrefix(name, "/")
		if rel == "." || !fs.ValidPath(rel) || strings.ContainsAny(name, "$(){};\\\"'\x60") {
			r.add(v.kind, Review, fmt.Sprintf("Nonliteral or ambiguous path in %q.", label), "Resolve the entry manually on the boot volume.")
			continue
		}
		base := c.base
		if !strings.HasPrefix(name, "/") {
			base = path.Dir(c.name)
		}
		p := path.Join(base, rel)
		detail := fmt.Sprintf("%q references %q.", label, "/"+p)
		if file(root, p) {
			r.add(v.kind, OK, detail, "")
		} else {
			status := severity
			if !strings.HasPrefix(name, "/") || strings.Contains(text, "set root=") {
				status = Review
			}
			r.add(v.kind, status, detail+" Cannot confirm a nonempty file.", "Verify the loader's filesystem and path. Restore the matching image or correct the entry.")
		}
	}
	if entries > 0 && len(refs) == entries {
		r.add("initramfs", Review, "No separate initramfs reference detected.", "Confirm early storage support is built in or supplied by an embedded image.")
	}
	for _, v := range roots {
		if strings.HasPrefix(v, "UUID=") && strings.HasPrefix(want, "UUID=") && !strings.ContainsAny(v+want, "{}$\\\"'") && !strings.EqualFold(v, want) {
			status := severity
			if len(roots) > 1 {
				status = Review
			}
			r.add("root-uuid", status, fmt.Sprintf("Root UUID in %q differs from /etc/fstab.", label), "Identify the intended root filesystem, then correct the stale UUID and recheck the generated entry.")
		}
	}
}
