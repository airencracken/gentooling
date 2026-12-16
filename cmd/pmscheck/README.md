# Portable PMS identity and dependency checks

Run from the Gentooling checkout. Go 1.24 or later is enough. No Gentoo
installation, package tree or Python runtime is required.

```sh
go run ./cmd/pmscheck
go run ./cmd/pmscheck -eapi 8 -op use-match
go run ./cmd/pmscheck -export > cases.jsonl
go run ./cmd/pmscheck -- /path/to/your-adapter
```

The [curated examples](identity.json), [generated boundaries](boundaries.go)
and [dependency tables](dependencies.go) cover names, CPV syntax, versions,
ordering, selected version operators, slot and USE constraints.
The runner checks every ASCII byte in three positions per applicable name
grammar, 65,537-character names, 5,000-digit numbers and long component lists.
The same rules recur across editions. Eclass names are checked only for
PMS 9. Section numbers in the export follow each edition.

The suite targets [PMS 7](https://projects.gentoo.org/pms/7/pms.html),
[PMS 8](https://projects.gentoo.org/pms/8/pms.html) and
[PMS 9](https://projects.gentoo.org/pms/9/pms.html). Its scope excludes
resolver policy, ebuild execution, installed records, merging and recovery.
Passing it cannot certify an entire package manager.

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
| `cpv` | One category/package-version, without operators, slots or qualifiers | `true` or `false` |
| `version` | One version string, optionally including a revision | `true` or `false` |
| `compare` | Two valid versions, left then right | `-1`, `0` or `1` |
| `match` | A version constraint on cat/pkg and a candidate version | `true` or `false` |
| `source-atom` | One unblocked source dependency on cat/pkg, outside any-of and PDEPEND. Assume every caller flag is declared. Check syntax only. | `true` or `false` |
| `slot-match` | An atom (possibly with a recorded binding) and the raw SLOT of cat/pkg-1 | `true` or `false` |
| `use-match` | An atom, the provider's referenceable flags, enabled provider flags and enabled caller flags. Each flag list is space-separated, with `""` for none. The provider is cat/pkg-1 in slot 0. | `true` or `false` |

For example, `["cat/pkg[!x?,y(+)]","x","x",""]` must return `"false"`.
The caller has `x` disabled, so the provider must too. The missing `y`
gets its enabled default. Every requirement must match.

Keep arguments as strings and allow input lines over 64 KiB. IDs identify
one run and can change as new tests are added. The export adds `section`
and `want` for use in other test frameworks. Live requests omit both.
Missing, extra, malformed or misordered replies, wrong answers and a
nonzero exit status fail the run.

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
