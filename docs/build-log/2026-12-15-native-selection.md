# Native affected selection and release checks

The Go walk counted other linked checkouts against one hidden directory budget.
It could stop between a package and its module manifest, assign the package to
the wrong module and force a full plan. Giving each tree another budget preserved
the unnecessary reads. Parallel walks still did extra work. The final approach
keeps the manifest but skips independently registered copies under the conditions
in AFP-V0-008. Unknown membership preserves the bounded walk. Independent review
identified dependent modules, stale registrations and case aliases as risks.
The guards and negative controls in TestHiddenLinkedCheckout_AFPV0008 cover these
boundaries. Roll back by removing the checkout exception and restoring the
original cache path.

For AFP-V0-9989 the exact root documentation link can be proved from the tree
and blob ID. TestAffectedHeadDocumentationAlias_AFPV09989 compares the result
with a clean checkout and rejects missing and escaping targets. Roll back by
refusing all symlinks before clone.

For UPD-V0-009 the published Core release entry declares a numeric build.
Independent review caught a difference between the per-binary and aggregate
checksum sources. TestCoreEntryMustBindApplyChecksum_UPDV0009 exercises the
aggregate used by apply and rejects ambiguous metadata. Live check reported
installed 220 ahead of release 204. UPD-V0-367 distinguishes a 404 from an
authenticated inventory with zero releases. Both leave freshness unknown.
No installation, lifecycle transition or publication was tested. Rollback
restores the version comparison and original inventory diagnostic.

## Local measurement

On a shared arm64 Mac with Go 1.27.4, compare the base at 8b0bb20f0 with the
candidate using the same Go cache. A disposable module contains 16 independent
packages with one addition test each. Two ignored linked checkouts under a
single dot directory each contain 10,000 extra empty files. Reverse the order
of the operands in one package. Use corvint test with the original commit as
base and Go result caching disabled. Exclude one warm-up per binary and
alternate the first binary over six pairs. Require the changed test to pass
on every run. A comment-only pilot did not execute the test and was discarded.

Median elapsed time was 1,139.5 ms before and 1,102.5 ms after. The Go invocation
fell from 381.5 ms to 230 ms. The narrowed run exercised one test and the full
run exercised 16. These are fixture measurements, not a quiet-host baseline.
The live consumer probes removed five and six spurious Go packages respectively.
The initial uncached planning runs were slower with narrowing enabled. The
narrowed verdict requires independent Go qualification. Retain the shell and
TypeScript full suites and all unknowns. No full-gate speedup is established.
