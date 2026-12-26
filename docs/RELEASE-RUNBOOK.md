# Reproducible release and recovery runbook

Ordered commands from a clean clone to a tagged release, then the rollback of a bad release.
Every step is local evidence until step 10; nothing here authorizes signing, upload or promotion,
which stay owner calls under [Public Release V0](specs/public-release-v0.md). The checks are
governed by [Stable operations V0](specs/stable-operations-v0.md) (`SOP-V0-001` to `SOP-V0-012`);
see also [archive integrity](specs/release-artifact-integrity-v0.md), the
[changelog](RELEASE-NOTES.md), [security/support policy](../SECURITY.md) and [INSTALL](INSTALL.md).

Replace `FULL_COMMIT` with the 40-hex commit being released and `X.Y.Z` with its version. Keep all
output directories outside the checkout; the reproducibility script refuses one inside it.

1. Clean clone at the exact commit; a dirty or shallow tree is not a release source.

   ```sh
   git clone https://github.com/Beamfall/corvint.git corvint-release
   cd corvint-release
   git checkout --detach FULL_COMMIT
   test -z "$(git status --porcelain)"
   ```

2. Toolchain identity. The build is reproducible only for this Go; record `go version` and
   `git --version` with the evidence.

   ```sh
   test "$(GOTOOLCHAIN=local go env GOVERSION)" = "go1.27.5"
   ```

3. Read-only readiness report. No row may be `FAIL`; a `FAIL` row names the clause to fix before
   continuing. Before promotion the `tag`, `publication` and `promotion` rows are `NOT_RUN` by
   design, `native-performance` stays `NOT_RUN` (`GOC-V0-005`, decision 0420), and `full-gate`
   and `go-archive` stay `NOT_RUN` until step 4 records their witnesses.

   ```sh
   script/release-checklist
   ```

4. The full gate on the exact commit. Run it once, alone on the host; commit nothing while it
   runs. Its receipt is the gate evidence for this commit. Then rerun the report in
   pre-promotion mode: it exits 0 only when `native-runtime`, `go-archive` and `full-gate` are
   `PASS` and no row is `FAIL` (`ARTIFACT-RDY-V0-001`).

   ```sh
   make gate
   script/release-checklist --pre-promotion
   ```

5. Produce the release archives into a new private directory. The producer writes
   `corvint_<goos>_<goarch>.tar.gz` for darwin/linux × amd64/arm64, `SHA256SUMS` and
   `verification-report.json`; retain the whole directory. It also writes
   `corvint_windows_amd64.zip`, which is not a qualified target. The output's parent must already
   exist as a real 0700 directory, or the producer refuses.

   ```sh
   mkdir -m 0700 /abs/release/X.Y.Z
   GOTOOLCHAIN=local go run ./conformance/release-artifact-v0 archive \
     --revision FULL_COMMIT --output /abs/release/X.Y.Z/core
   ```

6. Checksum manifest. Verify it independently of the producer and record the digests in the
   release evidence; publish `SHA256SUMS` beside the archives.

   ```sh
   (cd /abs/release/X.Y.Z/core && shasum -a 256 -c SHA256SUMS)
   ```

7. Reproducibility. The gate builds every declared target twice in one profile and requires
   byte-identical outputs; its `report.json` is retained with the release.

   ```sh
   CORVINT_RELEASE_ARTIFACT_OUTPUT=/abs/release/X.Y.Z/repro \
     script/check-release-artifact-reproducibility.sh
   ```

