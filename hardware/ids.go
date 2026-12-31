// Package hardware reads Linux hardware inventories without running host
// utilities. Open a sysfs directory explicitly, including for saved captures.
// A rescue system's /sys describes the rescue machine.
package hardware

import (
	"bufio"
	"errors"
	"io"
	"strings"
)

// Names is an optional lookup table for one bus. Its zero value leaves labels empty.
type Names struct {
	vendors  map[string]string
	products map[string]string
}

// ReadIDs loads vendor and device names from pci.ids or usb.ids. Subsystem
// IDs and unrelated class tables are outside the two-level lookup.
func ReadIDs(r io.Reader) (Names, error) {
	names := Names{vendors: map[string]string{}, products: map[string]string{}}
	limited := &io.LimitedReader{R: r, N: 32<<20 + 1}
	sc := bufio.NewScanner(limited)
	var vendor string
	for sc.Scan() {
		line := sc.Text()
		if line == "" || line[0] == '#' || strings.HasPrefix(line, "\t\t") {
			continue
		}
		product := line[0] == '\t'
		if !product {
			vendor = ""
		}
		id, text, ok := strings.Cut(strings.TrimPrefix(line, "\t"), "  ")
		if !ok || text == "" || !hexID(id, 4) {
			continue
		}
		id = strings.ToLower(id)
		if !product {
			vendor = id
			names.vendors[id] = text
		} else if vendor != "" {
			names.products[vendor+":"+id] = text
		}
	}
	if err := sc.Err(); err != nil {
		return Names{}, err
	}
	if limited.N == 0 {
		return Names{}, errors.New("hardware ID database exceeds 32 MiB")
	}
	if len(names.vendors) == 0 {
		return Names{}, errors.New("no hardware vendors found")
	}
	return names, nil
}

func hexID(value string, width int) bool {
	if len(value) != width {
		return false
	}
	for _, r := range value {
		if !strings.ContainsRune("0123456789abcdefABCDEF", r) {
			return false
		}
	}
	return true
}

// Lookup returns vendor and product labels for a pair of four-digit hex IDs.
func (n Names) Lookup(vendor, product string) (string, string) {
	v := strings.ToLower(vendor)
	return n.vendors[v], n.products[v+":"+strings.ToLower(product)]
}
