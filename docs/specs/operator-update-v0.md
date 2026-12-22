# Operator update V0

Owner: Russell Lewis
Date: 2026-09-29
Requirement prefix: `UPD-V0`
Intent status: proposed technical contract under owner-requested V1-0505 outcome
Delivery status: experimental
Health: KEEP
Authoritative inputs: owner instructions of 2026-09-29 to use current Corvint/Core/Tasks machine-wide
and implement V1-0505; `../../AGENTS.md` invariants 4 and 7; `../INSTALL.md` upgrade/rollback contract.

## Agent digest
- Claim: An optional operator updater checks Core and Tasks release channels and preserves verified rollback bytes without adding network access to Core.
- Status: proposed technical contract under owner-requested V1-0505 outcome / experimental
- Exists: separate `../../cmd/corvint-update` and `../../internal/update`; focused regression and actual macOS evidence are required before delivery.
- Blocked on: final focused checks, independent review, actual published-archive lifecycle and native completion. Publisher identity and full Tasks qualification remain NOT_VERIFIED/NOT_OBSERVED.
- Read next: Requirements; Trust boundary and limits; Acceptance evidence. A Core switch refreshes index snapshots of named and indexed enclosing checkouts (`UPD-V0-008`). `check` states the installed-to-available relation (`UPD-V0-009`). An unnumbered local install (build 0 or none) still checks, as `installedBuildStatus` `UNNUMBERED`, and `apply` refuses to replace it (`UPD-V0-010`). A stop is observed before switch or rollback, and the old build restarts under a cleanup context (`UPD-V0-015`); check and apply share the Tasks report binding (`UPD-V0-016`), read per platform with a legacy fallback (`UPD-V0-017`). Every check names the component's official source (`beamfall/corvint` for Core, `beamfall/corvint-tasks` for Tasks, decision 0594) and channel, admits RC and developer prereleases, and explains an UNKNOWN freshness (`UPD-V0-367`); `--github-token-env` authenticates API reads only (`UPD-V0-368`). A core apply installs and rolls back the whole core set, `corvint` with its three apps (`UPD-V0-920` to `UPD-V0-922`).

## Human intent and current state

The owner asks all machine work to use Corvint and Tasks wherever possible, retain observed gaps as
native tickets, and use latest compatible versions. On 2026-09-29 the machine had Core rc.1 build163
and Tasks build163; official Tasks developer release `tasks-dev-20260929.2` provides build202.
The installation guide requires manual checksums and versioned rollback. V1-0505 requests a reusable
optional updater. The technical contract is an experimental proposal; observed implementation does
not accept new product authority or promote a release.

User/job: a local operator checks available releases, activates one checksum-verified compatible
component, and can restore exact previous executable bytes without itself touching any repository or
store; after a Core switch it asks Core's own `index` verb to refresh derived snapshots (`UPD-V0-008`).
The baseline is manual archive verification and copying binaries, with external agent scheduling.

## Requirements

- `UPD-V0-001`: `check` MUST require explicit network opt-in, distinguish Core `v*` and standalone
  Tasks `tasks-dev-*` release channels, select host-compatible assets independently, and report
  installed/available identity and freshness UNKNOWN when network, installed-build identity,
  assets or complete bounded discovery are unavailable. Check MUST write no files.
- `UPD-V0-002`: `apply` MUST verify the release archive checksum before extraction, verify internal
  checksum inventories before execution, retain the supplied archive notices, source/manifests when provided, and qualification evidence,
  and refuse missing/inconsistent host or build identity. Checksums MUST NOT imply publisher identity
  or full Tasks runtime qualification. Core's internal checksum list covers the binary alone;
  its current archive provides no separate source archive or release manifest, which MUST remain
  explicitly NOT_PROVIDED rather than synthesized.
- `UPD-V0-003`: Downloads, release discovery, extracted bytes/members and subprocess output/time MUST
  be bounded. Extraction MUST refuse unsafe paths (since V1-3179, any member that `filepath.IsLocal`
  rejects on the running platform, joined through the shared `internal/archivepath` check), aliases, duplicate files and all link/special
  entries. Managed executable/state paths MUST refuse symlink aliases and overlap. Mutation MUST
  serialize by canonical destination independently of state-directory choice.
- `UPD-V0-004`: Apply MUST mutate only one selected component, refuse downgrades/unknown builds,
  smoke-check the verified candidate, preserve prior executable bytes and a bound prepared receipt,
  revalidate the current destination just before atomic activation, and leave it unchanged on any
  earlier error or cancellation. Same-byte current installation is a no-op after final destination digest revalidation;
  redundant staging MUST be removed so scheduled unchanged checks do not accumulate downloads.
- `UPD-V0-005`: Offline `rollback` MUST use a locally retained transaction bound to component,
  canonical destination and both digests; verify saved bytes and refuse destination drift. A prepared
  receipt MUST permit recovery after interruption between activation and any subsequent bookkeeping.
  Rollback MUST preserve both transaction evidence and repository/store data.
- `UPD-V0-006`: Owned executable probes MUST isolate HOME/cwd, bound output/time, and retire ordinary
  descendants on timeout or interruption. Unobserved cleanup MUST fail the probe. Operators MUST see
  qualification limits, partial failures and known durability exclusions in command output/docs.
