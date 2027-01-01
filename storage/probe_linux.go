package storage

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"syscall"
)

// ProbeDevice reads only the kernel-named node for one major:minor pair.
// Recheck sysfs and the open descriptor to reject stale or substituted
// nodes. The optional prior inventory block ties the read to a scan.
func ProbeDevice(device string, prior *Block) (ProbeResult, error) {
	sys, err := os.OpenRoot("/sys")
	if err != nil {
		return ProbeResult{}, err
	}
	defer sys.Close()
	dev, err := os.OpenRoot("/dev")
	if err != nil {
		return ProbeResult{}, err
	}
	defer dev.Close()
	return probeDevice(sys, dev, device, prior)
}

func probeDevice(sys, dev *os.Root, id string, prior *Block) (ProbeResult, error) {
	if !devNumber.MatchString(id) {
		return ProbeResult{}, errors.New("invalid device number")
	}
	dir := "dev/block/" + id + "/"
	event, err := read(sys, dir+"uevent")
	if err != nil {
		return ProbeResult{}, err
	}
	name := field(event, "DEVNAME")
	if name == "" || field(event, "MAJOR")+":"+field(event, "MINOR") != id {
		return ProbeResult{}, errors.New("inconsistent kernel device identity")
	}
	sectors, err := read(sys, dir+"size")
	if err != nil {
		return ProbeResult{}, err
	}
	n, err := strconv.ParseInt(sectors, 10, 55)
	if err != nil || n <= 0 {
		return ProbeResult{}, errors.New("invalid block device size")
	}
	if prior != nil && (prior.Name != name || prior.Device != id || prior.sequence != field(event, "DISKSEQ") || prior.Bytes != uint64(n)*512) {
		return ProbeResult{}, errors.New("device changed since inventory")
	}
	check := func(st os.FileInfo) error {
		if st.Mode()&(os.ModeDevice|os.ModeCharDevice) != os.ModeDevice {
			return errors.New("expected a block device")
		}
		// Linux kernel dev_t uses 12 major bits and 20 minor bits.
		v := uint64(st.Sys().(*syscall.Stat_t).Rdev)
		major, minor := (v>>8)&0xfff, (v&255)|((v>>12)&0xfff00)
		if fmt.Sprintf("%d:%d", major, minor) != id {
			return errors.New("block node number differs from sysfs")
		}
		return nil
	}
	st, err := dev.Lstat(name)
	if err != nil {
		return ProbeResult{}, err
	}
	if err = check(st); err != nil {
		return ProbeResult{}, err
	}
	f, err := dev.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOCTTY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return ProbeResult{}, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil {
		return ProbeResult{}, err
	}
	if err = check(opened); err != nil {
		return ProbeResult{}, err
	}
	result, err := Probe(f, n*512)
	if err != nil {
		return ProbeResult{}, err
	}
	again, err := read(sys, dir+"uevent")
	if err != nil || again != event {
		return ProbeResult{}, errors.New("block device changed while reading")
	}
	if after, err := read(sys, dir+"size"); err != nil || after != sectors {
		return ProbeResult{}, errors.New("block capacity changed while reading")
	}
	return result, nil
}
