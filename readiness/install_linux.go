package readiness

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

type mount struct{ device, fs, source string }
type mounts map[string][]mount

var decode = strings.NewReplacer("\\040", " ", "\\011", "\t", "\\012", "\n", "\\134", "\\")

func mounted(in io.Reader, target string) (mounts, error) {
	m := mounts{}
	sc := bufio.NewScanner(in)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		fields := strings.Split(sc.Text(), " ")
		sep := slices.Index(fields, "-")
		if sep < 6 || sep+3 >= len(fields) {
			return nil, errors.New("invalid mountinfo record")
		}
		name := decode.Replace(fields[4])
		if name == target {
			name = "/"
		} else if strings.HasPrefix(name, target+"/") {
			name = strings.TrimPrefix(name, target)
		} else {
			continue
		}
		m[name] = append(m[name], mount{fields[2], fields[sep+1], decode.Replace(fields[sep+2])})
	}
	return m, sc.Err()
}

// Inspect reviews an OpenTarget installation. Pass nil for sys to skip live hardware.
func Inspect(ctx context.Context, root, sys *os.Root, release, mode string) (Report, error) {
	r := Report{Schema: "gentooling.readiness/v1", Target: root.Name(), Scope: mode}
	if mode != "resume" && mode != "doctor" || sys == nil && release != "" {
		return r, errors.New("invalid inspection options")
	}
	f, err := os.Open("/proc/self/mountinfo")
	if err != nil {
		return r, err
	}
	defer f.Close()
	m, err := mounted(f, root.Name())
	if err != nil {
		return r, err
	}
	r.install(root, m)
	if err := ctx.Err(); err != nil {
		return r, err
	}
	if sys != nil {
		err = r.compare(ctx, root, sys, release)
	}
	return r, err
}

func (r *Report) install(root *os.Root, m mounts) {
	if len(m["/"]) != 1 {
		r.add("mount", Blocked, "Target is not a single mountpoint. Files below may belong to the live environment.", "Confirm the destination device and mount it exactly once before continuing.")
	} else {
		r.add("mount", OK, fmt.Sprintf("Target root is mounted (%s, %s).", m["/"][0].fs, m["/"][0].device), "")
	}
	if file(root, "etc/gentoo-release") && directory(root, "var/db/pkg") {
		r.add("stage", OK, "Found the Gentoo release file and package database directory.", "")
	} else {
		r.add("stage", Blocked, "Gentoo release file or package database directory missing.", "Confirm the target and any separate /var mount. Check stage extraction before overwriting anything.")
	}
	if r.Scope == "resume" {
		for _, p := range []string{"/dev", "/proc", "/sys", "/run"} {
			if len(m[p]) != 1 {
				r.add("chroot", Review, p+" has no single dedicated mount.", "Check the chroot mounts before running target commands.")
			}
		}
		if !file(root, "var/db/repos/gentoo/profiles/repo_name") {
			r.add("repository", Review, "No Gentoo repository marker at the default location.", "Check repos.conf, any separate mounts, and repository sync status.")
		}
		if !directory(root, "etc/portage/make.profile") {
			r.add("profile", Review, "Cannot resolve /etc/portage/make.profile inside the target.", "Check the profile link from inside the chroot, especially for an absolute symlink.")
		} else {
			r.add("profile", OK, "The profile directory resolves within the target.", "")
		}
	}
	missing, want := r.volumes(root, m)
	r.startup(root, m, missing, want)
}

