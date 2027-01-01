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
	var result ProbeResult
	err := liveDevice(device, prior, func(f *os.File, size int64, sys *os.Root, dir string) error {
		var err error
		result, err = Probe(f, size)
		return err
	})
	if err != nil {
		return ProbeResult{}, err
	}
	return result, nil
}

// ReadDeviceTable reads the table on a whole disk from a live inventory.
// The kernel reports capacity in 512-byte units regardless of sector size.
func ReadDeviceTable(disk Block) (PartitionTable, error) {
	if disk.Kind != "disk" {
		return PartitionTable{}, errors.New("expected a whole disk")
	}
	var table PartitionTable
	err := liveDevice(disk.Device, &disk, func(f *os.File, size int64, sys *os.Root, dir string) error {
		v, err := read(sys, dir+"queue/logical_block_size")
		if err != nil {
			return err
		}
		sector, err := strconv.ParseInt(v, 10, 32)
		if err != nil {
			return err
		}
		table, err = ReadPartitionTable(f, size, sector)
		return err
	})
	if err != nil {
		return PartitionTable{}, err
	}
	return table, nil
}

type deviceReader func(*os.File, int64, *os.Root, string) error

func liveDevice(device string, prior *Block, inspect deviceReader) error {
	sys, err := os.OpenRoot("/sys")
	if err != nil {
		return err
	}
	defer sys.Close()
	dev, err := os.OpenRoot("/dev")
	if err != nil {
		return err
	}
	defer dev.Close()
	return inspectDevice(sys, dev, device, prior, inspect)
}

func inspectDevice(sys, dev *os.Root, id string, prior *Block, inspect deviceReader) error {
	if !devNumber.MatchString(id) {
		return errors.New("invalid device number")
	}
	dir := "dev/block/" + id + "/"
	event, err := read(sys, dir+"uevent")
	if err != nil {
		return err
	}
	name := field(event, "DEVNAME")
	if name == "" || field(event, "MAJOR")+":"+field(event, "MINOR") != id {
		return errors.New("inconsistent kernel device identity")
	}
	sectors, err := read(sys, dir+"size")
	if err != nil {
		return err
	}
	n, err := strconv.ParseInt(sectors, 10, 55)
	if err != nil || n <= 0 {
		return errors.New("invalid block device size")
	}
	if prior != nil && (prior.Name != name || prior.Device != id || prior.sequence != field(event, "DISKSEQ") || prior.Bytes != uint64(n)*512) {
		return errors.New("device changed since inventory")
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
		return err
	}
	if err = check(st); err != nil {
		return err
	}
	f, err := dev.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOCTTY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil {
		return err
	}
	if err = check(opened); err != nil {
		return err
	}
	if err := inspect(f, n*512, sys, dir); err != nil {
		return err
	}
	again, err := read(sys, dir+"uevent")
	if err != nil || again != event {
		return errors.New("block device changed while reading")
	}
	if after, err := read(sys, dir+"size"); err != nil || after != sectors {
		return errors.New("block capacity changed while reading")
	}
	return nil
}
