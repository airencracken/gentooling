# gentooling

Reusable Go libraries for Gentoo system and package tooling.

[Field guide](https://airencracken.github.io/gentooling/) · [API reference](https://pkg.go.dev/github.com/airencracken/gentooling)

Use [Awaken](https://airencracken.github.io/awaken/#start) to review a stage3
archive or stage4 backup against a mounted destination without extracting files.
In Go, use `stage.Inspect` for a decompressed tar stream or, on Linux,
`stage.InspectFile` for compressed archives and an optional SHA-512 check.
Use `snapshots.Read` to review saved storage listings.

The initial API provides explicit system paths, stable package identities, and
read-only installed-package inventory. Inventory scans support partial
inspection with typed diagnostics and strict evidence validation for consumers
that must not act on incomplete package-manager state. Independent package
records are scanned and revalidated with bounded concurrency while results and
diagnostics remain deterministic.

```go
paths := gentooling.DefaultSystemPaths("/")
repositories, err := gentooling.ReadRepositories(ctx, paths)
candidateInventory, err := gentooling.ReadRepositoryCandidates(ctx, repositories,
    gentooling.CandidateOptions{Integrity: gentooling.RequireComplete})
kernelRequirements, err := gentooling.ReadKernelRequirements(ctx,
    candidateInventory.Candidates[0], repositories,
    gentooling.KernelRequirementOptions{Integrity: gentooling.AllowPartial})
evaluatedKernelRequirements, err := gentooling.EvaluateKernelRequirements(ctx,
    candidateInventory.Candidates[0], repositories,
    gentooling.KernelRequirementContext{
        Phase: "pkg_setup", KernelRelease: "6.12.31",
        EffectiveUSE: []string{"ssl"},
    })
modules, err := gentooling.ReadInstalledKernelModules(ctx, paths,
    gentooling.InstalledKernelModuleOptions{
        Integrity: gentooling.RequireComplete,
        TargetKernelRelease: "6.12.31",
    })
inventory, err := gentooling.ReadInstalled(ctx, paths, gentooling.InstalledOptions{
    Integrity: gentooling.RequireComplete,
})

profile, err := gentooling.ReadProfile(ctx, gentooling.SystemPaths{
    ActiveProfile: "/etc/portage/make.profile",
    Repositories: []gentooling.RepositoryPath{
        {Name: "gentoo", Path: "/var/db/repos/gentoo"},
    },
})

config, err := gentooling.ReadEffectiveConfig(ctx, paths, gentooling.ConfigOptions{
    Environment: os.Environ(),
})

atom, err := gentooling.ParseAtom(">=sys-kernel/gentoo-sources-6.12:6.12")
matches, err := atom.Matches(packageID, gentooling.UseState{})

use, err := config.EvaluateUse(ctx, gentooling.PackageContext{
    ID: packageID,
    DeclaredUse: installedPackage.DeclaredUse,
    Stable: true,
})

selections, err := gentooling.ReadSelections(ctx, paths)

newsState, err := gentooling.ReadNewsState(ctx, gentooling.NewsPaths{
    RepositoryName: "gentoo",
    NewsDirectory:  "/var/db/repos/gentoo/metadata/news",
    StateDirectory: "/var/lib/gentoo/news",
}, gentooling.NewsContext{
    Architecture: "amd64",
    Profile: "default/linux/amd64/23.0",
    InstalledPackages: installedIDs,
})

preserved, err := gentooling.ReadPreservedLibraries(ctx, "/",
    "/var/lib/portage/preserved_libs_registry")

snapshot, err := gentooling.ReadSystemSnapshot(ctx, paths, gentooling.SnapshotOptions{
    Installed: gentooling.InstalledOptions{
        Integrity: gentooling.RequireComplete,
    },
    Config: gentooling.ConfigOptions{
        Environment: os.Environ(),
    },
    IncludeCandidates: true,
    Candidates: gentooling.CandidateOptions{
        Integrity: gentooling.RequireComplete,
    },
})

prospective, err := snapshot.EvaluateCandidate(ctx, candidateID)
```

`Environment` is always explicit. Passing `nil` performs a disk-only
evaluation and never imports the process environment.

Atom matching returns `false, nil` for an ordinary mismatch and wraps malformed
input with `ErrInvalidData`. Effective USE evaluation only returns declared
flags, sorts decisions by name, and retains applied evidence in policy
precedence order. Consumers decide whether a package is stable and pass that
decision explicitly.

## Trace a mounted filesystem

Use `storage.Mount(ctx, sys, mountinfo, "/mnt/gentoo")` with an open sysfs
root and a reader for the same Linux system's `/proc/self/mountinfo`.
Each node's `Parents` contains the major and minor numbers of its backing
devices. For example, a logical volume can lead to a LUKS mapping, a
partition, and then an NVMe disk. The reader skips raw device contents.
It rejects missing or stacked mountpoints, cycles, and anonymous device
numbers, including those used by some Btrfs mounts. A successful trace
describes observed block relationships and makes no bootability claim.

Use `storage.Live(ctx)` for a read-only inventory of the running Linux
system. For captured inputs, pass an open sysfs root, mountinfo and swaps
readers, and an optional udev data root to `storage.Inspect`. Walk upward
from a disk with `inventory.Consumers("259:0")`. Each layer includes its
size, backing devices, consumers, mountpoints, and swap activity.

Sizes and partition starts are bytes. Filesystem signatures and partition
tables come from cached udev metadata. No device contents are read. Review
warnings and verify identity independently before any write. Missing
signatures, inactive mappings, and mounts in other namespaces can all
hide existing data. The inventory omits hardware serials and UUIDs.
Use `storage.ParseMapping` separately to parse an active LUKS mapping ID.

For a selected Linux device, call `storage.ProbeDevice(block.Device, &block)`
with a live inventory entry. For a raw image use `storage.Probe(readerAt, sizeBytes)`.
Both sample up to 68 KiB at the start and 4 KiB at the end. They recognize
GPT, MBR, LUKS, LVM2, swap, the ext family, XFS, Btrfs, and FAT without
udev or helper programs. Treat signatures as evidence only. A zero sample
can miss data elsewhere, and a damaged header can look valid.

Use `result.Identity("ext4")` to get a volume ID from one matching
signature. It rejects ambiguous or missing IDs. The ext2, ext3, and ext4
formats share a signature. Confirm the mounted type separately. Keep
volume IDs out of inventory reports.

### Read a partition table

Use `storage.ReadPartitionTable(image, sizeBytes, sectorBytes)` on a raw
image with 512 or 4096 byte logical sectors. On Linux pass a whole disk
from `storage.Live` to `storage.ReadDeviceTable` for a read-only check.
Ranges include the first and last logical sector. Gaps exclude GPT
metadata and extended containers. They can contain boot code or old data.

The reader checks both GPT copies, their CRCs, and partition ranges. It
rejects hybrid tables and limits each array to 4 MiB and 16,384 entries.
MBR inspection follows up to 256 linked extended records. Treat every
error, including `storage.ErrNoTable`, as inconclusive for reuse.

### Create an empty partitioned image

Use `storage.NewPartitionTable(format, sizeBytes, sectorBytes, parts)`
with `gpt` (128 slots) or `mbr` (four primary slots). Supply one-based slot
numbers, inclusive LBAs, and GPT type GUIDs or MBR codes such as `0x83`.
The result includes gaps and keeps the original slot numbers.

`storage.CreatePartitionImage(path, table)` creates a new sparse file in a
trusted directory with hard link support. It checks the metadata by reading
it back before publishing. Existing paths are never replaced. The new image
has fresh identifiers, empty partitions, and no bootloader.

### Build a Linux rescue initramfs

Use `initramfs.New(writer)` to stream a newc archive. Add relative paths
with `File`, then call `Finish`. `Tool` reads trusted ELF executables,
their interpreters, and linked libraries without running the binaries.
Supply library search directories in order and include `/lib` in the
guest loader path. Include plugins and configuration separately. Discard
the archive on any error.

### Create a small FAT seed

Use `storage.FATSeed("CIDATA", serial, files)` for a new 8 MiB FAT16
image. Supply a nonzero uint32 serial and a `map[string][]byte` of flat
files such as `meta-data` and `user-data`. The same inputs produce the same
bytes. Publish the image to a new file and keep credentials off the seed.

Use `storage.FATLabel(readerAt, sizeBytes)` to check a FAT12/16 or FAT32
seed label before mounting. The reader requires a directory label and
checks it against the boot sector. It reads at most 128 KiB of directory
entries and rejects a FAT32 directory extending beyond the first cluster.

## Inspect an installation offline

On Linux, use `readiness.OpenTarget` for a separate installation and close
the returned root when done. Call `readiness.Inspect(ctx, root, nil, "", "resume")`
for an interrupted installation or use `"doctor"` before reboot. Pass an
opened live sysfs root and a release to include driver comparisons, or call
`readiness.Compare` separately. `readiness.Diagnose` checks network, graphics,
or session configuration. Only an explicit `/` enables live session checks.

Reports use `gentooling.readiness/v1`. Show `Next` first and retain all
`Checks`. A review requires human judgment even when `Blocked` is false.
Check the EFI files on the intended mounted partition. Seeing an EFI file
does not establish which entry the firmware will select. For matched built-in
drivers, `Compare` checks literal firmware names in `modules.builtin.modinfo`
against the target's `/lib/firmware`, including XZ and Zstandard files.
A driver may cover several devices or embed firmware. Confirm the device's
actual request before installing anything. File presence cannot prove loading.

Tests in `readiness` use disposable roots and synthetic sysfs and mount data.

## Identify Linux hardware

Open a sysfs tree explicitly. For a live machine, use `os.OpenRoot("/sys")`
and close it when you finish. To inspect another machine, provide a captured
tree with its relative links intact. A bind-mounted `/sys` describes the
machine doing the rescue.

| Call | Result |
| --- | --- |
| `hardware.ReadPCI(ctx, sys, names)` | PCI addresses, IDs, class codes, drivers, and module aliases |
| `hardware.ReadUSB(ctx, sys, names)` | USB devices and root hubs, with their individual interfaces and drivers |
| `hardware.ReadSystem(ctx, sys)` | DMI system, board, and firmware labels, device-backed network interfaces, and whole block devices |

Use `hardware.ReadIDs(reader)` on `pci.ids` or `usb.ids` for the corresponding
bus. Pass `hardware.Names{}` when the database is unavailable. Join a
network endpoint's `PCIAddress` to the PCI function's `Address` when present.
A missing driver does not establish whether the hardware is supported.

On Linux, pass a release directory such as `/lib/modules/$(uname -r)` to
`modalias.Load(ctx, dir)`. Check `index.Missing` before drawing conclusions.
Use `index.Match(alias)` with a PCI function or USB interface modalias to
find competing drivers. A present module file does not guarantee a successful
probe. A second index can identify drivers omitted from a minimal kernel.

`index.Leaves(aliases, modules)` lists installed PCI and USB driver modules
with no observed match or recorded hard dependents. Include historical
devices and loaded modules in those inputs. Check boot paths and package
requirements separately before changing a configuration.
Inspectors only read metadata. They do not probe disks or execute utilities.
Treat device labels as untrusted input before rendering them in a terminal.

## Compare x86 CPU flags

Pass readers for a machine's `/proc/cpuinfo` and a Gentoo repository's
`profiles/desc/cpu_flags_x86.desc` to `cpuflags.X86`. The result lists
the number of processors, flags common to every processor, and flags
that vary. Linux may mask capabilities. Review the common flags for
`CPU_FLAGS_X86` only on the machine you sampled. For a mounted target,
use a capture from the intended hardware.

## Inspect sets and slots

Use one `NewSetExpander` per configuration snapshot. Supply direct members
for each named set, including the leading `@` on nested references. Your
loader decides which sets exist and validates the package atoms. Expansion
retains the first occurrence of each leaf and rejects cycles and paths
longer than 64 sets.

```go
sets := gentooling.NewSetExpander(loadMembers)
members, err := sets.Expand("@world")
```

`CompareSlots(candidate, installed)` returns a `SlotEffect` and the matching
installed identities. A subslot change is a reason to inspect consumers.
Use `Atom.BindsSubslot()` on active installed dependencies to distinguish
a recorded binding such as `cat/lib:0/1=` from `cat/lib:=`.

## Read merge history

Import `github.com/airencracken/gentooling/mergehistory` and pass the log
paths explicitly. Plain, gzip, and bzip2 logs may overlap across rotations.

```go
report, err := mergehistory.Read(ctx, paths)
if err != nil {
    return err
}
stats := mergehistory.Summarize(report.Events)
estimate, ok := mergehistory.Predict(report.Events, "sys-process/htop",
    "sys-process/htop-3.5.3", "gentoo", "/")
```

Check `report.MalformedLines` before relying on the history. Predictions
use the median of successful runs of the requested version, falling back
to the same package. Pass an empty version to pool versions. Logs do not
identify build flags or hardware. On Linux, `CurrentMerges` checks for
active build log writers under a caller-supplied proc directory.

## Compare package keywords

Feed recipes to `KeywordHistory.Add` in ascending version order, including
older versions outside the requested range. Each category, package,
repository, and main slot has its own history. A subslot change keeps the
same history. The first recipe has a zero `Previous` identity.

```go
var history gentooling.KeywordHistory
id := gentooling.PackageID{
	Category: "app-misc", Name: "example", Repository: "gentoo", Slot: "0", Version: "1",
}
history.Add(id, []string{"~amd64", "arm64"})
id.Version = "2"
diff := history.Add(id, []string{"amd64", "arm64"})
// diff.Added is ["amd64"] and diff.Removed is ["~amd64"].
```

The history compares declared tokens. Use `EffectiveKeywords` for the
active declarations after removals, and `EvaluateVisibility` to include
the operator’s masks and keyword policy. `SplitCPV` accepts either a plain
package name with its category or a versioned one. `ParsePackageID`
requires a version.

## Search Gentoo Bugzilla

Import `github.com/airencracken/gentooling/bugzilla` for explicit, read-only
queries. The core package has no dependency on this HTTP client. Ask the
operator before sending a package name or free text to a public service.

```go
client := bugzilla.Client{}
reports, err := client.Search(ctx, bugzilla.Query{
	Kind: "package", Text: "x11-libs/gtk+-2.24.33-r4", Limit: 20,
})
```

Package mode sends the category and package name. The version stays local
and ranks exact title matches within the returned page. The other search
modes are `id`, `summary`, and `comments`. Set `All` to include closed
reports. The client refuses redirects and limits responses to 1 MiB.
Treat returned text as untrusted when displaying it.

## Profile evaluation and explanations

Profile inspection, discovery and comparison are library operations with explicit
paths and repository identities. They do not switch the selected profile or
create temporary symlinks. A selector is `active`, `REPOSITORY:PROFILE`, a unique
repository-relative path, or an absolute directory inside a configured repository.
`ReadProfileDirectory` also accepts an explicit absolute directory directly.

```go
inspection, err := gentooling.InspectProfile(ctx, paths, "active")
explanation, found := inspection.ExplainVariable("USE")
for _, step := range explanation.Steps {
    fmt.Printf("%s:%d: %q -> %q (expression %q, expanded %q)\n",
        step.Source.Path, step.Source.Line, step.Before, step.After,
        step.Expression, step.Expanded)
}
policy, found := inspection.ExplainPolicy("use.mask")

profiles, err := gentooling.ListProfiles(ctx, paths,
    gentooling.ProfileListOptions{})
comparison, err := gentooling.CompareProfiles(ctx, paths, "active",
    "gentoo:default/linux/amd64/23.0/desktop")

use, err := inspection.Config.EvaluateUse(ctx, packageContext)
visibility, err := inspection.Config.EvaluateVisibility(ctx, packageVisibilityContext)
```

`InspectProfile` retains the inherited layers, merged defaults, effective policy,
ordered package rules and all contributing source lines. `Trace` records each
assignment as the configuration evaluator applies it: its original expression,
expanded expression, previous and resulting effective value, whether the variable
already existed, and whether it stacks incrementally. Explicit empty assignments
remain distinguishable from unassigned variables. Explanation queries return
owned evidence and retain contributions later removed or overridden.

The inspection's `Config` contains profile policy only. Its existing package USE
and visibility evaluators explain declared flags, forces, masks, matching atoms,
source lines and mask reasons. Global USE force/mask evidence now includes the
physical source line, including stable-only policy. To answer questions about a
configured system including local policy, use `ReadEffectiveConfig` with explicit
`ConfigOptions.Environment`, then the same package evaluators. A package context
is required to evaluate package-specific rules; profile-wide `USE` alone is not
the final USE state of every package.

`ReadProfile.MakeDefaults` remains the legacy leaf-assignment summary. Use
`InspectProfile` for evaluated defaults and their histories. Both evaluation paths
share assignment parsing, reference expansion and incremental stacking. As in
`ReadEffectiveConfig`, references expand against prior assignments; unresolved
references are empty and do not acquire values from later assignments.

Profile discovery reads configured `profiles.desc` catalogs, retaining advertised
status and deprecation metadata. It filters by the active profile's architecture,
an explicit `ProfileListOptions.Architecture`, or all architectures when requested.
Explicit architecture/all-architecture discovery works without an active profile.
Discovery checks directory containment; inspection/comparison validates the full
inheritance graph. Architecture filtering does not assess migration requirements.

Comparisons preserve ordered rules and distinguish absent assignments from empty
values. Set-valued policy ignores cosmetic ordering. Order-sensitive license and
keyword expressions retain their order. Comparisons expose before/after source
contributions for changed settings and complete rule sequences. Shell hooks and
unsupported files remain explicit unevaluated inputs. Inspection is a read-only
observation, without the stabilization guarantee of `ReadSystemSnapshot`.

These APIs return typed configuration evidence. Applications own commands,
terminal styling, versioned report documents, dependency solving, hashed execution
plans and any migration workflow.

## System snapshots and inventory

`ReadSystemSnapshot` observes the Portage-compatible VDB and world fcntl locks
used by Portage and Arise, then requires two consecutive complete observations
to agree. This also detects configuration edits and non-cooperating writers
which do not honor those locks. The call waits for cooperating writers,
respects context cancellation, retries a bounded number of observations, and
returns `ErrConcurrentMutation` rather than a mixed view when state does not
stabilize.

Setting `IncludeCandidates` adds repository metadata to both stabilizing
observations. `SystemSnapshot.EvaluateCandidate` then evaluates visibility and
effective USE together from that captured policy and candidate state. Missing
or ambiguous candidate evidence is an error rather than an implicit lookup
outside the snapshot.

Alternate-root callers use the same absolute locations normally written in
repos.conf; Gentooling rebases them beneath `SystemPaths.Root` and never
consults the corresponding host paths. Repositories are returned
master-before-child and are included in effective configuration and combined
snapshots.

Repository candidate discovery reads Portage's evaluated `metadata/md5-cache`
rather than executing ebuild shell code. It exposes version, repository,
slot/subslot, EAPI, KEYWORDS, structured IUSE defaults, REQUIRED_USE, inherited
eclasses, and dependency metadata. Scans are bounded, deterministic,
symlink-safe, and report malformed, unreadable, or concurrently changing
evidence through the same partial and strict integrity model as
installed-package inventory.

Set `CandidateOptions.Category` and `Package` to read only cache entries
for an exact category and package name. Either can be omitted. For example,
`CandidateOptions{Package: "zlib"}` selects every version of zlib across
categories, excluding zlib-ng. With a filter, completeness and snapshot
stability apply to the selected candidates. Use the zero value to scan
all entries. Set `CandidateOptions.AcceptEAPI` to reject duplicate,
missing or unsupported EAPI fields before interpreting the cache. Verify
the selected cache against the current ebuild and eclasses separately.

Installed-package inventory preserves the VDB's `REQUIRED_USE` alongside its
effective USE, declared IUSE, EAPI, and dependency metadata. Consumers can
validate installed state without combining it with newer repository
constraints.

To inspect module ownership for one package while retaining all reverse
dependencies, set `IncludeContents: true` and supply a concurrent-safe
`ContentsFor` predicate over package IDs. Other records keep their
dependency fields and an empty `Contents` string. Every committed record
still requires a regular `CONTENTS` file. Omit the predicate to read every
file list.

Set `InstalledOptions.AcceptEAPI` when interpreting package metadata.
The callback receives the identifier with at most one final LF removed.
Use exact matches and allow concurrent calls. For example, a consumer
that understands three EAPIs can use

```go
inventory, err := gentooling.ReadInstalled(ctx, paths, gentooling.InstalledOptions{
    Integrity: gentooling.RequireComplete,
    AcceptEAPI: func(id string) bool {
        return id == "7" || id == "8" || id == "9"
    },
})
```

A rejection produces an `IssueInvalidMetadata` on the EAPI path before
opening slot, repository, dependency or file list data. Strict mode also
returns `ErrIncompleteEvidence`. Omit the filter to inspect raw inventory.

Kernel requirement discovery and evaluation never source an ebuild or eclass.
The evaluated API follows bounded static wrapper calls and computes variable
state at each `linux-info_pkg_setup` or `check_extra_config` invocation. It
supports multiline and local assignments, replacement and append flow, boolean
USE branches, explicit target-kernel predicates, and demonstrably static arrays
and loops. Unsupported active shell behavior remains explicit unresolved
evidence; inactive branches and warning-only uncertainty do not block a
complete active-path result. Merely inheriting `linux-info` is not unresolved
evidence. No running-kernel, current-directory, or implicit Portage state is
consulted.

Installed kernel-module inventory combines VDB `INHERITED` metadata with owned
out-of-tree `.ko` artifacts. The target kernel release is explicit and is
compared with the releases embedded in owned module paths. Gentooling never
consults the running kernel implicitly.

Canonical multiline assignments in `make.globals` and `make.conf`, including
quoted `FEATURES` blocks and backslash continuations, retain the source line of
the assignment and reject incomplete input.

`LockedAndStabilized` is the default snapshot guarantee. Unprivileged
inspection may explicitly request `StabilizedLockless`; Gentooling records that
mode in the result and still requires consecutive agreeing observations.
Failure to read a lock returns `ErrStateLockUnavailable` and never triggers an
implicit lockless fallback.

`ReadSelections` independently observes the world lock while reading user
selections. Profile policy remains protected by validation rather than a
package-manager transaction lock because administrator edits do not
participate in that lock protocol.

Prospective visibility evaluation combines the candidate's repository
`KEYWORDS` with effective `ACCEPT_KEYWORDS`, matching
`package.accept_keywords` rules, and repository/profile/user
`package.mask`/`package.unmask` policy. Ordinary rejection is returned as a
typed result with ordered evidence; malformed policy remains an error.

Run the complete validation target with:

```sh
make test
```

Gentooling is an interoperable library. It does not execute, replace, or modify
Portage and its surrounding tools.

See [COMPATIBILITY.md](COMPATIBILITY.md) for the pre-1.0 API policy.

## Test another package manager

Run `go run ./cmd/pmscheck` to check Gentooling's name, version, slot
USE dependency and profile stacking behavior. The [portable test guide](cmd/pmscheck/README.md)
shows how to export JSON Lines or attach an adapter in any language.

Use `ParseRequiredUse` and `ParseLicense` to validate expressions once
and match many USE selections. Use `LicenseExpression.Names()` to check
every referenced file, including licenses behind disabled flags.
See the [examples](expressions_test.go)
and [API contract](COMPATIBILITY.md#conditional-expressions).

Use `ParsePackageID` for installed identities and `ParseAtom` for constraints.
Use `Version.Compare` for ordering and `Version.RevisionText()` when you need
all the digits of a revision.

## License

Gentooling is licensed under the GNU General Public License, version 3. See
[LICENSE](LICENSE).

## Acknowledgment

The name Gentooling is inspired by Gentoolkit and acknowledges the established
Gentoo package-tooling ecosystem that made this work possible. Gentooling is an
independent project: it is not affiliated with Gentoolkit and is intended to
work alongside existing Gentoo tools, not replace them.