func (r *Report) volumes(root *os.Root, m mounts) (map[string]bool, string) {
	expected := map[string]string{}
	data, err := read(root, "etc/fstab")
	if err != nil {
		r.add("fstab", Review, "Cannot read /etc/fstab.", "Verify the root, boot, and EFI mount policy before trusting boot files.")
	}
	for _, line := range strings.Split(data, "\n") {
		text, _, _ := strings.Cut(line, "#")
		f := strings.Fields(text)
		if len(f) == 0 {
			continue
		}
		if len(f) < 4 {
			r.add("fstab", Review, "Incomplete fstab line.", "Review the target's fstab syntax.")
			continue
		}
		name := filepath.Clean(decode.Replace(f[1]))
		switch name {
		case "/", "/usr", "/boot", "/efi", "/boot/efi":
		default:
			continue
		}
		if _, exists := expected[name]; exists {
			r.add("fstab", Blocked, "Duplicate fstab entry for "+name+".", "Resolve conflicting mount definitions before continuing.")
		}
		expected[name] = strings.Trim(f[0], "\"")
		if len(m[name]) == 1 {
			a := m[name][0]
			r.checkIdentity(name, expected[name], a, blockID)
			if f[2] != "auto" && f[2] != "none" && a.fs != f[2] {
				r.add("filesystem", Review, fmt.Sprintf("%s is %q, fstab specifies %q.", name, a.fs, f[2]), "Check filesystem aliases and the selected device.")
			}
			if strings.HasPrefix(f[0], "/dev/") && strings.HasPrefix(a.source, "/dev/") && a.source != f[0] {
				r.add("source", Review, name+" uses a different device name from fstab.", "Resolve both device aliases and verify that they identify the same filesystem.")
			}
		}
	}
	if expected["/"] == "" && err == nil {
		r.add("root", Review, "No root entry in fstab.", "Confirm the kernel or initramfs supplies the intended root.")
	}
	missing := map[string]bool{}
	for _, p := range []string{"/usr", "/boot", "/boot/efi", "/efi"} {
		if len(m[p]) > 1 || expected[p] != "" && len(m[p]) == 0 {
			missing[p] = true
			r.add("mount", Blocked, p+" does not have the expected single mount. Files underneath may be misleading.", "Check the intended device and mount "+p+" inside the target before writing there.")
		} else if len(m[p]) == 1 {
			r.add("mount", OK, fmt.Sprintf("%s is mounted (%s, %s).", p, m[p][0].fs, m[p][0].device), "")
		}
	}
	return missing, expected["/"]
}

func (r *Report) startup(root *os.Root, m mounts, missing map[string]bool, want string) {
	if !missing["/usr"] {
		init, err := root.Stat("sbin/init")
		if err != nil || !init.Mode().IsRegular() || init.Size() == 0 || init.Mode().Perm()&0111 == 0 {
			status := Review
			if _, e := root.Lstat("sbin/init"); errors.Is(e, os.ErrNotExist) {
				status = Blocked
			}
			r.add("init", status, "Cannot confirm executable /sbin/init.", "Verify the init package, absolute symlinks inside the chroot, and any init= override.")
		} else {
			r.add("init", OK, "Found executable /sbin/init.", "")
		}
	}
	r.boot(root, m, missing, want)
	shadow, _ := read(root, "etc/shadow")
	password := false
	for _, line := range strings.Split(shadow, "\n") {
		if rest, ok := strings.CutPrefix(line, "root:"); ok {
			val, _, valid := strings.Cut(rest, ":")
			password = valid && val != "" && !strings.ContainsAny(val[:1], "!*")
			break
		}
	}
	if !password {
		r.add("login", Review, "Cannot confirm a usable root password entry.", "Verify an administrative login, including keys or a privileged local user, before leaving rescue media.")
	} else {
		r.add("login", OK, "Root password field is populated and has no lock marker. Login untested.", "")
	}
	r.network(root)
	r.add("handoff", Review, "Filesystem checks cannot prove bootability.", "Confirm device UUIDs, firmware boot order, the chosen entry, and any storage unlock steps. Keep fallback media ready.")
}

// Only consult links supplied by the live environment. Never open a block
// device or treat the target's /dev as evidence of the mounted filesystem.
func blockID(p string) string {
	st, err := os.Stat(p)
	if err != nil || st.Mode()&(os.ModeDevice|os.ModeCharDevice) != os.ModeDevice {
		return ""
	}
	v := uint64(st.Sys().(*syscall.Stat_t).Rdev)
	return fmt.Sprintf("%d:%d", (v>>8)&0xfff, (v&255)|((v>>12)&0xfff00))
}
func (r *Report) checkIdentity(name, source string, a mount, lookup func(string) string) {
	kind, key, ok := strings.Cut(source, "=")
	if !ok || kind != "UUID" && kind != "PARTUUID" {
		return
	}
	key = strings.Trim(key, "\"")
	if key == "" || strings.Trim(key, "0123456789abcdefABCDEF-") != "" || len(key) > 128 {
		r.add("identity", Review, "Cannot interpret the device identifier for "+name+".", "Inspect the UUID syntax in fstab.")
		return
	}
	id := lookup("/dev/disk/by-" + strings.ToLower(kind) + "/" + key)
	switch {
	case id == "" || strings.HasPrefix(a.device, "0:") || a.fs == "btrfs":
		r.add("identity", Review, "Cannot confirm the mounted device against the "+kind+" for "+name+".", "Compare the filesystem and partition identifiers with fstab. Check subvolumes separately.")
	case id != a.device:
		r.add("identity", Blocked, fmt.Sprintf("%s mounts %s but the fstab %s resolves to %s.", name, a.device, kind, id), "Identify the correct filesystem before editing fstab or installing boot files.")
	default:
		r.add("identity", OK, "Mounted device agrees with the live "+kind+" link for "+name+".", "")
	}
}
