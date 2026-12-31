package hardware

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"
	"syscall"
)

// Device contains the stable numeric identity and the current sysfs bus address.
// USB function drivers are recorded separately for composite devices.
type Device struct {
	Address   string `json:"address"`
	VendorID  string `json:"vendor_id"`
	ProductID string `json:"product_id"`
	Vendor    string `json:"vendor,omitempty"`
	Product   string `json:"product,omitempty"`
	Class     string `json:"class,omitempty"`
	Driver    string `json:"driver,omitempty"`
	Modalias  string `json:"modalias,omitempty"`
}

type USBDevice struct {
	Device
	Bus        int         `json:"bus"`
	Number     int         `json:"number"`
	Interfaces []Interface `json:"interfaces"`
}

type Interface struct {
	Address  string `json:"address"`
	Driver   string `json:"driver,omitempty"`
	Modalias string `json:"modalias,omitempty"`
}

func attribute(root *os.Root, path string) (string, error) {
	f, err := root.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOCTTY, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return "", err
	}
	if !st.Mode().IsRegular() {
		return "", fmt.Errorf("%s is not a regular attribute", path)
	}
	data, err := io.ReadAll(io.LimitReader(f, 65537))
	if err != nil {
		return "", err
	}
	if len(data) > 65536 {
		return "", fmt.Errorf("oversized attribute %s", path)
	}
	return strings.TrimSpace(string(data)), nil
}

func attributes(sys *os.Root, dir string, keys ...string) (map[string]string, error) {
	values := make(map[string]string, len(keys))
	for _, key := range keys {
		v, err := attribute(sys, dir+"/"+key)
		if err != nil {
			return nil, err
		}
		values[key] = v
	}
	return values, nil
}

func entries(sys *os.Root, path string) ([]os.DirEntry, error) {
	f, err := sys.OpenFile(path, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	es, err := f.ReadDir(65537)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if len(es) > 65536 {
		return nil, fmt.Errorf("too many entries in %s", path)
	}
	slices.SortFunc(es, func(a, b os.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return es, nil
}

func event(uevent, key string) string {
	for _, line := range strings.Split(uevent, "\n") {
		if v, ok := strings.CutPrefix(line, key+"="); ok {
			return v
		}
	}
	return ""
}

func device(names Names, address, v, p, class, uevent string) (Device, error) {
	v = strings.ToLower(strings.TrimPrefix(v, "0x"))
	p = strings.ToLower(strings.TrimPrefix(p, "0x"))
	if !hexID(v, 4) || !hexID(p, 4) {
		return Device{}, fmt.Errorf("invalid or missing device IDs at %s", address)
	}
	vendor, product := names.Lookup(v, p)
	return Device{Address: address, VendorID: v, ProductID: p, Vendor: vendor, Product: product, Class: strings.TrimPrefix(class, "0x"), Driver: event(uevent, "DRIVER"), Modalias: event(uevent, "MODALIAS")}, nil
}

// ReadPCI reads PCI functions in address order under an explicitly opened sysfs.
func ReadPCI(ctx context.Context, sys *os.Root, names Names) ([]Device, error) {
	const base = "bus/pci/devices"
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	es, err := entries(sys, base)
	if err != nil {
		return nil, err
	}
	result := make([]Device, 0, len(es))
	for _, e := range es {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		a, err := attributes(sys, base+"/"+e.Name(), "vendor", "device", "class", "uevent")
		if err != nil {
			return nil, err
		}
		d, err := device(names, e.Name(), a["vendor"], a["device"], a["class"], a["uevent"])
		if err != nil {
			return nil, err
		}
		result = append(result, d)
	}
	return result, nil
}

// ReadUSB groups function drivers by device, retaining root hubs and devices
// without a bound driver. It does not read serial numbers or raw descriptors.
func ReadUSB(ctx context.Context, sys *os.Root, names Names) ([]USBDevice, error) {
	const base = "bus/usb/devices"
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	es, err := entries(sys, base)
	if err != nil {
		return nil, err
	}
	result := []USBDevice{}
	functions := map[string][]Interface{}
	for _, e := range es {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		path := base + "/" + e.Name()
		if parent, _, ok := strings.Cut(e.Name(), ":"); ok {
			if bus, hub := strings.CutSuffix(parent, "-0"); hub {
				parent = "usb" + bus
			}
			ev, err := attribute(sys, path+"/uevent")
			if err != nil {
				return nil, err
			}
			functions[parent] = append(functions[parent], Interface{Address: e.Name(), Driver: event(ev, "DRIVER"), Modalias: event(ev, "MODALIAS")})
			continue
		}
		a, err := attributes(sys, path, "idVendor", "idProduct", "bDeviceClass", "busnum", "devnum", "uevent", "manufacturer", "product")
		if err != nil {
			return nil, err
		}
		d, err := device(names, e.Name(), a["idVendor"], a["idProduct"], a["bDeviceClass"], a["uevent"])
		if err != nil {
			return nil, err
		}
		if d.Vendor == "" {
			d.Vendor = a["manufacturer"]
		}
		if d.Product == "" {
			d.Product = a["product"]
		}
		bus, bErr := strconv.ParseUint(a["busnum"], 10, 16)
		num, nErr := strconv.ParseUint(a["devnum"], 10, 16)
		if bErr != nil || nErr != nil || bus == 0 || num == 0 {
			return nil, fmt.Errorf("invalid USB bus or number at %s", path)
		}
		result = append(result, USBDevice{Device: d, Bus: int(bus), Number: int(num)})
	}
	for i, d := range result {
		result[i].Interfaces = append([]Interface{}, functions[d.Address]...)
		delete(functions, d.Address)
	}
	if len(functions) != 0 {
		return nil, errors.New("USB interfaces without a parent device. Retry after hotplug settles")
	}
	slices.SortFunc(result, func(a, b USBDevice) int {
		if a.Bus != b.Bus {
			return a.Bus - b.Bus
		}
		return a.Number - b.Number
	})
	return result, nil
}