8. Install lifecycle on this host's archive: verified install, first index and read, upgrade into
   a second store, rollback, uninstall with `.corvint` retained, backup/restore, and corrupted-snapshot
   recovery. To exercise a real N-1 upgrade, install the previous release first (its archive as
   `CORVINT_LIFECYCLE_ARCHIVE`, or its `corvint` as `CORVINT_LIFECYCLE_BINARY`) and set
   `CORVINT_LIFECYCLE_UPGRADE_BINARY` to this release's `corvint`, the executable the script installs
   as the upgrade. The upgrade's packet is compared to the one it builds from a cold index and
   reported `packet=identical` or `packet=changed` (decision 0360); without
   `CORVINT_LIFECYCLE_UPGRADE_BINARY` the upgrade is reported `same-bytes`. `make install-lifecycle-test`
   and `make hostile-regressions-test` check the two scripts themselves. Then the hostile
   regression matrix; both must end `status=PASS` / `check-hostile-regressions: PASS`. The `tee`
   pipelines run under `bash -o pipefail` and keep stderr, so a failing gate fails the command and its
   whole output is retained (V1-0375). The log path is a double-quoted argument to `bash`, never part of the
   `-c` script. Repeat step 8 on each supported host with its own archive; a host not run is
   `NOT_RUN`, never implied.

   ```sh
   CORVINT_LIFECYCLE_ARCHIVE=/abs/release/X.Y.Z/core/corvint_$(go env GOOS)_$(go env GOARCH).tar.gz \
     CORVINT_LIFECYCLE_REPORT=/abs/release/X.Y.Z/lifecycle-$(go env GOOS)-$(go env GOARCH).txt \
     script/check-install-lifecycle.sh
   # N-1: W.V.U is the previous release; the upgrade is this release's corvint, extracted from its archive.
   CORVINT_LIFECYCLE_ARCHIVE=/abs/release/W.V.U/core/corvint_$(go env GOOS)_$(go env GOARCH).tar.gz \
     CORVINT_LIFECYCLE_UPGRADE_BINARY=/abs/extracted/X.Y.Z/corvint \
     CORVINT_LIFECYCLE_REPORT=/abs/release/X.Y.Z/lifecycle-n1-$(go env GOOS)-$(go env GOARCH).txt \
     script/check-install-lifecycle.sh
   bash -o pipefail -c 'script/check-hostile-regressions.sh 2>&1 | tee "$1"' _ "/abs/release/X.Y.Z/hostile-regressions.txt"
   ```

   For the hosted `Release gates` workflow, lifecycle qualification normally selects the newest
   prior reachable `v*` tag, which must be a published release of this repository. If published tags were preserved across a history rewrite, supply
   both `previous_release_tag` and `previous_release_oid` when dispatching. The OID is the exact
   direct value of `refs/tags/TAG` (the commit OID for a lightweight tag), not a branch name or an
   abbreviated commit. For example, inspect `git rev-parse refs/tags/vW.V.U` and
   `git rev-parse 'refs/tags/vW.V.U^{commit}'` before supplying the chosen published predecessor.
   The selector logs the candidate, tag, direct OID and peeled commit, rejects mismatches, missing
   or malformed selection, the candidate itself and its descendants, and never falls back to an
   older tag after refusal. Its ancestry reads ignore replacement objects and grafts.

   An explicit disconnected tag is allowed; Git cannot prove its chronological precedence. The
   operator owns the published lifecycle predecessor choice. Published checksums still verify the
   downloaded archive, without independently proving it was built from the pinned tag. The Core
   replay gate below uses the same predecessor (V1-3177). By hand, `make core-n1-replay`
   without `CORE_N1_TAG` uses the same selector's tag for `HEAD` (pre-release tags count) and reports
   `NOT_APPLICABLE FIRST_RELEASE` when none precedes it; pass `CORE_N1_TAG` for any other tag (V1-3203).

   Then the CCF-V1-007 N-1 replay (accepted 2026-09-26, decision 0422; from decision 0398): every
   frozen Core mode except the skips CCF-V1-007 names also runs under the previous release tag over a
   fresh fixture; it must exit alike and keep the CCF-V1-002 identifiers, every member it emits must
   still be emitted by this commit with the same JSON type, and every value it writes at a registered
   path must still be registered here. Each Core verb's pinned refusal also runs under that tag and
   must keep its exit class, envelope members and code (CCF-V1-010). It must end `ok`; retain its output. The
   `core-n1-replay` gate of `.github/workflows/release-gates.yml` runs this replay at the dispatched
   `sha` and nightly on `main` against the previous release published in this repository, selected
   by `script/core-n1-source.sh` as the lifecycle predecessor above (owner decision 2026-10-30,
   V1-3177: the `v0.8.1` and `v1.0.0-rc.1` baselines are not in this repository). Cite that run's
   `core-n1-replay-<release>-ubuntu-24.04` artifact, or run the command below for another tag.

   To bind linux/amd64 evidence to the candidate bytes (decision 0420 item 2, `PRS-V1-1900`),
   dispatch Release gates at the candidate's commit with `candidate_sums_sha256` set to the digest
   field of `shasum -a 256 /abs/release/X.Y.Z/core/SHA256SUMS`. `linux-core` rebuilds the archives
   at that commit and fails unless its `SHA256SUMS` has exactly that digest. Retain its
   `candidate-identity` log, which must hold `verdict=CANDIDATE_BYTES` and end
   `candidate-identity EXIT 0`, and its `report-index` log. A run without the input says
   `SOURCE_ONLY`, and a dispatch form without that input predates the binding; either leaves
   linux/amd64 FALLBACK.

   The first release of this repository, `v1.0.0-rc.3`, has no N-1. When no prior tag is reachable
   and no published release could precede the candidate, the replay gate and `linux-core`'s N-1
   fetch, N-1 install lifecycle and host lifecycle upgrade case each report `FIRST_RELEASE` not
   applicable in their log, a notice and the step summary; the host lifecycle's other eight cases
   still run and must pass. Retain those lines as the release's N-1 evidence. Any published release
   that is not the candidate or its descendant, or a selected tag that is not a published release
   or whose archive cannot be fetched or verified, fails the gate instead; supply
   `previous_release_tag` and `previous_release_oid` for a published nonancestor predecessor.
   A published release whose tag a rewrite of `main` left unreachable (`v1.0.0-rc.3` after V1-5621)
   is pinned with its direct tag OID in `script/core-n1-preserved-releases.tsv`, so scheduled runs
   select it without inputs (CCF-V1-007); add a line there, by review, when a rewrite strands
   another published release.

   ```sh
   bash -o pipefail -c 'make core-n1-replay CORE_N1_TAG=vW.V.U 2>&1 | tee "$1"' _ "/abs/release/X.Y.Z/core-n1-replay.txt"
   ```

   Then the docs-search qualification (RCF-V1-008, V1-5689). When a trigger file changed since the
   commit in `docs/specs/rcf-qualification.json`, the owner runs it from a clean clone at
   `FULL_COMMIT`, with the Go toolchain of `go.mod`, git and network access to the pinned
   repositories. `/abs/qualify` is a new or empty directory outside the clone, or one an earlier run
   of this command made. Anything else there is refused and left unchanged:

   ```sh
   make rcf-qualify RCF_QUALIFY_DIR=/abs/qualify
   ```

   That one command builds `corvint-docs` with `-buildvcs=false`, checks out each repository of
   `cmd/corvint-docs/testdata/rcf-v1-qualification/queries.json` at its pinned commit with full
   history, builds each corpus artifact with `--schema 2`, asks every query and writes
   `/abs/qualify/report.json`. It passes only when the last line is `ok` and the report's `verdict`
   is `PASS`. A VCS-stamped builder makes every query fail with "artifact cannot be rederived from
   current builder". The seven Corvint files that carry a generated-output marker are left out by
   name (DCP-V1-607, `rcfGeneratedInputs` in `cmd/corvint-docs/rcf_prepare_test.go`); update that
   list when the pinned commit moves. A second run reuses the checkouts and renames an earlier
   `report.json` to `report.1.json` (then `.2` and so on). The candidate gate
   repeats the qualification from the same configuration, and refuses an existing report:

   ```sh
   rm /abs/qualify/report.json
   CORVINT_RCF_QUALIFY=/abs/qualify/config.json go run ./tools/rcf-currency --candidate FULL_COMMIT
   ```

   The same gate holds a second pin, `docs/specs/dtp-qualification.json`, for `docs_locate`,
   `docs_claims` and `docs_find_related` (DTP-V1-004, DTP-V1-008, V1-5831). It fails while that pin
   is missing. The run uses the checkouts and corpora above with its own report. `/abs/dtp` is a new
   directory outside the clone and outside `/abs/qualify`:

   ```sh
   jq '.report = "/abs/dtp/report.json"' /abs/qualify/config.json > /abs/dtp/config.json
   CORVINT_DTP_QUALIFY=/abs/dtp/config.json go test -count=1 -v -timeout 30m \
     -run '^TestDTPV1004Qualification$' ./cmd/corvint-docs
   ```

   For the candidate gate, remove that report too and set `CORVINT_DTP_QUALIFY=/abs/dtp/config.json`
   beside `CORVINT_RCF_QUALIFY`.

   Decision 0594 retired the optional companion bundle, its gate and its installed
   qualification (`script/corvint-companion-release-gate`, `script/public-release-check`); a
   release now carries only Core tuples.

