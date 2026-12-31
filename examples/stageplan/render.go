package main

import (
	"fmt"
	"strings"
)

func count(n int, singular, plural string) string {
	if n == 1 {
		return "1 " + singular
	}
	return fmt.Sprintf("%d %s", n, plural)
}

func render(r report, page int) string {
	var b strings.Builder
	inv := r.Inventory
	status := "Review required"
	if r.Blocked {
		status = "Restore blocked"
	}
	fmt.Fprintf(&b, "%s  |  Read-only  |  No files extracted\n", status)
	if page == 0 || page == 1 {
		fmt.Fprintf(&b, "\nArchive  %q\n", r.Archive)
		if r.DigestMatched {
			fmt.Fprintln(&b, "  SHA-512 matches the supplied digest")
		}
		fmt.Fprintf(&b, "  %s  |  %.1f MiB in regular files\n", count(inv.Entries, "entry", "entries"), float64(inv.FileBytes)/(1<<20))
		world := "world file missing"
		if inv.WorldPresent {
			world = count(inv.WorldEntries, "world entry", "world entries")
		}
		fmt.Fprintf(&b, "  %s  |  %s  |  %s\n", count(inv.PackageRecords, "package record", "package records"), world, count(inv.NamedSets, "named set", "named sets"))
		fmt.Fprintln(&b, "  "+count(inv.KernelImages, "recognized kernel image", "recognized kernel images"))
		if inv.Profile != "" {
			fmt.Fprintln(&b, "  Profile  "+inv.Profile)
		}
	}
	if page == 0 || page == 2 {
		if t := r.Target; t != nil {
			fmt.Fprintf(&b, "\nDestination  %q\n", t.Path)
			if t.Mounted {
				fmt.Fprintf(&b, "  Mounted as %q\n", t.Filesystem)
			} else {
				fmt.Fprintln(&b, "  No mount at this path")
			}
			if t.Nonempty {
				fmt.Fprintln(&b, "  Existing entries detected")
			}
		} else {
			fmt.Fprintln(&b, "\nArchive only. Supply --target DIR to check a mounted destination.")
		}
		for _, storage := range r.Storage {
			fmt.Fprintf(&b, "\n%s  |  Saved listing, independent of the archive and target\n", strings.ToUpper(storage.Backend))
			for _, v := range storage.Volumes {
				fmt.Fprintf(&b, "  %s  %q", v.Kind, v.Name)
				if v.Parent != "" {
					fmt.Fprintf(&b, "  nested under %q", v.Parent)
				} else if v.ParentID != "" && v.ParentID != "5" {
					fmt.Fprintf(&b, "  nested under ID %s", v.ParentID)
				}
				if v.Origin != "" {
					fmt.Fprintf(&b, "  from %q", v.Origin)
				} else if v.ParentUUID != "" {
					fmt.Fprintf(&b, "  source UUID %s", v.ParentUUID)
				}
				if v.Pool != "" {
					fmt.Fprintf(&b, "  pool %q", v.Pool)
				}
				if v.Mountpoint != "" {
					fmt.Fprintf(&b, "  mountpoint %q", v.Mountpoint)
				}
				if v.DataPercent != "" {
					fmt.Fprintf(&b, "  data %s%%", v.DataPercent)
				}
				if v.MetadataPercent != "" {
					fmt.Fprintf(&b, "  metadata %s%%", v.MetadataPercent)
				}
				fmt.Fprintln(&b)
			}
			for _, note := range storage.Advice {
				fmt.Fprintln(&b, "  "+note)
			}
		}
		for _, m := range inv.Mounts {
			note := ""
			if m.NoArchivedChildren {
				note = "  No archived contents"
			}
			fmt.Fprintf(&b, "  fstab  %q  %q  (%s)%s\n", m.Path, m.Filesystem, m.SourceType, note)
		}
	}
	if page == 0 || page == 3 {
		for _, level := range []string{"block", "review"} {
			for _, finding := range inv.Findings {
				if finding.Severity == level {
					fmt.Fprintf(&b, "\n  %-6s  %s\n", strings.ToUpper(level), finding.Advice)
				}
			}
		}
	}
	return b.String()
}
