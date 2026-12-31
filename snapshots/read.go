// Package snapshots reads saved storage inventories. It never opens a device,
// activates a volume, or treats a listing as proof that a backup is usable.
package snapshots

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Inventory struct {
	Backend string   `json:"backend"`
	Volumes []Volume `json:"volumes"`
	Advice  []string `json:"advice"`
}

type Volume struct {
	Name            string `json:"name"`
	Kind            string `json:"kind"`
	Origin          string `json:"origin,omitempty"`
	ID              string `json:"id,omitempty"`
	ParentID        string `json:"parent_id,omitempty"`
	Parent          string `json:"parent,omitempty"`
	Pool            string `json:"pool,omitempty"`
	Mountpoint      string `json:"mountpoint,omitempty"`
	Attributes      string `json:"attributes,omitempty"`
	DataPercent     string `json:"data_percent,omitempty"`
	MetadataPercent string `json:"metadata_percent,omitempty"`
	UUID            string `json:"uuid,omitempty"`
	ParentUUID      string `json:"parent_uuid,omitempty"`
}

func printable(s string) bool {
	return s != "" && utf8.ValidString(s) && strings.IndexFunc(s, func(r rune) bool { return !unicode.IsPrint(r) }) < 0
}

// Read accepts btrfs subvolume list -p -u -q, lvs JSON, or tab-separated
// zfs list -H -o name,type,origin,mountpoint reports. See the example for
// the exact columns. Reject invalid reports as a whole.
func Read(backend string, input io.Reader) (Inventory, error) {
	const limit = 4 << 20
	data, err := io.ReadAll(io.LimitReader(input, limit+1))
	if err != nil {
		return Inventory{}, err
	}
	if len(data) > limit || !utf8.Valid(data) {
		return Inventory{}, errors.New("expected a UTF-8 storage report up to 4 MiB")
	}
	inv := Inventory{Backend: backend}
	switch backend {
	case "lvm":
		err = inv.lvm(data)
	case "btrfs", "zfs":
		i := 0
		for raw := range bytes.SplitSeq(bytes.TrimSuffix(data, []byte("\n")), []byte("\n")) {
			i++
			line := strings.TrimSuffix(string(raw), "\r")
			var v Volume
			if backend == "zfs" {
				v, err = zfs(line)
			} else {
				v, err = btrfs(line)
			}
			if err != nil {
				return Inventory{}, fmt.Errorf("%s line %d: %w", backend, i, err)
			}
			inv.Volumes = append(inv.Volumes, v)
		}
	default:
		return Inventory{}, errors.New("expected btrfs, lvm, or zfs")
	}
	if err != nil {
		return Inventory{}, err
	}
	if len(inv.Volumes) == 0 {
		return Inventory{}, errors.New("empty storage inventory")
	}
	byID := map[string]string{}
	byName, byUUID := map[string]bool{}, map[string]string{}
	for _, v := range inv.Volumes {
		if byName[v.Name] || v.UUID != "" && byUUID[v.UUID] != "" {
			return Inventory{}, errors.New("duplicate volume name or UUID")
		}
		byName[v.Name] = true
		if v.ID != "" {
			if byID[v.ID] != "" {
				return Inventory{}, errors.New("duplicate subvolume ID")
			}
			byID[v.ID] = v.Name
		}
		if v.UUID != "" {
			byUUID[v.UUID] = v.Name
		}
	}
	if backend == "btrfs" {
		inv.Advice = append(inv.Advice, "Check each nested subvolume separately. A parent snapshot omits its contents. Verify read-only status before using a donor.")
	}
	if backend == "zfs" {
		inv.Advice = append(inv.Advice, "Check child datasets, mountpoints, and encryption keys separately. Keep origin snapshots while reviewing clones.")
	}
	if backend == "lvm" {
		inv.Advice = append(inv.Advice, "Check classic snapshot space and thin pool data and metadata before writing. Thin volume usage alone does not show pool capacity.")
	}
	missing := false
	for i := range inv.Volumes {
		v := &inv.Volumes[i]
		if v.ParentID != "" && v.ParentID != "5" {
			v.Parent = byID[v.ParentID]
			if v.ParentID == v.ID {
				return Inventory{}, errors.New("self-referencing subvolume")
			}
			if v.Parent == "" {
				missing = true
			}
		}
		if v.ParentUUID != "" {
			v.Origin = byUUID[v.ParentUUID]
			if v.Origin == "" {
				missing = true
			}
		}
		if v.Origin != "" && !byName[v.Origin] || v.Pool != "" && !byName[v.Pool] {
			missing = true
		}
		if v.Origin == v.Name {
			return Inventory{}, errors.New("self-referencing snapshot")
		}
	}
	if missing {
		inv.Advice = append(inv.Advice, "A parent, origin, or pool is absent from this listing. Check the full inventory before choosing a source.")
	}
	return inv, nil
}

const uuid = "[[:xdigit:]]{8}-[[:xdigit:]]{4}-[[:xdigit:]]{4}-[[:xdigit:]]{4}-[[:xdigit:]]{12}"

