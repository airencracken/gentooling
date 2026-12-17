# Compatibility

Gentooling follows semantic versioning.

Before version 1.0, a minor release may make an incompatible API change when a
real consumer demonstrates that the existing contract is unsafe or
insufficient. Patch releases remain backward compatible within their minor
series.

Incompatible minor releases will document migrations. Stable issue codes,
sentinel errors, serialized field meanings, and integrity guarantees are
treated as API contracts. Consumers should use `errors.Is` and `errors.As`
rather than matching error or issue messages.

Deprecated APIs will normally remain for at least one minor release unless
retaining them would preserve unsafe behavior.

Atom parsing, version comparison, ordinary no-match behavior, deterministic
USE decision ordering, and USE evidence precedence are public compatibility
contracts. Package stability is explicit consumer input; Gentooling does not
silently infer accepted keyword policy.

World and system selections are sorted by their rendered value. Duplicate
world entries are collapsed. Snapshot consistency means shared VDB/world locks
were held and two complete observations agreed; it does not claim that
administrator configuration files participate in Portage's transaction lock.

Visibility outcomes, stability, effective keyword ordering, mask/unmask
precedence, and evidence ordering are public contracts. An empty matching
`package.accept_keywords` rule means the host testing keyword. Explicit command
environment `ACCEPT_KEYWORDS` resets disk policy before applying its values.

Repository locations are interpreted relative to explicit `SystemPaths.Root`,
and discovered repositories are ordered masters before children. Snapshot
consistency modes are validated public evidence: locked mode never degrades to
lockless mode implicitly.

Kernel requirements are conservative evidence. Static requirements and dynamic
shell expressions are separate public contracts; Gentooling does not execute
ebuild or eclass code to convert dynamic evidence into a claim. Kernel-module
rebuild state is evaluated only against an explicit target release.

Candidate visibility and USE evaluation performed through `SystemSnapshot` is
bound to the candidates and policy retained in that stabilized snapshot. It
never performs an implicit live repository lookup.

For EAPIs 7–9, `SystemSnapshot.EvaluateCandidate` checks `REQUIRED_USE`
after applying USE policy. Unmet and invalid constraints give
`required_use_masked` and `invalid_required_use` respectively. If a keyword
or package mask already applies it stays primary. Examine the `required-use`
evidence for the expression and reason. Decisions include referenced implicit
flags while the candidate's declared USE stays unchanged.
`EffectiveConfig.EvaluateVisibility` alone checks only masks and keywords.
A user or command assignment to a prefixed USE_EXPAND group replaces the
earlier choices for that group. An empty assignment clears it. Profile
defaults still accumulate across layers.

## Identity parsing changes

Callers should handle `ErrInvalidData` for dotted package names, leading
plus signs in package names, package or repository names ending in a version,
and USE names starting with punctuation. A trailing hyphen is legal in
a package name. Do not split an identity at the first hyphen followed by
a digit. Use `ParsePackageID` to get both fields.

Version constraints now use component comparisons. For example, `5.2*`
can match `5.2.1` and excludes `5.22`. Tilde ignores the revision and
compares the base using PMS ordering. Use `Compare` for comparisons,
including revisions larger than an int. `RevisionText` preserves leading
zeros and returns `"0"` for an omitted revision.

On a Ryzen 7 PRO 4750U with GOMAXPROCS=1, the median time to parse
`dev-libs/foo-1.2_rc3-r2` fell from 696 ns to 72 ns compared with
0f49507. A synthetic package name with 128 repeated `x-1-` segments fell
from 448 µs to 564 ns. Checking the last possible version boundary avoids
repeated scans of increasingly long prefixes.

To repeat, run `GOMAXPROCS=1 go test -run '^$' -bench BenchmarkPMSIdentity -benchtime=200ms -benchmem .`
with the same benchmark function in both trees. Alternate order, discard
one warmup per tree and compare the medians of seven samples. Timings
cover parsing one identity in memory.

## Dependency atoms in EAPIs 7–9

Use `ParseSourceAtom` for one unblocked atom in an ebuild. It preserves
repeated constraints, including `[x,x]`, and rejects repository qualifiers
and saved bindings such as `:2/3=`. The caller still checks group context,
dependency field and owner declarations. `ParseAtom` accepts saved
bindings and repository qualifiers for queries. It still rejects exact
duplicate USE tokens. Both APIs require consistent defaults per flag.

`Atom.Matches` uses `PackageID.EffectiveSubslot()` when matching a
subslot. Supply referenceable flags in `UseState.Declared`, provider
selections in `Enabled` and caller selections in `Caller`. Set a map
value to true for membership. An inactive conditional imposes no match
constraint. A missing active flag requires an explicit default.

## Conditional expressions

For EAPIs 7–9, `ParseRequiredUse` and `ParseLicense` take the expression
and a map keyed by IUSE_EFFECTIVE. A key with value false still declares
a flag. An empty map declares none. Pass nil to validate syntax alone.
Parsing checks every branch. A malformed expression returns an error
wrapping `ErrInvalidData`. Check it before using the result.

Reuse the parsed value for multiple selections. `Matches` counts only
immediate members of each group. A disabled immediate conditional is
absent. An explicit all-of group still participates when its children
are disabled. An empty selection of alternatives satisfies `??`, fails
`||` and fails `^^`. Empty parentheses in source are invalid.

`LicenseExpression.Names()` returns a caller-owned slice of distinct file
names in first appearance order. It includes every branch regardless of
USE settings. An empty expression has no file references.

