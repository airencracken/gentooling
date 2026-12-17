# Portable PMS checks

Run from the Gentooling checkout. Go 1.24 or later is enough. No Gentoo
installation, package tree or Python runtime is required.

```sh
go run ./cmd/pmscheck
go run ./cmd/pmscheck -eapi 8 -op use-match
go run ./cmd/pmscheck -op license-files -export > license-files.jsonl
go run ./cmd/pmscheck -export > cases.jsonl
go run ./cmd/pmscheck -- /path/to/your-adapter
```

The [curated examples](identity.json), [generated boundaries](boundaries.go),
[dependency tables](dependencies.go) and [group tables](groups.go) cover
names, CPV syntax, versions, ordering, selected version operators, slot
and USE constraints, REQUIRED_USE and LICENSE.
The runner checks every ASCII byte in three positions per applicable name
grammar, 65,537-character names, 5,000-digit numbers and long component lists.
The same rules recur across editions. Eclass names are checked only for
PMS 9. Section numbers in the export follow each edition.

The suite targets [PMS 7](https://projects.gentoo.org/pms/7/pms.html),
[PMS 8](https://projects.gentoo.org/pms/8/pms.html) and
[PMS 9](https://projects.gentoo.org/pms/9/pms.html). Its scope excludes
resolver policy, ebuild execution, installed records, merging and recovery.
Passing it cannot certify an entire package manager.

## EAPI headers

Use the [24 prefixes per edition](../../pmscheck/eapi.go) to compare
header extraction without running ebuild code. The input is the exact
source text including line endings. Report the first eligible assignment
or `0` under §7.3.1. Extraction and name validation are separate. For
example, `EAPI=+9` yields `+9` even though it fails the `eapi` name check.

```sh
go run ./cmd/pmscheck -op eapi-header -export > headers.jsonl
go run ./cmd/pmscheck -cases headers.jsonl
go run ./cmd/pmscheck -op eapi-header -- python3.14 -I -B cmd/pmscheck/eapi_reference.py portage
go run ./cmd/pmscheck -op eapi-header -- python3.14 -I -B cmd/pmscheck/eapi_reference.py pkgcore
```

The optional comparisons report differences with a nonzero exit.
The adapter reports `rejected` if pkgcore raises a metadata exception.

For Go readers, `gentooling.ReadEbuildEAPI` accepts an `io.Reader` and
defaults to 0. `gentooling.EbuildHeader` keeps an absent or empty value
as `""`. Use `gentooling.LookupEAPI` for exact capabilities.
The [Go audit](../../pmscheck/eapiaudit/audit.go) follows typed assignments,
function values, closures, interface calls, bound methods and returns.
Pass imported packages explicitly to `eapiaudit.Check`. It tracks individual
record fields and constant map keys, including fixed lists of keys in
range loops. It reports ordering, numeric conversion and common string
normalization calls. A direct blank-field check preserves the input.
Run `go test -count=1 ./pmscheck/eapiaudit` for the mutation fixtures.

This is a source review aid. Results depend on the selected build tags
and recognizable identifier sources. Nested containers, reflection,
pointer aliases, method expressions and shell programs need separate
review. Multiple calls to one function can share a result path.

## Repository layout

Run `go run ./cmd/pmscheck -op tree -export > tree.jsonl` and replay
with `go run ./cmd/pmscheck -cases tree.jsonl`. The [18 layouts](../../pmscheck/tree.go)
per edition cover source discovery, linked directories and files, an
intermediate link before `..`, category lists, masters and repository EAPIs.

Each `tree` request starts with a case name. Split each remaining string
at its first two colons. Create `file:path:contents` and `link:path:target`
under a private empty directory, preserving relative link targets. Use
only trusted fixtures. The runner accepts exact catalog inputs for replay.
The selected tree is `repo`. If present, `master` supplies categories.
Scan the tree and look up `cat/pkg` directly. Both must find the same
versions in these examples. Report `unsupported` for an unsupported tree
or master, otherwise `eapi=N` followed by sorted CPVs separated by single
spaces. N is the selected repository's top-level EAPI, defaulting to 0.

Go callers can use `pmscheck.TreeCases(api)` and `pmscheck.MakeTree(api, tc.Args)`.
Remove the returned directory after the test. `RepositoryFiles.OpenRecipeTree`
exposes the reader independently of the corpus. Supply an open `os.Root`
for a mounted target to allow relative links within it and reject escapes
and absolute links. The zero value follows host links normally.

## Profile stacking

The [Go corpus](../../pmscheck/profile.go) supplies 114 independent examples
per EAPI for PMS §5.3.1. Call `pmscheck.ProfileCases()` from another Go test,
or export the same 342 cases and replay them with a JSON Lines adapter.

```sh
go run ./cmd/pmscheck -op profile-stack -export > profiles.jsonl
go run ./cmd/pmscheck -cases profiles.jsonl
go run ./cmd/pmscheck -cases profiles.jsonl -- /path/to/adapter
```

For `profile-stack` the first two arguments give the comparison mode
and variable name. Each remaining argument is one parent-first
`NAME=value` layer. Split at the first equals sign and put the value in
double quotes in `make.defaults`. Append `OBSERVED="$NAME"` to the final
file, substituting the requested variable name. Read profiles as data.
Never execute assignment strings in a shell.

Return the observed string prefixed by `value=`, including for an empty
assignment. In `literal` mode retain the exact text. In `tokens` mode
split on whitespace, sort the tokens lexically and join with single
spaces. Keep duplicates. For example,
`["tokens","USE","USE=-* a b","USE=-a c"]` expects `"value=b c"`.

To compare the value read *at substitution time* with the optional
[reference adapter](profile_reference.py), use the built-in inputs.

```sh
go run ./cmd/pmscheck -op profile-stack -- python3.14 -I -B cmd/pmscheck/profile_reference.py portage
go run ./cmd/pmscheck -op profile-stack -- python3.14 -I -B cmd/pmscheck/profile_reference.py pkgcore
```

The adapter uses temporary repositories. Differences give a nonzero exit.
The corpus tests the value visible to a later assignment. Gentooling
uses the current incremental list for substitutions. A standalone
`$USE` or `${USE}` in an assignment to USE already supplies the inherited
list. Gentooling preserves literal repeats, explicit repeated references
and embedded substitutions such as `${IUSE_IMPLICIT}b`. PMS §5.2.4 and
§5.3.1 describe expansion and stacking separately. This interaction is
an interpretation. A disagreement here alone does not establish a PMS
violation or a different set of enabled package flags.

## Connect another implementation

The runner starts the adapter once. Read UTF-8 JSON objects from standard
input, one per line, until EOF. Each request has the following form.

```json
{"id":1,"eapi":"7","op":"category","args":["_"]}
```

Write one JSON object per line in request order. Copy the integer ID.
The answer is always a **string**. Send diagnostics to standard error.

```json
{"id":1,"got":"true"}
```

| Operation | Arguments | Answer |
|---|---|---|
| `category`, `package`, `slot`, `use`, `repository`, `eclass`, `license`, `keyword`, `eapi` | One bare name. Check spelling, independent of EAPI support or local configuration. A slot is one component. | `true` or `false` |
| `eapi-header` | Ebuild source prefix | Extracted identifier or `0` |
| `tree` | Case name and filesystem records | Repository EAPI and CPVs, or `unsupported` |
| `profile-stack` | Comparison mode, variable name and parent-first assignments as described above | `value=` followed by the observed value |
| `cpv` | One category/package-version, without operators, slots or qualifiers | `true` or `false` |
| `version` | One version string, optionally including a revision | `true` or `false` |
| `compare` | Two valid versions, left then right | `-1`, `0` or `1` |
| `match` | A version constraint on cat/pkg and a candidate version | `true` or `false` |
| `source-atom` | One unblocked source dependency on cat/pkg, outside any-of and PDEPEND. Assume every caller flag is declared. Check syntax only. | `true` or `false` |
| `slot-match` | An atom (possibly with a recorded binding) and the raw SLOT of cat/pkg-1 | `true` or `false` |
| `use-match` | An atom, the provider's referenceable flags, enabled provider flags and enabled caller flags. Each flag list is space-separated, with `""` for none. The provider is cat/pkg-1 in slot 0. | `true` or `false` |
| `required-use-syntax`, `license-syntax` | Expression and space-separated IUSE_EFFECTIVE names. Validate all branches, including inactive ones. | `true` or `false` |
| `required-use` | Valid expression, IUSE_EFFECTIVE names and enabled flags | `true` or `false` |
| `license-files` | Valid expression, IUSE_EFFECTIVE names and available license filenames. Every referenced name must exist, even in an inactive branch or an unselected alternative. | `true` or `false` |
| `license-match` | Valid expression, IUSE_EFFECTIVE names, enabled flags and accepted license names. An empty last argument explicitly accepts none. | `true` or `false` |

For `license-files`, `["|| ( MIT a? ( BSD ) )","a","MIT"]` must return
`"false"`. The inventory lacks `BSD`. This tests [PMS section 7.3](https://projects.gentoo.org/pms/9/pms.html#x1-640007.3)
token correspondence. Filesystem precedence, readability and completeness
of the license text need separate repository tests. In Go, call
`ParseLicense` and iterate `expr.Names()` to check your own inventory.

Lists are space-separated. No group expansion or repository lookup is needed.
For example, `["cat/pkg[!x?,y(+)]","x","x",""]` must return `"false"`.
The caller has `x` disabled, so the provider must too. The missing `y`
gets its enabled default. Every requirement must match.

Keep arguments as strings and allow input lines over 64 KiB. IDs identify
one run and can change as new tests are added. The export adds `section`
and `want` for use in other test frameworks. Live requests omit both.
Missing, extra, malformed or misordered replies, wrong answers and a
nonzero exit status fail the run.

## Replay your own cases

Save an export and use `-cases` to compare a different implementation
against those recorded answers. Use the same format for local regression
cases. Keep the positive integer IDs strictly increasing. Different
records can have the same arguments, for example when sampling a tree.

```sh
go run ./cmd/pmscheck -op required-use -export > choices.jsonl
go run ./cmd/pmscheck -cases choices.jsonl -eapi 8 -- ./your-adapter
```

The supplied file replaces the built-in cases for that run. The runner
checks the record format before filtering. It cannot verify the origin
or correctness of supplied expectations. Keep those results separate
from checks against the built-in tables.

## Compare a single operation

Use `-op` to start with one operation. Add `-eapi 7`, `-eapi 8` or
`-eapi 9` to limit a run or export to one edition. A selection without
cases fails. Filtered IDs can have gaps. The optional Python adapter needs
the chosen manager's Python library. Run from the Gentooling checkout.

```sh
go run ./cmd/pmscheck -op match
go run ./cmd/pmscheck -op match -- python3 cmd/pmscheck/reference.py portage
go run ./cmd/pmscheck -op match -- python3 cmd/pmscheck/reference.py pkgcore
```

A rejected valid constraint produces `"rejected"` and counts as a
mismatch. The runner reports all mismatches and exits nonzero. An adapter
crash or incomplete response fails the run separately.

### Version operators

These commands check 20 distinct constraints under each of three EAPIs.
In the December 15, 2026 sample, Gentooling and Arise matched all 20 in
each edition. Portage 3.0.82.2 and pkgcore 0.12.47 matched 16 each. Here
are all distinct disagreements. Every row expects a match.

| Constraint on cat/pkg | Candidate | Portage | pkgcore |
|---|---|---|---|
| `=cat/pkg-1.010*` | `01.01_rc1` | false | false |
| `=cat/pkg-1_p01*` | `1_p1_rc` | false | false |
| `=cat/pkg-1-r0*` | `1` | false | false |
| `~cat/pkg-01.010` | `1.01-r4` | false | true |
| `~cat/pkg-1-r1` | `1-r8` | true | rejected |

The expected answers apply [the PMS operator rules](https://projects.gentoo.org/pms/9/pms.html#x1-820008.3.1)
with §3.3 component comparison. A wildcard stops comparison at the last
specified component. Numeric suffixes compare as integers, an absent
revision equals zero and tilde ignores revisions on both sides. These
examples deliberately probe edge cases. They measure only the selected
constraint APIs and cannot rank overall conformance.

### Dependency constraints

```sh
go run ./cmd/pmscheck -op use-match -- python3 cmd/pmscheck/reference.py portage
go run ./cmd/pmscheck -eapi 9 -op slot-match -- python3 cmd/pmscheck/reference.py pkgcore
```

The same sample gave these counts **per edition**. Each cell counts
answers matching the tables. The optional adapter uses Portage's
`match_from_list` and pkgcore's `atom.match` with synthetic packages.
USE comparisons require `_emerge.Package` and `pkgcore.package.mutated` in
the respective Python installations.

| Operation | Cases | Gentooling | Arise | Portage | pkgcore |
|---|---:|---:|---:|---:|---:|
| `source-atom` | 47 | 47 | 47 | 45 | 45 |
| `slot-match` | 50 | 50 | 50 | 50 | 50 |
| `use-match` | 826 | 826 | 826 | 826 | 771 |

Both generic Python parsers accepted `:2/3=` with and without `[x]`.
This binding belongs in recorded metadata. A later validation step
may still reject it in an ebuild.

The 106 single-flag cases cover six forms, both caller states, three
provider states and both defaults or none. Two inactive conditions on
missing flags without defaults are left unscored because preflight
declaration checks and matching after conditional expansion differ.
The 720 pairs exercise every ordered pair of forms, on the same flag
and on independent declared flags, across all caller and provider states.

Five pkgcore differences involved missing declarations. The other 50
involved two disabled requirements with exactly one provider flag enabled,
for example `cat/pkg[-x,-y]` with `x` enabled. These counts apply to
the particular library calls above. No ebuild was sourced or installed.

### Repository license inventories

Run `-op license-files` to check 132 hand-specified inventory decisions.
Gentooling, Arise, Portage 3.0.82.2 and pkgcore 0.12.47 matched all 132
on December 16, 2026. The adapters use Portage's `use_reduce(matchall=True)`
and pkgcore's `find_cond_nodes` with unconditional terms included.

To add local examples, the [generator](license_inventory.py) needs Python
with Portage. Once exported, the JSON Lines file works offline. Your adapter
only sees the expression, referenced flags and a list of available names.

```sh
python3 cmd/pmscheck/license_inventory.py /var/db/repos/*/metadata/md5-cache > local.jsonl
go run ./cmd/pmscheck -cases local.jsonl
go run ./cmd/pmscheck -cases local.jsonl -- /path/to/your-adapter
go run ./cmd/pmscheck -cases local.jsonl -- python3 cmd/pmscheck/reference.py pkgcore
python3 -B -m unittest discover -s cmd/pmscheck -p 'test_license_inventory.py'
```

For each distinct EAPI and expression, the generator uses Portage's tokens
to make one complete inventory and one copy per missing name. It treats
all referenced flags as declared. The comparison and optional integration
test above need pkgcore. The local run yielded 2,943 complete and 13,002
incomplete inventories. All four agreed. These are differential checks
with Portage as the source of names. No repository files are changed.

## Conditional groups

Run `-op required-use` or `-op license-match` to compare valid expressions.
The optional Python adapter uses Portage's `check_required_use` and
`LicenseManager.getMissingLicenses` and pkgcore's evaluated dependency
sets and domain license filter. The latter comparison supplies identical
accepted names, independently of local settings. Portage's license
method takes no EAPI argument. The two syntax operations are separate
and require an adapter that checks declarations.

On December 16, 2026 these were the counts matching the tables across
EAPIs 7, 8 and 9. The [USE tables](../../pmscheck/use.go) vary five flags across eight
expressions and three operators. An additional 24 controls per edition
remove the parentheses around `a? ( b )` in `( a? ( b ) ) c` and vary
`a b c`. The first 16,870 exported cases keep their IDs. License cases
vary two USE flags and acceptance of three license names.

| Operation | Cases | Gentooling | Arise | Portage 3.0.82.2 | pkgcore 0.12.47 |
|---|---:|---:|---:|---:|---:|
| `required-use` | 2,376 | 2,376 | 2,376 | 2,280 | 2,076 |
| `license-match` | 768 | 768 | 768 | 732 | 708 |

For Go tests, combine `pmscheck.UseChoices()` and `pmscheck.DirectUseChoices()`.
`Matched` gives the expected number of matching immediate children.
With only `c` enabled, `^^ ( a? ( b ) c )` has one match and
`^^ ( ( a? ( b ) ) c )` has two. With no flags enabled the counts
are zero and one. Only the direct inactive conditional drops out.

The [immediate-child rule](https://projects.gentoo.org/pms/9/pms.html#x1-780008.2.3)
matters for `|| ( ( a? ( MIT ) ) BSD )`. When `a` is off, the explicit
conjunction is satisfied. Both Python libraries required BSD in that
case. In `|| ( a? ( MIT ) BSD )` the disabled conditional itself is a
direct child, so BSD is required. These examples are chosen to reveal
differences. They do not measure how often these shapes occur in a tree.

## Profile selection and stable USE rules

`go run ./cmd/pmscheck -op profile-policy -export` emits 25 disposable
two-repository cases each for 7 and 8, and 26 for 9. The 22 new cases
follow all 17,065 existing IDs. They exercise exact line removal in
`package.use` and its mask, force and stable variants. A removal drops
all earlier copies in that file. A later copy or a different flag list
on the same atom survives.
The first three arguments are the case name, KEYWORDS and IUSE for
`cat/pkg-1:0::gentoo`. Remaining arguments use the same file and link
records as `tree`. Configure repositories `base` and `gentoo` at their
respective directories below the temporary root and select the supplied
`etc/portage/make.profile` link. The Go helper `pmscheck.MakePolicy`
accepts only exact catalog entries and returns a directory owned by the
caller. Remove it after each test.

Report `reject` for an unsupported profile EAPI. For an accepted version,
report the ordered system set, whether a stable keyword is required and
the sorted enabled flags within the supplied IUSE. For example,
`system=cat/base,cat/leaf stable=true use=base,drop,forced,restored,stable`.
Compare all 76 results with `go run ./cmd/pmscheck -op profile-policy -- /path/to/adapter`.

## Phase environments

Export the separate executable corpus from the Gentooling checkout.

```sh
go run ./cmd/pmsenv > environments.jsonl
```

Each line describes one of 24 independent probes. The exporter never
sources an ebuild. To test a package manager, use a disposable root with
a minimal amd64 profile. Set its `eapi` file to `profile_eapi` and start
`make.defaults` with `ARCH="amd64"`, `USE_EXPAND_UNPREFIXED="ARCH"`,
`USE_EXPAND_IMPLICIT="ARCH"` and `USE_EXPAND_VALUES_ARCH="amd64"`.
Append `defaults`. Write `ebuild` to `app-misc/state-probe/state-probe-1.ebuild`
and each `eclasses` value to `eclass/NAME.eclass`. Run setup, unpack,
prepare, configure, compile and install into a private image. Never merge it.

Require exit status zero and the six `PMS_ENV_PHASE` lines in order,
followed by one `PMS_ENV_OK`. A failed assertion names the affected
setting. Keep setup failures separate from assertion failures.

## Installed environments

Export one PMS §9.1 case per EAPI with `go run ./cmd/pmsstate > state.jsonl`.
The exporter writes JSON Lines and runs no package code. For each record
use a fresh disposable amd64 root with a writable `var/tmp` under EROOT.

1. Put the first ebuild and its eclass at the named repository paths.
   Leave the `current_only` variables unset. Install probe-1 from source or
   install a binary built from that recipe.
2. Remove both files from the repository. Keep the installed database intact.
   Add `current_only` to the manager's current package settings. Verify the
   manager actually passes these to a fresh build before claiming isolation.
3. If supported, invoke the installed `pkg_info` twice. Each should print
   `info_line`. Configure the installed package once.
4. Add the second recipe and upgrade to probe-2 using the same install mode.
   Compare `var/tmp/state-trace` under EROOT with the expected string and
   check that `usr/share/payload` now contains `2` followed by a newline.

The trace tests saved functions, package identity and the handoff from
`pkg_prerm` to `pkg_postrm`. Record skipped optional hooks separately.

## Source phase working directories

Run `go run ./cmd/pmscwd > cwd.jsonl` for 13 cases per EAPI. The exporter
runs no package code. Use a disposable amd64 profile with tests enabled
and a fresh `app-misc/state-probe-1` per row. Install any supplied
eclasses and stage the named archive locally when present. Do not fetch.

Run only the specified phase after environment setup. Leave the default
`S` path absent, make it a regular file, or create the directory as
specified by `source`. Put the supplied Makefile in `WORKDIR` and also
in `S` when it is a directory. Require a single `PMS_CWD` line with
the expected absolute directory and successful completion. For `reject`,
require an explicit source directory error and no marker. Record the
command exit code separately.

## Block operators

Run `go run ./cmd/pmsblock > blocks.jsonl` for one independent scenario per
line. Start each with a single root, empty world and system sets and
`cat/lib-1:0` installed. Make that recipe and the optional `library_versions`
(each `version:slot`) available. Add `cat/app-1:0` with `expression` in
`field`. Use the row's EAPI throughout. Leave all other dependencies empty
and all other packages unavailable.

Request `cat/app` with deep updates enabled. Compare `expect` with the
chosen action on the installed library. `keep` leaves it in place, `upgrade`
replaces it in the same slot, `remove` uninstalls it and `reject` refuses
the transaction. These are reference solver choices. Other safe plans
can satisfy the PMS. Inspect the selected alternative and final installed
set independently. For `absent_before` check that the old version is gone
before the requesting package enters that phase. An omitted deadline
permits overlap during the transaction.

## Standalone removal

Run `go run ./cmd/pmsremove > removal.jsonl`. Use a fresh disposable
native system for each row, with the same host and target. Install the
two included recipes, `app-misc/pms-tool` first, then `app-misc/pms-client`.
Check that the trace in `var/tmp/pms-removal-trace` records two successful
installer calls. If `remove_tool` is true, unmerge the tool now. In a
separate transaction unmerge the client. Compare all four trace lines
with the row, including the final newline, and confirm the client record
and payload are gone.

The two install hooks require the executable. Both removal hooks query
the host database and run the tool only when present. A missing provider
is different from a provider with a broken executable. The fixture fails
on the latter. EAPI 7 has no IDEPEND.

## Interrupted replacements

Run `go run ./cmd/pmsretry > retry.jsonl`. Use a new disposable native
root per row. Install the previous recipe, then update to the incoming
version with tests enabled. Allow both recipes to append to `trace_path`
under the target root. Keep this file outside the installed payload.

Pause after the shell worker for `stop_after` returns, before the manager
moves on. Check that a competing package writer cannot acquire the same
target, host or SDK while an unrelated writer can proceed. Kill the manager
and compare the trace with `phases` up to and including that phase. The
removal hooks belong to version 1. The other hooks belong to version 2.

Inspect the journal, installed files and package records before retrying.
For an entirely new build attempt, compare only newly appended lines
against the full sequence. Never assume an interrupted transaction requires
reinstalling the package. The PMS limits invocations within a build process.
The manager determines how to handle an uncertain commit.

## Source downloads

Run `go run ./cmd/pmsfetch > fetch.jsonl`. Each line describes one
independent case. Start an HTTP server on loopback and replace `{server}`
with its base URL. Return the literal bytes from `responses` for each
matching request path including its query. Return 404 for other requests.

Build Manifest DIST records from `manifest_bytes` using byte lengths
and SHA512. Start a fresh DISTDIR with just `initial`. Configure the
implicit mirror, thirdpartymirrors, ARCH, USE and ebuild metadata from
the case. Record requests, outcome and the resulting files.

- `ok` requires verified files matching `files`.
- `manual` requires user input. `failure` means no source provided
  verified bytes. Neither may publish a failed download.
- `invalid` probes rejection of selective prefixes before EAPI 8,
  including in an inactive branch. This is a metadata validation check.

The reference trace uses Gentoo's filename-hash layout followed by flat
paths, then the origin. Implementations may choose other mirror policies,
orders and retry counts. Compare allowed destinations, exact URI paths,
renames and final bytes independently of those choices. For explicit
mirrors, preserve the source path even when saving under a new name.

## Phase variable scopes

Run `go run ./cmd/pmsvars > variables.jsonl` for 16 observations per
EAPI. Use a source package, source it for `pkg_setup` to sample `global`,
then sample each named function on entry. Exercise `pkg_nofetch` and
the standalone package hooks separately. No binary package is assumed.

- `exported` names must be defined and identical in the shell and a child.
- `shell_only` names must be defined in the shell and absent from the child.
- `optional` lists replacement variables that may be absent. When present,
  check the transaction value and the EAPI export rule (shell only in 9).
- `inaccessible` names must be absent from both observations.

Distinguish empty strings from unset names. Supply expected paths, package
identity, distfiles and transaction values from the harness. Inspect path
strings without touching phase-restricted directories. Ignore unlisted
names, including removed `AA`, `KV`, `PORTDIR` and `ECLASSDIR`.
PMS §11.1 specifies where values have meaning. It permits additional
variables outside those scopes.

## Package moves across roots

Run `go run ./cmd/pmstransitions > transitions.jsonl`. Each line contains
one source recipe, a repository update file and the expected post-move
identity. Run each case twice in fresh disposable roots.

1. Use amd64 as an implicit architecture, enable `selected` and disable
   `other`. Install from source for the first trial. For the second, build
   a binary without installing it, then install that binary into a different
   root with the same Prefix. Do not transfer the builder's repository.
2. Remove the original source recipe. Reverse the profile flags, apply
   the supplied updates in order and verify `result_cpv`. Repeating the
   update should leave no pending moves.
3. Run `pkg_info`, `pkg_config` and a normal unmerge. Each installed
   hook must emit `trace_prefix` followed by a space and the function
   name. The last identity in the prefix is the exported build-time value.

For shell replay with `cmd/pmsstate`, the install and info hooks also
print `STATE_ID` with the current category/PF, PN, P, PV, PR and PVR.

## Alternating managers

Export `go run ./cmd/pmshandoff > handoff.jsonl`. Each row pairs two
managers for one EAPI. Use a fresh disposable Gentoo guest per row with
an empty world and VDB, amd64, USE `selected` and CONFIG_PROTECT `/etc`.

1. Install the supplied recipe as `app-misc/handoff-1` with `first`.
   Edit `/etc/handoff.conf`. Upgrade to 2 using `second` and downgrade
   to 1 using `first`. Use the same recipe for both versions. After each
   transaction run the other manager's configuration hook.
2. Move both recipes to `app-test/moved-handoff`, rename their files
   and apply the supplied repository update with `second`. Verify the
   moved world entry and VDB record. Run configuration with both tools.
3. Unmerge with `second`. The world entry, payload and installed record
   should disappear. The local edit should survive.

Check `/var/tmp/handoff.trace` after each step. Its columns are the hook,
current CPV, original build CPV and bracketed replacement value or `config`.
An absent replacement variable prints `[unset]`. Compare observations
separately from the PMS verdict. Only run trusted recipes in isolated guests.

For pkgcore, use `go run ./cmd/pmshandoff -pkgcore`. Invoke `pmerge` for
its installs and removals, `pquery -I --cpv` for queries and `pconfig package`
for configuration. Arise applies the move in both directions. Record the
configuration exit status separately from the observed hook trace.

## Selected table values

Download `pms-cells.tsv` from the Arise compatibility page. Keep the
edition, table number, row and column as the key. Record one JSON object
per value from your own probes. For example, a banned command that
aborts a build even when its exit status is ignored yields

```json
{"eapi":"8","table":"12.3","row":"EAPI","column":"hasq","value":"Yes","kind":"observed"}
```

Use `permission` for a relaxed requirement and `inactive` for a variable
removed in this dialect. Record the table spelling including footnote
numbers. Run `go run ./cmd/pmstables pms-cells.tsv < observations.jsonl`.
Missing, duplicate, extra and conflicting values fail. The checker validates
the comparison. The producer must verify the underlying behavior and the
reason for any exception. Use `pmscheck.TableValues.Check` for one probe.

## Saved profile values

Run `go run ./cmd/pmssavedprofile > profiles.jsonl`. Use each recipe as
`app-misc/probe-1` in an empty temporary root with `build_defaults`
appended to the profile. Compare `usr/share/probe/profile` in the image
with `initial`. For a source install, switch to `current_defaults` before
unmerging. For a binary install, use a separate root with those defaults
from the start. Compare `profile-trace` below EROOT after removal with
`trace`. The last hook also checks a value exported in the preceding hook.