9. Changelog entry. Add the `## X.Y.Z` section at the top of `docs/RELEASE-NOTES.md` naming the
   version, `Corvint X.Y.Z (build N)` and `FULL_COMMIT`, where `N` is
   `git rev-list --count --first-parent FULL_COMMIT`. If `VERSION` and `const version` in
   `cmd/corvint/main.go` change, that is a separate earlier commit that steps 1–8 already ran on;
   the notes commit is the only commit after the gate, its only parent is `FULL_COMMIT`, and it
   changes only Markdown under `docs/` (decision 0380).

   ```sh
   git rev-list --count --first-parent FULL_COMMIT
   git add docs/RELEASE-NOTES.md && git commit -m "docs: release notes for X.Y.Z"
   ```

10. Tag and publish (owner action). Merge first, then tag: before tagging, verify `FULL_COMMIT` is
    on `origin/main`'s first-parent chain, so its stamped build number (step 9) matches what a fresh
    clone of `origin/main` reproduces and cannot collide with a later, unrelated `origin/main` commit
    at the same first-parent count (decision 0375, `PUB-V0-021`).

    ```sh
    git fetch origin
    git merge-base --is-ancestor FULL_COMMIT origin/main
    bash -o pipefail -c 'git rev-list --first-parent origin/main | grep -x FULL_COMMIT'
    ```

    For a 1.0 release candidate, tag corvint-tasks first. Then, before signing or tagging Corvint,
    check the pair from a clean checkout of the commit the candidate was built from. `RECORD` is the
    conformance record made at that corvint-tasks tag. `TASKS_REPO` is a local clone of
    `beamfall/corvint-tasks` that holds the tag. Any `REFUSE` line stops the release (`TIN-V1-001`
    to `TIN-V1-004`). The check trusts the record's contents and the clone's tag, so take both
    straight from the official repository.

    ```sh
    make tasks-release-check RELEASE_OUT=DIR TASKS_REPO=TASKS_REPO TASKS_RECORD=RECORD
    ```

    The tag points at the notes commit. `script/release-checklist --pre-promotion`, run from
    `FULL_COMMIT`, passes its tag row only for that shape (`ARTIFACT-RDY-V0-003`). The archives, `SHA256SUMS`,
    `verification-report.json`, the reproducibility `report.json`, the lifecycle reports and the
    hostile-regression report are the release evidence. Pushing the tag and uploading assets are
    outward actions that need the owner's explicit go.

    ```sh
    git tag -a vX.Y.Z -m "Corvint X.Y.Z"
    git push origin vX.Y.Z
    ```

