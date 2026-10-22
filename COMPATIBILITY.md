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

Profile inspection and comparison use explicit `SystemPaths` and repository
identities. `ReadProfileDirectory` requires an absolute directory, validates its
configured or inferred repository boundary and rejects symlinked directory components below
that boundary. Active-profile loading uses the same validation. Filesystem errors
and `ErrProfileCycle` remain discoverable with `errors.Is`; malformed selectors,
ambiguous names and invalid policy wrap `ErrInvalidData`.

Variable traces are ordered by graph evaluation and assignment order. They retain
the expression, expansion, effective before/after values, source line and prior
defined state. `ExplainVariable` distinguishes an unassigned variable from an
empty assignment. Explanation query results own their collections. References use
prior assignments, matching `ReadEffectiveConfig`; later assignments never satisfy
forward references. CONFIG_PROTECT and CONFIG_PROTECT_MASK stack incrementally.

Inspection excludes make.globals, local configuration, process environment and
package IUSE. Its explicit package evaluators require caller-supplied package
context. Profile comparisons preserve package-rule order and duplicates, normalize
set-valued policy, and retain before/after provenance for changed values. Catalog
architecture matching expresses discovery filtering, not migration compatibility.
These observations do not imply snapshot stabilization or authorize mutation.

Gentooling's typed profile results contain no application-specific schema identity
or terminal styling. Applications own their serialized report contracts.
