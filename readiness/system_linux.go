package readiness

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// Diagnose reads only the selected root. It can inspect a running system or
// a mounted installation without mistaking the live environment for the target.
func Diagnose(root *os.Root, area string) (Report, error) {
	r := Report{Schema: "gentooling.readiness/v1", Target: root.Name(), Scope: area}
	switch area {
	case "network":
		r.network(root)
	case "graphics":
		r.graphics(root)
	case "session":
		r.session(root)
	default:
		return r, errors.New("expected network, graphics, or session")
	}
	if root.Name() == "/" {
		r.live(root)
	}
	return r, nil
}

func (r *Report) network(root *os.Root) {
	data, err := read(root, "etc/resolv.conf")
	remote, local := false, false
	for _, line := range strings.Split(data, "\n") {
		f := strings.Fields(line)
		if len(f) < 2 || f[0] != "nameserver" {
			continue
		}
		a := net.ParseIP(strings.SplitN(f[1], "%", 2)[0])
		if a == nil || a.IsUnspecified() {
			continue
		}
		if a.IsLoopback() {
			local = true
		} else {
			remote = true
		}
	}
	switch {
	case err != nil:
		r.add("resolver", Review, "Cannot read the target's /etc/resolv.conf.", "Check for a missing file or a resolver symlink into /run. Verify DNS separately inside the chroot.")
	case remote:
		r.add("resolver", OK, "Found a non-loopback nameserver. Reachability untested.", "")
	case local:
		r.add("resolver", Review, "Only loopback nameservers are configured.", "Check whether the local resolver runs in this environment, especially in a chroot.")
	default:
		r.add("resolver", Review, "No usable nameserver address found.", "Review how the target obtains DNS before fetching packages.")
	}
	var enabled []string
	for _, p := range []string{"etc/runlevels/default", "etc/runlevels/boot", "etc/systemd/system/multi-user.target.wants", "etc/systemd/system/network-online.target.wants"} {
		entries, _ := names(root, p)
		for _, entry := range entries {
			n := strings.TrimSuffix(entry, ".service")
			switch {
			case n == "dhcpcd", n == "NetworkManager", n == "systemd-networkd", n == "connman", strings.HasPrefix(n, "net.") && n != "net.lo":
				enabled = append(enabled, fmt.Sprintf("%q", n))
			}
		}
	}
	if len(enabled) == 0 {
		r.add("network-service", Review, "No common startup entry for networking found.", "For network access, check OpenRC runlevels or systemd units, interface names, and DHCP or static settings.")
	} else {
		r.add("network-service", OK, "Network startup entries: "+strings.Join(enabled, ", ")+".", "")
	}
	if !directory(root, "lib/firmware") {
		r.add("firmware", Review, "No /lib/firmware directory found.", "Check the adapter's firmware requirements against the target kernel.")
	}
}

func (r *Report) graphics(root *os.Root) {
	var stacks []string
	for _, name := range []string{"usr/bin/Xorg", "usr/bin/X", "usr/bin/sway", "usr/bin/kwin_wayland", "usr/bin/gnome-shell", "usr/bin/Hyprland", "usr/bin/niri", "usr/bin/weston"} {
		if file(root, name) {
			stacks = append(stacks, name)
		}
	}
	if len(stacks) == 0 {
		r.add("display", Review, "No common X server or Wayland compositor found.", "Confirm the intended desktop or compositor. A console-only system can omit this.")
	} else {
		r.add("display", OK, "Found "+strings.Join(stacks, ", ")+".", "")
	}
	if !directory(root, "lib/firmware") {
		r.add("firmware", Review, "No /lib/firmware directory found.", "Check whether the GPU needs firmware in the kernel or initramfs.")
	}
	if data, err := read(root, "var/log/Xorg.0.log"); err == nil {
		for _, pattern := range []string{"no screens found", "Cannot open /dev/tty", "Failed to load module", "Permission denied"} {
			if strings.Contains(data, pattern) {
				r.add("xorg-log", Review, "Xorg.0.log mentions "+pattern+".", "Check the log date, GPU binding, VIDEO_CARDS, and device access for the affected user.")
			}
		}
	}
	r.add("gpu", Review, "Static files cannot establish display output.", "Compare the running GPU driver with the selected kernel, then check the session with arise doctor session.")
}