## Check the tag build attestation

The protected tag workflow creates two run artifacts. `release-binaries` contains the release
files and `release-provenance` contains the signed `provenance.json` bundle. The isolated
attestation job checks every release file before publication can be approved
([decision 0607](decisions/0607-isolate-release-attestation-2026-12-26.md)). Publication
stays disabled by default. The owner must separately authorize it in the protected
`release` environment. The publish job rechecks both artifacts and includes the bundle
alongside the unchanged files.

To verify a downloaded file, use the independently confirmed release tag and the full commit
at that tag. For Core this is the notes commit, one commit after `FULL_COMMIT`. In a clean
directory containing the downloaded bundle and asset, set `TAG`, `TAG_COMMIT` and `ASSET`
to those values and run the following command for each asset except the bundle itself.

```sh
gh attestation verify "./${ASSET:?}" --bundle ./provenance.json \
  --repo beamfall/corvint --source-digest "${TAG_COMMIT:?}" --source-ref "refs/tags/${TAG:?}" \
  --signer-workflow beamfall/corvint/.github/workflows/release-binaries.yml \
  --deny-self-hosted-runners
```

Stop if verification fails or the bundle is missing. The build attestation does not replace
the archive checksum, internal checksum or installation checks.

## Official update sources for RC and developer builds