var subvolume = regexp.MustCompile("^ID ([0-9]+) gen [0-9]+ parent ([0-9]+) top level [0-9]+ parent_uuid (" + uuid + "|-) +uuid (" + uuid + ") +path (.+)$")

func btrfs(line string) (Volume, error) {
	m := subvolume.FindStringSubmatch(line)
	if m == nil || len(m[5]) > 4096 || !printable(m[5]) || path.IsAbs(m[5]) || path.Clean(m[5]) != m[5] || m[5] == "." || m[5] == ".." || strings.HasPrefix(m[5], "../") {
		return Volume{}, errors.New("expected btrfs subvolume list -p -u -q from the top level")
	}
	v := Volume{ID: m[1], ParentID: m[2], Name: m[5], Kind: "subvolume", UUID: strings.ToLower(m[4])}
	if m[3] != "-" {
		v.Kind = "snapshot"
		v.ParentUUID = strings.ToLower(m[3])
	}
	return v, nil
}

func zfs(line string) (Volume, error) {
	f := strings.Split(line, "\t")
	bad := errors.New("expected name, type, origin, and mountpoint from zfs list -H")
	if len(f) != 4 || !printable(f[0]) || !printable(f[2]) || !printable(f[3]) {
		return Volume{}, bad
	}
	v := Volume{Name: f[0], Kind: f[1]}
	switch v.Kind {
	case "snapshot":
		name, tag, ok := strings.Cut(v.Name, "@")
		if !ok || name == "" || tag == "" || strings.ContainsAny(tag, "@/") || f[2] != "-" || f[3] != "-" {
			return Volume{}, bad
		}
		v.Origin = name
	case "filesystem", "volume":
		if strings.Contains(v.Name, "@") {
			return Volume{}, bad
		}
		if f[2] != "-" {
			name, tag, ok := strings.Cut(f[2], "@")
			if !ok || name == "" || tag == "" || strings.ContainsAny(tag, "@/") {
				return Volume{}, bad
			}
			v.Origin = f[2]
			v.Kind += " clone"
		}
		if f[3] != "-" {
			v.Mountpoint = f[3]
		}
	default:
		return Volume{}, bad
	}
	return v, nil
}

var lvName = regexp.MustCompile("^[a-zA-Z0-9_+.-]+$")
var decimal = regexp.MustCompile("^[0-9]+([.][0-9]+)?$")

func (inv *Inventory) lvm(data []byte) error {
	var reports struct {
		Report []struct {
			LV []map[string]string `json:"lv"`
		} `json:"report"`
	}
	if err := json.Unmarshal(data, &reports); err != nil {
		return err
	}
	for _, r := range reports.Report {
		if r.LV == nil {
			return errors.New("missing lvs rows")
		}
		for _, row := range r.LV {
			for _, key := range []string{"vg_name", "lv_name", "lv_attr", "origin", "pool_lv", "data_percent", "metadata_percent"} {
				if _, ok := row[key]; !ok {
					return fmt.Errorf("missing lvs column %s", key)
				}
			}
			for _, key := range []string{"vg_name", "lv_name", "origin", "pool_lv"} {
				if row[key] == "" && (key == "origin" || key == "pool_lv") {
					continue
				}
				if !lvName.MatchString(row[key]) {
					return errors.New("invalid LVM name")
				}
			}
			vg := row["vg_name"] + "/"
			v := Volume{Name: vg + row["lv_name"], Kind: "LV", Attributes: row["lv_attr"], DataPercent: row["data_percent"], MetadataPercent: row["metadata_percent"]}
			if len(v.Attributes) != 10 || !printable(v.Attributes) {
				return errors.New("invalid lv_attr")
			}
			if row["origin"] != "" {
				v.Origin = vg + row["origin"]
			}
			if row["pool_lv"] != "" {
				v.Pool = vg + row["pool_lv"]
			}
			switch v.Attributes[0] {
			case 's', 'S':
				v.Kind = "classic snapshot"
			case 't':
				v.Kind = "thin pool"
			case 'V':
				v.Kind = "thin volume"
				if v.Origin != "" {
					v.Kind = "thin snapshot"
				}
			}
			high := false
			for _, pct := range []string{v.DataPercent, v.MetadataPercent} {
				if pct == "" {
					continue
				}
				n, err := strconv.ParseFloat(pct, 64)
				if !decimal.MatchString(pct) || err != nil || n > 100 {
					return errors.New("invalid lvs usage percentage")
				}
				if n >= 90 && (v.Kind == "classic snapshot" || v.Kind == "thin pool") {
					high = true
				}
			}
			if high {
				inv.Advice = append(inv.Advice, v.Name+" reports at least 90% usage. Check capacity before continuing.")
			}
			if v.Attributes[4] == 'I' || v.Attributes[4] == 'S' || v.Attributes[4] == 'm' || v.Attributes[4] == 'M' {
				inv.Advice = append(inv.Advice, v.Name+" reports an invalid snapshot or failed merge. Do not rely on this copy.")
			}
			inv.Volumes = append(inv.Volumes, v)
		}
	}
	return nil
}
