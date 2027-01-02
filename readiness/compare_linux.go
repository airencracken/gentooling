package readiness

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/airencracken/gentooling/hardware"
	"github.com/airencracken/gentooling/modalias"
)

type Comparison struct {
	Bus        string            `json:"bus"`
	Address    string            `json:"address"`
	LiveDriver string            `json:"live_driver"`
	Candidates []modalias.Driver `json:"candidates"`
	Status     string            `json:"status"`
}

// Compare checks bound PCI functions and USB interfaces from the supplied sysfs.
// It never infers a target release from the running kernel or version ordering.
func Compare(ctx context.Context, root, sys *os.Root, release string) (Report, error) {
	r := Report{Schema: "gentooling.readiness/v1", Scope: "drivers", Target: root.Name()}
	err := r.compare(ctx, root, sys, release)
	return r, err
}

func (r *Report) compare(ctx context.Context, root, sys *os.Root, release string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if sys == nil {
		return errors.New("live sysfs root is required")
	}
	if release == "" {
		ns, err := names(root, "lib/modules")
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		var dirs []string
		for _, n := range ns {
			if directory(root, "lib/modules/"+n) {
				dirs = append(dirs, n)
			}
		}
		if len(dirs) != 1 {
			r.add("modules", Blocked, fmt.Sprintf("Found %d kernel module trees.", len(dirs)), "Check /lib/modules and select the intended kernel with --module-release RELEASE.")
			return nil
		}
		release = dirs[0]
	}
	if release == "." || release == ".." || strings.ContainsAny(release, "/\x00\r\n") {
		return errors.New("invalid module release")
	}
	r.ModuleRelease = release
	tree, err := root.OpenRoot("lib/modules/" + release)
	if errors.Is(err, os.ErrNotExist) {
		r.add("modules", Blocked, fmt.Sprintf("Kernel module tree %q is missing.", release), "Check the installed release and any separate /usr mount before retrying.")
		return nil
	}
	if err != nil {
		return fmt.Errorf("target module tree: %w", err)
	}
	defer tree.Close()
	idx, err := modalias.LoadRoot(ctx, tree)
	if err != nil {
		return fmt.Errorf("target module index: %w", err)
	}
	if len(idx.Missing) > 0 {
		r.add("modules", Review, fmt.Sprintf("Kernel %q lacks %s.", release, strings.Join(idx.Missing, ", ")), "Verify the selected release and its depmod indexes before ruling out built-in support.")
	} else {
		r.add("modules", OK, fmt.Sprintf("Read target indexes for %q.", release), "")
	}
	checked := map[string]bool{}
	check := func(bus, addr, driver, alias string) {
		if driver == "" {
			return
		}
		candidates := idx.Match(alias)
		var present, unknown bool
		var options []string
		for _, m := range candidates {
			options = append(options, fmt.Sprintf("%q (%s)", m.Name, m.State))
			present = present || m.State == "builtin" || m.State == "present"
			unknown = unknown || m.State == "unknown"
		}
		status, next := OK, ""
		desc := strings.Join(options, ", ")
		if !present {
			status = Review
			next = "Compare the exact kernel configuration, built-ins, and target driver files."
			if len(candidates) == 0 {
				desc = "no recorded match"
			} else if !unknown && len(idx.Missing) == 0 {
				status = Blocked
				next = "Restore the missing target module files or check for an alternative driver."
			}
		}
		r.Devices = append(r.Devices, Comparison{bus, addr, driver, candidates, status})
		r.add("driver", status, fmt.Sprintf("%s %q runs %q here. Target: %s.", bus, addr, driver, desc), next)
		for _, m := range candidates {
			if m.State == "builtin" && !checked[m.Name] {
				checked[m.Name] = true
				for _, fw := range idx.BuiltinFirmware(m.Name) {
					r.checkFirmware(root, m.Name, fw)
				}
			}
		}
	}
	pci, err := hardware.ReadPCI(ctx, sys, hardware.Names{})
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, p := range pci {
		if err := ctx.Err(); err != nil {
			return err
		}
		check("PCI", p.Address, p.Driver, p.Modalias)
	}
	usb, err := hardware.ReadUSB(ctx, sys, hardware.Names{})
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, u := range usb {
		for _, i := range u.Interfaces {
			if err := ctx.Err(); err != nil {
				return err
			}
			check("USB", i.Address, i.Driver, i.Modalias)
		}
	}
	if len(r.Devices) == 0 {
		r.add("inventory", Review, "No bound PCI functions or USB interfaces found.", "Run on the intended machine with sysfs mounted.")
	}
	r.add("probe", Review, "A matching driver is only a candidate.", "Verify device firmware, early modules, and a real boot with fallback media.")
	return nil
}

func (r *Report) checkFirmware(root *os.Root, driver, name string) {
	for _, dir := range []string{"updates/" + r.ModuleRelease + "/", "updates/", r.ModuleRelease + "/", ""} {
		for _, suffix := range []string{"", ".xz", ".zst"} {
			p := "lib/firmware/" + dir + name + suffix
			if file(root, p) {
				r.add("driver-firmware", OK, fmt.Sprintf("Found %q for built-in %q. Loading untested.", "/"+p, driver), "")
				return
			}
		}
	}
	r.add("driver-firmware", Review, fmt.Sprintf("Built-in %q declares %q. No matching file found under /lib/firmware.", driver, name),
		"Confirm the firmware requested by this device. Check for embedded firmware or install the matching files and update the initramfs if needed for early boot.")
}