`corvint-update` reads Core only from the GitHub releases of `beamfall/corvint` and Tasks only
from those of `beamfall/corvint-tasks` (`UPD-V0-367`, decision 0594), so a build is checkable and
appliable through the supported update route only after it is published in its repository as
a non-draft release (a prerelease is enough; no stable `v1.0.0` is needed first). Each component
is its own release, published by the owner (step 10 for Core):

| Component | Tag | Assets the updater reads |
|---|---|---|
| Core RC or stable | `vX.Y.Z-rc.N` or `vX.Y.Z` | `corvint_<goos>_<goarch>.tar.gz`, `SHA256SUMS` and `verification-report.json` from step 5 |
| Tasks developer | `tasks-dev-YYYYMMDD.N` | `corvint-tasks_<goos>_<goarch>.tar.gz`, `SHA256SUMS` and `build-verification_<goos>_<goarch>.json`, published from [beamfall/corvint-tasks](https://github.com/beamfall/corvint-tasks) (decision 0594; [INSTALL](INSTALL.md#standalone-tasks-archive)) |

Until such a release exists, `corvint-update check --allow-network --component core|tasks`
reports freshness `UNKNOWN` with an `unknownReason` naming the empty channel (`unknownReasonCode`
`no-published-release`, or `no-matching-release` when other releases exist); that is the expected
state, not an updater fault. After publication, retain each component's `check` and a disposable
`apply`/`rollback` (`--bin-dir`/`--state-dir` in a scratch directory) as the release's update-route
evidence. Publishing a release or marking it a prerelease is an owner action like the tag push.

## Rollback of a bad release

Public tags and published assets are never moved, deleted or rewritten. To roll back:

1. Add a `## X.Y.Z withdrawn` line at the top of `docs/RELEASE-NOTES.md` naming the defect and the
   release users should run instead; commit it.
2. Users select the previous retained version by absolute path, as [INSTALL](INSTALL.md) describes;
   the installer never replaces a version in place, so the previous store is intact.
3. Fix on main, then run this runbook from step 1 for `X.Y.Z+1`. Do not re-tag `vX.Y.Z`.
4. If the defect is a security issue, follow [SECURITY.md](../SECURITY.md): the withdrawn release
   is outside the support window immediately upon withdrawal (decision 0433).

## Existing security evidence and remaining qualification

| Boundary | Existing regression/evidence | Remaining release obligation |
|---|---|---|
| Candidate integrity and inventory | `internal/releasecandidate` checksum/source/version/inventory tests; runbook step 6 | Exact future closed artifact verification |
| Upgrade, rollback, reinstall, removal | `TestPUBV0025RecoveryLifecycle`; `script/check-install-lifecycle.sh` (SOP-V0-001..006) | Native runs on every supported host with the previous release as the upgrade source |
| Store symlinks, case aliases and overlap | `TestPUBV0025HostileStore`, no-replace promotion tests | Exclusive store ownership; concurrent malicious renames unqualified |
| Probe output, cancellation and descendants | `TestPUBV0026ProbeFailureCleansInstall`, `TestPUBV0026InterruptedInstallReapsDescendant`, `internal/procgroup` | Escaped descendants remain outside owned-group proof |
| Hostile repositories, paths, symlinks, case folds, bounded output, time, interruption, secrets, corrupt derived state | `script/check-hostile-regressions.sh` (SOP-V0-007..009), 29 rows | `memory-resident` (whole-process and git child memory) is NOT_COVERED; case-fold rows are NOT_RUN on a case-sensitive filesystem |
| Hostile archives and repository exports | `internal/corerelease` unsafe path, casefold, source count/byte tests; `go-archive-gate-injection-test` | Capability-specific exact artifact/security gates; injection gate is opt-in |
| Secrets and evidence | `internal/secretscreen`, `internal/trace`, local-completion screening | Review retained release evidence before sharing; fixtures are not a comprehensive audit |
