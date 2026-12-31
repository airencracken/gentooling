// Stageplan is an experimental, read-only consumer of gentooling/stage.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/airencracken/gentooling/snapshots"
	"github.com/airencracken/gentooling/stage"
)

type targetInfo struct {
	Path       string `json:"path"`
	Mounted    bool   `json:"mounted"`
	Filesystem string `json:"filesystem,omitempty"`
	Nonempty   bool   `json:"nonempty"`
	ReadOnly   bool   `json:"read_only"`
}

type report struct {
	Storage       []snapshots.Inventory `json:"storage,omitempty"`
	Schema        string                `json:"schema"`
	Archive       string                `json:"archive"`
	DigestMatched bool                  `json:"digest_matched"`
	Target        *targetInfo           `json:"target,omitempty"`
	Inventory     stage.Inventory       `json:"inventory"`
	Blocked       bool                  `json:"blocked"`
}

func mountInfo(r io.Reader, target *targetInfo) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(nil, 1<<20)
	unescape := strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, "\\")
	for sc.Scan() {
		left, right, ok := strings.Cut(sc.Text(), " - ")
		fields := strings.Fields(left)
		fs := strings.Fields(right)
		if !ok || len(fields) < 6 || len(fs) < 3 {
			return errors.New("invalid mount table")
		}
		if unescape.Replace(fields[4]) != target.Path {
			continue
		}
		if target.Mounted {
			return errors.New("multiple mounts at destination. Check the visible mount before planning")
		}
		target.Mounted = true
		target.Filesystem = fs[0]
		target.ReadOnly = strings.Contains(","+fields[5]+",", ",ro,") || strings.Contains(","+fs[2]+",", ",ro,")
	}
	return sc.Err()
}

func destination(name string) (*targetInfo, error) {
	path, err := filepath.Abs(name)
	if err != nil {
		return nil, err
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return nil, err
	}
	dir, err := os.OpenFile(path, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	st, err := dir.Stat()
	if err != nil {
		return nil, err
	}
	live, err := os.Stat("/")
	if err != nil {
		return nil, err
	}
	if os.SameFile(live, st) {
		return nil, errors.New("refusing the running root or its alias as a restore destination")
	}
	names, err := dir.Readdirnames(1)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	info := &targetInfo{Path: path, Nonempty: len(names) != 0}
	mounts, err := os.Open("/proc/self/mountinfo")
	if err != nil {
		return nil, err
	}
	defer mounts.Close()
	if err = mountInfo(mounts, info); err != nil {
		return nil, err
	}
	return info, nil
}

func review(ctx context.Context, archive, target, digest string) (report, error) {
	r := report{Schema: "stageplan.review/v1", Archive: archive}
	inv, err := stage.InspectFile(ctx, archive, digest)
	if err != nil {
		return report{}, err
	}
	r.Inventory = inv
	r.DigestMatched = digest != ""
	add := func(code, level, advice string) {
		r.Inventory.Findings = append(r.Inventory.Findings, stage.Finding{Code: code, Severity: level, Advice: advice})
	}
	if digest == "" {
		add("unverified", "review", "Compare the archive with a trusted digest using --sha512 before restoring.")
	}
	if target != "" {
		r.Target, err = destination(target)
		if err != nil {
			return report{}, err
		}
		if !r.Target.Mounted {
			add("unmounted", "block", "The destination is not a mount point. Check the intended disk before restoring.")
		}
		if r.Target.ReadOnly {
			add("read_only", "block", "The destination is read-only. Confirm that the correct volume is mounted.")
		}
		if r.Target.Nonempty {
			add("occupied", "block", "The target contains entries. Check existing data and nested mounts before any restore.")
		}
		for _, m := range inv.Mounts {
			if m.Path == "/" && r.Target.Mounted && m.Filesystem != r.Target.Filesystem && m.Filesystem != "auto" {
				add("root_fs_change", "review", "The root filesystem type differs. Review fstab and the target kernel's built-in drivers.")
				break
			}
		}
	}
	for _, f := range r.Inventory.Findings {
		if f.Severity == "block" {
			r.Blocked = true
		}
	}
	return r, nil
}

func run(ctx context.Context, args []string, out, stderr io.Writer) int {
	flags := flag.NewFlagSet("stageplan", flag.ContinueOnError)
	flags.SetOutput(stderr)
	type sourceFlag struct {
		backend string
		file    *string
	}
	var reports []sourceFlag
	for _, backend := range []string{"btrfs", "lvm", "zfs"} {
		reports = append(reports, sourceFlag{backend, flags.String(backend+"-report", "", "saved "+backend+" listing for separate snapshot review")})
	}
	target := flags.String("target", "", "optional mounted destination directory")
	digest := flags.String("sha512", "", "expected SHA-512 from a trusted source")
	js := flags.Bool("json", false, "emit stageplan.review/v1")
	ui := flags.Bool("tui", false, "review interactively")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Usage: stageplan [options] ARCHIVE\nRead-only Gentoo stage3 or stage4 review. Never extracts files.")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 1 || *js && *ui {
		flags.Usage()
		return 2
	}
	var storage []snapshots.Inventory
	for _, source := range reports {
		if *source.file == "" {
			continue
		}
		inv, err := readReport(source.backend, *source.file)
		if err != nil {
			fmt.Fprintf(stderr, "stageplan: %s report: %q\n", source.backend, err.Error())
			return 1
		}
		storage = append(storage, inv)
	}
	r, err := review(ctx, flags.Arg(0), *target, *digest)
	r.Storage = storage
	if err == nil {
		switch {
		case *js:
			err = json.NewEncoder(out).Encode(r)
		case *ui:
			err = interactive(r, out)
		default:
			_, err = io.WriteString(out, render(r, 0))
		}
	}
	if err != nil {
		fmt.Fprintf(stderr, "stageplan: %q\n", err.Error())
		return 1
	}
	if r.Blocked {
		return 1
	}
	return 0
}

func readReport(backend, name string) (snapshots.Inventory, error) {
	f, err := os.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOCTTY, 0)
	if err != nil {
		return snapshots.Inventory{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return snapshots.Inventory{}, err
	}
	if !info.Mode().IsRegular() {
		return snapshots.Inventory{}, errors.New("expected a regular storage report file")
	}
	return snapshots.Read(backend, f)
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	rc := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(rc)
}
