# Gentooling

This Go library serves Arise, Maize, Awaken, and independent consumers.
Keep shared facts and parsing here. Leave prompts, repair decisions, and
application-specific defaults to callers.

- Check the root package for package and dependency semantics. See
  `hardware/`, `modalias/`, `storage/`, `initramfs/`, and `stage/` for
  system inspection. Prefer a fixture-driven API alongside live probes.
- Preserve the difference between absent, unknown, and explicitly disabled.
  Test incomplete or inconsistent input, including systems without udev
  and roots mounted somewhere other than the running system.
- For PMS work, identify the EAPI and relevant specification requirement.
  Add reusable cases under `pmscheck/` where appropriate. Keep comparisons
  with other implementations separate from the expected result.
- Check public behavior from a caller's perspective. See
  `api_external_test.go` and `examples/`. When a change affects several
  tools, test the affected callers against the local module and report
  which versions were exercised. Keep machine-local paths out of go.mod.

## Testing standard

- Add or update tests for every behavior change. For a bug, reproduce it
  with a failing regression test before the fix when practical. Check that
  it fails for the reported reason, then rerun the same test after the fix.
- Test observable results and side effects. Derive expectations from an
  independent example, specification, or invariant. Include a success,
  a meaningful boundary, and a failure where relevant.
- Choose coverage by risk. Use focused unit tests for rules and integration
  tests at the boundaries they cross. For critical guards, try removing or
  inverting the guard in a disposable copy and confirm a test catches it.
  Preserve a minimal reproducer for any property or fuzz failure.
- Never weaken assertions, regenerate expectations blindly, or hide skipped
  or failing checks. Report commands run, passes, failures, blocked checks,
  and material gaps. For docs-only changes, validate affected examples,
  paths, and references. No new behavior tests are needed.

## Choose checks for the change

- **Public contracts.** Test from an external package. Compile an affected
  caller and check return values, error classification, and whether inputs
  changed. For serialized data, check field names, types, and absent versus
  empty values against the documented format.
- **Parsing and comparison.** Pair accepted and rejected examples around
  each changed boundary. Test ordering for antisymmetry and transitivity.
  Try malformed, oversized, and truncated inputs. For portable PMS cases,
  record the expected result and section per applicable EAPI, then run
  `go run ./cmd/pmscheck` for operations it covers. See
  `cmd/pmscheck/README.md` for exporting cases to independent adapters.
- **System probes.** Use a synthetic root with known contents. Remove a
  parent device, introduce a cycle, or change a mount during inspection.
  Assert incomplete evidence cannot turn into an unused-disk verdict.
  Check the fixture does not silently fall back to the host.
- **Concurrency.** For caches, compare cold and warm results after a single
  input changes. Exercise concurrent readers and invalidation under the
  race detector.

Run `make test` for normal tests, race tests, and vet. Report any affected
downstream consumers you could not exercise.
