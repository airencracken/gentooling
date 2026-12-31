package hardware

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"
)

// System is a deliberately small DMI and device inventory. No serial numbers,
// UUIDs, network addresses, or storage contents are requested.
type System struct {
	Vendor          string     `json:"vendor,omitempty"`
	Product         string     `json:"product,omitempty"`
	Version         string     `json:"version,omitempty"`
	BoardVendor     string     `json:"board_vendor,omitempty"`
	Board           string     `json:"board,omitempty"`
	FirmwareVendor  string     `json:"firmware_vendor,omitempty"`
	FirmwareVersion string     `json:"firmware_version,omitempty"`
	Network         []Endpoint `json:"network"`
	Disks           []Disk     `json:"disks"`
}

// Endpoint identifies a device-backed Linux interface. A PCI address links
// to Device.Address when its immediate parent is a PCI function.
type Endpoint struct {
	Name       string `json:"name"`
	Driver     string `json:"driver,omitempty"`
	PCIAddress string `json:"pci_address,omitempty"`
	Modalias   string `json:"modalias,omitempty"`
}

type Disk struct {
	Endpoint
	Model string `json:"model,omitempty"`
	Bytes uint64 `json:"bytes"`
}

// ReadSystem reads DMI when present, network interfaces with device parents,
// and whole device-backed block devices. The network and block classes must
// both be present. No fallback to the caller's running machine is performed.
func ReadSystem(ctx context.Context, sys *os.Root) (System, error) {
	if err := ctx.Err(); err != nil {
		return System{}, err
	}
	a, err := attributes(sys, "class/dmi/id", "sys_vendor", "product_name", "product_version", "board_vendor", "board_name", "bios_vendor", "bios_version")
	if err != nil {
		return System{}, err
	}
	result := System{
		Vendor: a["sys_vendor"], Product: a["product_name"], Version: a["product_version"],
		BoardVendor: a["board_vendor"], Board: a["board_name"],
		FirmwareVendor: a["bios_vendor"], FirmwareVersion: a["bios_version"],
		Network: []Endpoint{}, Disks: []Disk{},
	}
	for _, class := range []string{"net", "block"} {
		base := "class/" + class
		es, err := entries(sys, base)
		if err != nil {
			return System{}, err
		}
		for _, e := range es {
			if err := ctx.Err(); err != nil {
				return System{}, err
			}
			path := base + "/" + e.Name()
			if _, err := sys.Stat(path + "/device"); errors.Is(err, fs.ErrNotExist) {
				continue
			} else if err != nil {
				return System{}, err
			}
			ev, err := attribute(sys, path+"/device/uevent")
			if err != nil {
				return System{}, err
			}
			parent := Endpoint{Name: e.Name(), Driver: event(ev, "DRIVER"), PCIAddress: event(ev, "PCI_SLOT_NAME"), Modalias: event(ev, "MODALIAS")}
			if class == "net" {
				result.Network = append(result.Network, parent)
				continue
			}
			if _, err := sys.Stat(path + "/partition"); err == nil {
				continue
			} else if !errors.Is(err, fs.ErrNotExist) {
				return System{}, err
			}
			info, err := attributes(sys, path, "device/model", "size")
			if err != nil {
				return System{}, err
			}
			// Linux exposes this attribute in 512-byte sectors regardless
			// of the logical block size.
			n, err := strconv.ParseUint(info["size"], 10, 55)
			if err != nil {
				return System{}, fmt.Errorf("invalid block size at %s: %w", path, err)
			}
			result.Disks = append(result.Disks, Disk{Endpoint: parent, Model: info["device/model"], Bytes: n * 512})
		}
	}
	return result, nil
}