- `UPD-V0-007`: (accepted by decision 0440; V1-0929) The state directory MUST
  stay bounded to what rollback needs. `apply` and `rollback` MUST hold an exclusive lock on the
  state directory for the whole run; under it they first remove every updater transaction
  directory (named `transaction-<digits>`, as `os.MkdirTemp` creates it) that has no `receipt.json`
  and was last modified more than 30 minutes ago: an apply killed before its receipt, which rollback
  can never use for any component, and which no live run can still own because a run is bounded at
  five minutes (this also covers an older updater without the state lock sharing the directory). A
  younger one is kept and named in `left`, and is swept by a later run. The age is the directory's
  wall-clock modification time: a forward clock jump of more than 30 minutes during a live pre-lock
  updater's staging can sweep its directory, and that apply then fails before its receipt and
  activation with its destination unchanged. After
  a successful activation, apply MUST remove the committed transaction's `archive.tar.gz`,
  `smoke-home` and extracted candidate executable (whose bytes are now the installed ones), keeping
  `receipt.json`, `previous`, the release checksums and metadata, qualification evidence, and the
  retained notices, manifests and source; it then removes every other transaction whose receipt
  names the same component and canonical destination. Each removed path is named in the result's
  `removed`; a transaction entry that is a link or not a directory, has an unreadable or malformed
  receipt, or fails to remove is kept and named in `left` as `path: reason`. Transactions with a
  receipt for another component or destination, and entries not named like an updater transaction,
  are untouched. `check` writes nothing and
  takes no state lock. Rollback depth is therefore one step: the latest committed transaction
  restores the previous executable; an earlier one is gone once superseded. A transaction left by a
  failed activation after its receipt was written is kept until the next successful apply of that
  component and destination. Falsifier: after an apply, a state directory holding a superseded
  transaction of the same component and destination, an archive, smoke home or candidate copy of
  the committed one, or a receipt-less updater transaction last modified more than 30 minutes before
  the run; a removal not named in `removed`; or a rollback
  after pruning that does not restore the exact previous digest. Rollback of this requirement:
  revert `sweepIncomplete`, `retainCommitted`, the state lock and the two result fields; transactions
  then accumulate as before and the operator prunes them by hand (older ones are not needed for the
  latest rollback).
- `UPD-V0-008`: (proposed (V1-1078)) An index snapshot is keyed by the Core executable's digest
  (`IDX-SNAP-V0-003`), so every Core switch leaves each checkout without a matching snapshot, and the
  host hooks then degrade with `dogfood-event-index-snapshot-stale` because they may not rebuild it
  (`IDX-SNAP-V0-012`). After a successful Core `apply` that activates a new binary, and after a
  successful Core `rollback`, the updater MUST run the switched binary's
  `corvint --root ROOT index --if-stale` once per checkout, in the foreground, as an owned process
  group bounded at two minutes, with the operator's environment, and cancelled by the updater's
  interruption, while it still holds the binary-directory lock, so a concurrent updater cannot
  replace that binary between refreshes. The checkouts are each `--refresh-index ROOT` the operator named, and the checkout
  enclosing the working directory (its nearest ancestor with a `.git` entry) only when it already
  has a snapshot store, shared or worktree fallback (`IDX-SNAP-V0-025`); one resolved path is
  refreshed once. The result's `indexRefresh` names each checkout with `state` `built`, `fresh`,
  `skipped` (an enclosing checkout without a store) or `failed` with a `reason`. A failed or
  interrupted refresh MUST NOT fail or reverse the switch. The updater writes nothing in any
  checkout itself: every write is Core's own `index` writer, under that verb's derived-state,
  symlink-refusal and eviction rules (`IDX-SNAP-V0-005`, `IDX-SNAP-V0-007`, `IDX-SNAP-V0-011`).
  An unchanged `apply`, `check`, and any Tasks switch run no refresh. Failure modes: a checkout the
  operator did not name and did not run from keeps its stale snapshot until its own explicit
  `index --if-stale`; a binary replaced outside the updater (a local build copied into place)
  refreshes nothing; a refresh longer than its bound is killed and reported `failed`, and the
  hook outcome stays the existing stale-snapshot notice. Falsifier: a Core switch whose result
  lacks an outcome for a named or indexed enclosing checkout; a refresh of an unindexed enclosing
  checkout; a refresh after `check`, an unchanged apply or a Tasks switch; or a failed refresh that
  changes the exit status or the installed binary. Rollback of this requirement: remove the
  refresh call, the `--refresh-index` flag and the `indexRefresh` field; the operator runs
  `corvint --root ROOT index --if-stale` by hand after each switch, as before.
- `UPD-V0-009`: (proposed (V1-0639)) Every `check` result that observes a release MUST state
  `relation` as `CURRENT`, `UPDATE_AVAILABLE`, `LOCAL_NEWER` or `UNKNOWN`, with `relationBasis`
  naming the compared field, so a caller never compares version strings itself. Tasks compares
  `installedBuild` with the integer `build` declared by the release's Tasks report for the host
  platform (`UPD-V0-017`; reported as `availableBuild`), accepted only when its `profile` is `corvint-tasks-archive/0`, its
  `target` is the host platform and its `archiveSha256` equals the `SHA256SUMS` digest of the
  platform archive; basis `build`. Core uses the positive build from `corvint.release-entry.json`
  when present (V1-5708). Require schema `corvint.release-entry/1`, name `corvint`, version set
  `core`, a semantic version matching the tag, and one host archive by name whose OS, architecture
  and digest match the platform and `SHA256SUMS`. A present but invalid declaration yields
  `UNKNOWN`. Only legacy Core releases without the entry use version precedence. Core then compares
  the whole-field semantic version (SemVer 2.0.0, no leading zeros) in the installed version label
  with the release tag by precedence, ignoring build metadata; basis `version`. `LOCAL_NEWER`
  carries a `relationReason` naming the would-be downgrade: on basis `build` one that `apply`
  refuses (`UPD-V0-004`); on basis `version` one that `apply` refuses only when the verified
  candidate build is lower. A missing, unreadable, oversized (over the metadata bound) or unbound
  declaration, or a label or tag that is not a semantic version, yields `UNKNOWN` with a
  `relationReason` and no basis. `check` still writes no files and the relation never gates
  `apply`, which keeps deciding from the verified candidate. Failure modes: a Tasks release whose
  declaration disagrees with the archive's internal build is caught only by `apply`'s verification;
  two legacy Core builds of one version label report `CURRENT`. Falsifier: a check result with an observed
  release and no relation, an `UNKNOWN` without a reason, a relation computed from an unbound
  declaration or a malformed version, or a basis-`build` `LOCAL_NEWER` for a release `apply` would
  install. Rollback of this requirement:
  remove `relate` and the four result fields; callers compare `installedVersion` and `availableTag`
  by hand, as before.