func (r *Report) session(root *os.Root) {
	var services []string
	for _, name := range []string{"etc/init.d/elogind", "etc/init.d/seatd", "etc/init.d/dbus", "usr/lib/systemd/system/systemd-logind.service", "usr/lib/systemd/system/seatd.service", "usr/lib/systemd/system/dbus.service"} {
		if file(root, name) {
			services = append(services, "/"+name)
		}
	}
	if len(services) != 0 {
		r.add("services", OK, "Installed service files: "+strings.Join(services, ", ")+".", "")
	}
	if root.Name() == "/" {
		return
	}
	r.add("session", Review, "A mounted filesystem cannot establish an active login session.", "From the affected login check XDG_RUNTIME_DIR, the session bus, and access to input and DRM devices. Use the seat provider appropriate to your session.")
}

// Never interpret the rescue shell's environment or bind-mounted device
// nodes as evidence of an active session on a separate installation.
func (r *Report) live(root *os.Root) {
	switch r.Scope {
	case "network":
		ns, err := names(root, "sys/class/net")
		if err != nil {
			r.add("interfaces", Review, "Cannot inspect network interfaces.", "Check that sysfs is mounted.")
			return
		}
		seen := false
		for _, n := range ns {
			if n == "lo" {
				continue
			}
			seen = true
			state, err := read(root, "sys/class/net/"+n+"/operstate")
			if err != nil {
				state = "unknown"
			}
			status, next := OK, ""
			if strings.TrimSpace(state) == "down" {
				status, next = Review, "Check the link or wireless association, then the interface configuration."
			}
			r.add("interface", status, fmt.Sprintf("%q reports %q.", n, strings.TrimSpace(state)), next)
		}
		if !seen {
			r.add("interfaces", Review, "No interface besides loopback visible.", "Check the network namespace, kernel driver, and adapter firmware.")
		}
	case "graphics":
		ns, _ := names(root, "dev/dri")
		for _, name := range ns {
			st, err := root.Stat("dev/dri/" + name)
			if err == nil && strings.HasPrefix(name, "card") && st.Mode()&os.ModeCharDevice != 0 {
				r.add("drm", OK, "Found a DRM card device. Access untested.", "")
				return
			}
		}
		r.add("drm", Review, "No DRM card device visible.", "Check the GPU driver, kernel DRM settings, and /dev mount.")
	case "session":
		dir := os.Getenv("XDG_RUNTIME_DIR")
		if !filepath.IsAbs(dir) || dir != filepath.Clean(dir) || dir == "/" {
			r.add("runtime", Review, "XDG_RUNTIME_DIR is missing or invalid for this shell.", "Run this check from the affected user's login. Check PAM or your session startup scripts.")
			return
		}
		rel := strings.TrimPrefix(dir, "/")
		st, err := root.Stat(rel)
		if err != nil || !st.IsDir() || st.Mode().Perm() != 0700 || int(st.Sys().(*syscall.Stat_t).Uid) != os.Getuid() {
			r.add("runtime", Review, "Cannot confirm a private runtime directory owned by this user.", "Verify the login manager or session setup creates XDG_RUNTIME_DIR with mode 0700 for the affected user.")
			return
		}
		r.add("runtime", OK, "XDG_RUNTIME_DIR is owned by this user with mode 0700.", "")
		bus, err := root.Stat(rel + "/bus")
		if err == nil && bus.Mode()&os.ModeSocket != 0 {
			r.add("bus", OK, "Found a user bus socket. Connectivity untested.", "")
		} else if os.Getenv("DBUS_SESSION_BUS_ADDRESS") != "" {
			r.add("bus", OK, "This shell has a session bus address. Connectivity untested.", "")
		} else {
			r.add("bus", Review, "No standard bus socket or session bus address found.", "Check how your desktop starts the per-user D-Bus session.")
		}
	}
}