`LicenseExpression.Matches` takes final per-name decisions. Resolve
local policy and check repository license files separately. The [portable
tests](cmd/pmscheck/README.md) exercise the expression rules.

## Installed metadata

Set `InstalledOptions.AcceptEAPI` to decide which installed records
to interpret. The reader strips a single final LF before calling the
filter. A rejected record has an `IssueInvalidMetadata` at the EAPI
path. Its slot, repository, dependencies and file list are never opened.
Without a filter, callers retain the previous raw inventory behavior.

## Profile inspection and comparison

Profile inspection and comparison use explicit `SystemPaths` and repository
identities. `ReadProfileDirectory` requires an absolute directory, validates its
configured or inferred repository boundary and rejects symlinked directory components below
that boundary. Active selection and repository selectors resolve directory links
inside the profiles root before calling this strict reader. Catalog entries keep
the advertised selector and the resolved directory. The catalog file can itself
be a link within the profiles root. Filesystem errors
and `ErrProfileCycle` remain discoverable with `errors.Is`. Malformed selectors,
ambiguous names and invalid policy wrap `ErrInvalidData`.

Variable traces are ordered by graph evaluation and assignment order. They retain
the expression, expansion, effective before/after values, source line and prior
defined state. `ExplainVariable` distinguishes an unassigned variable from an
empty assignment. Explanation query results own their collections. References use
prior assignments, matching `ReadEffectiveConfig`. Later assignments never satisfy
forward references. CONFIG_PROTECT and CONFIG_PROTECT_MASK stack incrementally.

Inspection lists each repository profile once. Effective configuration replays
repeated parents in order and adds the administrator's profile directory last
when a configuration root and an active profile are supplied. Its parent file
has no effect. Effective USE defaults include EAPI 9 `use.stable` and
`package.use.stable` for stable packages. Repository `package.provided` is
ignored from EAPI 7 onward. The administrator may still supply it locally.

Inspection excludes make.globals, local configuration, process environment and
package IUSE. Its explicit package evaluators require caller-supplied package
context. Profile comparisons preserve package-rule order and duplicates, normalize
set-valued policy, and retain before/after provenance for changed values. Catalog
architecture matching filters the list of available profiles.
These observations do not imply snapshot stabilization or authorize mutation.

Gentooling's typed profile results contain no application-specific schema identity
or terminal styling. Applications own their serialized report contracts.

## Repository configuration on a fresh root

`DefaultSystemPaths(root)` sets `ShippedReposConf` to the target's
`usr/share/portage/config/repos.conf`. If present, this file supplies
defaults before local `etc/portage/repos.conf` entries. Later sections
override individual keys. The reported source tracks the active location.
Leave `ShippedReposConf` empty for a standalone custom configuration.

### Profile stability

`VisibilityResult.Stable` now reports whether admitting a version requires
a stable keyword. For the literal host keyword, inspect `PackageKeywords`.
`EvaluateKeywords` accepts the ebuild tokens and the final accepted list.
In ebuild metadata `-*` leaves listed architectures intact. In user
policy it resets earlier acceptance. Profile inspection rejects unknown
EAPIs in any selected layer, including the owning repository. The graph
reader remains available for diagnosis.

For PMS 5.3.2 and 11.1, call `ProfileShellVariables` with the ebuild EAPI
and profile values before applying `ENV_UNSET`. This preserves the names of
USE expansion groups even when their controlling lists are hidden.
`ExcludePhaseVariable` handles the fixed incoming exclusions for EAPIs
7–9. Apply the profile unset list separately at startup. Preserve subsequent
ebuild exports between phases. See the [portable phase fixtures](cmd/pmscheck/README.md#phase-environments).

For installed hooks, `pmscheck.InstalledStateCases` supplies the two recipes,
eclass, configuration change and expected results. See the
[portable upgrade procedure](cmd/pmscheck/README.md#installed-environments).

For source phase entry, use `pmscheck.WorkingDirectoryCases` and the
[portable directory probes](cmd/pmscheck/README.md#source-phase-working-directories).

For weak and strong blockers, use `pmscheck.BlockCases` and the
[portable solver scenarios](cmd/pmscheck/README.md#block-operators).

For installer availability during standalone removal, replay
[`pmscheck.RemovalToolCases`](cmd/pmscheck/README.md#standalone-removal).

For replacement interruptions and invocation counts see
[`pmscheck.RetryCases`](cmd/pmscheck/README.md#interrupted-replacements).

For source downloads, restrictions and mirror selection see
[`pmscheck.FetchCases`](cmd/pmscheck/README.md#source-downloads).

For the phase-by-phase export contract, use
[`pmscheck.PhaseVariableCases`](cmd/pmscheck/README.md#phase-variable-scopes).

For category changes, package renames and ordered moves after binary
installation, replay [`pmscheck.TransitionCases`](cmd/pmscheck/README.md#package-moves-across-roots).

For alternating source installs, upgrades, downgrades, moves and removals
on a shared VDB see [`pmscheck.HandoffCases`](cmd/pmscheck/README.md#alternating-managers).

Use `ReadPkgcoreIdentity` for a trusted pkgcore VDB record with implicit
category and PF. It checks the numeric release marker, directory name,
stored recipe and any explicit identity pair without writing to the VDB.

For edition-specific table observations use
[`pmscheck.TableValues`](cmd/pmscheck/README.md#selected-table-values).
