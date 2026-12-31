# Stageplan

Review a Gentoo stage3 or stage4 before you commit to a disk layout. Stageplan
reads an archive and optionally checks an already mounted destination on Linux.
It never extracts files, mounts devices, modifies packages, or executes files
from the archive. Run it as an ordinary user with read access.

## Try it

From this directory, with Go 1.26 and the parent gentooling checkout available,
run the following commands. Put options before the archive name.

```sh
go build -o stageplan .
./stageplan /backups/server.tar.zst
./stageplan --target /mnt/gentoo --sha512 "$expected" /backups/server.tar.zst
./stageplan --json /backups/server.tar.zst
```

Plain tar, gzip, and bzip2 work in-process. XZ and Zstandard require the
host's `xz` or `zstd` in PATH and use a 256 MiB decoder memory limit.
Supply the expected SHA-512 of the original file from a trusted source.
Verify signatures separately. A digest comparison alone cannot authenticate
a backup.

For an interactive review, build with Bubble Tea enabled.

```sh
go build -tags tui -o stageplan-tui .
./stageplan-tui --tui /backups/server.tar.zst
```

Use Tab or h/l to switch between Overview, Archive, Storage, and Actions.
Use j/k to scroll, g/G to jump, and q to exit. All views use the same report.

## Read the result

* **Archive** counts installed package CONTENTS records, package selections,
  named sets, and possible kernel images. An empty world file is distinct from
  a missing one. These counts cannot establish that an installation is intact.
* **Storage** shows mount paths, filesystem types, and disk identifier types.
  A separate local volume with no archived children may need its own backup.
  Even when files are present, check for stale files underneath mount points.
* **Actions** highlights machine identity, credentials, SSH host keys, encrypted
  devices, and boot preparation. Decide whether this is the original machine
  or a clone before reusing any identity. Review reports before sharing them.
  Archive names, destination paths, profile names, and mount points are visible.
* **Destination** rejects the live root and its aliases. An unmounted directory,
  a read-only mount, or any existing entry (including lost+found) blocks the
  review. Inspect the disk layout and preserve existing data. Never empty a
  directory just to clear a finding.

JSON uses `stageplan.review/v1`. Check `blocked` and `inventory.findings`.
Exit 0 means the review completed without a blocking finding. Review items
can still require work. Exit 1 means a blocking report or an inspection error.
Errors go to stderr and may leave stdout empty. Exit 2 indicates incorrect usage.

This prototype expects one root-relative tar archive with two end blocks.
It limits scans to 2 million entries, 128 MiB of names, 1 TiB of decoded
and logical data each, and 1 MiB per reviewed text file. Some valid archives
with unusual names or hard-link ordering are unsupported. It cannot verify
backup completeness, bootability, free space, or the safety of extracting
an archive. Only inspect backups you trust.

## Test

The example has its own Go module to isolate terminal dependencies. Run
`make test` here and in the gentooling root.

## Review snapshots alongside a backup

Save the listings that apply to your system. Use a trusted directory and
private permissions. For Btrfs, point the command at the mounted top level.
For ZFS, use an already imported pool. Run these commands separately and
check each exit status before using the output.

```sh
btrfs subvolume list -p -u -q /mnt/top > subvolumes.txt
lvs --reportformat json -o vg_name,lv_name,lv_attr,origin,pool_lv,data_percent,metadata_percent > volumes.json
zfs list -H -t filesystem,volume,snapshot -o name,type,origin,mountpoint > datasets.tsv
```

Pass any combination of the three reports. Review names and origins in
the text report, the TUI's Storage tab, or the JSON `storage` array.

```sh
./stageplan --btrfs-report subvolumes.txt --lvm-report volumes.json backup.tar
./stageplan-tui --tui --zfs-report datasets.tsv backup.tar
./stageplan --json --zfs-report datasets.tsv backup.tar
```

The [snapshots library](../../snapshots) reads UTF-8 reports up to 4 MiB
each. It distinguishes a nested subvolume from a snapshot's source,
shows thin pool usage separately from volume usage, and identifies ZFS
clone origins. Review warnings about missing origins and capacity.
Reports can be stale or incomplete. Stageplan cannot establish that a
snapshot belongs to the backup or destination. It never imports a pool,
activates an LV, selects a rollback point, or changes a volume.

The Btrfs and LVM fixtures come from disposable Maize guests. The ZFS
fixture models the [OpenZFS listing format](https://openzfs.github.io/openzfs-docs/man/master/8/zfs-list.8.html).
Live ZFS recovery still needs a guest test.

## Installer direction

**Awaken** is the planned guided installer for Gentoo. It will use
gentooling to review a stage3 installation or a stage4 restore before
writing to disk. Stageplan remains a standalone, read-only review tool
for anyone who wants to inspect an archive or storage report independently.