- `UPD-V0-910`: (experimental under the standing lane auto-accept, 2026-10-31; V1-3301) On basis
  `version`, an installed label whose last dot-separated prerelease identifier is exactly `dev`
  (`1.0.0-rc.3.dev`, or `1.0.0-dev` for a final release; `1.0.0-rc.3-dev` ends in `3-dev` and is not one) is a development build of the version without that identifier,
  and precedes it: against the release tag of that same version the relation is
  `UPDATE_AVAILABLE` with the `relationReason` "the installed build is a development build of
  this release; the published release supersedes it", never `LOCAL_NEWER` as plain SemVer
  precedence would give (`rc.3.dev` sorts above `rc.3`). A tag of any other version compares the
  label by ordinary precedence, so a development build of `rc.3` is still `LOCAL_NEWER` than
  `v1.0.0-rc.2`. `apply` is unchanged: it still decides from the verified candidate build.
  Rollback: drop the development-build rule.
- `UPD-V0-010`: (accepted under the owner's standing auto-accept (2026-10-11); V1-1364) An installed
  version label that passes the component identity check and carries build 0 or no build marker
  at all (a marker `build` followed by `.`, space, `=` or `:` that is not read as digits stays
  `invalid numeric build`), as a local
  build from source reports (`Corvint 1.0.0-rc.3 (build 0)`, since PUB-V0-053 `Corvint 1.0.0-rc.3.dev
  (commit <sha>)`, `0.0.0-tcp01-unverified+build.0`), is an
  unnumbered build, not an unknown identity. `check` MUST still report the available release
  (`availableTag`, and `availableBuild` when a Tasks declaration is bound as in `UPD-V0-009`) with
  freshness `RELEASE_OBSERVED`, set `installedBuildStatus` to `UNNUMBERED`, and state `relation`
  `UNKNOWN` with no basis and a `relationReason` saying the installed build is unnumbered or local so
  its freshness cannot be ordered against releases; it MUST NOT exit with only an opaque build error.
  This narrows `UPD-V0-001`'s UNKNOWN freshness for an unavailable installed-build identity to labels
  that fail the component identity check. `apply` MUST refuse to replace an unnumbered installed build
  after release discovery and before any download, naming the reason, leave the destination
  unchanged and create no transaction (the lock-held sweep of stale receipt-less transactions,
  `UPD-V0-007`, still runs as for every apply); no flag overrides it, because force-downgrade is a non-goal, so the
  operator who chooses to replace a local build does so by hand. A candidate whose own version label
  is unnumbered stays an unknown build that `apply` refuses (`UPD-V0-004`). `rollback` is unchanged.
  Failure modes: a numbered build that a local source build reuses is still compared as that number;
  an unnumbered build newer than every release keeps reporting `UNKNOWN` until it is replaced.
  Falsifier: a check of an unnumbered install that exits without `availableTag`, reports a relation
  other than `UNKNOWN` or lacks `installedBuildStatus` `UNNUMBERED`; or an apply that replaces an
  unnumbered install. Rollback of this requirement: restore the build-0 refusal in `version` and
  remove `installedBuildStatus`; check then exits with `invalid numeric build` again.
- `UPD-V0-011`: (accepted under the owner's standing auto-accept (2026-10-11); V1-1599)
  `apply --restart-service PROGRAM` MUST drive the operator's service around the switch through
  `PROGRAM status|stop|start|live-attempts`, each a bounded owned process (30 s per step) run with
  `CORVINT_UPDATE_COMPONENT` and `CORVINT_UPDATE_BINARY` (the managed destination) in its environment.
  `PROGRAM` MUST be a clean absolute path to an executable regular file; the service and hook options
  are refused by `check` and `rollback`. `status` exits 0 when the service is running and 3 (the LSB
  code) when it is stopped; any other exit, or an unobserved exit, is unknown and refuses before any
  stop or switch (`FAILED`, destination unchanged). The run reads `status` before the switch: a
  service that was not running is switched under and left stopped (`NOT_RUNNING_BEFORE`); a running one is stopped
  before activation and started on the new build afterwards, and `start` succeeds only when `status`
  reports running within `--start-timeout` (default 30 s, at most 2 min). The result carries
  `service` with `program`, `mode`, `wasRunning`, `liveAttempts` and a final `state` (`RESUMED`,
  `NOT_RUNNING_BEFORE`, `RESUMED_OLD`, `ROLLED_BACK` or `FAILED`) and `switched`. A failure before
  activation (stop, drain or a later preparation refusal) starts the old build again (`RESUMED_OLD`)
  with the destination unchanged. Failure modes: a control program that reports running before its
  service accepts work is trusted; a service that cannot be restarted on the old build ends `FAILED`
  and names it. Falsifier: an apply that switches while the service still runs, or leaves a
  previously running service stopped without reporting `FAILED`. Rollback of this requirement:
  remove the option; apply then switches without touching any service, as before.
- `UPD-V0-012`: (accepted under the owner's standing auto-accept (2026-10-11); V1-1599) Each
  `--post-switch CMD` (at most 8, each at most 4096 bytes) MUST run through `/bin/sh -c` only after a
  switch that stands, in order, in the working directory (or the install directory), with
  `CORVINT_UPDATE_COMPONENT`, `CORVINT_UPDATE_BINARY` and `CORVINT_UPDATE_BUILD`, as an owned process
  bounded by `--hook-timeout` (default 2 min, at most 10 min) and retried up to `--hook-attempts`
  runs (default 3, at most 5). The result lists one `hooks` entry per command with `command`,
  `attempts`, `exitStatus` (-1 when no exit was observed), `state` (`SUCCEEDED` or `FAILED`), the last
  2048 bytes of its combined output and a reason. A failed hook MUST be reported (exit 1, with an
  error saying the switch to the new build stands) and MUST NOT reverse the switch: `switched` stays
  true and the installed build is the new one. Every hook runs even after an earlier one fails.
  Failure modes: a hook that is not idempotent is retried anyway; output beyond the tail is dropped.
  Falsifier: a hook failure that rolls the binary back, hides its retry count, or reports success.
  Rollback of this requirement: remove the option.
- `UPD-V0-013`: (accepted under the owner's standing auto-accept (2026-10-11); V1-1599) When a
  service that was running does not report running on the new build within the start bound, apply
  MUST stop it, restore the previous binary through the same verified rollback as `UPD-V0-005`, start
  the service on the previous build, run no hooks, and report action `rolled-back`, `switched` false,
  the previous build as installed, service state `ROLLED_BACK` (or `FAILED` when the old build does
  not start or the rollback itself fails, the latter leaving `switched` true) and an error. No
  rollback is attempted when the new build's service cannot be stopped, or in `DRAIN` mode (Tasks
  formats differ or are unknown): the new build stays installed, `switched` is true, the state is
  `FAILED` and the error says so. The stop, the restore and the old-build start run under a fresh
  cleanup context that survives the run's cancellation, bounded by the start bound plus two steps
  (V1-3033), so a run cancelled during the rollback still restores the previous build and keeps the
  start failure in the reason. Failure modes: a service that starts and then crashes after the bound is not observed. Falsifier: a failed
  start that leaves the new binary installed, leaves the service stopped while reporting
  `ROLLED_BACK`, or runs hooks. Rollback of this requirement: remove the automatic rollback; the
  operator runs `rollback` by hand.
- `UPD-V0-014`: (accepted under the owner's standing auto-accept (2026-10-11); V1-1599) Live
  attempts MUST follow the Tasks compatibility rules (`CAL-V0-130`, `CAL-V0-131`): for Tasks the
  installed and candidate builds' sorted `formats` from `version` are compared; equal, non-empty sets
  run in `ADOPT` mode (stop, switch, start; the restarted service adopts live attempts and
  `liveAttempts` records how many there were); different or unreadable sets run in `DRAIN` mode,
  where the update waits after `stop` until `live-attempts` prints 0, within `--drain-timeout`
  (default 10 min, at most 15 min). `DRAIN` mode waits even when the service was already stopped,
  since stopped dispatchers can leave live attempts. A drain that does not reach zero, or a count
  that cannot be read, refuses before activation, starts the old build again when it was running
  and leaves the destination unchanged. Core
  runs in `RESTART` mode. The run budget grows by the drain bound, four start bounds and six steps
  (`UPD-V0-015`).
  Failure modes: a control program that reports zero while attempts still run is trusted.
  Falsifier: a `DRAIN` mode switch while `live-attempts` is non-zero, or an `ADOPT` choice for
  different format sets. Rollback of this requirement: drain always.

- `UPD-V0-015`: (accepted under the owner's standing auto-accept (2026-10-11); V1-3011, V1-3012)
  After `stop`, apply MUST poll `status` until it reports `STOPPED`, within the start bound, before
  draining, activation or the automatic rollback (`UPD-V0-013`). A service still `RUNNING` at the
  bound, or a status that is neither running nor stopped, refuses: before activation the
  destination is unchanged and the old build is started again; before rollback the new build stays
  installed with `FAILED` and no rollback is attempted. Every restart of the old build after a
  refusal (a stop that is not observed, a drain failure, a cancelled or failed run before the
  switch, and the start after a rollback) MUST run under a fresh cleanup context that survives the
  run's cancellation, bounded by the start bound plus two steps, so a cancelled operation still
  resumes the old service. A restart that fails is retained: the service state is `FAILED` and the
  reason keeps the original refusal followed by `old build restart: <cause>`. The run budget is the
  drain bound, four start bounds and six steps. Failure modes: a service that reports `STOPPED`
  while its processes still exit is trusted. Falsifier: activation or rollback while `status` still
  reports running or unknown; a cancelled run that leaves a previously running service stopped
  without attempting the restart; or a failed restart reported as `RESUMED_OLD` or with the
  original reason dropped. Rollback of this requirement: remove the status poll and the cleanup
  context; stop is trusted on exit 0 and a cancelled run leaves the service stopped, as before.
- `UPD-V0-016`: (accepted under the owner's standing auto-accept (2026-10-11); V1-3013) `check` and
  `apply` MUST validate the Tasks report through one shared check: profile
  `corvint-tasks-archive/0`, `target` the host platform, a positive integer `build`, and
  `archiveSha256` equal to the digest of the platform archive (the `SHA256SUMS` digest for `check`,
  the downloaded and verified archive for `apply`). `apply` refuses a mismatch before activation
  with the destination unchanged. Failure modes: a publisher that signs a consistent but wrong
  report and archive pair is not detected (publisher authentication is out of scope). Falsifier:
  an `apply` that installs from an archive whose digest differs from the report's
  `archiveSha256`, or a report `check` accepts and `apply` refuses for the same reason (or the
  reverse). Rollback of this requirement: drop the digest comparison from `apply`; `check` keeps
  its own binding, as before.
- `UPD-V0-017`: (accepted under the owner's standing auto-accept (2026-10-11); V1-3014) A Tasks
  release MAY carry one report per platform archive, as the asset
  `build-verification_<goos>_<goarch>.json` with the unchanged `corvint-tasks-archive/0` content.
  `check` and `apply` MUST read the host platform's per-platform report when the release lists it,
  and otherwise the legacy single `build-verification.json`, which qualifies only the platform its
  `target` names. `RunTasksArchive` MUST retain the per-platform report beside the archive and
  `SHA256SUMS`, bound to the archive digest and without the host-local `archivePath`; the
  `SHA256SUMS` bytes are unchanged. Failure modes: a release whose legacy report names the other
  platform and that lacks a per-platform report for this one stays `UNKNOWN` and refuses to apply;
  a publisher who uploads only the legacy asset qualifies one platform. Falsifier: a release with
  per-platform reports for both archives that fails to qualify either platform; a legacy report
  that qualifies a platform it does not name; or a producer bundle without the per-platform report.
  Rollback of this requirement: stop publishing and reading the per-platform asset; releases then
  qualify only the platform named by the legacy report, as before.

- `UPD-V0-367`: (proposed (V1-3184); amended by decision 0594) Core and Tasks are each checked from
  their own official source: Core from the GitHub releases of `beamfall/corvint` on the `v` channel
  (RC tags `vX.Y.Z-rc.N` and stable `vX.Y.Z`), and Tasks from the GitHub releases of
  `beamfall/corvint-tasks` on the `tasks-dev-` channel (`tasks-dev-YYYYMMDD.N`), each independently.
  Before decision 0594 both channels were read from `beamfall/corvint`; Core no longer bundles or
  publishes Tasks.
  Discovery MUST admit published prereleases, so an RC or developer build is checkable before, and
  without, any published stable `v1.0.0`. Every `check` and `apply` result MUST carry `source` and
  `channel`, including a refusal before any request; after a completely read inventory it MUST
  carry `releasesObserved`, the number of published non-draft releases read, serialised even when
  it is 0, and omit it when the inventory was not read. Whenever discovery cannot select a release, the result MUST keep
  `freshness` `UNKNOWN`, keep the installed version and build when they were read, exit non-zero,
  and carry `unknownReason`: for an inventory with no matching release, the count observed, the
  channel prefix, the host asset name and that an official release of that channel must be
  published (an owner-authorized action); for an unreadable inventory, the cause and to retry with
  network access (and with `--github-token-env` when unauthenticated). For HTTP 404 explain
  that the repository may be private, inaccessible or missing and recommend checking read access
  (V1-5615). For a missing network grant,
  to rerun with `--allow-network`; for the pagination cap, that the window was exhausted. Failure
  modes: a release published as a draft, or under another tag prefix, is not a candidate; the
  source is fixed, so a fork or mirror is never consulted. Falsifier: a check whose result lacks
  `source` or `channel`, a prerelease-only inventory reported as having no release, or an UNKNOWN
  result without `unknownReason`. Rollback of this requirement: remove the four fields and the
  reasons; the error line alone states the UNKNOWN, as before.
- `UPD-V0-368`: (proposed (V1-3184)) `--github-token-env NAME` MAY authenticate release reads with
  the token in the named environment variable. The token MUST be sent only as an `Authorization`
  header to `api.github.com` (release inventory and asset API reads), never to `github.com`, a CDN or
  redirect host, the result, the error text or retained transaction evidence. A named variable
  that is unset or empty MUST refuse `check` and `apply` before any request with an `unknownReason`
  naming it; `rollback` is offline and ignores the option. The
  result's `authenticated` is true when discovery ran with the token. Authentication raises the
  API rate limit and binds the observation to an operator identity; it is not publisher
  authentication and does not change checksum, identity or downgrade rules. Failure modes: a
  token without read access to the repository yields an unreadable inventory reported as UNKNOWN.
  Falsifier: a request to any host other than `api.github.com` carrying the token, or a token
  value in output. Rollback of this requirement: remove the option; requests stay anonymous.
- `UPD-V0-200`: (proposed 2026-12-22; delivery experimental; V1-5573) Whenever a result carries
  `unknownReason` (`UPD-V0-367`) it MUST also carry `unknownReasonCode`, one of
  `network-not-permitted`, `token-variable-unset`, `source-needs-authentication`,
  `source-not-visible-to-token`, `no-published-release`, `no-matching-release`, `pagination-cap`
  and `inventory-unreadable`; a result without `unknownReason` MUST omit it. HTTP 404 to an
  anonymous request is `source-needs-authentication`, because GitHub hides a private repository
  behind 404: its reason MUST say that a private source needs authentication and name
  `--github-token-env`, and MUST NOT name a rate limit. HTTP 404 to a request carrying the token
  is `source-not-visible-to-token`. Every other failed read, HTTP 401 and 403 and a network
  failure included, is `inventory-unreadable`. The field is additive; exit codes, stderr and
  successful output do not change. Failure mode: an anonymous request cannot tell a private
  repository from a missing one, so the code names the remedy and the reason keeps both causes.
  Falsifier: a private source reported as unreadable inventory, or a reason without a code.
  Rollback of this requirement: remove the field; the reason text alone remains.
- `UPD-V0-201`: (proposed 2026-12-22; delivery experimental; V1-5573) A completely read inventory
  holding no published non-draft release MUST be `no-published-release`, with a reason saying the
  source was read and has no published release yet. It MUST stay distinct from
  `no-matching-release`, where releases exist but none matches the channel and host asset, and
  from every authentication or network failure. Falsifier: a source with zero releases reported
  under another code. Rollback of this requirement: report both as `no-matching-release`.
- `UPD-V0-920`: (proposed 2026-11-12; delivery experimental; V1-5466) `apply --component core`
  MUST install `corvint` and, on a platform the release catalog ships app archives for
  (darwin/arm64, linux/amd64, linux/arm64), every core-set app (`corvint-docs`, `corvint-docs-mcp`,
  `corvint-mcp`) from the same release into the same directory (`CMS-V0-002`). Each app MUST come
  from the release asset `<app>_<goos>_<goarch>.tar.gz` whose digest equals its row in the release
  `SHA256SUMS`; its root `<app>_<goos>_<goarch>/` MUST hold the executable, a `SHA256SUMS` that is
  exactly the executable's row, and only notice files byte-equal to the `corvint` archive's (an
  archive with no notice file is admitted, since the installed notices are the `corvint` archive's). Each
  app MUST pass the platform inspection, and its `--version` MUST name the app and agree with the
  `corvint` candidate's line (one version, one commit when both are stamped) before any destination
  changes. The receipt MUST record every member with its previous digest (empty when absent) and
  candidate digest, and the apps MUST switch before `corvint`. An app absent before the apply MUST be
  placed without replacing a file that appeared meanwhile: a hard link, or an exclusive create
  written and synced where the file system refuses the link. On a supported Core platform outside
  that list the apply MUST install `corvint` alone and say so in the qualification line. The set is
  the `core` component's executables, so `UPD-V0-004`'s one component per apply still holds.
  Failure modes: a release published without app archives refuses (`UPD-V0-922`); darwin/amd64
  keeps `corvint` alone. Falsifier: an apply that leaves any app at another digest than the
  release's, or installs an app whose version disagrees. Rollback of this requirement: drop the
  app step; the core apply installs `corvint` alone again.
- `UPD-V0-921`: (proposed 2026-11-12; delivery experimental; V1-5466) `rollback` of a receipt with
  members MUST restore every member: put back its previous bytes, or remove it when it was absent
  before, with `corvint` last. It MUST first check that every member is at its candidate digest or
  already at its previous state, and refuse with the member named otherwise, before changing
  anything, so an interrupted rollback can run again. When an apply fails or is cancelled after
  some members switched, it MUST restore those members, from the bytes they held before that run,
  under a bounded cleanup context, and then withdraw that run's receipt before returning the error,
  so an earlier receipt stays the rollback anchor. An apply that finds a receipt of an earlier
  run from the same `corvint` previous digest, killed before it switched `corvint`, MUST carry it
  even when a newer release has since replaced that run's candidate; it MUST carry that run's previous state forward for each member that still holds its
  candidate or is absent, and supersede that receipt. A receipt without members MUST roll back `corvint` alone. An apply that
  leaves `corvint` unrewritten (`UPD-V0-922`) and finds a receipt whose candidate is the installed
  `corvint` MUST carry that receipt's anchor forward: its `corvint` previous digest and bytes, and
  each member's previous state when the member still holds that receipt's candidate or is absent,
  naming the transaction it supersedes; rollback MUST ignore a retained superseded receipt, so the
  rollback still reaches the set before the first apply. A receipt that left `corvint` unrewritten
  MUST report `corvint` `unchanged` on rollback, and when no member is at its candidate the
  rollback MUST refuse with nothing to restore. Failure modes: a
  process kill between two renames leaves a mixed set that every member refuses with
  `version-mismatch` (`CMS-V0-002`) and that a rerun apply completes. Falsifier: a rollback that
  leaves an app installed that was absent before, a cancelled apply that returns with a member
  switched, or a rollback after a completion that leaves `corvint` at the completed build. Rollback of this requirement: receipts lose `Members`; rollback restores `corvint`.
- `UPD-V0-922`: (proposed 2026-11-12; delivery experimental; V1-5466) On a platform in the app
  list, a release that lacks an app archive, or whose `SHA256SUMS` lacks its row, MUST refuse the
  apply with the app named and every destination unchanged. When the candidate `corvint` is the
  installed build with equal bytes, the apply MUST install every app that is absent or differs from
  its candidate, leave `corvint` unrewritten, and answer `unchanged` only when every member equals
  its candidate. Failure modes: until the release workflow publishes app archives every apply on
  those platforms refuses and the manual archive install in `docs/INSTALL.md` is the path.
  Falsifier: an `unchanged` result while an app is absent, or an apply that changes a destination
  and then refuses for a missing archive. Rollback of this requirement: the equal build answers
  `unchanged` again.

## Non-goals

No Core network dependency, daemon, account, silent background service, mutable repository index,
package manager, publisher authentication, dirty-source installation, configuration rewrite,
force-downgrade, store migration or release publication. The command is a separately built optional
operator tool. Scheduling belongs to the caller; it does not change project authority.
The retention bound (`UPD-V0-007`) is not multi-step rollback history, a generic state-directory
cleaner, or a garbage collector for other components' transactions; it never removes the installed
destination or anything outside `transaction-*` directories of the state directory.
The snapshot refresh (`UPD-V0-008`) is not a repository scanner, a background or scheduled refresh,
or a hook-time rebuild: it touches only checkouts named or enclosing the run, and only through
Core's explicit `index` verb.
The service restart (`UPD-V0-011` to `UPD-V0-014`) is not a service manager: the operator supplies
the control program, `check` and `rollback` never touch a service, and no launchd, systemd or Tasks
`service` verb is bound in; a live platform service remains NOT_RUN until observed.

## Trust boundary and limits

Only official public GitHub release endpoints and their bounded HTTPS asset redirects are used.
Explicit network opt-in grants downloading, not execution of unchecked bytes. Verified executable
probes run only after complete archive/internal checksum and platform validation. The threat boundary
is an operator-owned local install/state tree with cooperating concurrent updater processes; another
same-user malicious writer, mutable parent replacement and publisher compromise are not contained.
Symlink/overlap checks, destination-scoped locking and digest revalidation refuse detectable drift.

Release inventory: at most five pages of 100 records; exhausting that window retains UNKNOWN.
Metadata/checksums: 2 MiB per response. Archives: 120 MiB compressed; extraction admits at most 4096 members and 300 MiB total
unpacked bytes. Network and probes have timeouts and cancellation. Exact code
limits are retained in the implementation and focused tests. Requests do not forward agent secrets.

Atomic activation and prepared receipts permit ordinary process-interruption recovery. This is not
power-loss durability: filesystem/hardware failures can require operator repair using retained
copies. Without `--restart-service` the updater does not stop active agents/providers; already running
executables continue, and callers restart them when the applicable host integration requires it.
With it, only the operator's control program is run (`UPD-V0-011`).

## Acceptance evidence

| Requirement | Implementation | Focused evidence |
|---|---|---|
| UPD-V0-001 | `internal/update`, `cmd/corvint-update` | `TestUPDV0001OfflineReadOnlyAndChannels`, `TestUPDV0001PaginationCapUnknown` and `TestUPDV0001TasksInstalledVersion`: channels, offline/unknown, read-only, Tasks version string from its command result |
| UPD-V0-002 | archive/identity verification | `TestUPDV0002ChecksumsAndArchive`, `TestUPDV0002PlatformAndQualificationIdentity`, `TestUPDV0002InternalTamperWithValidOuterChecksum`: outer/internal checksums, host, notices, evidence |
| UPD-V0-003 | bounded transport, paths and destination lock | `TestUPDV0003ArchivePathsAndLocks`: caps, aliases, traversal, concurrent state roots; `TestV13179ExtractConfinesMembersToDest` (V1-3179 shared join) |
| UPD-V0-004 | candidate preparation and activation | `TestUPDV0004ActivationDowngradeCancelRace`, `TestUPDV0004UnchangedCleanupAndDestinationDrift`, `TestUPDV0004PartialArchiveCancellation`: no-op, downgrade, race and partial-download cancellation |
| UPD-V0-005 | bound prepared receipts and rollback | `TestUPDV0005ApplyRollbackAndPreparedReceipt` and `TestUPDV0005PreparedReceiptInterruptionRecovery`: exact restored digest, interrupted prepared state and drift |
| UPD-V0-007 | `sweepIncomplete`, `retainCommitted`, state lock | `TestUPDV0007RetentionBoundInterruptedSweepAndRollback`: three padded applies keep one transaction's previous bytes (state constant instead of growing per apply), exact `removed`/`left`, other component kept, malformed receipt left and named, a fresh receipt-less transaction and a `transaction-notes` operator directory kept, a stale interrupted (receipt-less) transaction swept by the next rollback, rollback after pruning restores the exact previous digest, a held state lock refuses the run; `TestUPDV0005ApplyRollbackAndPreparedReceipt` tampers the retained transaction |
| UPD-V0-008 | `refreshIndexes`, `--refresh-index` | `TestUPDV0008CoreSwitchRefreshesIndexedCheckouts`: an apply and a rollback refresh a named root once when it also encloses the working directory; outcomes `failed` (exit status and stderr line), `built`, `fresh` in order, an unindexed enclosing checkout `skipped` without a run, no outcome outside any checkout, exact argv, no refresh after an unchanged apply or a successful Tasks rollback; live: the installed Core build 404 reported `built` then `fresh` on a scratch indexed repository (2026-10-09) |
| UPD-V0-009 | `relate`, `declaredBuild`, `compareSemver` | `TestUPDV0009CoreEntryOutranksDevLabel` checks lower, equal, higher and invalid Core declarations. `TestUPDV0009CheckStatesRelation`: Core `CURRENT`, `LOCAL_NEWER`, `UPDATE_AVAILABLE` (including a prerelease below its release, numeric prerelease order beyond machine integers, and build metadata ignored) and `UNKNOWN` for a non-semantic tag, leading zeros or a malformed installed label; Tasks `LOCAL_NEWER` with the downgrade reason (declared 202 against installed 407), `CURRENT`, `UPDATE_AVAILABLE`, and `UNKNOWN` for an unbound or missing declaration; no state written |
| UPD-V0-010 | `version`, `errUnnumbered`, `relate`, apply refusal | `TestUPDV0010UnnumberedLocalBuild`: Core and Tasks installs with build 0 and with no build number check as `UNNUMBERED` / `UNKNOWN` with the available tag (and Tasks declared build 500), write no state, and apply refuses with the destination unchanged and no transaction created; a `build -1` label stays `invalid numeric build`; a build-0 candidate is refused as an unknown candidate build; live (2026-10-14): installed Core `1.0.0-rc.3 (build 0)` and Tasks `+build.0` reported `v1.0.0-rc.2` and `tasks-dev-20260929.2` (build 202) |
| UPD-V0-011 | `validateService`, `service`, `quiesce`, apply restart | `TestUPDV0011ServiceRestartsAroundSwitch`: stop on build 162 before start on build 163 with component and binary in the environment, `RESUMED`; a stopped service switched under and not started; check and relative-program refusals; hook bound refusal; `TestUPDV0014StoppedDispatcherStillDrainsAndUnknownStatusRefuses`: status exit 2 refuses before stop or switch |
| UPD-V0-012 | `runHooks` | `TestUPDV0012PostSwitchHooksReportedAndSwitchStands`: four hooks (success, success on the third attempt, exit 7 three times, timeout with exit -1) reported with attempts and output tails; error says the switch stands; new build stays installed |
| UPD-V0-013 | apply rollback on failed start | `TestUPDV0013RollbackWhenServiceDoesNotStart`: build 163 never reports running; previous digest restored, service running on build 162, action `rolled-back`, no hooks run; `TestUPDV0013NoRollbackWithoutStopOrAcrossFormats`: a new build that cannot be stopped stays installed with `FAILED`, and `DRAIN` refuses rollback; `TestUPDV0013CancelledRollbackStillRestores`: a run cancelled as the rollback begins still restores build 162, starts the service on it and reports `ROLLED_BACK` with the start failure |
| UPD-V0-014 | `serviceMode`, `tasksFormats`, `quiesce` drain | `TestUPDV0014LiveAttemptsAdoptedOrDrained`: mode table, sorted formats and unreadable output; adopt stops with two live attempts; drain waits to zero; a drain past the bound resumes the old build and refuses; `TestUPDV0014StoppedDispatcherStillDrainsAndUnknownStatusRefuses`: a stopped service still drains |
| UPD-V0-015 | `service.stopped`, `service.stop`, `service.restartOld`, `quiesce`, `rollbackPermitted` | `TestUPDV0015CancelledRunRestartsOldService`: a run cancelled just before activation resumes the old build (`RESUMED_OLD`), and a failing restart is `FAILED` with `old build restart` after the original refusal; `TestUPDV0015CancelledDrainRestartsOldService`: a cancelled drain resumes the old build; `TestUPDV0015StopObservedBeforeSwitch`: a slow stop is polled until `STOPPED` before the switch, and a service that never stops or whose status breaks after stop refuses with the destination unchanged and the old build resumed; `TestUPDV0015StopObservedBeforeRollback`: a new build that never stops stays installed with `FAILED`, a slow one is rolled back |
| UPD-V0-016 | `tasksDeclaredBuild`, `declaredBuild`, `verifyQualification` | `TestUPDV0016ApplyBindsReportToArchiveDigest`: a report naming another archive's digest is `UNKNOWN` for check and refused by apply with the destination unchanged; the bound report applies |
| UPD-V0-017 | `tasksDeclaration`, `tasksReportAsset`, `RunTasksArchive` | `TestUPDV0017PerPlatformTasksReports`: a release with both archives and per-platform reports, the same beside a legacy report naming the other platform, and the legacy single-platform layout each check and apply; a legacy report for the other platform alone is `UNKNOWN` and refused; `TestUPDV0017TasksReportAssetPerPlatform`: the producer names one report per target, bound to the archive digest, without the host-local path |
| UPD-V0-367 | `officialSource`, `channel`, `discover`, `unknownReason` | `TestUPDV0367CheckExplainsSourceAndUnknown`: a prerelease `v1.0.0-rc.3` is selected beside a later Tasks prerelease and a draft (2 observed); a Tasks-only inventory, an empty inventory, HTTP 403, HTTP 404 with and without credentials and no network grant each stay UNKNOWN with the installed build and an actionable reason; no state written; `TestUPDV0367ReleasesObservedSerialisedAndTokenRefusal`: the serialised result carries `"releasesObserved":0` for a read empty inventory and no count for an unread one, and an unset-token refusal names source and channel, with Tasks naming `beamfall/corvint-tasks` (decision 0594); live (2026-10-30, Linux amd64): Core build 7 and Tasks build 7 checks against `beamfall/corvint` report UNKNOWN with `lists 0 published release(s)` (`docs/build-log/2026-10-30-official-update-sources.md`) |
| UPD-V0-368 | `--github-token-env`, `get` | `TestUPDV0368TokenReachesOnlyTheAPIHost`: the token reaches `api.github.com` only, never `github.com` or the asset host, `authenticated` is set and the token never appears in the result; an unset variable refuses with its name; `TestUPDV0367ReleasesObservedSerialisedAndTokenRefusal`: rollback with an unset token variable is not refused on it; live authenticated check NOT_RUN (no token on the lane host) |
| UPD-V0-200 | `unknownReason`, `UnknownReasonCode` | `TestUPDV0200UnknownReasonCodes`: an anonymous HTTP 404 names authentication and `--github-token-env` and no rate limit; HTTP 404 with a token, HTTP 401 and 403, a dial failure, no network grant and an unset token variable each carry their own code; the token value never appears; an observed release carries neither field; live check against the private source NOT_RUN |
| UPD-V0-201 | `unknownReason` | `TestUPDV0200UnknownReasonCodes`: an empty inventory and a draft-only one are `no-published-release`, with and without a token; an inventory holding only the other channel is `no-matching-release` |
| UPD-V0-920 | `prepareApps`, `prepareApp`, `verifyApp`, `setApps`, `coreSetApps`, `appPlatforms`, receipt `Members` | `TestUPDV0920ApplyInstallsTheWholeCoreSet`: from build 162 with no apps, one apply leaves `corvint` and the three apps at the release digests, lists the set and records three members with empty previous digests; an app whose `--version` names another version or another app, a foreign notice, or an inner checksum that disagrees refuses naming `corvint-docs` with every destination unchanged. `TestUPDV0920SetListsMatchTheReleaseCatalog`: the app and platform lists equal `internal/releasecandidate`'s. `TestUPDV0920AppArchiveWithoutNotices`: an app archive with no notice file is accepted |
| UPD-V0-921 | `rollback`, `rollbackReceipt` (`Supersedes`), `carryForward`, `carryInterrupted`, `carryMembers`, `restoreMember`, `restoreSwitched`, `keepPrevious`, `activate`, `createAbsent` | `TestUPDV0921RollbackAndInterruptedSetRestore`: rollback restores `corvint` and a previous `corvint-docs` and removes the two apps absent before; a second rollback matches no receipt; a hand-changed `corvint-mcp` refuses naming it with nothing changed, and once that member is back at its previous state the rollback reruns; an apply cancelled after the first app switched returns an error with every destination as before. `TestUPDV0921CompletionKeepsTheRollbackAnchor`: apply, delete `corvint-mcp`, completion apply, rollback returns `corvint` and `corvint-docs` to their bytes before the first apply and removes the other apps, and a second rollback refuses; a completion cancelled after its receipt was written withdraws it, leaving only the first receipt, and rollback still reaches the set before the first apply; `TestUPDV0921CancelledCompletionRestoresPreRunMembers`: a cancelled completion with new member bytes restores the pre-run set and a later rollback reaches the set before the first apply; `TestUPDV0921RetryAfterKillKeepsMemberAnchors`: an apply killed at the `corvint` switch, then retried against the same release or a newer one, rolls back to the set before either run; a completion with no earlier receipt rolls back to `corvint` `unchanged` (not rewritten) and a second rollback refuses with nothing to restore. `TestUPDV0921SwitchFailuresRestoreTheApps`: a `corvint` activation conflict after every app switched restores them; a destination that appears before an absent app is placed refuses, keeps that file and restores the switched app. `TestUPDV0921RollbackRefusesATamperedMember`: a receipt member with an unknown name or another destination refuses with nothing changed. The link-refused fallback of `createAbsent` is not exercised by a test |
| UPD-V0-922 | `prepareApps` errors, `appsPending`, `applySet` | `TestUPDV0922MissingAppRefusesAndEqualBuildCompletesTheSet`: a missing `corvint-mcp` archive and a missing `corvint-docs` `SHA256SUMS` row refuse naming the app with nothing changed and no staging kept; `corvint` at the release build with the apps absent installs them without rewriting `corvint` and answers `applied`, then `unchanged`; `darwin_amd64` installs `corvint` alone with the qualification line |
| UPD-V0-006 | owned bounded process probes | `TestUPDV0006SubprocessCancellationCleanup`: timeout/interruption descendant cleanup |

Actual macOS evidence MUST start disposable installs with retained Core/Tasks bytes, exercise the
published release check/apply path, upgrade Tasks build163 to build202, and restore the exact old
SHA-256. Negative checksum/availability/download/compatibility cases are deterministic fixtures;
fixtures do not qualify remote publisher identity or every platform. Linux and other host outcomes
remain NOT_RUN until observed. Retain original command output and independent findings in the task
build-log entry; do not replace full Tasks qualification with this install smoke.

## Rollout, rollback and maintenance

Build separately with `go build ./cmd/corvint-update`; install only this optional operator executable.
Keep existing Core/Tasks paths and stores. Adopt the command in this machine's existing update
heartbeat after focused checks, actual macOS lifecycle and independent review. Disabling the caller's
schedule/removing the separate updater returns to the manual baseline. Rollback remains explicit
and local, and reaches one step back once `UPD-V0-007` has pruned superseded transactions. Recheck official archive/manifest layouts when releases drift; refuse unknown layouts
instead of guessing. Any claim of stable delivery or additional platform support needs its own
retained acceptance evidence and owner-approved promotion.

## Remaining decisions

Technical contract acceptance, publisher-authenticated distribution and full Tasks runtime
qualification remain open. The requested local outcome can be observed without claiming those
promotions. Native ticket completion still needs the current queue's integration and gate rules.
