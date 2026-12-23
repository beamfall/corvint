#!/usr/bin/env bash
# usage: script/heavy.sh [NAME=VALUE...] COMMAND [ARG...]
#        script/heavy.sh --admit-only COMMAND [ARG...]
#        script/heavy.sh --print-lock-dir
#
# --admit-only takes a slot (load gate, niceness, -p bound, GOCACHE default) for COMMAND without
# reading its arguments: no selection policy, sh -c unwrapping, -timeout or offload, so a codex
# prompt or a make recipe is never misread; under a make dry run (MAKEFLAGS with n) it runs
# COMMAND directly (ASD-V0-930). The Makefile's HEAVY_ADMIT and script/codex-review.sh use it.
#
# --print-lock-dir prints the slot lock directory a run would use (HEAVY_LOCK_DIR, else HEAVY_CONFIG,
# else the default below), exactly as given (a relative one is relative to the working directory),
# and exits 0 without creating it or taking a slot (DCW-V0-357).
#
# Runs one heavy Go command (go test, go build ./..., go vet, a make target that builds) under a
# host-wide counting semaphore, so concurrent lanes queue instead of thrashing the host
# (ASD-V0-014, docs/LANE-ORCHESTRATION.md). A `go test`, `go vet` or `make windows-vet` command may
# instead run on a configured remote Linux host (ASD-V0-028).
# A go test may name several packages; they run as one command, and its failure ends with the
# ASD-V0-940 cause line like any other (ASD-V0-980).
#
#   HEAVY_SLOTS     concurrent heavy commands admitted host-wide; default max(1, CPUs/4)
#   HEAVY_P         Go build/test parallelism (-p) exported through GOFLAGS unless GOFLAGS already
#                   sets -p; default max(1, CPUs/HEAVY_SLOTS). An explicit -p argument still wins.
#                   Local commands also inherit GOMAXPROCS=HEAVY_P unless the caller set it
#                   (ASD-V0-2477); an argv GOMAXPROCS assignment still wins.
#                   With no GOFLAGS in the environment, -p is appended to `go env GOFLAGS` (a GOENV
#                   or $GOROOT/go.env value), which the exported GOFLAGS would otherwise replace.
#   GO_TEST_P       the Makefile's package parallelism (GOC-V0-095). With HEAVY_P unset it is the -p
#                   exported through GOFLAGS, at most the CPU count; GOMAXPROCS keeps the HEAVY_P
#                   default. --admit-only ignores it, so no gate-ledger key (which binds GOFLAGS)
#                   depends on it, and an offloaded command uses the remote host's own bound.
#   HEAVY_LOCK_DIR  directory holding the slot lock files; default /tmp/corvint-heavy-<uid>.
#                   Every lane on the host must use the same directory and the same HEAVY_SLOTS.
#   HEAVY_NICE      scheduling niceness the command runs at (0..19); default 10, so hook adapters
#                   keep their CPU share under lane test load (AHI-199). 0 keeps the caller's
#                   priority; a caller already nicer than HEAVY_NICE is never raised.
#   HEAVY_CONFIG    optional KEY=VALUE file read for any HEAVY_* setting the environment leaves
#                   unset; default ${XDG_CONFIG_HOME:-$HOME/.config}/corvint/heavy.env.
#                   Every run prints `heavy.sh: host=H why=W` first (ASD-V0-920): the host the
#                   command is routed to (`local` or HEAVY_REMOTE_HOST) and why, naming whether the
#                   host came from the environment or this file, or that neither set it.
#
# Lane policy (ASD-V0-030, ported from the lane prototype so its cutover loses nothing):
#   HEAVY_WHOLE_REASON   a `go test` without `-run` (a whole package) is refused with exit 2 unless
#                        this names why, for example "corvint selected the package whole" or Corvint's
#                        FALLBACK/UNKNOWN reason. Select units with `corvint test --base SHA --dry-run`.
#                        It (and HEAVY_LOCAL_REASON) may also be a leading NAME=VALUE word or an
#                        `env NAME=VALUE` word before the command; `go test -c` runs no test and
#                        needs no reason (ASD-V0-910).
#   HEAVY_SMALL_TEST_BYTES  a whole-package `go test` whose every package is a plain local directory
#                        under tools/ or conformance/ (no `...`) and whose *_test.go files total at
#                        most this many bytes runs without HEAVY_WHOLE_REASON, logged as
#                        `whole reason=small-package:NB` (ASD-V0-074, V1-3120); default 49152. On
#                        2026-10-30 the six such packages measured (4-45 KB of tests) each ran whole
#                        in 0.6-16 s; cmd/ and internal/ packages are never exempt. 0 disables it.
#   HEAVY_SELECTION      a `corvint test --base SHA --dry-run --manifest M` manifest of HEAD; a
#                        whole-package go test whose every ./REL package M selects whole needs no
#                        HEAVY_WHOLE_REASON, logged `whole reason=corvint-selection:HEX12` (ASD-V0-891).
#                        `script/heavy.sh --plan M` prints one such command per unit of M, runs none.
#                        A relative .git/REL resolves to Git's path (linked worktrees); when M
#                        admits nothing, one `HEAVY_SELECTION=M not admitted: REASON` line says why
#                        (ASD-V0-722). A `go test -c` only compiles and needs no reason (ASD-V0-721).
#                        A FULL manifest prints one `heavy.sh: FULL-selection: ...` stderr line with
#                        its recorded reason and incomplete entries on every go test and --plan
#                        (ASD-V0-5190); every log line under it carries `scope=S` and every --plan
#                        command `HEAVY_SELECTION_SCOPE=S` (S FULL, NARROWED, NOTHING or UNKNOWN for
#                        a manifest without one; ASD-V0-5191).
#   HEAVY_SELECTION_SCOPE  the scope a recorded --plan command claims; a go test whose
#                        HEAVY_SELECTION manifest is unset, unreadable or of another scope is refused
#                        with exit 2 before it runs (selection-scope-mismatch, ASD-V0-5192).
#   HEAVY_REUSE          a `corvint test reuse decide --out D` decision of HEAD; `--plan M` then prints
#                        `# reused go:P: ...` instead of a command for each package D decides REUSE
#                        (AFP-V0-2326). A decision of another head or an unreadable one is not applied,
#                        named on one stderr line, and the full plan prints.
#   HEAVY_GO_TEST_TIMEOUT  a go test naming no -timeout (argument, -test.timeout or GOFLAGS) gets
#                        `-timeout VALUE` after `test`, before any offload; default 30m, off adds none
#                        (ASD-V0-938, V1-3630).
#   sh -c / bash -c      a wrapped string holding go test or go vet is unwrapped into its words when it
#                        is a simple command (quotes and escapes only; leading NAME=V words via env)
#                        and refused with exit 2 otherwise; other wrapped strings run as given
#                        (ASD-V0-939, V1-3628).
#   HEAVY_MIN_FREE_GB    whole GiB a scratch or Go-cache file system must have free, default 3, 0
#                        off (ASD-V0-937): a remote below it is unavailable (exit 97, so the next host
#                        or the fallback runs it) and is ordered last by the probe; a local run below
#                        it warns and logs `lowdisk-local` but still runs. Every low-disk line is
#                        followed by one `heavy.sh: to free space: ...` hint (ASD-V0-062).
#   HEAVY_REFUSE_FREE_GB whole GiB below which a local run is refused instead (ASD-V0-062, V1-3824):
#                        default 1, 0 off. It prints `heavy.sh: REFUSED low-disk (exit 2)`, logs
#                        `lowdisk-refused`, and runs nothing, so a full /tmp the agent harness shares
#                        keeps its last space for command output.
#   HEAVY_TMP_FSTYPE     the file-system type of /tmp, read on Linux with `stat -f -c %T /tmp` when
#                        unset. When it is `tmpfs` (a RAM-backed /tmp, 16 GiB on WSL), a local run
#                        whose caller set neither GOCACHE nor CORVINT_GOCACHE uses
#                        ${XDG_CACHE_HOME:-$HOME/.cache}/corvint-go-build-cache, the remote half's
#                        default, and one whose caller set no TMPDIR uses .../corvint-tmp, naming both
#                        on one stderr line (ASD-V0-061, V1-3824, V1-2904). `disk` keeps the /tmp paths.
#                        On a tmpfs, a caller's GOCACHE or CORVINT_GOCACHE at or below the tmpfs root,
#                        and a CORVINT_GOCACHE that would be derived from a TMPDIR there, move to the
#                        home-disk cache too, one line each (V1-2691).
#   HEAVY_TMP_ROOT       the directory HEAVY_TMP_FSTYPE describes and stat probes, default /tmp.
#   HEAVY_TMPFS_CACHE_GIB  on a tmpfs, the automatic trim (HEAVY_CACHE_TRIM_HOURS) also bounds
#                        HEAVY_TMP_ROOT/corvint-go-build-cache, the cache a make recipe run outside
#                        this wrapper fills, to this many GiB of entries over an hour old (default 2;
#                        V1-2691).
#   HEAVY_CACHE_TRIM_HOURS  hours between automatic Go cache trims, default 6, 0 off (ASD-V0-104,
#                        V1-3787): a local run whose HEAVY_LOCK_DIR/cache-trim.stamp is missing or
#                        older runs `go-cache-trim.sh --apply` on its GOCACHE and TMPDIR first, with
#                        that script's bounds (entries over 12 h old, down to 20 GiB or 40% of the
#                        file system); a failed trim warns and the run still goes ahead.
#   HEAVY_SELECTION_LOG  every `go test` appends `UTC selected|whole reason=Q|refused pwd=... cmd=...`
#                        here; default HEAVY_LOCK_DIR/selection.log.
#   Unwritable paths    before routing, probe the lock directory/files, logs and transport TMPDIR;
#                        before local admission, also probe effective TMPDIR, GOTMPDIR (when set),
#                        GOCACHE and CORVINT_GOCACHE. Refuse once with exit 2 and a
#                        fix: line naming writable overrides under $PWD/.lane-tmp (ASD-V0-1972).
#                        Keep HEAVY_LOCK_DIR shared with the host lanes when choosing an override.
#   HEAVY_LOCAL_REASON   with HEAVY_REMOTE=0, a go test, go vet or make windows-vet is refused with exit
#                        2 (logged as reason=refused-local) unless this names why it needs this host.
#   HEAVY_MAX_LOAD       a local run first waits while the integer 1-minute load average exceeds this,
#                        checking every 5 s, for at most HEAVY_LOAD_WAIT seconds (default 120); an
#                        unreadable load average does not wait. Unset, the threshold is
#                        floor(HEAVY_LOAD_PER_CPU x CPUs), HEAVY_LOAD_PER_CPU defaulting to 1.0
#                        (ASD-V0-932). A nested admission does not wait (ASD-V0-931).
#   HEAVY_CLASS          light admits a short, bounded command on its own pool of HEAVY_LIGHT_SLOTS
#                        slots (default 2, 1..16) in LOCK_DIR/light, so it never queues behind the
#                        heavy slots; it still passes the load gate. It runs under a hard cap of
#                        HEAVY_LIGHT_MAX_SECS seconds (default 300): past it the command's process group
#                        is stopped (TERM, then KILL 5 s later), the run exits 124 with cause=light-cap
#                        and one `heavy.sh: rerun as heavy:` line. heavy (the default) is unchanged.
#                        Only the environment sets it, never the config file; a nested admission takes
#                        its holder's class; an offload is unchanged (ASD-V0-731, NEW-B6).
#   TMPDIR               the command runs with a private TMPDIR, heavy-run.XXXXXX under this one
#                        (else /tmp), removed with all its contents when the run ends, including
#                        after a forwarded signal or a timeout or cap kill; only a KILL of the
#                        wrapper itself leaves it. A local run's CORVINT_GOCACHE stays the cache
#                        derived from the caller's TMPDIR (ASD-V0-734, V1-4319). Go tests instead
#                        share a stable heavy-go-test-UID child for Go result-cache reuse; the last
#                        active test run cleans its contents under a lock (ASD-V0-734, V1-4725).
#                        GOTMPDIR is unchanged, including when it is unset. The slot holder prints
#                        one `heavy.sh: TMPDIR=PATH` line naming the TMPDIR the command gets, or
#                        `unset` (ASD-V0-9950, V1-4841).
#
# Run telemetry (ASD-V0-037, V1-2905). This file is the one runner: its remote half is the same file,
# shipped over ssh on every offload, so no copy lives on a remote host. Every run prints
# `heavy.sh: script sha256=HASH PATH` to stderr, and every selection-log line ends with
# `script=HASH12` (its first 12 hex digits), so a log line names the exact runner that wrote it.
# The selection log also gets, per run:
#   UTC offload host=H pack=Ns remote=Ns rc=N [receive=Ns wait=Ns prepare=Ns run=Ns worktree=W] ...
#       each offload attempt; the bracketed fields are the remote's phase line when it printed one.
#   UTC fallback host=H ...   an offload that stayed unavailable after its retry and ran locally.
#   UTC local wait=Ns run=Ns rc=N loadwait=Ns load=L queue=Ns ...   each local run, after the command
#       exits: slot wait, run wall time, status, the load-gate wait and the starting 1-minute load
#       (ASD-V0-970), and the whole queue wait (ASD-V0-935); the
#       holder also prints `heavy.sh: done queue=Ns (load=Ns slot=Ns) run=Ns rc=N` to stderr.
#   UTC pick hosts=H:LOAD/CPUS|H:down,... chose=H probe=Ns ...   the remote choice (ASD-V0-933).
#   UTC darwin-local n=N first=F ...   a darwin-only run kept on a Darwin host (ASD-V0-934).
#   UTC alert remote-unavailable streak=N host=H ...   when the last HEAVY_FALLBACK_ALERT (default
#       3; 0 disables) fallbacks happened with no successful offload between them (an offload with
#       any status other than 97 or ssh's 255 ends a streak); the same text goes to stderr.
#
# Remote offload (ASD-V0-028), only when HEAVY_REMOTE_HOST is set and the command contains `go test`,
# `go vet` or `make windows-vet`:
#   HEAVY_REMOTE_HOST     ssh destination; unset or empty means every command runs locally (set
#                         empty in the environment, it also overrides HEAVY_REMOTE_HOSTS).
#   HEAVY_REMOTE_HOSTS    several ssh destinations (whitespace or commas), winning over
#                         HEAVY_REMOTE_HOST (ASD-V0-933, V1-3518). Put a user and port in the
#                         destination (ssh://user@host:2222) or ~/.ssh/config; every other
#                         HEAVY_REMOTE_* setting applies to each host. With two or more, each host is
#                         probed (one ssh, bounded by HEAVY_REMOTE_PROBE_TIMEOUT seconds, default 15)
#                         for its 1-minute load and CPU count; an offload tries the hosts once each by
#                         load per CPU, unreachable ones last, and the retry and local fallback below
#                         apply only when all were unavailable. A build tries the first only.
#   HEAVY_REMOTE          0 runs this command locally (darwin-specific tests); default 1.
#   Darwin-only files (V1-2552): before each offload of a go test or go vet, the package arguments
#   that are local paths (`./x`, `./x/...`, `.`) are scanned for Go files the Linux remote neither
#   builds nor runs: a `_darwin.go`, `_darwin_test.go` or `_darwin_<arch>` name, or a `//go:build`
#   line that requires darwin (`darwin` alone or joined only by `&&`). When any exist, one stderr
#   line and a `darwin-only` selection-log line name the count and the first file, so such a run is
#   never offloaded silently; HEAVY_REMOTE=0 with HEAVY_LOCAL_REASON runs them on this host. On a
#   Darwin host (uname -s) such a command is never offloaded: it runs here without
#   HEAVY_LOCAL_REASON after a stderr line and `darwin-local` fallback- and selection-log lines
#   (ASD-V0-934).
#   HEAVY_REMOTE_RETRY    seconds before the one retry of an unavailable offload; default 15.
#   HEAVY_FALLBACK_LOG    file every local run of an offloadable command is appended to (UTC time,
#                         pwd, reason, command); default HEAVY_LOCK_DIR/fallback.log.
#   HEAVY_REMOTE_SHELL    remote command that runs bash on the script it reads from stdin; default
#                         `bash -s` (a Windows host with WSL: `wsl -d Ubuntu -- bash -s; exit $LASTEXITCODE`).
#   HEAVY_REMOTE_CLONE    remote clone of this repository's origin; default $HOME/corvint.
#   HEAVY_REMOTE_ROOT     remote scratch and lock root; default $HOME/.cache/corvint-heavy.
#   HEAVY_REMOTE_SLOTS    remote concurrent commands; default max(1, remote CPUs/4).
#   HEAVY_REMOTE_GOMAXPROCS  GOMAXPROCS the remote command runs with, so each slot's test binaries
#                         stay within their share of the remote CPUs (V1-1628); default the remote
#                         -p, max(1, remote CPUs/slots); 0 sets none. A GOMAXPROCS the caller exported
#                         travels with the command and wins over it and over the remote environment
#                         file (ASD-V0-835); a leading GOMAXPROCS=N word wins over all of them.
#   HEAVY_REMOTE_ENV      host-only configuration sourced first (for example the pinned Go PATH).
#                        Its real path must be outside every Git checkout, the caller checkout,
#                        remote clone and remote worktree area; refusal is an infra error (97).
#   HEAVY_REMOTE_TIMEOUT  bound on the remote command's run once it holds a remote slot, enforced with
#                         timeout(1), which the remote must have; the slot wait is not bounded; default 40m.
#   HEAVY_REMOTE_BUSY_PROCESS  process name (pgrep -x) whose presence on the remote makes the offload
#                         unavailable (exit 97, so the command runs locally after the retry); for a box
#                         that also hosts CI runners, Runner.Worker. Unset: never busy.
#   HEAVY_CI_REPO         owner/name of the GitHub repository whose Actions runs keep work off the
#                         remote (ASD-V0-040); default this checkout's origin when it is on github.com;
#                         `off` disables the guard.
#   HEAVY_CI_GH           the gh command that answers the query; default gh.
#   HEAVY_CI_STATUSES     run statuses that count as CI running; default "queued in_progress".
#   HEAVY_CI_TIMEOUT      seconds each query may take; default 20.
#   HEAVY_CI_GUARD        auto (default) skips the guard while the CI repository's Actions variable
#                         CORVINT_SELF_HOSTED reads `off` (CI on GitHub-hosted runners); on always
#                         guards; off never guards.
#   HEAVY_BUILD_OFFLOAD   0 keeps builds local; default 1 (ASD-V0-041).
#   HEAVY_REMOTE_BUILD_MAX_LOAD  the remote's 1-minute load above which a build stays local; default 16.
# CI guard (ASD-V0-040, owner rule of 2026-10-28): the remote's runners are the CI, so before any
# offload (test, vet or build) the wrapper asks `gh run list --repo HEAVY_CI_REPO --status S --limit 5
# --json databaseId --jq length` for each status S. Any run, a failed or non-numeric answer or a query
# that outlives HEAVY_CI_TIMEOUT keeps the work local: one stderr line, a `ci-running` fallback-log
# line and a `ci-busy` selection-log line (not a fallback for the alert streak), and no
# HEAVY_LOCAL_REASON is needed. With no repository (HEAVY_CI_REPO=off, or unset with a non-GitHub
# origin) nothing is queried. Under HEAVY_CI_GUARD=auto the wrapper first asks `gh variable get
# CORVINT_SELF_HOSTED --repo HEAVY_CI_REPO`, bounded by HEAVY_CI_TIMEOUT: the answer `off` means CI
# runs on GitHub-hosted runners, not the remote, so the run query is skipped and the work offloads;
# any other answer, a failure or a timeout leaves the guard in force (fail closed).
# Build offload (ASD-V0-041): `go build`, `make ... build` and `make ... tasks-build` cross-compile on
# the remote for this host's GOOS/GOARCH (Go's cross-build default CGO_ENABLED=0) in one try, only
# while the remote's load is at most HEAVY_REMOTE_BUILD_MAX_LOAD and no CI runs. Absolute outputs
# (-o P, -o=P, NAME_BIN=P) are built under the remote worktree and installed at P; relative ones
# land at the same checkout path. Every file the build wrote under the worktree is copied back (a
# tracked path only when it still holds its tested content; ignored outputs are overwritten, as a
# local build would). A busy, unavailable or failed copy-back (exit 96 or 97), an argument with a
# .. component or a file-writing GOFLAGS builds locally with one `build-local` log line each.
# The remote runs the command at this checkout's exact tree (HEAD as a bundle over its origin/main
# merge base, plus the uncommitted diff and untracked files under 50 MB) in a detached worktree
# of the remote slot (HEAVY_REMOTE_ROOT/wt/heavy-slotN, kept and reset on each run so the Go build
# cache hits; V1-2819), admitted through the same flock semaphore under HEAVY_REMOTE_ROOT, and
# prints `heavy.sh: phase receive= wait= prepare= run= worktree=` wall-clocks.
# Untracked files travel whenever `git ls-files -o --exclude-standard` lists any (V1-2802). The
# tested content is identified by the Git tree of the working tree (HEAD plus staged, unstaged and
# untracked non-ignored changes, written through a scratch index) and its count of paths differing
# from HEAD: the remote rebuilds that tree, refuses to run (exit 97) when its tree differs, and
# prints `running on HOST OS/ARCH GOVERSION at HEAD [+wip] tree=TREE dirty=N`. A local run of an
# offloadable command prints `running locally at HEAD tree=TREE dirty=N` (tree=unknown when Git
# cannot compute it).
# Any clone (ASD-V0-056, V1-3202): when origin is a local repository with an origin of its own (a
# plain `git clone` of a lane checkout), that origin's URL and that repository's origin/main stand in
# for origin and origin/main, one hop only. A checkout that cannot offload (no Git checkout, no
# origin, the base missing, or no history shared with it) prints `heavy.sh: offload unavailable from
# this checkout: REASON` once and runs locally, unretried.
# When the host is unreachable or the remote cannot reproduce the tree (exit 97, or ssh's 255), the
# offload is retried once after HEAVY_REMOTE_RETRY seconds; if that also fails, one stderr line says
# so and the command runs locally under the local semaphore. A failure to prepare the payload here is
# not retried. A TERM, INT or HUP to this wrapper during an offload stops the local ssh and exits
# 143, 130 or 129; the remote command keeps running until it ends or HEAVY_REMOTE_TIMEOUT stops it.
# Each local run of an offloadable command (unavailable, HEAVY_REMOTE=0, a file-writing flag) is
# appended to HEAVY_FALLBACK_LOG, so host load from local runs stays visible. Only the argv, the
# caller's exported GOMAXPROCS (ASD-V0-835) and GIT_CONFIG_GLOBAL (ASD-V0-909: the same value, a path
# read on the remote, or unset when the caller has it unset) travel:
# set test environment with `env K=V` inside the command, or as leading K=V words, which become
# `env K=V ...` (ASD-V0-830). GOCACHE/CORVINT_GOCACHE/GOMODCACHE and TMPDIR/GOTMPDIR assignments are
# dropped remotely in every Make form (=, :=, ::=, :::=, +=, ?=, !=, blanks allowed), and a command
# with a file-writing flag (-o, -c, -outputdir, -coverprofile, the profiles, -trace, -test.*), as an
# argument, in a GOFLAGS= argument or in the exported GOFLAGS, always runs locally, because its
# files would stay on the remote.
# Checkout files a remote run writes (DCW-V0-359, V1-2858; for example goldens regenerated with
# -update) are copied back. After the command the remote compares its worktree with the tested tree
# (non-ignored paths, as the tree identity counts them); when they differ it keeps the written files,
# the deleted paths and the command's status in HEAVY_REMOTE_ROOT/out/ID.tar and exits 95, and the
# wrapper fetches that over a second ssh connection, which removes it. Only when every such local
# path still holds its tested content are the files installed (sibling copy, then rename) and the
# deletions made, one `heavy.sh: copied back PATH` line each, and the command's status returned;
# otherwise nothing is changed, the paths are named and the wrapper exits 96 asking for a local run.
# A run that writes no checkout file opens no second connection. Stale stores go after a day.
#
# Remote build cache (V1-2691): /tmp on a Linux host is often a small tmpfs and a Go build cache
# there filled it (ENOSPC). The remote command therefore gets CORVINT_GOCACHE (honoured by the
# Makefile's `?=`, so `make windows-vet` uses it) and GOCACHE (for a plain `go test`/`go vet`) set to
# ${HEAVY_REMOTE_GOCACHE:-${XDG_CACHE_HOME:-$HOME/.cache}/corvint-go-build-cache} on the remote disk,
# unless the remote environment (HEAVY_REMOTE_ENV) already exports them. On Linux both cache paths
# are checked with stat: tmpfs/ramfs caches move to $HOME/.cache/corvint-go-build-cache, even when
# explicitly set in the env file. If that path is RAM-backed too, or its type cannot be checked,
# the remote is unavailable (97), with a fix naming HEAVY_REMOTE_ENV (ASD-V0-2120).
# HEAVY_REMOTE_GOCACHE is
# read on the remote. No remote command default touches /tmp for the Go cache; trim it with
# `make go-cache-trim` if it grows. Except for Go tests' stable, locked namespace (ASD-V0-734),
# the remote command's TMPDIR is a fresh directory under
# ${HEAVY_REMOTE_TMPDIR:-HEAVY_REMOTE_ROOT/tmp} (read on the remote), removed with everything in it
# when the command ends (V1-2563: the remote disk, as on the CI runners, not a tmpfs /tmp), and its
# GOTMPDIR is that directory too unless HEAVY_REMOTE_GOTMPDIR or the env file sets one (ASD-V0-938).
# Caller TMPDIR/GOTMPDIR assignments in argv are dropped even when their paths exist here: remote
# scratch is host-local and per-run, so a Mac /var/folders path cannot override it (ASD-V0-2121).
# Each dropped word is named on one `heavy.sh: remote ignores caller WORD ...` line, and the
# `heavy.sh: TMPDIR=PATH` line names the remote TMPDIR the command used; set HEAVY_REMOTE_TMPDIR in
# the remote environment file to choose another remote scratch root (ASD-V0-9950, V1-4841).
#
# Pinned Go: the repository root's go.mod (else the nearest one) names the pinned release in its
# toolchain line, else its go line. When the go on PATH reports another release and the pinned one
# is installed in $HOME/sdk/goX or the module cache (golang.org/toolchain@v0.0.1-goX.OS-ARCH), its
# bin goes first on PATH, so GOTOOLCHAIN=local commands run it; otherwise one warning line names
# the go that will run.
#
# A slot is an flock(2) on HEAVY_LOCK_DIR/slotN. The command inherits the locked descriptor, so
# the slot stays held while any workload process that kept it runs, even if the wrapper is killed.
# The kernel releases it when the last holder exits, so a dead owner never strands a slot and no
# reclaim step can race a live owner. The holder exports HEAVY_HELD (the slot file) to the command;
# a heavy.sh run inside it (an admitted make target whose steps call heavy.sh) whose HEAVY_HELD names
# a slot of the same lock dir takes the holder's token HEAVY_HELD.inner or any free slot, whichever
# frees first, and never waits for a slot of its own, so nesting cannot deadlock (ASD-V0-931). The
# Makefile prefixes its heavy targets with HEAVY_ADMIT (this script; empty under CI) and
# script/codex-review.sh runs codex through it (ASD-V0-930). The command runs in its own process group. The wrapper waits
# quietly, prints one line to stderr when admitted (slot and wait seconds), forwards INT/TERM/HUP
# to the command's whole process group and exits with the command's status.
#
# The whole script is function definitions followed by one `main` line, so the remote bash parses
# it completely before main reads the offload payload that follows it on the same stdin.
set -uo pipefail

# git ARG...: ASD-V0-909 (V1-3684). heavy.sh's own Git calls ignore a caller's GIT_CONFIG_GLOBAL
# (a lane that points it at a directory or a scratch file made every rev-parse fail, so the run lost
# its tested-tree line and its offload); the wrapped command still inherits it unchanged, on the
# remote too (offload carries it in the payload).
git() { env -u GIT_CONFIG_GLOBAL git "$@"; }

refuse() {
  printf 'heavy.sh: REFUSE %s\n' "$*" >&2
  printf 'heavy.sh: REFUSED %s (exit 2)\n' "${1%% *}" # stdout marker survives `| tail` (V1-3213)
  exit 2
}

# load_config FILE: KEY=VALUE lines (blank and # lines ignored; one level of quotes stripped) for
# HEAVY_* keys the environment leaves unset. Nothing in the file is executed.
load_config() {
  local file=$1 line key value
  [[ -r $file && -f $file ]] || return 0
  while IFS= read -r line || [[ -n $line ]]; do
    [[ $line =~ ^[[:space:]]*(#|$) ]] && continue
    [[ $line =~ ^[[:space:]]*(export[[:space:]]+)?(HEAVY_[A-Z_]+)=(.*)$ ]] || {
      printf 'heavy.sh: ignoring config line in %s: %s\n' "$file" "$line" >&2
      continue
    }
    key=${BASH_REMATCH[2]} value=${BASH_REMATCH[3]}
    [[ $value =~ ^\"(.*)\"$ || $value =~ ^\'(.*)\'$ ]] && value=${BASH_REMATCH[1]}
    [[ -n ${!key+set} ]] || export "$key=$value"
  done < "$file"
}

cpu_count() {
  local n
  n=$(getconf _NPROCESSORS_ONLN 2> /dev/null || sysctl -n hw.ncpu 2> /dev/null || echo 4)
  [[ $n =~ ^[1-9][0-9]*$ ]] || n=4
  printf '%s\n' "$n"
}

pin_go() {
  local d want have cache os arch c
  d=$(git rev-parse --show-toplevel 2> /dev/null)
  if [[ -z $d || ! -f $d/go.mod ]]; then
    d=$PWD
    until [[ -f $d/go.mod || $d == / ]]; do d=$(dirname "$d"); done
  fi
  [[ -f $d/go.mod ]] && command -v go > /dev/null || return 0
  want=$(sed -n 's/^toolchain go\([0-9][0-9.]*\)[[:space:]]*$/\1/p' "$d/go.mod" | head -n 1)
  [[ -n $want ]] || want=$(sed -n 's/^go \([0-9][0-9.]*\)[[:space:]]*$/\1/p' "$d/go.mod" | head -n 1)
  [[ $want =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || return 0 # a language-only line pins no release
  { read -r have; read -r cache; read -r os; read -r arch; } < <(GOTOOLCHAIN=local go env GOVERSION GOMODCACHE GOOS GOARCH 2> /dev/null)
  [[ ${have-} == "go$want" ]] && return 0
  for sdk in "${HOME:-/nonexistent}/sdk/go$want/bin" "${cache-}/golang.org/toolchain@v0.0.1-go$want.${os-}-${arch-}/bin"; do
    if [[ -x $sdk/go && $(GOTOOLCHAIN=local "$sdk/go" env GOVERSION 2> /dev/null) == "go$want" ]]; then
      export PATH="$sdk:$PATH"
      return 0
    fi
  done
  printf 'heavy.sh: pinned go%s not installed; running %s\n' "$want" "${have:-an unknown go}" >&2
}

# slot_limits CPUS: validated slots, parallelism and niceness into the globals slots, par, nice_level.
slot_limits() {
  local cpus=$1
  slots=${HEAVY_SLOTS:-$((cpus / 4 > 0 ? cpus / 4 : 1))}
  if ! [[ $slots =~ ^[1-9][0-9]*$ ]] || ((slots > 64)); then
    refuse "invalid-slots HEAVY_SLOTS=$slots (want 1..64)"
  fi
  par=${HEAVY_P:-$((cpus / slots > 0 ? cpus / slots : 1))}
  if ! [[ $par =~ ^[1-9][0-9]*$ ]] || ((par > cpus)); then
    refuse "invalid-parallelism HEAVY_P=$par (want 1..$cpus)"
  fi
  nice_level=${HEAVY_NICE:-10}
  if ! [[ $nice_level =~ ^(0|[1-9][0-9]?)$ ]] || ((nice_level > 19)); then
    refuse "invalid-nice HEAVY_NICE=$nice_level (want 0..19)"
  fi
}

# command_goflags COMMAND...: resolve defaults using the child's leading environment assignments.
# Unsupported env options cannot establish automatic whole-package authority (ASD-V0-2478).
command_goflags() {
  local arg assignments=()
  for arg in "$@"; do
    if [[ $arg =~ ^[A-Za-z_][A-Za-z0-9_]*= ]]; then
      assignments+=("$arg")
    elif [[ ${arg##*/} == env ]]; then
      :
    elif [[ ${arg##*/} == go ]]; then
      env ${assignments[@]+"${assignments[@]}"} GOTOOLCHAIN=local "$arg" env GOFLAGS 2> /dev/null
      return $?
    else
      return 1
    fi
  done
  return 1
}

# ASD-V0-2475 (V1-4513): an exported GOFLAGS replaces the GOFLAGS that `go env` reads from the GOENV
# file or $GOROOT/go.env, so with none in the environment the bound starts from that value. A value
# that already sets -p is left to go, unexported.
bound_parallelism() {
  local limit=$1 flags=${GOFLAGS-}
  shift
  if flags=$(command_goflags "$@"); then
    :
  elif [[ -z ${GOFLAGS-} ]] && command -v go > /dev/null; then
    flags=$(GOTOOLCHAIN=local go env GOFLAGS 2> /dev/null) || flags=
  else
    flags=${GOFLAGS-}
  fi
  case " $flags " in
    *" -p="* | *" -p "*) ;;
    *) export GOFLAGS="${flags:+$flags }-p=$limit" ;;
  esac
}

# The flock semaphore (see the header): perl -e "$slot_perl" LOCK_DIR SLOTS NICE COMMAND...
# V1-3629: a quoted heredoc, so the perl body may hold any quote; read -d '' ends at EOF with status 1.
IFS= read -r -d '' slot_perl << 'PERL' || :
use strict;
use warnings;
use Fcntl qw(:flock F_SETFD);
use File::Path ();
use File::Find ();
use File::Temp ();
use POSIX qw(setpgid strftime);
use Time::HiRes qw(time);
use Cwd ();
use Config;
my ($dir, $n, $nice, @cmd) = @ARGV;
# ASD-V0-037: HEAVY_RUN_LOG names the selection log a local run appends its status line to, and
# HEAVY_RUN_TAG the suffix that line ends with; neither reaches the command.
my $log = delete $ENV{HEAVY_RUN_LOG} // "";
my $tag = delete $ENV{HEAVY_RUN_TAG} // "";
# ASD-V0-935: HEAVY_RUN_LOAD is the load-gate wait in seconds, logged beside the slot wait; the
# load beside it is sampled once the slot is held, just before the command starts (ASD-V0-970).
my $loadwait = delete $ENV{HEAVY_RUN_LOAD} // 0;
# ASD-V0-731 (NEW-B6): HEAVY_RUN_CLASS names a light admission in its lines, HEAVY_RUN_CAP is its
# hard run-time cap in seconds, and HEAVY_RUN_CAP_HINT the rerun line printed when the cap stops it.
my $cls = delete $ENV{HEAVY_RUN_CLASS} // "";
my $cap = delete $ENV{HEAVY_RUN_CAP} // 0;
my $hint = delete $ENV{HEAVY_RUN_CAP_HINT} // "";
my $test_parent = delete $ENV{HEAVY_RUN_TEST_PARENT};
my $pfx = length $cls ? "$cls " : "";
my $t0 = time;
my ($lock, $slot, $path, $held, $told);
# ASD-V0-931: inside an admitted command (HEAVY_HELD names a slot file of this lock dir) the
# holder's token HEAVY_HELD.inner is a candidate too, and no candidate is waited for, so a nested
# admission runs on its own lane slot or a free one and never deadlocks behind its own holder.
my @cand = map { ["$dir/slot$_", $_] } 1 .. $n;
my $hh = $ENV{HEAVY_HELD} // "";
my $nested = $hh =~ m{^\Q$dir\E/slot([0-9]+(?:\.inner)*)$};
if ($nested) { unshift @cand, ["$hh.inner", "$1.inner"] }
# ASD-V0-926: a run inside an enclosing heavy.sh workload reuses that slot instead of waiting for
# another (nested wrappers would deadlock at HEAVY_SLOTS=1), but only when the inherited descriptor
# is the slot file of this lock directory and its lock is held through it; anything else queues.
my ($hk, $hfd) = (delete $ENV{HEAVY_SLOT} // "", delete $ENV{HEAVY_SLOT_FD} // "");
# Batch 1101a: the ASD-V0-931 inner token applies first; this reuse is for a nested run whose
# HEAVY_HELD does not name a slot of this lock directory.
if (!$nested && $hk =~ /^[1-9][0-9]{0,3}$/ && $hfd =~ /^[0-9]{1,4}$/ && open(my $dup, ">>&", $hfd)) {
    my @a = stat($dup);
    my @b = stat("$dir/slot$hk");
    if (@a && @b && $a[0] == $b[0] && $a[1] == $b[1] && flock($dup, LOCK_EX | LOCK_NB)) {
        ($lock, $slot, $path, $held) = ($dup, $hk, "$dir/slot$hk", 1);
    }
}
until ($lock) {
    for my $c (@cand) {
        open(my $fh, ">>", $c->[0]) or die "heavy.sh: REFUSE lock-open-failed $c->[0]: $!\n";
        if (flock($fh, LOCK_EX | LOCK_NB)) { ($lock, $slot, $path) = ($fh, $c->[1], $c->[0]); last }
        close $fh;
    }
    next if $lock;
    printf STDERR "heavy.sh: queued for a %sslot (%d/%d held)\n", $pfx, $n, $n unless $told++;
    select(undef, undef, undef, 1);
}
unless ($held) {
    truncate($lock, 0);
    syswrite($lock, "$$\n");
}
my $t1 = time;
# ASD-V0-970: sampled once the slot is held (and named), just before the command starts.
my $load = "unknown";
if (qx{sysctl -n vm.loadavg 2>/dev/null} =~ /^\{?\s*([0-9]+)/) { $load = $1 }
elsif (open(my $avg, "<", "/proc/loadavg")) { $load = $1 if <$avg> =~ /^([0-9]+)/; close $avg }
$ENV{HEAVY_HELD} = $path;
if ($held) {
    printf STDERR "heavy.sh: slot %s/%d held by an enclosing heavy.sh\n", $slot, $n;
} else {
    printf STDERR "heavy.sh: %sslot %s/%d after %ds\n", $pfx, $slot, $n, $t1 - $t0;
}
# The command inherits the locked descriptor, so the slot stays held until every process that
# kept it has exited, even when the wrapper itself is killed.
fcntl($lock, F_SETFD, 0) or die "heavy.sh: fcntl failed: $!\n";
# ASD-V0-734 (V1-4319): the command gets a private TMPDIR under the caller's, removed once the run
# is over, after a forwarded INT/TERM/HUP or a timeout or cap kill too, so files a killed test's
# own cleanup never removed do not pile up in a shared (often RAM-backed) /tmp. Go tests use
# a stable test namespace instead, managed below; GOTMPDIR is left unchanged.
my $tparent = length($ENV{TMPDIR} // "") && -d $ENV{TMPDIR} ? $ENV{TMPDIR} : "/tmp";
my $rtmp = eval { File::Temp::tempdir("heavy-run.XXXXXX", DIR => $tparent) };
printf STDERR "heavy.sh: no private TMPDIR under %s; the run uses it directly\n", $tparent unless $rtmp;
# ASD-V0-734 (V1-4725): Go's result cache observes TMPDIR. Use a stable,
# private namespace for test binaries, leaving GOTMPDIR unchanged. Shared locks
# cover concurrent test runs; only an exclusive holder may clear leaked test temporaries.
# The remote runner adds exactly this timeout prefix. env/leading assignments are the local
# forms normalized by main; inspect argv, never words embedded in a shell command or prompt.
my $test_at = @cmd >= 2 && $cmd[0] eq "timeout" ? 2 : 0;
my ($assigned_tmp, $test_env, $env_tmp, $env_opaque);
if (($cmd[$test_at] // "") eq "env") {
    $test_env = 1;
    ++$test_at;
    # Match the env options already recognized by writable_paths before its assignments.
    while ($test_at < @cmd) {
        my $a = $cmd[$test_at];
        my $unset;
        if ($a eq "--") { ++$test_at; last }
        if ($a eq "-i" || $a eq "-" || $a eq "--ignore-environment") {
            ($assigned_tmp, $env_tmp) = ("/tmp", "");
        } elsif ($a eq "-u" && $test_at + 1 < @cmd) {
            $unset = $cmd[++$test_at];
        } elsif ($a =~ /^(?:-u|--unset=)(.+)$/s) {
            $unset = $1;
        } else {
            # An option this scan does not read (env -C DIR, -S STRING, -P PATH) hides the words
            # after it, a TMPDIR= word included: the command's TMPDIR is then not known here.
            $env_opaque = 1 if $a =~ /^-/;
            last;
        }
        ($assigned_tmp, $env_tmp) = ("/tmp", "") if defined($unset) && $unset eq "TMPDIR";
        ++$test_at;
    }
    while ($test_at < @cmd && $cmd[$test_at] =~ /^[A-Za-z_][A-Za-z0-9_]*=/) {
        if ($cmd[$test_at] =~ /^TMPDIR=(.*)$/s) {
            ($assigned_tmp, $env_tmp) = (length($1) ? $1 : "/tmp", $1);
        }
        ++$test_at;
    }
}
my $go_test = $test_at + 1 < @cmd && $cmd[$test_at] =~ m{(?:^|/)go$} && $cmd[$test_at + 1] eq "test";
my ($ttmp, $tlock);
sub clear_test_tmp {
    return unless $ttmp && flock($tlock, LOCK_EX | LOCK_NB);
    opendir(my $dh, $ttmp) or return;
    my @entries = grep { $_ ne "." && $_ ne ".." && $_ ne ".lock" } readdir($dh);
    closedir $dh;
    if (@entries) {
        # File::Path cannot enter mode-000 trees on Unix. Restore directory access before
        # removal, without following symlinks out of this current-user private namespace.
        File::Find::find({ no_chdir => 1, wanted => sub {
            chmod 0700, $File::Find::name if -d $File::Find::name && !-l $File::Find::name;
        } }, map { "$ttmp/$_" } @entries);
        File::Path::remove_tree((map { "$ttmp/$_" } @entries), { error => \my $err });
        printf STDERR "heavy.sh: could not remove the run's TMPDIR %s\n", $ttmp if @$err;
    }
}
if ($go_test) {
    my $parent = $test_parent // $assigned_tmp // $tparent;
    # macOS TMPDIR ends in "/": a "//" here reaches os.TempDir unchanged and makes every
    # t.TempDir() unclean, which absolute-clean-path guards then refuse (V1-4738).
    $parent =~ s{/+\z}{};
    my $candidate = "$parent/heavy-go-test-$<";
    mkdir($candidate, 0700);
    my @st = lstat($candidate);
    if (@st && -d _ && !-l _ && $st[4] == $< && ($st[2] & 0777) == 0700 &&
        open($tlock, ">>", "$candidate/.lock")) {
        $ttmp = $candidate;
        clear_test_tmp(); # Recover leftovers after a KILL of the wrapper, before joining readers.
        if (flock($tlock, LOCK_SH)) {
            fcntl($tlock, F_SETFD, 0) or die "heavy.sh: fcntl failed: $!\n";
        } else {
            $ttmp = undef;
        }
    }
}
# ASD-V0-9950 (V1-4841): say which TMPDIR the command gets. An env word (-i, -u TMPDIR, TMPDIR=)
# wins over the environment, except the Go test namespace, spliced after the command's own words.
# Behind an env option the scan above does not read, the value is reported as unknown, not guessed.
my $cmd_tmp = $go_test && $ttmp ? $ttmp : $env_tmp // ($go_test ? undef : $rtmp) // $ENV{TMPDIR};
$cmd_tmp = "unknown" if $env_opaque;
printf STDERR "heavy.sh: TMPDIR=%s\n", length($cmd_tmp // "") ? $cmd_tmp : "unset";
my $pid = fork;
unless (defined $pid) {
    File::Path::remove_tree($rtmp) if $rtmp;
    die "heavy.sh: fork failed: $!\n";
}
if ($pid == 0) {
    setpgid(0, 0);
    if ($go_test) {
        if ($ttmp) {
            $ENV{TMPDIR} = $ttmp;
            # env -i/-u can erase the inherited value; append after existing assignments.
            splice @cmd, $test_at, 0, "TMPDIR=$ttmp" if $test_env;
        }
    } else {
        $ENV{TMPDIR} = $rtmp if $rtmp;
    }
    setpriority(0, 0, $nice) if $nice > getpriority(0, 0);
    @ENV{qw(HEAVY_SLOT HEAVY_SLOT_FD)} = ($slot, fileno($lock));
    no warnings "exec";
    exec { $cmd[0] } @cmd or print STDERR "heavy.sh: cannot run $cmd[0]: $!\n";
    POSIX::_exit(127);
}
setpgid($pid, $pid);
# The command runs in its own process group; a forwarded signal reaches the whole group.
$SIG{$_} = do { my $s = $_; sub { kill $s, -$pid } } for qw(INT TERM HUP);
# ASD-V0-731: past the cap the whole group gets TERM, then KILL 5 s later, and the run exits 124.
my ($capped, $termed) = (0, 0);
if ($cap) {
    $SIG{ALRM} = sub {
        if ($capped++) { kill "KILL", -$pid; return }
        printf STDERR "heavy.sh: %srun exceeded its %ds cap; stopping it\n", $pfx, $cap;
        $termed = time;
        kill "TERM", -$pid;
        alarm 5;
    };
    alarm $cap;
}
my $got;
do { $got = waitpid($pid, 0) } until $got == $pid || ($got == -1 && !$!{EINTR});
my $status = $?;
alarm 0 if $cap;
# A capped run is over only when its whole group is: a descendant that outlives the command, and
# may ignore TERM, still holds the slot through the inherited lock, so the KILL escalation stays
# armed until no group member is left (bounded, since KILL cannot be ignored).
if ($capped) {
    my $deadline = $capped < 2 ? $termed + 5 : time + 5;
    while (kill(0, -$pid)) {
        if (time >= $deadline) {
            last if $capped >= 2;
            kill "KILL", -$pid;
            ($capped, $deadline) = (2, time + 5);
        }
        select(undef, undef, undef, 0.1);
    }
}
clear_test_tmp();
if ($rtmp) {
    File::Path::remove_tree($rtmp, { error => \my $err });
    printf STDERR "heavy.sh: could not remove the run's TMPDIR %s\n", $rtmp if -e $rtmp;
}
my $rc = $capped ? 124 : $status & 127 ? 128 + ($status & 127) : $status >> 8;
my $t2 = time;
printf STDERR "heavy.sh: done queue=%.1fs (load=%ds slot=%.1fs) run=%.1fs rc=%d\n", $loadwait + $t1 - $t0, $loadwait, $t1 - $t0, $t2 - $t1, $rc;
# ASD-V0-940 (V1-3247): a non-zero exit names its cause, so it never reads as a silent wrapper failure.
if ($rc) {
    my $cause = "command";
    if ($capped) { $cause = "light-cap" }
    elsif ($status & 127) { my @sig = split " ", $Config{sig_name}; $cause = "signal-" . ($sig[$status & 127] // $status & 127) }
    elsif ($cmd[0] eq "timeout" && $rc == 124) { $cause = "timeout" }
    printf STDERR "heavy.sh: exit rc=%d cause=%s cmd=%s\n", $rc, $cause, $cmd[0] eq "timeout" ? $cmd[2] // "" : $cmd[0];
    print STDERR "$hint\n" if $capped && length $hint;
}
if (length $log) {
    my $line = sprintf "%s local wait=%.1fs run=%.1fs rc=%d loadwait=%ds load=%s queue=%.1fs pwd=%s cmd=%s%s\n",
        strftime("%Y-%m-%dT%H:%M:%SZ", gmtime), $t1 - $t0, $t2 - $t1, $rc, $loadwait, $load, $loadwait + $t1 - $t0,
        $ENV{PWD} // Cwd::getcwd(), "@cmd", $tag;
    if (open(my $fh, ">>", $log)) { print $fh $line; close $fh }
    else { print STDERR "heavy.sh: cannot append to $log\n" }
}
exit $rc;
PERL

# origin_key URL: host-independent repository identity (owner/name) of a Git remote URL.
origin_key() {
  local u=${1%/}
  u=${u%.git}
  u=${u#*://}
  u=${u#*@}
  u=${u#*[:/]}
  printf '%s\n' "$u" | tr '[:upper:]' '[:lower:]'
}

# upstream TOP: the effective origin of the checkout at TOP (ASD-V0-056, V1-3202), as
# `URL<TAB>BASEREF`. A plain clone of a local checkout (`git clone ~/corvint scratch`) has a local
# path as its origin, whose `main` may be an unrelated lineage, so when origin is a local repository
# that itself has an origin, that repository's origin URL and its `origin/main` commit stand in, one
# hop only. Otherwise origin and `origin/main`. Fails, with the reason and its recovery on stdout,
# when TOP has no origin, or that repository has no origin/main or its commit is not in TOP.
upstream() {
  local top=$1 url path up ref
  url=$(git -C "$top" remote get-url origin 2> /dev/null) || { printf 'no origin remote\n'; return 1; }
  path=${url#file://}
  if [[ $path == /* || $path == .* ]] && [[ $path != *:* ]]; then
    [[ $path == /* ]] || path=$top/$path
    if up=$(git -C "$path" remote get-url origin 2> /dev/null) && [[ -n $up ]]; then
      ref=$(git -C "$path" rev-parse -q --verify 'refs/remotes/origin/main^{commit}' 2> /dev/null) ||
        { printf 'the source checkout %s has no origin/main; run git -C %s fetch origin\n' "$path" "$path"; return 1; }
      git -C "$top" cat-file -e "$ref^{commit}" 2> /dev/null ||
        { printf 'base %s (origin/main of %s) is not in this clone; run git fetch %s refs/remotes/origin/main\n' "$ref" "$path" "$path"; return 1; }
      printf '%s\t%s\n' "$up" "$ref"
      return 0
    fi
  fi
  printf '%s\torigin/main\n' "$url"
}

# tree_identity TOP INDEX: the content identity of TOP's working tree as Git would commit it (HEAD
# plus staged, unstaged and untracked non-ignored changes) into heavy_tree, and the number of paths
# where it differs from HEAD into heavy_dirty. INDEX is a scratch index file (a copy of the real
# one, so unchanged files are not rehashed); the real index is never written. Writes only blob and
# tree objects to the object store.
tree_identity() {
  local top=$1 index=$2 real
  heavy_tree= heavy_dirty= heavy_copy_err=
  real=$(git -C "$top" rev-parse --path-format=absolute --git-path index 2> /dev/null) || return 1
  /bin/rm -f "$index"
  if [[ -f $real ]] && ! heavy_copy_err=$(/bin/cp -f "$real" "$index" 2>&1); then
    heavy_copy_err=${heavy_copy_err:-cp exited non-zero}
    /bin/rm -f "$index"
    return 1
  fi
  heavy_copy_err=
  GIT_INDEX_FILE=$index git -C "$top" add -A > /dev/null 2>&1 || return 1
  heavy_tree=$(GIT_INDEX_FILE=$index git -C "$top" write-tree 2> /dev/null) || return 1
  heavy_dirty=$(git -C "$top" diff-tree -r --name-only -z HEAD "$heavy_tree" 2> /dev/null | tr -cd '\0' | wc -c | tr -d ' ')
  /bin/rm -f "$index"
  [[ -n $heavy_tree ]]
}

# offload_unavailable REASON: the one stderr line naming why this checkout cannot offload.
offload_unavailable() { printf 'heavy.sh: offload unavailable from this checkout: %s\n' "$1" >&2; }

# offload COMMAND...: run a go test, go vet or (with heavy_build set to the remote's maximum load) a
# build on HEAVY_REMOTE_HOST at this checkout's exact tree. Returns the command's status, or 97 when
# the remote cannot run it.
offload() {
  local top rel head base ref origin t size t0 t1 tree back wip= flags
  t0=$(heavy_now)
  heavy_noretry=1 # cleared once the payload is ready: only a remote failure is retried
  # ASD-V0-056 (V1-3202): a checkout that cannot offload says why, once, before the local run.
  top=$(git rev-parse --show-toplevel 2> /dev/null) || { offload_unavailable 'not a Git checkout'; return 97; }
  origin=$(upstream "$top") || { offload_unavailable "$origin"; return 97; }
  ref=${origin#*$'\t'} origin=${origin%%$'\t'*}
  rel=$(git -C "$PWD" rev-parse --show-prefix 2> /dev/null) || return 97
  rel=${rel%/}
  head=$(git -C "$top" rev-parse HEAD 2> /dev/null) || { offload_unavailable 'no HEAD commit'; return 97; }
  git -C "$top" cat-file -e "$ref^{commit}" 2> /dev/null ||
    { offload_unavailable "base $ref is not in this clone; run git fetch origin main"; return 97; }
  base=$(git -C "$top" merge-base HEAD "$ref" 2> /dev/null) ||
    { offload_unavailable "HEAD shares no history with $ref (a pre-snapshot lineage?); base the branch on origin/main"; return 97; }
  t=$(mktemp -d "${TMPDIR:-/tmp}/heavy-offload.XXXXXX") || return 97
  heavy_tmp=$t # removed by main, or by its EXIT trap when the wrapper is interrupted
  if [[ $head != "$base" ]]; then
    git -C "$top" bundle create -q "$t/head.bundle" HEAD "^$base" < /dev/null 2> /dev/null || return 97
  fi
  git -C "$top" diff --binary HEAD > "$t/wip.patch" 2> /dev/null || return 97
  local tarflags=() files=(meta.env wip.patch)
  tar --version 2> /dev/null | grep -q bsdtar && tarflags=(--no-xattrs --no-mac-metadata)
  # V1-2802: whether untracked files exist is read from the file list, never from the archive
  # size (a tar of one small file is the same 10240-byte record as an empty one). No list, no tar.
  git -C "$top" ls-files -o --exclude-standard -z > "$t/untracked.list" 2> /dev/null || return 97
  if [[ -s $t/untracked.list ]]; then
    (cd "$top" && COPYFILE_DISABLE=1 tar ${tarflags[@]+"${tarflags[@]}"} --null -T "$t/untracked.list" \
      -cf "$t/untracked.tar" 2> /dev/null) || return 97
    size=$(wc -c < "$t/untracked.tar" | tr -d ' ')
    if ((size >= 50000000)); then
      printf 'heavy.sh: untracked files over 50 MB; not offloading\n' >&2
      return 97
    fi
    files+=(untracked.tar)
    wip=1
  fi
  [[ -s $t/wip.patch ]] && wip=1
  # The tested tree's identity, taken after the payload so a later edit shows up as a mismatch
  # on the remote rather than as a wrong label.
  tree_identity "$top" "$t/index" || return 97
  tree=$heavy_tree
  local xgoos='' xgoarch=''
  if [[ -n ${heavy_build-} ]]; then
    { read -r xgoos; read -r xgoarch; } < <(GOTOOLCHAIN=local go env GOOS GOARCH 2> /dev/null)
    [[ -n $xgoos && -n $xgoarch ]] || return 97
  fi
  back=$(od -An -N8 -tx1 /dev/urandom | tr -d ' \n')
  [[ $back =~ ^[0-9a-f]{16}$ ]] || return 97
  {
    printf 'BASE=%q\nHEAD=%q\nRELDIR=%q\nWIP=%q\nORIGIN=%q\n' "$base" "$head" "${rel:-.}" "$wip" "$(origin_key "$origin")"
    printf 'TREE=%q\nDIRTY=%q\nBACK=%q\nCHECKOUT=%q\n' "$heavy_tree" "$heavy_dirty" "$back" "$top"
    printf 'CLONE=%q\nROOT=%q\nSLOTS=%q\nENVFILE=%q\nTIMEOUT=%q\n' "${HEAVY_REMOTE_CLONE-}" "${HEAVY_REMOTE_ROOT-}" \
      "${HEAVY_REMOTE_SLOTS-}" "${HEAVY_REMOTE_ENV-}" "${HEAVY_REMOTE_TIMEOUT:-40m}"
    printf 'BUSY=%q\nGMP=%q\nMINFREE=%q\nCALLER_GMP=%q\n' "${HEAVY_REMOTE_BUSY_PROCESS-}" "${HEAVY_REMOTE_GOMAXPROCS-}" "$heavy_min_free" "${GOMAXPROCS-}"
    printf 'CALLER_GCG_SET=%q\nCALLER_GCG=%q\n' "${GIT_CONFIG_GLOBAL+1}" "${GIT_CONFIG_GLOBAL-}"
    [[ -n ${heavy_build-} ]] && printf 'BUILD=1\nXGOOS=%q\nXGOARCH=%q\nMAXLOAD=%q\n' "$xgoos" "$xgoarch" "$heavy_build"
    printf 'CMD=('
    # Bind Go tests to the sender's effective defaults. A command-local assignment in CMD
    # keeps the envelope's existing fields; serve consumes it before bounding parallelism.
    if [[ " $* " == *" go test "* ]] && flags=$(command_goflags "$@"); then
      printf '%q ' "GOFLAGS=$flags"
    fi
    printf '%q ' "$@"
    printf ')\n'
  } > "$t/meta.env"
  [[ -f $t/head.bundle ]] && files+=(head.bundle)
  local self=${BASH_SOURCE[0]} rc phase=
  mkfifo "$t/stderr" || return 97
  heavy_noretry=
  t1=$(heavy_now)
  # ASD-V0-037: the remote's stderr passes through unchanged, and its phase line is also kept so the
  # selection log records the remote phases. Both run in the background so a signal trapped by main
  # interrupts the wait and stops them (heavy_abort); waiting for the filter makes the kept line
  # complete before it is read.
  perl -e '$| = 1; open(my $p, ">", shift) or die; while (<STDIN>) { print STDERR $_; print $p $_ if /^heavy\.sh: phase / }' \
    "$t/phase" < "$t/stderr" &
  heavy_filter=$!
  {
    printf '__heavy_serve=1\n'
    cat "$self"
    COPYFILE_DISABLE=1 tar ${tarflags[@]+"${tarflags[@]}"} -C "$t" -cf - ${files[@]+"${files[@]}"} | base64
  } | ${HEAVY_REMOTE_SSH:-ssh} -o BatchMode=yes -o ConnectTimeout=5 -o ServerAliveInterval=30 \
    "$HEAVY_REMOTE_HOST" "${HEAVY_REMOTE_SHELL:-bash -s}" 2> "$t/stderr" &
  heavy_ssh=$!
  wait "$heavy_ssh"
  rc=$?
  heavy_ssh=
  wait "$heavy_filter"
  heavy_filter=
  [[ -s $t/phase ]] && phase=" $(sed -n '$s/^heavy\.sh: phase //p' "$t/phase")"
  # V1-2819: the local phases of every offload attempt, then the remote's own phase line.
  selection_log "$(date -u +%Y-%m-%dT%H:%M:%SZ) offload host=$HEAVY_REMOTE_HOST pack=$(heavy_secs "$t0" "$t1")s remote=$(heavy_secs "$t1" "$(heavy_now)")s rc=$rc$phase pwd=$PWD cmd=$*"
  ((rc == 255)) && return 97
  ((rc == 95)) && { copy_back "$top" "$tree" "$back" "$t"; return; }
  return "$rc"
}

# copy_back TOP TREE ID SCRATCH: fetch and remove the remote's store ID of the checkout files a run
# wrote (DCW-V0-359) and install them in TOP when each local path still holds its content in TREE.
# Returns the remote command's status, 95 when there is no store (the command's own status), or 96
# when nothing was installed.
copy_back() {
  local top=$1 tree=$2 id=$3 d=$4/back p want have conflicts=() status
  mkdir -p "$d/files" || return 96
  { printf '__heavy_fetch=%q\n__heavy_fetch_root=%q\n' "$id" "${HEAVY_REMOTE_ROOT-}"; cat "${BASH_SOURCE[0]}"; } |
    ${HEAVY_REMOTE_SSH:-ssh} -o BatchMode=yes -o ConnectTimeout=5 -o ServerAliveInterval=30 \
      "$HEAVY_REMOTE_HOST" "${HEAVY_REMOTE_SHELL:-bash -s}" > "$d/store.b64"
  status=$?
  ((status == 3)) && return 95
  if ((status != 0)) || ! base64 -d < "$d/store.b64" | tar -x -C "$d" 2> /dev/null ||
    ! tar -x -C "$d/files" -f "$d/files.tar" 2> /dev/null || [[ ! $(cat "$d/rc" 2> /dev/null) =~ ^[0-9]{1,3}$ ]]; then
    printf 'heavy.sh: the remote run wrote checkout files that could not be fetched; nothing was copied back. Rerun locally: HEAVY_REMOTE=0 HEAVY_LOCAL_REASON=%q\n' 'writes checkout files' >&2
    return 96
  fi
  # Every written or deleted path must still hold its tested content here (absent when the tested
  # tree lacks it), so a local edit made during the run is never overwritten.
  while IFS= read -r -d '' p; do
    # A build's absolute output, or one absent from the tested tree (ignored or new), is overwritten,
    # as a local build would (ASD-V0-041).
    [[ -n ${heavy_build-} && $p == .rt-abs/* ]] && continue
    want=$(git -C "$top" rev-parse -q --verify "$tree:$p" 2> /dev/null) || want=
    [[ -n ${heavy_build-} && -z $want ]] && continue
    if [[ -e $top/$p || -L $top/$p ]]; then have=$(git -C "$top" hash-object -- "$p" 2> /dev/null) || have=unreadable; else have=; fi
    [[ $have == "$want" ]] || conflicts+=("$p")
  done < <(cat "$d/write.list" "$d/delete.list")
  if ((${#conflicts[@]})); then
    printf 'heavy.sh: the remote run wrote checkout files that changed here meanwhile; nothing was copied back: %s. Rerun locally: HEAVY_REMOTE=0 HEAVY_LOCAL_REASON=%q\n' "${conflicts[*]}" 'writes checkout files' >&2
    return 96
  fi
  local dst
  while IFS= read -r -d '' p; do
    dst=$(build_dest "$top" "$p") || return 96
    # A file the run rewrote with the same content and mode here is not a change: it is neither
    # installed nor listed (V1-4063, ASD-V0-824).
    if [[ -f $dst && ! -L $dst ]] && cmp -s "$d/files/$p" "$dst"; then
      { [[ -x $d/files/$p ]] && [[ -x $dst ]]; } || { [[ ! -x $d/files/$p ]] && [[ ! -x $dst ]]; } && continue
    fi
    # A fresh mktemp sibling, never a predictable name an existing file or symlink could occupy.
    if ! { mkdir -p "$(dirname "$dst")" && tmp=$(mktemp "$dst.heavy-new.XXXXXX") &&
      /bin/cp -p "$d/files/$p" "$tmp" && /bin/mv -f "$tmp" "$dst"; }; then
      [[ -n ${tmp:-} ]] && /bin/rm -f "$tmp"
      printf 'heavy.sh: copying back %s failed; rerun locally: HEAVY_REMOTE=0 HEAVY_LOCAL_REASON=%q\n' "$p" 'writes checkout files' >&2
      return 96
    fi
    printf 'heavy.sh: copied back %s\n' "${dst#"$top/"}" >&2
  done < "$d/write.list"
  while IFS= read -r -d '' p; do
    /bin/rm -f "$top/$p" || return 96
    printf 'heavy.sh: copied back the deletion of %s\n' "$p" >&2
  done < "$d/delete.list"
  return "$(cat "$d/rc")"
}

# build_dest TOP PATH: where a copied-back PATH goes: TOP/PATH, or for a build's .rt-abs/K[/REST]
# the absolute output build_abs[K][/REST] (ASD-V0-041). Returns 1 for an unknown K.
build_dest() {
  local top=$1 p=$2 rest k
  if [[ -z ${heavy_build-} || $p != .rt-abs/* ]]; then
    printf '%s/%s\n' "$top" "$p"
    return 0
  fi
  rest=${p#.rt-abs/}
  k=${rest%%/*}
  [[ $k =~ ^[0-9]+$ && -n ${build_abs[k]-} ]] || return 1
  if [[ $rest == "$k" ]]; then printf '%s\n' "${build_abs[k]%/}"; else printf '%s/%s\n' "${build_abs[k]%/}" "${rest#*/}"; fi
}

# fetch: the remote half of copy_back. Prints the store as base64 and removes it; exit 3 = none.
fetch() {
  local root=${__heavy_fetch_root:-$HOME/.cache/corvint-heavy} f
  root=${root/#\~/$HOME}
  [[ $__heavy_fetch =~ ^[0-9a-f]{16}$ ]] || exit 3
  f=$root/out/$__heavy_fetch.tar
  [[ -f $f ]] || exit 3
  base64 < "$f" | tr -d '\n' && /bin/rm -f "$f"
}

# heavy_now: wall-clock seconds with millisecond precision.
heavy_now() {
  perl -MTime::HiRes=time -e 'printf "%.3f\n", time'
}

# heavy_secs FROM TO: TO - FROM in seconds, one decimal.
heavy_secs() {
  awk -v a="$1" -v b="$2" 'BEGIN { printf "%.1f", b - a }'
}

# worktree_slot DIR N: take the first free of N worktree locks DIR/slotI.lock on descriptor 7, which
# the command inherits so the lock is held until it exits, waiting while all N are held; set
# wt_slot to I. Returns 1 when a lock cannot be opened.
worktree_slot() {
  local dir=$1 n=$2 i
  mkdir -p "$dir" || return 1
  while :; do
    for ((i = 1; i <= n; i++)); do
      exec 7>> "$dir/slot$i.lock" || return 1
      # The flock belongs to the open file description bash keeps on descriptor 7, so it outlives perl.
      perl -MFcntl=:flock -e 'open(my $h, ">>&=", 7) or exit 2; exit(flock($h, LOCK_EX | LOCK_NB) ? 0 : 1)'
      case $? in
        0) wt_slot=$i && return 0 ;;
        1) exec 7>&- ;;
        *) return 1 ;;
      esac
    done
    sleep 1
  done
}

# Keep cleanup in a parsed function body rather than an opaque trap string.
heavy_cleanup_run_tmp() {
  [[ -n ${run_tmp-} ]] && { chmod -R u+rwx "$run_tmp"; /bin/rm -rf "$run_tmp"; }
}

# serve: the remote half. Reads the payload from stdin, reproduces the tree in this slot's reused
# worktree of the remote clone, and runs the command under the remote flock semaphore. Exit 97 =
# the remote cannot run it (the caller then runs locally).
# shellcheck disable=SC1090,SC2153 # meta.env (written by offload) defines BASE, HEAD, ORIGIN, CMD...
serve() {
  local slots par nice_level a cmd=() t0 t1 t2 t3 t4 rc reused=reused common fg drop_re flags i prefix
  t0=$(heavy_now)
  infra() {
    printf 'heavy.sh: remote %s: %s\n' "$(command -p hostname)" "$*" >&2
    exit 97
  }
  root=$HOME/.cache/corvint-heavy
  id=$(date +%s)-$$
  # TSP-V0-004: the default PATH keeps the fresh payload directory provable (this file sets PATH).
  w=$(command -p mktemp -d "${TMPDIR:-/tmp}/corvint-heavy-in.XXXXXX") || infra "mktemp failed"
  # shellcheck disable=SC2016 # expanded when the trap runs
  trap 'git -C "${clone:-/nonexistent}" update-ref -d "refs/heavy/$id" > /dev/null 2>&1
    heavy_cleanup_run_tmp > /dev/null 2>&1
    /bin/rm -rf "$w"' EXIT
  trap 'exit 130' INT TERM HUP
  command -p base64 -d | command -p tar -x -C "$w" || infra "payload decode failed"
  # shellcheck disable=SC1091 # generated by offload
  . "$w/meta.env" || infra "metadata unreadable"
  # AFP-V0-3340/3341: validate on the consuming host, before executing any configuration.
  # Keep this operand in sync with the checked host-source form in the shell analyzer.
  # shellcheck disable=SC2016 # the single-quoted program is Perl, expanded by perl
  [[ -n $ENVFILE ]] && { . "$(command -p perl -MCwd=realpath -MFile::Basename=dirname -e '
    my $file = realpath(shift @ARGV);
    die "host-only ENVFILE: unreadable path\n" unless defined($file) && -f $file && $file !~ /[\r\n]/;
    die "host-only ENVFILE: hard-linked $file\n" if (stat $file)[3] != 1;
    for my $root (@ARGV) {
      $root =~ s{^~(?=/|$)}{$ENV{HOME}};
      next unless length($root) && -e $root;
      $root = realpath($root);
      die "host-only ENVFILE: unresolved root\n" unless defined($root);
      die "host-only ENVFILE: repository path $file\n" if $file eq $root || index($file, "$root/") == 0 || $root eq "/";
    }
    for (my $dir = dirname($file); ; $dir = dirname($dir)) {
      die "host-only ENVFILE: Git checkout $file\n" if -e "$dir/.git" || -l "$dir/.git";
      last if $dir eq dirname($dir);
    }
    print $file;
  ' -- "${ENVFILE/#\~/$HOME}" "${CHECKOUT-}" "${CLONE:-$HOME/corvint}" "${ROOT:-$root}/wt")" || infra "host-only env file $ENVFILE failed"; }
  # ASD-V0-037 (ported from the box prototype): while BUSY runs here (a CI job), the run goes local.
  if [[ -n $BUSY ]] && pgrep -x "$BUSY" > /dev/null 2>&1; then infra "busy: $BUSY is running"; fi
  # ASD-V0-041 (ported from the box prototype): a build runs here only while the box is quiet.
  if [[ -n ${BUILD-} ]]; then
    a=$(load1)
    [[ $a =~ ^[0-9]+$ ]] || infra "busy: load unreadable; building locally"
    ((a <= MAXLOAD)) || infra "busy: load $a above $MAXLOAD; building locally"
  fi
  clone=${CLONE:-$HOME/corvint}
  clone=${clone/#\~/$HOME} # ASD-V0-933: a ~ path from the config expands on each host
  clone=${clone/#\~/$HOME}
  root=${ROOT:-$root}
  root=${root/#\~/$HOME}
  [[ -d $clone/.git || -f $clone/.git ]] || infra "no clone at $clone (set HEAVY_REMOTE_CLONE)"
  [[ $(origin_key "$(git -C "$clone" remote get-url origin 2> /dev/null)") == "$ORIGIN" ]] ||
    infra "clone $clone is not a clone of $ORIGIN"
  git -C "$clone" cat-file -e "$BASE^{commit}" 2> /dev/null || git -C "$clone" fetch -q origin < /dev/null ||
    infra "fetch origin failed"
  git -C "$clone" cat-file -e "$BASE^{commit}" 2> /dev/null || infra "base $BASE is not on origin"
  if [[ $HEAD != "$BASE" ]]; then
    git -C "$clone" fetch -q "$w/head.bundle" "HEAD:refs/heavy/$id" < /dev/null 2> /dev/null || infra "bundle fetch failed"
  fi
  HEAVY_SLOTS=${SLOTS-} HEAVY_NICE=5
  unset HEAVY_P
  slot_limits "$(cpu_count)"
  t1=$(heavy_now)
  # V1-2819: each of the $slots worktree locks owns one worktree at a fixed path, reset to the tested
  # tree on every run. Go keys compiled packages by their directory, so a fresh path per run would
  # rebuild every package of the module; a fixed one lets the remote build cache hit.
  worktree_slot "$root/wt" "$slots" || infra "worktree lock under $root/wt unavailable"
  t2=$(heavy_now)
  wt=$root/wt/heavy-slot$wt_slot
  common=$(git -C "$clone" rev-parse --path-format=absolute --git-common-dir 2> /dev/null)
  if ! {
    [[ -f $wt/.git && $(git -C "$wt" rev-parse --path-format=absolute --git-common-dir) == "$common" ]] &&
      git -C "$wt" checkout -q --detach --force "$HEAD" && git -C "$wt" clean -q -ffdx
  } < /dev/null > /dev/null 2>&1; then
    # Missing, from another clone, or left unusable by an interrupted run: recreate it.
    reused=created
    /bin/rm -rf "$wt"
    git -C "$clone" worktree add -q -f --detach "$wt" "$HEAD" < /dev/null > /dev/null 2>&1 || infra "worktree add failed"
  fi
  cd "$wt" || infra "worktree unreadable"
  if [[ -s $w/wip.patch ]]; then git apply --binary "$w/wip.patch" || infra "uncommitted diff did not apply"; fi
  if [[ -s $w/untracked.tar ]]; then tar -xf "$w/untracked.tar" || infra "untracked files did not unpack"; fi
  tree_identity "$wt" "$w/index" || infra "tree identity unavailable"
  [[ $heavy_tree == "$TREE" ]] || infra "reproduced tree $heavy_tree differs from the local tree $TREE"
  cd "$wt/$RELDIR" || infra "directory $RELDIR missing"
  mkdir -p "$root/slots" || infra "lock dir $root/slots unavailable"
  # V1-2563, V1-2691: the command's temporary files live in a per-run directory on the remote disk
  # (not a tmpfs /tmp), removed afterwards with whatever the tests leaked into it.
  mkdir -p "${HEAVY_REMOTE_TMPDIR:-$root/tmp}" || infra "temp dir ${HEAVY_REMOTE_TMPDIR:-$root/tmp} unavailable"
  run_tmp=$(mktemp -d "${HEAVY_REMOTE_TMPDIR:-$root/tmp}/run.XXXXXX") || infra "per-run temp dir unavailable"
  export TMPDIR=$run_tmp
  # ASD-V0-938 (V1-2691): Go's work files go to the remote disk too, unless the env file chose.
  : "${GOTMPDIR:=${HEAVY_REMOTE_GOTMPDIR:-$run_tmp}}"
  export GOTMPDIR
  mkdir -p "$GOTMPDIR" || infra "GOTMPDIR $GOTMPDIR unavailable"
  pin_go
  : "${CORVINT_GOCACHE:=${HEAVY_REMOTE_GOCACHE:-${XDG_CACHE_HOME:-$HOME/.cache}/corvint-go-build-cache}}"
  : "${GOCACHE:=$CORVINT_GOCACHE}"
  export CORVINT_GOCACHE GOCACHE
  # ASD-V0-930: a Makefile recipe run here is not admitted a second time through this host's heavy.sh.
  export HEAVY_ADMIT=
  remote_caches
  # ASD-V0-937: a host short of scratch or cache space is unavailable (97), so the next one is tried.
  for a in "$run_tmp" "$GOCACHE"; do
    fg=$(free_gb "$a")
    [[ $fg =~ ^[0-9]+$ ]] && ((${MINFREE:-0} > 0 && fg < MINFREE)) && infra "low-disk $a free=${fg}G floor=${MINFREE}G"
  done
  # Offload's leading assignment binds the admitted defaults, even when empty. Consume it
  # before host setup can export receiver-only filters, preserving the original command argv.
  if [[ ${CMD[0]-} == GOFLAGS=* ]]; then
    flags=${CMD[0]#GOFLAGS=}
    # An empty GOFLAGS still permits Go's GOENV defaults. A nonempty neutral bound prevents
    # that fallback, including when the original argv explicitly assigned an empty GOFLAGS.
    flags=${flags:--p=$par}
    export GOFLAGS=$flags
    CMD=("${CMD[@]:1}")
    prefix=1
    for ((i = 0; i < ${#CMD[@]} && prefix; i++)); do
      case ${CMD[i]} in
        GOFLAGS=*) CMD[i]=GOFLAGS=$flags ;;
        env | */env | *=*) ;;
        *) prefix=0 ;;
      esac
    done
  fi
  bound_parallelism "$par" ${CMD[@]+"${CMD[@]}"}
  # V1-1628: -p bounds how many packages build or test at once, not the threads inside one test
  # binary, so a whole-package run on every slot would still contend for all the CPUs.
  # ASD-V0-835: only the argv and this metadata cross ssh, so the caller's exported GOMAXPROCS is
  # carried as CALLER_GMP and applied over the environment file's and the default.
  if [[ -n ${CALLER_GMP-} ]]; then
    export GOMAXPROCS=$CALLER_GMP
  elif [[ -z ${GOMAXPROCS-} ]] && ((${GMP:-$par} > 0)); then
    export GOMAXPROCS=${GMP:-$par}
  fi
  printf 'heavy.sh: remote bound -p=%s GOMAXPROCS=%s\n' "$par" "${GOMAXPROCS:-unset}" >&2
  printf 'heavy.sh: running on %s %s/%s %s at %s%s tree=%s dirty=%s\n' "$(hostname)" "$(go env GOOS 2> /dev/null)" \
    "$(go env GOARCH 2> /dev/null)" "$(go env GOVERSION 2> /dev/null)" "$HEAD" "${WIP:+ +wip}" "$TREE" "$DIRTY" >&2
  if [[ -n ${BUILD-} ]]; then
    # The caller's absolute outputs are built under $wt/.rt-abs (offload's @RT@) for its platform.
    mkdir -p "$wt/.rt-abs" || infra "build output dir unavailable"
    export GOOS=$XGOOS GOARCH=$XGOARCH
    printf 'heavy.sh: building for %s/%s\n' "$GOOS" "$GOARCH" >&2
  fi
  # Caller cache and scratch paths mean nothing here; keep the host-local setup above, including
  # Makefile variable assignments (CORVINT_GOCACHE), env words and leading NAME=VALUE words. Make
  # applies every assignment operator (=, :=, ::=, :::=, +=, ?=, !=, blanks allowed around the name
  # and operator) over the environment, so each form is dropped (ASD-V0-2120, ASD-V0-2121).
  drop_re='^[[:space:]]*(GOCACHE|CORVINT_GOCACHE|GOMODCACHE|TMPDIR|GOTMPDIR)[[:space:]]*(:{0,3}|[+?!])='
  for a in ${CMD[@]+"${CMD[@]}"}; do
    [[ -n ${BUILD-} ]] && a=${a//@RT@/$wt}
    if [[ $a =~ $drop_re ]]; then
      # ASD-V0-9950 (V1-4841): a dropped word, such as a Mac /var/folders TMPDIR, is named, not silent.
      printf 'heavy.sh: remote ignores caller %s (host-local scratch and caches, ASD-V0-2121)\n' "$a" >&2
    else
      cmd+=("$a")
    fi
  done
  command -v timeout > /dev/null || infra "timeout(1) missing; HEAVY_REMOTE_TIMEOUT cannot be enforced"
  # ASD-V0-909: the command sees the caller's GIT_CONFIG_GLOBAL, set or unset, as a local run would,
  # over any value the environment file sets; heavy.sh's own Git calls (the git function) never do.
  if [[ -n ${CALLER_GCG_SET-} ]]; then export GIT_CONFIG_GLOBAL=$CALLER_GCG; else unset GIT_CONFIG_GLOBAL; fi
  : > "$w/marker" || infra "marker unwritable"
  t3=$(heavy_now)
  HEAVY_RUN_TEST_PARENT=${HEAVY_REMOTE_TMPDIR:-$root/tmp} perl -e "$slot_perl" "$root/slots" "$slots" "$nice_level" timeout "$TIMEOUT" ${cmd[@]+"${cmd[@]}"} < /dev/null
  rc=$?
  t4=$(heavy_now)
  # run is the build and the test or vet together (Go does not report them apart).
  printf 'heavy.sh: phase receive=%ss wait=%ss prepare=%ss run=%ss worktree=%s/%s\n' "$(heavy_secs "$t0" "$t1")" \
    "$(heavy_secs "$t1" "$t2")" "$(heavy_secs "$t2" "$t3")" "$(heavy_secs "$t3" "$t4")" "heavy-slot$wt_slot" "$reused" >&2
  if [[ -n ${BUILD-} ]]; then keep_built "$rc" || return 96; else keep_written "$rc" || return 96; fi
  return "$rc"
}

# remote_caches: ASD-V0-2120. An env file can still carry an old /tmp cache setting. Check both
# the plain Go and Makefile cache, following symlinks with stat, before either command can grow it.
remote_caches() {
  local key path fs fallback=$HOME/.cache/corvint-go-build-cache
  for key in CORVINT_GOCACHE GOCACHE; do
    path=${!key}
    mkdir -p "$path" || infra "go cache $path unavailable"
    if [[ $(uname -s) == Linux ]]; then
      fs=$(stat -f -c %T "$path" 2> /dev/null) ||
        infra "cannot check $key=$path; fix: set HEAVY_REMOTE_GOCACHE in HEAVY_REMOTE_ENV to a checkable disk directory"
      case $fs in
        tmpfs | ramfs)
          mkdir -p "$fallback" || infra "go cache $fallback unavailable"
          fs=$(stat -f -c %T "$fallback" 2> /dev/null) || fs=unknown
          case $fs in
            tmpfs | ramfs | unknown)
              infra "$key=$path is RAM-backed and fallback $fallback is $fs; fix: set HEAVY_REMOTE_GOCACHE and both cache variables in HEAVY_REMOTE_ENV to a disk directory" ;;
          esac
          printf 'heavy.sh: remote %s=%s is RAM-backed; using %s\n' "$key" "$path" "$fallback" >&2
          printf -v "$key" '%s' "$fallback"
          ;;
      esac
    fi
  done
}

# keep_written RC: in serve, after the command. When the worktree no longer matches the tested
# tree, store the written files, the deleted paths and RC under $root/out/$BACK.tar and set rc to
# 95 (DCW-V0-359). Returns 1, naming the paths, when they cannot be stored.
# shellcheck disable=SC2153 # BACK and TREE come from meta.env (serve)
keep_written() {
  local o=$w/back
  if ! tree_identity "$wt" "$w/index"; then
    printf 'heavy.sh: remote %s: no worktree identity after the run, so checkout files it wrote cannot be copied back. Rerun locally: HEAVY_REMOTE=0 HEAVY_LOCAL_REASON=%q\n' "$(hostname)" 'writes checkout files' >&2
    return 1
  fi
  [[ $heavy_tree == "$TREE" ]] && return 0
  mkdir -p "$o" "$root/out" || return 1
  find "$root/out" -name '*.tar*' -mmin +1440 -exec /bin/rm -f {} + 2> /dev/null
  git -C "$wt" diff-tree -r --no-renames -z --name-only --diff-filter=d "$TREE" "$heavy_tree" > "$o/write.list" &&
    git -C "$wt" diff-tree -r --no-renames -z --name-only --diff-filter=D "$TREE" "$heavy_tree" > "$o/delete.list" || return 1
  store_back "$1"
}

# keep_built RC: in serve, after a build (ASD-V0-041). When it passed, store every file it wrote
# under the worktree (newer than the run's marker; .git excluded) for copy-back, setting rc to 95.
keep_built() {
  local o=$w/back
  (($1 == 0)) || return 0
  mkdir -p "$o" "$root/out" || return 1
  find "$root/out" -name '*.tar*' -mmin +1440 -exec /bin/rm -f {} + 2> /dev/null
  (cd "$wt" && find . -path ./.git -prune -o -type f -newer "$w/marker" -print0) |
    perl -0 -pe 's#^\./##' > "$o/write.list" || return 1
  : > "$o/delete.list" || return 1
  [[ -s $o/write.list ]] || return 0
  store_back "$1"
}

# store_back RC: write the store $root/out/$BACK.tar of the files in $w/back/write.list (from the
# worktree), the paths in delete.list and RC, and set rc to 95. Returns 1, naming the paths, on failure.
# shellcheck disable=SC2153 # BACK comes from meta.env (serve)
store_back() {
  local o=$w/back n
  n=$(cat "$o/write.list" "$o/delete.list" | tr -cd '\0' | wc -c | tr -d ' ')
  printf '%s\n' "$1" > "$o/rc"
  if [[ ! $BACK =~ ^[0-9a-f]{16}$ ]] ||
    ! (cd "$wt" && tar --null -T "$o/write.list" -cf "$o/files.tar") ||
    ! tar -C "$o" -cf "$root/out/$BACK.tar.part" rc write.list delete.list files.tar ||
    ! /bin/mv -f "$root/out/$BACK.tar.part" "$root/out/$BACK.tar"; then
    printf 'heavy.sh: remote %s: the run wrote %s checkout files that stay on the remote: %s. Rerun locally: HEAVY_REMOTE=0 HEAVY_LOCAL_REASON=%q\n' \
      "$(hostname)" "$n" "$(cat "$o/write.list" "$o/delete.list" | tr '\0' ' ')" 'writes checkout files' >&2
    return 1
  fi
  rc=95
}

# index_copy_refuse DIR ERROR: the ASD-V0-908 refusal, naming DIR's file system (mount point and free
# KiB, as df -Pk reports them) and the copy's own error line.
index_copy_refuse() {
  local vol
  vol=$(df -Pk "$1" 2> /dev/null | awk 'NR == 2 { printf "%s (%s KiB free)", $6, $4 }')
  refuse "index-copy-failed cannot copy the Git index to a scratch file in $1 on volume ${vol:-unknown}: ${2//$'\n'/ }; free space there or set TMPDIR to a writable directory with space"
}

# local_identity COMMAND...: for an offloadable command run here inside a Git checkout, one stderr
# line naming the tested tree (tree_identity), or tree=unknown when it cannot be computed. It is
# taken before slot admission, so an edit made while waiting is not reflected.
local_identity() {
  local top head idx
  offloadable "$@" || return 0
  top=$(git rev-parse --show-toplevel 2> /dev/null) || return 0
  head=$(git -C "$top" rev-parse HEAD 2> /dev/null) || head=unknown
  # ASD-V0-908 (V1-3523): a scratch index that cannot be created or copied (a full or read-only
  # temp volume) refuses before the command runs, naming the volume, instead of a missed cp error.
  local tdir=${TMPDIR:-/tmp} err
  tdir=${tdir%/}
  if ! idx=$(mktemp "$tdir/heavy-index.XXXXXX" 2>&1); then
    err=$idx idx=
    index_copy_refuse "$tdir" "${err:-mktemp failed}"
  fi
  if ! tree_identity "$top" "$idx"; then
    [[ -n ${heavy_copy_err-} ]] && { /bin/rm -f "$idx"; index_copy_refuse "$tdir" "$heavy_copy_err"; }
    heavy_tree=unknown heavy_dirty=unknown
  fi
  [[ -n ${idx-} ]] && /bin/rm -f "$idx"
  printf 'heavy.sh: running locally at %s tree=%s dirty=%s\n' "$head" "$heavy_tree" "$heavy_dirty" >&2
}

# offloadable ARG...: true for a command kind the remote runs (go test, go vet, make windows-vet).
offloadable() {
  case " $* " in
    *" go test "* | *" go vet "* | *" make windows-vet "*) return 0 ;;
  esac
  return 1
}

# buildable ARG...: true for a build the remote may cross-compile (ASD-V0-041).
buildable() {
  local a
  [[ " $* " == *" go build "* ]] && return 0
  [[ " $* " == *" make "* ]] || return 1
  for a; do
    [[ $a == build || $a == tasks-build ]] && return 0
  done
  return 1
}

# build_map COMMAND...: the build command into build_cmd with each absolute output (-o P, -o=P,
# NAME_BIN=P) replaced by @RT@/.rt-abs/K (serve puts the remote worktree for @RT@) and P into
# build_abs[K]; relative outputs keep their checkout path. Returns 1 for an argument with a ..
# component, whose meaning the remote worktree cannot keep.
build_map() {
  local a prev='' k slash
  build_cmd=() build_abs=()
  for a in "$@"; do
    [[ $a =~ (^|[/=])\.\.(/|$) ]] && return 1
    k=${#build_abs[@]} slash=
    [[ $a == */ ]] && slash=/
    if [[ ($prev == -o || $prev == --o) && $a == /?* ]]; then
      build_abs+=("$a")
      a=@RT@/.rt-abs/$k$slash
    elif [[ $a =~ ^(--?o=|[A-Z_]*BIN=)(/.+)$ ]]; then
      build_abs+=("${BASH_REMATCH[2]}")
      a=${BASH_REMATCH[1]}@RT@/.rt-abs/$k$slash
    fi
    build_cmd+=("$a")
    prev=$a
  done
}

# ci_repo: the repository whose Actions runs keep work local (ASD-V0-040): HEAVY_CI_REPO, else this
# checkout's origin when it is on github.com; nothing for HEAVY_CI_REPO=off or another origin.
ci_repo() {
  local r=${HEAVY_CI_REPO-} u
  if [[ -z $r ]]; then
    u=$(upstream "$(git rev-parse --show-toplevel 2> /dev/null)") || return 0
    u=${u%%$'\t'*}
    case $u in *github.com[:/]*) r=$(origin_key "$u") ;; *) return 0 ;; esac
  fi
  [[ $r == off ]] || printf '%s\n' "$r"
}

# ci_gh LIMIT GH... -- ARGS...: run the gh query with its stdin closed and stderr dropped. perl's
# alarm survives the exec, so a hung query ends at LIMIT seconds and fails.
ci_gh() {
  local limit=$1
  shift
  perl -e 'alarm shift; exec @ARGV or exit 127' "$limit" "$@" < /dev/null 2> /dev/null
}

# ci_busy: true, with the evidence in ci_why, when an Actions run of the CI repository has one of
# HEAVY_CI_STATUSES or the query fails, outlives HEAVY_CI_TIMEOUT or answers a non-number
# (ASD-V0-040). False when no repository is configured, under HEAVY_CI_GUARD=off, or under
# HEAVY_CI_GUARD=auto while the repository's CORVINT_SELF_HOSTED variable reads off.
ci_busy() {
  local repo s n total=0 limit=${HEAVY_CI_TIMEOUT:-20} statuses=${HEAVY_CI_STATUSES:-queued in_progress} gh
  local guard=${HEAVY_CI_GUARD:-auto}
  ci_why=''
  case $guard in auto | on) ;; off) return 1 ;; *) refuse "invalid-ci-guard HEAVY_CI_GUARD=$guard (want auto, on or off)" ;; esac
  repo=$(ci_repo)
  [[ -n $repo ]] || return 1
  [[ $repo =~ ^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$ ]] || refuse "invalid-ci-repo HEAVY_CI_REPO=$repo (want owner/name or off)"
  [[ $limit =~ ^[1-9][0-9]{0,2}$ ]] || refuse "invalid-ci-timeout HEAVY_CI_TIMEOUT=$limit (want 1..999 seconds)"
  [[ $statuses =~ ^[[:space:]]*[a-z_]+([[:space:]]+[a-z_]+)*[[:space:]]*$ ]] ||
    refuse "invalid-ci-statuses HEAVY_CI_STATUSES=$statuses (want run statuses such as queued in_progress)"
  read -ra gh <<< "${HEAVY_CI_GH:-gh}"
  ((${#gh[@]})) || gh=(gh)
  # CI on GitHub-hosted runners does not use the remote; any other answer keeps the guard.
  [[ $guard == auto && $(ci_gh "$limit" ${gh[@]+"${gh[@]}"} variable get CORVINT_SELF_HOSTED --repo "$repo") == off ]] && return 1
  for s in $statuses; do
    if ! n=$(ci_gh "$limit" ${gh[@]+"${gh[@]}"} run list --repo "$repo" --status "$s" --limit 5 --json databaseId --jq length) ||
      [[ ! $n =~ ^[0-9]+$ ]]; then
      ci_why="repo=$repo status=$s query-failed"
      return 0
    fi
    total=$((total + n))
  done
  ((total > 0)) || return 1
  ci_why="repo=$repo runs=$total"
}

# ci_local COMMAND...: report and log a command kept local because CI runs (ASD-V0-040).
ci_local() {
  printf 'heavy.sh: CI is running or unknown (%s); not using %s, running locally\n' "$ci_why" "$HEAVY_REMOTE_HOST" >&2
  fallback_log "ci-running $ci_why" "$@"
  selection_log "$(date -u +%Y-%m-%dT%H:%M:%SZ) ci-busy host=$HEAVY_REMOTE_HOST $ci_why pwd=$PWD cmd=$*"
}

# build_local REASON COMMAND...: report and log a build kept local (ASD-V0-041).
build_local() {
  local why=$1
  shift
  printf 'heavy.sh: building locally (%s)\n' "$why" >&2
  fallback_log "build-local $why" "$@"
  selection_log "$(date -u +%Y-%m-%dT%H:%M:%SZ) build-local host=$HEAVY_REMOTE_HOST reason=$(printf %q "$why") pwd=$PWD cmd=$*"
}

# offload_traps: during an offload, an INT/TERM/HUP stops ssh and removes the payload.
offload_traps() {
  trap '/bin/rm -rf "${heavy_tmp-}"' EXIT
  trap 'heavy_abort 130' INT
  trap 'heavy_abort 143' TERM
  trap 'heavy_abort 129' HUP
}

# build_offload COMMAND...: one try at the build on the remote (ASD-V0-041). Returns 0 with the
# build's status in rc, or 1 when the build runs locally.
build_offload() {
  local max=${HEAVY_REMOTE_BUILD_MAX_LOAD:-16} a flags=()
  [[ $max =~ ^[0-9]{1,6}$ ]] || refuse "invalid-build-max-load HEAVY_REMOTE_BUILD_MAX_LOAD=$max (want 0..999999)"
  for a in "$@" "GOFLAGS=${GOFLAGS-}"; do [[ $a == GOFLAGS=* ]] && flags+=("$a"); done
  if writes_files ${flags[@]+"${flags[@]}"}; then
    build_local "GOFLAGS writes files" "$@"
    return 1
  fi
  if ! build_map "$@"; then
    build_local "an argument has a .. component" "$@"
    return 1
  fi
  if ci_busy; then
    ci_local "$@"
    return 1
  fi
  pick_remote "$@"
  offload_traps
  heavy_build=$max
  try_offload ${build_cmd[@]+"${build_cmd[@]}"}
  heavy_build=
  trap - EXIT INT TERM HUP
  case $rc in
    96 | 97)
      build_local "remote busy or unavailable (rc=$rc)" "$@"
      return 1
      ;;
  esac
}

# fallback_log REASON COMMAND...: append one line for a local run of an offloadable command.
fallback_log() {
  local reason=$1
  shift
  printf '%s pwd=%s reason=%s cmd=%s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$PWD" "$reason" "$*" \
    >> "${HEAVY_FALLBACK_LOG:-$lock_dir/fallback.log}" 2> /dev/null ||
    printf 'heavy.sh: cannot append to %s\n' "${HEAVY_FALLBACK_LOG:-$lock_dir/fallback.log}" >&2
}

# try_offload COMMAND...: offload, removing its scratch directory. Sets rc.
try_offload() {
  offload "$@"
  rc=$?
  /bin/rm -rf "${heavy_tmp-}"
}

# heavy_abort STATUS: the offload's INT/TERM/HUP handler. Stops ssh, removes the payload, exits.
heavy_abort() {
  [[ -n ${heavy_ssh-} ]] && kill "$heavy_ssh" 2> /dev/null
  [[ -n ${heavy_filter-} ]] && kill "$heavy_filter" 2> /dev/null
  /bin/rm -rf "${heavy_tmp-}"
  trap - EXIT
  exit "$1"
}

# writes_flag ARG: true for a go flag that writes a file the caller would read afterwards (a
# profile, a coverage file, a test binary).
writes_flag() {
  local f=$1
  [[ $f == --* ]] && f=${f#-}
  case $f in -o | -o=* | -outputdir* | -coverprofile* | -cpuprofile* | -memprofile* | -blockprofile* | \
    -mutexprofile* | -trace | -trace=* | -test.* | -c) return 0 ;;
  esac
  return 1
}

# writes_files ARG...: true when an argument, or a flag inside a GOFLAGS= argument, writes a file;
# such a command runs locally.
writes_files() {
  local a f flags
  for a in "$@"; do
    if [[ $a == GOFLAGS=* ]]; then
      read -ra flags <<< "${a#GOFLAGS=}"
      for f in ${flags[@]+"${flags[@]}"}; do writes_flag "$f" && return 0; done
    fi
    writes_flag "$a" && return 0
  done
  return 1
}

# darwin_only COMMAND...: print the Go files under the command's local package arguments that only
# build for darwin (V1-2552), at most one path per line; prints nothing on any error.
darwin_only() {
  local a d depth
  for a in "$@"; do
    case $a in . | ./*) ;; *) continue ;; esac
    d=${a%/...} depth=(-maxdepth 1)
    [[ $d != "$a" ]] && depth=()
    [[ -d $d ]] || continue
    find "$d" ${depth[@]+"${depth[@]}"} -type f -name '*.go' 2> /dev/null
  done | sort -u | while IFS= read -r a; do
    case ${a##*/} in
      *_darwin.go | *_darwin_test.go | *_darwin_*.go) printf '%s\n' "$a"; continue ;;
    esac
    grep -qE '^//go:build darwin( *&&.*)?$' "$a" 2> /dev/null && ! grep -qE '^//go:build .*\|\|' "$a" 2> /dev/null && printf '%s\n' "$a"
  done
}

# darwin_notice COMMAND...: before an offload, name the darwin-only files the remote will skip.
darwin_notice() {
  local files n
  files=$(darwin_only "$@")
  [[ -n $files ]] || return 0
  n=$(grep -c . <<< "$files")
  printf 'heavy.sh: offloading to %s, which neither builds nor runs %s darwin-only file(s), first %s; HEAVY_REMOTE=0 with HEAVY_LOCAL_REASON runs them here\n' \
    "$HEAVY_REMOTE_HOST" "$n" "$(head -n 1 <<< "$files")" >&2
  selection_log "$(date -u +%Y-%m-%dT%H:%M:%SZ) darwin-only host=$HEAVY_REMOTE_HOST n=$n first=$(head -n 1 <<< "$files") pwd=$PWD cmd=$*"
}

# selection_log LINE: append LINE and this runner's script=HASH12 to the selection log, or say it
# could not.
selection_log() {
  printf '%s script=%s\n' "$1" "${heavy_script:0:12}" >> "${HEAVY_SELECTION_LOG:-$lock_dir/selection.log}" 2> /dev/null ||
    printf 'heavy.sh: cannot append to %s\n' "${HEAVY_SELECTION_LOG:-$lock_dir/selection.log}" >&2
}

# small_package_bytes COMMAND...: print the total *_test.go bytes of the go test's packages and
# succeed when every package is a plain local directory under tools/ or conformance/ and the total
# is at most HEAVY_SMALL_TEST_BYTES (ASD-V0-074, V1-3120). Flags are skipped, with the value of a
# flag that takes one; any other package form (an import path, `...`, a file) fails.
small_package_bytes() {
  local limit=${HEAVY_SMALL_TEST_BYTES:-49152} seen=0 skip=0 prev_go=0 package_state=0 flag arg dir total=0 n=0 f size
  [[ $limit =~ ^[0-9]+$ ]] && ((limit > 0)) || return 1
  for arg in "$@"; do
    if ((!seen)); then [[ $arg == test && $prev_go == 1 ]] && seen=1; [[ $arg == go ]] && prev_go=1 || prev_go=0; continue; fi
    if ((skip)); then skip=0; continue; fi
    # Go accepts one contiguous package list; a later positional word starts the binary tail.
    if [[ $arg == -* ]]; then
      ((package_state != 1)) || package_state=2
    else
      ((package_state != 2)) || return 1
      package_state=1
    fi
    case $arg in
      -C | -C=*) return 1 ;;
      -*)
        go_test_known_flag "$arg" || return 1
        flag=${arg#-}; flag=${flag#-}; flag=${flag#test.}
        if go_test_value_flag "$flag"; then skip=1; fi
        ;;
      *)
        dir=${arg#./}
        [[ $arg == ./* && $dir != *...* && $dir != *..* && ($dir == tools/* || $dir == conformance/*) && -d $dir ]] || return 1
        n=$((n + 1))
        for f in "$dir"/*_test.go; do
          [[ -f $f ]] || continue
          size=$(wc -c < "$f" | tr -d ' ') || return 1
          total=$((total + size))
        done
        ;;
    esac
  done
  (( !skip )) || return 1
  ((n > 0 && total <= limit)) || return 1
  printf '%s\n' "$total"
}

# new_package_base COMMAND...: ASD-V0-2400 (V1-3968). Succeeds, printing the first 12 hex digits of
# the base, when every package argument is a ./REL directory of this checkout that holds a Go file
# and no Go file directly under it exists at the merge base of HEAD and origin/main: a brand-new
# package, whose every test is new, so Corvint's selection runs it whole and no narrower run exists.
# Other flags are skipped as in small_package_bytes; ./..., .., -C, an unresolvable base or a failed
# git call is not admitted.
new_package_base() {
  local seen=0 skip=0 prev_go=0 package_state=0 flag arg dir base n=0 listed
  base=$(git rev-parse --verify -q origin/main 2> /dev/null) && base=$(git merge-base HEAD "$base" 2> /dev/null) && [[ -n $base ]] || return 1
  for arg in "$@"; do
    if ((!seen)); then [[ $arg == test && $prev_go == 1 ]] && seen=1; [[ ${arg##*/} == go ]] && prev_go=1 || prev_go=0; continue; fi
    if ((skip)); then skip=0; continue; fi
    # Go accepts one contiguous package list; a later positional word starts the binary tail.
    if [[ $arg == -* ]]; then
      ((package_state != 1)) || package_state=2
    else
      ((package_state != 2)) || return 1
      package_state=1
    fi
    case $arg in
      -C | -C=*) return 1 ;;
      -*)
        go_test_known_flag "$arg" || return 1
        flag=${arg#-}; flag=${flag#-}; flag=${flag#test.}
        if go_test_value_flag "$flag"; then skip=1; fi
        ;;
      *)
        dir=${arg#./}
        dir=${dir%/}
        [[ $arg == ./* && -n $dir && $dir != *...* && $dir != *..* && -d $dir ]] || return 1
        compgen -G "$dir/*.go" > /dev/null || return 1
        listed=$(git ls-tree --name-only "$base" -- "$dir/" 2> /dev/null) || return 1
        ! grep -q '\.go$' <<< "$listed" || return 1
        n=$((n + 1))
        ;;
    esac
  done
  (( !skip )) || return 1
  ((n > 0)) || return 1
  printf '%s\n' "${base:0:12}"
}

# changed_source_base COMMAND...: ASD-V0-2478. Without a line-level selection, a source edit
# admits its package whole. Compare the merge base through the working tree (staged and unstaged)
# and include untracked source. Every named package must qualify; never infer a glob or -C scope.
changed_source_base() {
  local seen=0 skip=0 prev_go=0 package_state=0 flag arg dir base n=0 path changed found
  base=$(git rev-parse --verify -q origin/main 2> /dev/null) && base=$(git merge-base HEAD "$base" 2> /dev/null) && [[ -n $base ]] || return 1
  for arg in "$@"; do
    if ((!seen)); then [[ $arg == test && $prev_go == 1 ]] && seen=1; [[ ${arg##*/} == go ]] && prev_go=1 || prev_go=0; continue; fi
    if ((skip)); then skip=0; continue; fi
    # Go accepts one contiguous package list; a later positional word starts the binary tail.
    if [[ $arg == -* ]]; then
      ((package_state != 1)) || package_state=2
    else
      ((package_state != 2)) || return 1
      package_state=1
    fi
    case $arg in
      -C | -C=* | -args | --) return 1 ;;
      -*)
        go_test_known_flag "$arg" || return 1
        flag=${arg#-}; flag=${flag#-}; flag=${flag#test.}
        if go_test_value_flag "$flag"; then skip=1; fi
        ;;
      *)
        dir=${arg#./}; dir=${dir%/}
        [[ ($arg == . || $arg == ./*) && -n $dir && $dir != *...* && $dir != *..* && -d $dir ]] || return 1
        changed=$(git -C "$dir" diff --relative --name-only --no-renames "$base" -- . 2> /dev/null) || return 1
        changed+=$'\n'$(git -C "$dir" ls-files --others --exclude-standard -- . 2> /dev/null) || return 1
        found=0
        while IFS= read -r path; do
          [[ $path != */* && $path == *.go && $path != *_test.go ]] && found=1
        done <<< "$changed"
        ((found)) || return 1
        n=$((n + 1))
        ;;
    esac
  done
  (( !skip )) || return 1
  ((n > 0)) || return 1
  printf '%s\n' "${base:0:12}"
}

# whole_run_pattern PATTERN: ASD-V0-2478. A bounded proof that every top-level test/example
# matches; selective subtest patterns and other regexes cannot supply whole-package authority.
whole_run_pattern() {
  case ${1#^} in '' | . | '.*' | '.+') return 0 ;; esac
  return 1
}

# go_test_flag_arity NAME: the closed automatic-admission table (ASD-V0-2478).
# Boolean flags consume no separate operand; value flags consume exactly one unless inline.
# Unknown names return no arity and cannot certify a selection. No prefix/pattern fallback.
go_test_flag_arity() {
  case $1 in
    run | skip | count | list | fuzz | exec | timeout | parallel | cpu | bench | benchtime | shuffle | vet | fuzztime | fuzzminimizetime | outputdir | blockprofile | blockprofilerate | coverprofile | cpuprofile | memprofile | memprofilerate | mutexprofile | mutexprofilefraction | trace | C | p | tags | ldflags | gcflags | asmflags | gccgoflags | mod | modfile | o | coverpkg | covermode | overlay | pkgdir | toolexec | buildmode | compiler | installsuffix | pgo | debug-actiongraph | debug-runtime-trace | debug-trace) printf '%s\n' value ;;
    a | asan | artifacts | benchmem | buildvcs | c | cover | failfast | fullpath | json | linkshared | modcacherw | msan | n | race | short | trimpath | v | work | x) printf '%s\n' boolean ;;
    *) return 1 ;;
  esac
}

# FLAG has no leading dashes or test. prefix. Inline values consume no following word.
go_test_value_flag() {
  [[ $(go_test_flag_arity "$1") == value ]]
}

# go_test_known_flag ARG: closed syntax/arity allowlist for automatic admission (ASD-V0-2478).
# New Go flags and custom test flags must acquire an explicit proof before they are admitted.
go_test_known_flag() {
  local flag=${1#-} name value arity
  [[ $1 == -* ]] || return 1
  flag=${flag#-}
  if [[ $flag == test.* ]]; then
    # Only cmd/go's forwarded test flags have a test. alias; build flags do not.
    name=${flag%%=*}; name=${name#test.}
    case $name in
      artifacts | bench | benchmem | benchtime | blockprofile | blockprofilerate | count | coverprofile | cpu | cpuprofile | failfast | fullpath | fuzz | fuzzminimizetime | fuzztime | list | memprofile | memprofilerate | mutexprofile | mutexprofilefraction | outputdir | parallel | run | short | shuffle | skip | timeout | trace | v) ;;
      *) return 1 ;;
    esac
    flag=${flag#test.}
  fi
  name=${flag%%=*}
  arity=$(go_test_flag_arity "$name") || return 1
  [[ $arity != value ]] || return 0
  [[ $flag == *=* ]] || return 0
  value=${flag#*=}
  case $value in 0 | 1 | true | false | TRUE | FALSE | True | False | t | f | T | F) return 0 ;; esac
  [[ $name == buildvcs && $value == auto || $name == v && $value == test2json ]]
}

# source_tests_unfiltered MODE COMMAND...: ASD-V0-2478. Source edits justify running every
# test, never silently excluding one. Preserve all environment assignments when inspecting Go's
# defaults; refuse unsupported env options instead of discarding their effect on the child.
# The manifest path may validate a direct -skip itself;
# inherited filters conservatively require an explicit command instead of a whole-unit witness.
source_tests_unfiltered() {
  local package_state=0
  local mode=$1 seen=0 count_next=0 run_next=0 value_next=0 run_set=0 run_value= arg flag go=go flags quoted=
  local inherited_run_set=0 inherited_run= goenv=() words=()
  shift
  for arg in "$@"; do
    if ((!seen)); then
      if [[ $arg =~ ^[A-Za-z_][A-Za-z0-9_]*= ]]; then
        goenv+=("$arg")
      elif [[ ${arg##*/} == env ]]; then
        :
      elif [[ ${arg##*/} == go ]]; then
        go=$arg seen=1
      else
        return 1
      fi
      continue
    fi
    if ((seen == 1)); then
      [[ $arg == test ]] || return 1
      seen=2
      continue
    fi
    if ((run_next)); then
      run_value=$arg run_set=1 run_next=0
      continue
    fi
    if ((count_next)); then
      [[ $arg =~ ^[1-9][0-9]*$ ]] || return 1
      count_next=0
      continue
    fi
    if ((value_next)); then value_next=0; continue; fi
    # Only the first contiguous package list is understood. After a following flag,
    # any positional word and its tail belong to the test binary, not another package list.
    if [[ $arg != -* ]]; then
      ((package_state != 2)) || return 1
      package_state=1
      continue
    fi
    ((package_state != 1)) || package_state=2
    go_test_known_flag "$arg" || return 1
    flag=${arg#-}; flag=${flag#-}; flag=${flag#test.}
    case $flag in
      skip | skip=*)
        [[ $mode == manifest && $arg == -skip* ]] || return 1
        [[ $flag != skip ]] || value_next=1
        ;;
      run | run=*)
        case $arg in -test.* | --test.*) return 1 ;; esac
        if [[ $flag == run ]]; then run_next=1; else run_value=${flag#run=} run_set=1; fi
        ;;
      list | list=* | short | short=* | fuzz | fuzz=* | exec | exec=* | args | '') return 1 ;;
      count) count_next=1 ;;
      count=*) [[ ${flag#count=} =~ ^[1-9][0-9]*$ ]] || return 1 ;;
      n | n=1 | n=true | n=TRUE | n=True | n=t | n=T) return 1 ;;
      *) if [[ $arg == -* ]] && go_test_value_flag "$flag"; then value_next=1; fi ;;
    esac
  done
  ((seen == 2 && !run_next && !count_next && !value_next)) || return 1
  (( !run_set )) || whole_run_pattern "$run_value" || return 1
  flags=$(env ${goenv[@]+"${goenv[@]}"} GOTOOLCHAIN=local "$go" env GOFLAGS 2> /dev/null) || return 1
  # GOFLAGS permits quoted words. Removing quotes is conservative: even a filter-looking word
  # inside another flag's value cannot grant automatic whole-package authority.
  [[ $flags != *\"* && $flags != *\'* ]] || quoted=1
  flags=${flags//\"/}; flags=${flags//\'/}
  flags=${flags//$'\n'/ }; flags=${flags//$'\r'/ }
  read -ra words <<< "$flags"
  for arg in ${words[@]+"${words[@]}"}; do
    go_test_known_flag "$arg" || return 1
    flag=${arg#-}; flag=${flag#-}; flag=${flag#test.}
    # GOFLAGS uses one word per flag, so value-taking flags need an inline operand.
    if [[ $flag != *=* ]] && go_test_value_flag "$flag"; then return 1; fi
    case $flag in
      run=*)
        [[ -z $quoted && $arg != *test.run=* ]] || return 1
        inherited_run=${flag#run=} inherited_run_set=1
        ;;
      run | skip | skip=* | list | list=* | short | short=* | fuzz | fuzz=* | exec | exec=* | count | c | c=* | n | n=1 | n=true | n=TRUE | n=True | n=t | n=T) return 1 ;;
      count=*) [[ ${flag#count=} =~ ^[1-9][0-9]*$ ]] || return 1 ;;
    esac
  done
  (( !inherited_run_set )) || whole_run_pattern "$inherited_run"
}

# run_selects_all COMMAND...: whether the final effective -run matches every test (ASD-V0-860):
# its part before the first /, less one leading ^, is empty, ., .*, .+, Test, Test.* or Test.+.
run_selects_all() {
  local package_state=0
  local arg flag value= next=0 skip=0 seen=0 prev_go=0 run_set=0 narrow_unproven=0
  for arg in "$@"; do
    if ((!seen)); then
      [[ $arg == test && $prev_go == 1 ]] && seen=1
      [[ ${arg##*/} == go ]] && prev_go=1 || prev_go=0
      continue
    fi
    if ((skip)); then skip=0; continue; fi
    if ((next)); then value=$arg run_set=1 next=0; continue; fi
    # Only the first contiguous package list is understood. After a following flag,
    # any positional word and its tail belong to the test binary, not another package list.
    if [[ $arg != -* ]]; then
      ((package_state != 2)) || return 0
      package_state=1
      continue
    fi
    ((package_state != 1)) || package_state=2
    # -args ends Go's flags; the existing alias/terminator guards check the binary tail.
    [[ $arg != -args ]] || break
    # Unknown syntax cannot certify a narrow selection: retain the whole-package claim.
    if [[ $arg == -* ]]; then go_test_known_flag "$arg" || return 0; fi
    case $arg in
      -run | --run) next=1 ;;
      -run=* | --run=*) value=${arg#*=} run_set=1 ;;
      -args | --) break ;;
      -*)
        flag=${arg#-}; flag=${flag#-}; flag=${flag#test.}
        # Go labels these debugging flags unstable. Their operands are understood, but
        # narrow admission with instrumentation is outside the certified allowlist.
        case ${flag%%=*} in debug-actiongraph | debug-runtime-trace | debug-trace) narrow_unproven=1 ;; esac
        if go_test_value_flag "$flag"; then skip=1; fi
        ;;
    esac
  done
  ((seen && !next && !skip && !narrow_unproven)) || return 0
  ((run_set)) || return 0 # No effective -run leaves the default whole-package selection.
  value=${value%%/*}
  value=${value#^}
  case $value in '' | . | '.*' | '.+' | Test | 'Test.*' | 'Test.+') return 0 ;; esac
  return 1
}

# manifest_perl: reads a corvint-test-manifest/0 (ARGV[0]) for manifest_admits and print_plan
# (ASD-V0-891). Mode "admit" (ARGV[1]) succeeds, printing the planDigest's first 12 hex digits, when
# source.head is ARGV[2] and every remaining package (an import path) is a unit with slice "whole",
# or, when the -skip pattern ARGV[3] is not empty, a unit of any slice with that -skip pattern. It
# fails with one `heavy.sh: HEAVY_SELECTION=PATH not admitted: REASON` stderr line (ASD-V0-722).
# Mode "plan" prints one heavy.sh command per go: unit under module ARGV[2], each slice with its own
# -run/-skip pattern and the repository's -timeout 30m (GO_TEST_TIMEOUT), or a skipped line. A
# non-empty ARGV[3] in plan mode is HEAVY_REUSE, a corvint-test-reuse-decision/0 of the manifest's
# source.head, re-evaluated for current inputs with the plan argv -count=1 -timeout 30m: each
# unit of a package still decided REUSE prints a `# reused` line. A failed re-evaluation or
# unusable decision prints one reason line and the full plan (AFP-V0-2326).
manifest_perl='
use strict; use warnings; use JSON::PP;
my ($path, $mode, $key, $skip, @pkgs) = @ARGV;
sub nope { exit $_[1] if $mode eq "scope"; print STDERR $mode eq "admit" ? "heavy.sh: HEAVY_SELECTION=$ARGV[0] not admitted: $_[0]\n" : "heavy.sh: REFUSE $_[0]\n"; exit $_[1] }
open(my $fh, "<", $path) or nope("manifest-unreadable $path", 2);
my $m = eval { local $/; JSON::PP->new->decode(<$fh>) };
ref $m eq "HASH" && ($m->{profile} // "") eq "corvint-test-manifest/0" && ref $m->{units} eq "ARRAY"
  or nope("manifest-invalid $path (want corvint-test-manifest/0)", 2);
my $digest = ($m->{planDigest} // "") =~ /^sha256:([0-9a-f]{12})/ ? $1 : "unknown";
# ASD-V0-5190/5191 (V1-5019): the scope, UNKNOWN unless the manifest records one Corvint writes; a
# FULL manifest is disclosed with its recorded reason and incomplete entries, cleaned and bounded.
my $scope = defined $m->{scope} && !ref $m->{scope} && $m->{scope} =~ /^(FULL|NARROWED|NOTHING)$/ ? $m->{scope} : "UNKNOWN";
# The decoded values are character strings: C0, DEL and C1 controls are replaced, a long value is cut
# at 512 characters, at most 20 incomplete entries are named with a "+N more" count, and STDERR is
# UTF-8 so a non-ASCII value prints as itself (gaterel review).
binmode STDERR, ":utf8";
sub clean { my $v = shift; return "" unless defined $v && !ref $v; $v =~ s/[\x00-\x1f\x7f-\x9f]/?/g; length($v) > 512 ? substr($v, 0, 512) . "...(" . length($v) . " chars)" : $v }
sub full_notice {
  return if $scope ne "FULL";
  my $why = clean($m->{reason}); $why = "NOT_RECORDED" if $why eq "";
  my @inc = ref $m->{incomplete} eq "ARRAY" ? grep { $_ ne "" } map { clean($_) } @{ $m->{incomplete} } : ();
  if (@inc > 20) { my $more = @inc - 20; splice(@inc, 20); push @inc, "+$more more" }
  print STDERR "heavy.sh: FULL-selection: HEAVY_SELECTION=$path (planDigest $digest) is scope FULL: every package runs whole, so this run is coverage, not narrowing evidence; reason: $why" . (@inc ? "; incomplete: " . join("; ", @inc) : "") . " (ASD-V0-5190)\n";
}
if ($mode eq "scope") { full_notice(); print "$scope\n"; exit 0 }
if ($mode eq "admit") {
  my $head = ref $m->{source} eq "HASH" ? $m->{source}{head} // "" : "";
  $head eq $key or nope("source.head $head is not HEAD $key (regenerate the manifest after this commit)", 1);
  my %admit = map { ($_->{unit} // "") => 1 } grep {
    $skip eq "" ? ($_->{slice} // "") eq "whole" : ($_->{flag} // "") eq "-skip" && ($_->{pattern} // "") eq $skip
  } @{ $m->{units} };
  $admit{"go:$_"} or nope($skip eq "" ? "unit go:$_ is not selected whole" : "unit go:$_ has no -skip $skip slice", 1) for @pkgs;
  print "$digest\n"; exit 0;
}
sub sq { (my $v = shift) =~ s/\x27/\x27\\\x27\x27/g; "\x27$v\x27" } # shell single quotes
my ($n, $r, %reused) = (0, 0);
full_notice();
if ($skip ne "") {
  my $why;
  my $mhead = ref $m->{source} eq "HASH" ? $m->{source}{head} // "" : "";
  if (!open(my $rh, "<", $skip)) { $why = "decision unreadable" }
  else {
    my $d = eval { local $/; JSON::PP->new->decode(<$rh>) };
    if (!(ref $d eq "HASH" && ($d->{profile} // "") eq "corvint-test-reuse-decision/0" && ref $d->{units} eq "ARRAY")) { $why = "not a corvint-test-reuse-decision/0" }
    elsif (($d->{head} // "") ne $mhead || $mhead eq "") { $why = "decision head " . ($d->{head} // "") . " is not the manifest source.head $mhead (rerun corvint test reuse decide at this commit)" }
    elsif (($pkgs[0] // "") eq "") { $why = "reuse re-evaluation failed" }
    else {
      $d = eval { JSON::PP->new->decode($pkgs[0]) };
      if (!(ref $d eq "HASH" && ($d->{profile} // "") eq "corvint-test-reuse-decision/0" && ($d->{head} // "") eq $mhead && ref $d->{units} eq "ARRAY")) { $why = "reuse re-evaluation failed" }
    }
    if (!defined $why) {
      for my $u (@{ $d->{units} }) {
        next unless ref $u eq "HASH" && ($u->{decision} // "") eq "REUSE" && ($u->{reason} // "") eq "RECORD_DIGEST_EQUAL" && ref $u->{witness} eq "HASH";
        $reused{$u->{package} // ""} = $u;
      }
    }
  }
  print STDERR "heavy.sh: HEAVY_REUSE=$skip not applied: $why; the full plan follows\n" if defined $why;
}
for my $u (@{ $m->{units} }) {
  my $unit = $u->{unit} // "";
  next unless $unit =~ /^go:(.+)$/;
  my $ip = $1;
  my $rel = $ip eq $key ? "." : index($ip, "$key/") == 0 ? "./" . substr($ip, length($key) + 1) : undef;
  if (!defined $rel) { print "# skipped $unit: outside $key\n"; next }
  if (my $w = $reused{$ip}) {
    printf "# reused %s: passed at %s (%s record %s), digest %s (AFP-V0-2326)\n", $unit, $w->{witness}{commit} // "", $w->{witness}{kind} // "", $w->{witness}{record} // "", $w->{digest} // "";
    $r++; next;
  }
  my ($slice, $flag, $pattern, $sel) = ($u->{slice} // "", $u->{flag} // "", $u->{pattern} // "", "");
  if ($slice ne "whole") {
    if (($flag ne "-run" && $flag ne "-skip") || $pattern eq "") { print "# skipped $unit: slice $slice has no -run/-skip pattern\n"; next }
    $sel = " $flag " . sq($pattern);
  }
  print "HEAVY_SELECTION=", sq($path), " HEAVY_SELECTION_SCOPE=$scope script/heavy.sh go test -count=1 -timeout 30m$sel $rel\n"; $n++;
}
print STDERR "heavy.sh: plan $n units from $path (planDigest $digest)" . ($r ? ", $r reused from $skip" : "") . "\n";
'

# module_path: the module path in ./go.mod, or nothing.
module_path() {
  awk '$1 == "module" { gsub(/"/, "", $2); print $2; exit }' go.mod 2> /dev/null
}

# not_admitted REASON: the one ASD-V0-722 stderr line naming why HEAVY_SELECTION admits nothing.
not_admitted() {
  printf 'heavy.sh: HEAVY_SELECTION=%s not admitted: %s\n' "$HEAVY_SELECTION" "$1" >&2
}

# confirmed_miss_block MANIFEST: RSP-V0-037/038. Prints why the selection policy
# (.corvint/selection-policy.json in the working tree, at HEAD or at the manifest's base) blocks this
# Go selection, or nothing. tools/selection-miss decides, with the decoder every planner uses, so no
# policy rule is repeated here; it is built only when one of the three places may hold a policy.
# Anything but its word "stated" blocks, so a policy, commit or tool that fails never passes.
confirmed_miss_block() {
  local manifest=$1 top base at listed found="" said source other='^\.corvint$'
  local policy=.corvint/selection-policy.json directory
  [[ $manifest == /* ]] || manifest=$PWD/$manifest
  top=$(git rev-parse --show-toplevel 2> /dev/null) && [[ -n $top ]] || { printf 'git names no repository root\n'; return; }
  # The working tree is read from the root, also when heavy.sh runs in a nested module.
  # Its directory is taken from the policy path: only that entry of the listing counts, so the planner
  # must read the policy here and not every file beside it (AFP-V0-012).
  directory=$top/${policy%/*}
  listed=$(ls -A "$directory" 2> /dev/null)
  if [[ -L $directory ]] || grep -qix 'selection-policy\.json' <<< "$listed" || [[ -d $directory && ! -r $directory ]]; then found=1; fi
  # A path is found under the asked spelling alone, so the root's names show a .corvint in another case.
  listed=$(ls -A "$top" 2> /dev/null) || found=1
  if grep -i "$other" <<< "$listed" | grep -qv "$other"; then found=1; fi
  base=$(perl -MJSON::PP -e '
    open(my $fh, "<", $ARGV[0]) or exit 1;
    my $m = eval { local $/; JSON::PP->new->decode(<$fh>) };
    ref $m eq "HASH" or exit 1;
    print !exists $m->{base} ? "" : defined $m->{base} && !ref $m->{base} && $m->{base} =~ /^[0-9a-f]{40,64}\z/ ? $m->{base} : "-";' "$manifest" 2> /dev/null) || base=-
  for at in HEAD ${base:+"$base"}; do
    [[ -z $found ]] || break
    # A commit that cannot be listed may hold a policy.
    listed=$(git -C "$top" ls-tree -r "$at^{commit}" -- .corvint 2> /dev/null) || found=1
    if grep -qiE $'\t\\.corvint(/selection-policy\\.json(/.*)?)?$' <<< "$listed"; then found=1; fi
    listed=$(git -C "$top" ls-tree --name-only "$at^{commit}" 2> /dev/null) || found=1
    if grep -i "$other" <<< "$listed" | grep -qv "$other"; then found=1; fi
  done
  [[ -n $found ]] || return 0
  # The build settings of the wrapped command, such as a cross GOOS, are not this tool's.
  source=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)
  said=$(cd "$top" && env GOOS= GOARCH= GOFLAGS= go run -C "$source" ./tools/selection-miss stated --root "$top" --manifest "$manifest" 2> /dev/null)
  [[ $said == stated ]] || printf '%s\n' "${said:-the selection policy could not be checked: go run ./tools/selection-miss gave no answer}"
}

# manifest_producer_check MANIFEST: TSP-V0-8131 (V1-5011). A corvint-test-manifest/0 names the HEAD
# it was planned for (source.head) and, since STR-V0-8301, the commit of the corvint that wrote it
# (producer.commit). Succeeds when source.head is HEAD and the producer is HEAD itself, or an
# ancestor of HEAD from which no non-test Go source, go.mod or go.sum differs (the AFP-V0-846
# staleness rule, narrowed to descendants). Otherwise sets producer_code (manifest-head,
# manifest-producer-missing, manifest-producer-unverified, manifest-producer-stale or
# manifest-confirmed-miss), producer_why
# and producer_fix (the regenerate command) and returns 1. A manifest Perl cannot parse, or of
# another profile, returns 0 so manifest_perl refuses it as before. Only git reads run, and
# tools/selection-miss when a selection policy may exist.
manifest_producer_check() {
  local manifest=$1 fields head mhead producer base paths count shown
  producer_code="" producer_why="" producer_fix=""
  fields=$(perl -MJSON::PP -e '
    use strict; use warnings;
    open(my $fh, "<", $ARGV[0]) or exit 1;
    my $m = eval { local $/; JSON::PP->new->decode(<$fh>) };
    ref $m eq "HASH" && ($m->{profile} // "") eq "corvint-test-manifest/0" or exit 1;
    my $head = ref $m->{source} eq "HASH" && defined $m->{source}{head} && !ref $m->{source}{head} ? $m->{source}{head} : "";
    my $producer = ref $m->{producer} eq "HASH" && defined $m->{producer}{commit} && !ref $m->{producer}{commit} ? $m->{producer}{commit} : "";
    print "$head $producer\n";' "$manifest" 2> /dev/null) || return 0
  # Space-separated, so an empty producer stays empty rather than taking the head's place.
  IFS=' ' read -r mhead producer <<< "$fields"
  head=$(git rev-parse HEAD 2> /dev/null) && [[ -n $head ]] || { producer_code=manifest-head producer_why="git rev-parse HEAD failed"; }
  base=$(git rev-parse --verify -q origin/main 2> /dev/null) || base='<origin/main sha>'
  producer_fix="rebuild corvint from this checkout (go install ./cmd/corvint, or run it without installing: go run ./cmd/corvint) and regenerate the manifest: corvint test --base $base --dry-run --manifest $manifest"
  # The head mismatch keeps its ASD-V0-722 wording, the first cause an admission names.
  if [[ -z $producer_code && $mhead != "$head" ]]; then
    producer_code=manifest-head producer_why="source.head $mhead is not HEAD $head (regenerate the manifest after this commit)"
    producer_fix="regenerate the manifest at this commit: corvint test --base $base --dry-run --manifest $manifest"
  fi
  if [[ -z $producer_code && ! $producer =~ ^[0-9a-f]{40}$ ]]; then
    producer_code=manifest-producer-missing producer_why="manifest-producer-missing: $manifest names no producer commit, so the corvint that wrote it (one older than STR-V0-8301, or a build without a Git stamp) cannot be checked against HEAD"
  fi
  if [[ -z $producer_code && $producer != "$head" ]]; then
    if ! git cat-file -e "$producer^{commit}" 2> /dev/null || ! git merge-base --is-ancestor "$producer" "$head" 2> /dev/null; then
      producer_code=manifest-producer-unverified producer_why="manifest-producer-unverified: $manifest was written by corvint built from ${producer:0:12}, which is not HEAD or an ancestor of HEAD $head here"
    else
      paths=$(git diff --name-only --no-renames "$producer" "$head" -- ':(glob)**/*.go' ':(exclude,glob)**/*_test.go' ':(exclude,glob)**/testdata/**' go.mod go.sum 2> /dev/null) ||
        { producer_code=manifest-producer-unverified producer_why="manifest-producer-unverified: $manifest was written by corvint built from ${producer:0:12}, which git could not compare with HEAD $head"; }
      if [[ -z $producer_code && -n $paths ]]; then
        count=$(printf '%s\n' "$paths" | wc -l | tr -d ' ')
        shown=$(printf '%s\n' "$paths" | head -n 3 | paste -sd ',' - | sed 's/,/, /g')
        producer_code=manifest-producer-stale producer_why="manifest-producer-stale: $manifest was written by corvint built from ${producer:0:12}, and $count Go source path(s) differ at HEAD ${head:0:12}: $shown"
      fi
    fi
  fi
  # RSP-V0-037/038: a confirmed Go miss runs every Go package, also from a manifest whose planner
  # did not read the selection policy or ran before the miss was recorded.
  if [[ -z $producer_code ]]; then
    producer_why=$(confirmed_miss_block "$manifest")
    [[ -z $producer_why ]] || producer_code=manifest-confirmed-miss producer_why="manifest-confirmed-miss: $producer_why"
  fi
  [[ -z $producer_code ]]
}

# selection_manifest PATH: PATH, or, when PATH is an unreadable relative .git/REL (a linked
# worktree's .git is a file), Git's own path for REL (ASD-V0-722).
selection_manifest() {
  local resolved
  if [[ ! -r $1 && $1 == .git/?* ]] && resolved=$(git rev-parse --path-format=absolute --git-path "${1#.git/}" 2> /dev/null); then
    printf '%s\n' "$resolved"
  else
    printf '%s\n' "$1"
  fi
}

# compile_only COMMAND...: succeeds when the go test arguments (up to -args) include -c, which
# builds the test binary and runs no test (ASD-V0-721); the go word may be path-qualified
# (ASD-V0-910, V1-3739).
compile_only() {
  local seen=0 prev_go=0 c=0 skip=0 arg
  for arg in "$@"; do
    if ((!seen)); then [[ $arg == test && $prev_go == 1 ]] && seen=1; [[ ${arg##*/} == go ]] && prev_go=1 || prev_go=0; continue; fi
    if ((skip)); then skip=0; continue; fi
    case ${arg#-} in
      -args | args) break ;;
      c | -c | c=1 | c=t | c=T | c=true | c=TRUE | c=True | -c=1 | -c=t | -c=T | -c=true | -c=TRUE | -c=True) c=1 ;;
      c=* | -c=*) c=0 ;;
      # A flag that takes a value consumes the next argument when written without "=".
      run | skip | bench | benchtime | timeout | count | p | parallel | cpu | tags | shuffle | vet | exec | ldflags | gcflags | asmflags | mod | modfile | o | coverpkg | covermode | coverprofile | cpuprofile | memprofile | memprofilerate | blockprofile | blockprofilerate | mutexprofile | mutexprofilefraction | trace | outputdir | list | fuzz | fuzztime | fuzzminimizetime | C | overlay | pgo | toolexec | installsuffix | pkgdir) skip=1 ;;
    esac
  done
  ((c))
}

# list_only COMMAND...: DTL-V0-007. Succeeds when the go test arguments give -list a non-empty value
# last, so the test binary only prints matching names and runs no test. It refuses, conservatively,
# every form whose last effective -list it cannot see: an empty last value (that lists nothing and
# runs the tests), a test.-prefixed flag anywhere (-test.list= is the same flag), any argument after
# -args (the test binary parses those last), and a non-empty -exec, which hands the binary to
# another program: on the command line, or in an exported GOFLAGS or a GOFLAGS= word that no
# command-line -exec overrides. An empty -exec= is the default and stays neutral. A -- after go test
# also refuses: go passes it on and the test binary stops parsing flags there (DTL-V0-007).
list_only() {
  local seen=0 prev_go=0 listed=0 skip=0 after=0 inherited=0 overridden=0 arg
  goflags_exec "${GOFLAGS-}" && inherited=1
  for arg in "$@"; do
    case $arg in -test.* | --test.*) return 1 ;; esac
    ((after)) && return 1
    if ((!seen)); then
      if [[ $arg == GOFLAGS=* ]]; then goflags_exec "${arg#GOFLAGS=}" && inherited=1 || inherited=0; fi
      [[ $arg == test && $prev_go == 1 ]] && seen=1; [[ ${arg##*/} == go ]] && prev_go=1 || prev_go=0; continue
    fi
    [[ $arg == -- ]] && return 1
    if ((skip == 2)); then [[ -n $arg ]] && listed=1 || listed=0; skip=0; continue; fi
    if ((skip)); then skip=0; continue; fi
    case ${arg#-} in
      -args | args) after=1 ;;
      list | -list) skip=2 ;;
      list=* | -list=*) [[ -n ${arg#*=} ]] && listed=1 || listed=0 ;;
      exec=* | -exec=*) [[ -z ${arg#*=} ]] || return 1; overridden=1 ;;
      exec | -exec) return 1 ;;
      run | skip | bench | benchtime | timeout | count | p | parallel | cpu | tags | shuffle | vet | ldflags | gcflags | asmflags | mod | modfile | o | coverpkg | covermode | coverprofile | cpuprofile | memprofile | memprofilerate | blockprofile | blockprofilerate | mutexprofile | mutexprofilefraction | trace | outputdir | fuzz | fuzztime | fuzzminimizetime | C | overlay | pgo | toolexec | installsuffix | pkgdir) skip=1 ;;
    esac
  done
  ((listed && (overridden || !inherited)))
}

# goflags_exec FLAGS: DTL-V0-007. True when the GOFLAGS value FLAGS sets a non-empty -exec (or
# names -exec without a value), which list-only admission refuses.
goflags_exec() {
  local word words
  read -ra words <<< "$1"
  for word in ${words[@]+"${words[@]}"}; do
    case ${word#-} in
      -exec | exec) return 0 ;;
      -exec=?* | exec=?*) return 0 ;;
    esac
  done
  return 1
}

# run_aliased COMMAND...: DTL-V0-007. True when a test.run flag (-test.run, --test.run, on the
# command line or after -args) can override the -run selection the policy reads.
run_aliased() {
  local arg
  for arg in "$@"; do
    case $arg in -test.run | -test.run=* | --test.run | --test.run=*) return 0 ;; esac
  done
  return 1
}

# flags_terminated COMMAND...: DTL-V0-007. True when a -- argument follows go test: go passes it
# to the test binary, which stops parsing flags there, so a -run or -list after it is ignored.
flags_terminated() {
  local seen=0 prev_go=0 arg
  for arg in "$@"; do
    if ((seen)); then [[ $arg == -- ]] && return 0; continue; fi
    [[ $arg == test && $prev_go == 1 ]] && seen=1
    [[ ${arg##*/} == go ]] && prev_go=1 || prev_go=0
  done
  return 1
}

# manifest_admits COMMAND...: ASD-V0-891. Succeeds, printing the manifest's planDigest prefix, when
# HEAVY_SELECTION is a manifest of HEAD that selects every package argument whole, or, with one
# -skip PATTERN, lists that -skip slice for each; each argument must be ./REL (or .) with no ..., ..
# or -C. Other flags are skipped as in small_package_bytes.
manifest_admits() {
  local seen=0 skip=0 prev_go=0 package_state=0 flag arg dir mod head manifest pkgs=() skips=()
  source_tests_unfiltered manifest "$@" || return 1
  mod=$(module_path) && [[ -n $mod ]] || { not_admitted "./go.mod names no module"; return 1; }
  head=$(git rev-parse HEAD 2> /dev/null) && [[ -n $head ]] || { not_admitted "git rev-parse HEAD failed"; return 1; }
  for arg in "$@"; do
    if ((!seen)); then [[ $arg == test && $prev_go == 1 ]] && seen=1; [[ $arg == go ]] && prev_go=1 || prev_go=0; continue; fi
    if ((skip)); then ((skip == 2)) && skips+=("$arg"); skip=0; continue; fi
    # Go accepts one contiguous package list; a later positional word starts the binary tail.
    if [[ $arg == -* ]]; then
      ((package_state != 1)) || package_state=2
    else
      ((package_state != 2)) || return 1
      package_state=1
    fi
    case $arg in
      -skip) skip=2 ;;
      -skip=*) skips+=("${arg#-skip=}") ;;
      -C | -C=*) not_admitted "argument $arg is not a ./REL directory"; return 1 ;;
      -*)
        go_test_known_flag "$arg" || return 1
        flag=${arg#-}; flag=${flag#-}; flag=${flag#test.}
        if go_test_value_flag "$flag"; then skip=1; fi
        ;;
      .) pkgs+=("$mod") ;;
      *)
        dir=${arg#./}
        dir=${dir%/}
        [[ $arg == ./* && -n $dir && $dir != *...* && $dir != *..* && -d $dir ]] || { not_admitted "argument $arg is not a ./REL directory"; return 1; }
        pkgs+=("$mod/$dir")
        ;;
    esac
  done
  (( !skip )) || return 1
  ((${#pkgs[@]})) || { not_admitted "no package argument"; return 1; }
  ((${#skips[@]} < 2)) || { not_admitted "more than one -skip"; return 1; }
  manifest=$(selection_manifest "$HEAVY_SELECTION")
  # TSP-V0-8131: a manifest a stale corvint wrote, or one planned for another HEAD, admits nothing.
  manifest_producer_check "$manifest" || { not_admitted "$producer_why"; printf 'fix: %s\n' "$producer_fix" >&2; return 1; }
  perl -e "$manifest_perl" "$manifest" admit "$head" "${skips[0]-}" ${pkgs[@]+"${pkgs[@]}"}
}

# print_plan MANIFEST: ASD-V0-891 --plan; prints the per-package heavy.sh commands, runs nothing.
print_plan() {
  local mod
  mod=$(module_path) && [[ -n $mod ]] || refuse "no-module ./go.mod names no module; run --plan from the module root"
  local fresh="" arg last
  local reuse_args=()
  if [[ -n ${HEAVY_REUSE-} ]]; then
    # Reopen the original records and recompute both eligibility and digests.
    # A saved status listing cannot prove that input bytes or identity still match.
    # NUL-delimited arguments preserve paths literally; only a complete parse ends in READY.
    while IFS= read -r -d '' arg; do reuse_args+=("$arg"); done < <(
      perl -MJSON::PP -e '
        use strict; use warnings;
        open(my $f, "<", $ARGV[0]) or exit 1;
        my $d = eval { local $/; JSON::PP->new->decode(<$f>) };
        ref $d eq "HASH" && ($d->{profile} // "") eq "corvint-test-reuse-decision/0" &&
          ref $d->{records} eq "ARRAY" && ref $d->{identity} eq "HASH" &&
          ref $d->{identity}{harness} eq "ARRAY" or exit 1;
        my (@args, %prs);
        for my $r (@{ $d->{records} }) {
          ref $r eq "HASH" or exit 1;
          next unless ($r->{verdict} // "") eq "ADMITTED";
          defined $r->{name} && !ref $r->{name} && $r->{name} ne "" or exit 1;
          push @args, "--records", $r->{name};
          if (($r->{source}{kind} // "") eq "pull_request") {
            my $pr = $r->{source}{pullRequest} // "";
            $pr =~ /^[1-9][0-9]*$/ or exit 1; $prs{$pr} = 1;
          }
        }
        keys(%prs) <= 1 or exit 1;
        push @args, "--trust", keys(%prs) ? "local,main,pull_request" : "local,main";
        push @args, "--pull-request", keys %prs if keys %prs;
        for my $h (@{ $d->{identity}{harness} }) {
          ref $h eq "HASH" && defined $h->{path} && !ref $h->{path} && $h->{path} ne "" or exit 1;
          push @args, "--harness", $h->{path};
        }
        print "$_\0" for (@args, "READY");
      ' "$HEAVY_REUSE" 2> /dev/null
    )
    last=$((${#reuse_args[@]} - 1))
    if ((last >= 0)) && [[ ${reuse_args[$last]} == READY ]]; then
      unset 'reuse_args[last]'
      fresh=$("${CORVINT_BIN:-corvint}" test reuse decide --argv "-count=1 -timeout 30m" ${reuse_args[@]+"${reuse_args[@]}"} 2> /dev/null) || fresh=""
    fi
  fi
  # TSP-V0-8131 (V1-5011): a plan from a manifest a stale corvint wrote could drop tests the change
  # affects; refuse it with the regenerate command, as a stale self-binary is refused (AFP-V0-846).
  local manifest
  manifest=$(selection_manifest "$1")
  if ! manifest_producer_check "$manifest"; then
    printf 'heavy.sh: REFUSE %s %s\n' "$producer_code" "${producer_why#"$producer_code": }" >&2
    printf 'fix: %s\n' "$producer_fix" >&2
    printf 'heavy.sh: REFUSED %s (exit 2)\n' "$producer_code" # stdout marker survives `| tail` (V1-3213)
    exit 2
  fi
  perl -e "$manifest_perl" "$manifest" plan "$mod" "${HEAVY_REUSE-}" "$fresh"
}

# selection_scope COMMAND...: ASD-V0-5190..5192 (V1-5019). For a go test under HEAVY_SELECTION, sets
# heavy_selection_scope to the manifest's scope (UNREADABLE when it cannot be read), printing the
# FULL-selection notice for a FULL one before any admission rule. With HEAVY_SELECTION_SCOPE set,
# returns 1 after one refusal line unless HEAVY_SELECTION is set and has exactly that scope.
selection_scope() {
  heavy_selection_scope=
  [[ -n ${HEAVY_SELECTION-} || -n ${HEAVY_SELECTION_SCOPE-} ]] || return 0
  case " $* " in *" go test "*) ;; *) return 0 ;; esac
  local fix='fix: rerun script/heavy.sh --plan M for the current manifest M and run the commands it prints, each with its own HEAVY_SELECTION_SCOPE (ASD-V0-5192)'
  if [[ -z ${HEAVY_SELECTION-} ]]; then
    printf 'heavy.sh: refused: HEAVY_SELECTION_SCOPE=%s names no HEAVY_SELECTION manifest (ASD-V0-5192)\n%s\n' "$HEAVY_SELECTION_SCOPE" "$fix" >&2
    return 1
  fi
  heavy_selection_scope=$(perl -e "$manifest_perl" "$(selection_manifest "$HEAVY_SELECTION")" scope "" "") || heavy_selection_scope=UNREADABLE
  [[ -n ${HEAVY_SELECTION_SCOPE-} ]] || return 0
  case $HEAVY_SELECTION_SCOPE in
    FULL | NARROWED | NOTHING | UNKNOWN) ;;
    *)
      printf 'heavy.sh: refused: HEAVY_SELECTION_SCOPE=%s is not FULL, NARROWED, NOTHING or UNKNOWN (ASD-V0-5192)\n%s\n' "$HEAVY_SELECTION_SCOPE" "$fix" >&2
      return 1
      ;;
  esac
  [[ $heavy_selection_scope == "$HEAVY_SELECTION_SCOPE" ]] && return 0
  printf 'heavy.sh: refused: HEAVY_SELECTION_SCOPE=%s but HEAVY_SELECTION=%s is scope %s: the recorded command no longer matches its manifest (ASD-V0-5192)\n%s\n' \
    "$HEAVY_SELECTION_SCOPE" "$HEAVY_SELECTION" "$heavy_selection_scope" "$fix" >&2
  return 1
}

# selection_policy COMMAND...: log every go test and refuse a whole-package one (no -run, or a -run
# that matches every test) without HEAVY_WHOLE_REASON (ASD-V0-030, ASD-V0-860). Returns 1 on refusal.
selection_policy() {
  local now cause='it names no -run, so every test in the package runs' sf=
  # ASD-V0-5191: under HEAVY_SELECTION every line records the manifest's scope.
  [[ -z ${heavy_selection_scope-} ]] || sf=" scope=$heavy_selection_scope"
  case " $* " in *" go test "*) ;; *) return 0 ;; esac
  now=$(date -u +%Y-%m-%dT%H:%M:%SZ)
  # ASD-V0-721 (V1-3845) and ASD-V0-910 (V1-3739): `go test -c` only compiles the test binary and runs no test.
  if compile_only "$@"; then
    selection_log "$now whole reason=compile-only$sf pwd=$PWD cmd=$*"
    return 0
  fi
  if list_only "$@"; then
    selection_log "$now whole reason=list-only$sf pwd=$PWD cmd=$*"
    return 0
  fi
  case " $* " in
    *" -run "* | *" -run="* | *" --run "* | *" --run="*)
      if run_aliased "$@"; then
        cause='a test.run flag can override its -run selection (DTL-V0-007)'
      elif flags_terminated "$@"; then
        cause='a -- argument ends the test binary flags, so a -run after it is ignored (DTL-V0-007)'
      elif ! run_selects_all "$@"; then
        selection_log "$now selected$sf pwd=$PWD cmd=$*"
        return 0
      else
        cause='its -run pattern matches every test name, such as ., .*, Test or an empty pattern (ASD-V0-860)'
      fi
      ;;
  esac
  local small digest unfiltered=
  if [[ -z ${HEAVY_WHOLE_REASON-} ]] && source_tests_unfiltered whole "$@"; then unfiltered=1; fi
  if [[ -z ${HEAVY_WHOLE_REASON-} && -n $unfiltered ]] && small=$(small_package_bytes "$@"); then
    heavy_selection_mode=whole
    selection_log "$now whole reason=small-package:${small}B$sf pwd=$PWD cmd=$*"
    return 0
  fi
  if [[ -z ${HEAVY_WHOLE_REASON-} && -n $unfiltered ]] && digest=$(new_package_base "$@"); then
    heavy_selection_mode=whole
    selection_log "$now whole reason=new-package:$digest$sf pwd=$PWD cmd=$*"
    return 0
  fi
  if [[ -z ${HEAVY_WHOLE_REASON-} && -n $unfiltered ]] && digest=$(changed_source_base "$@"); then
    heavy_selection_mode=whole
    selection_log "$now whole reason=changed-source:$digest$sf pwd=$PWD cmd=$*"
    return 0
  fi
  if [[ -z ${HEAVY_WHOLE_REASON-} && -n ${HEAVY_SELECTION-} ]] && digest=$(manifest_admits "$@"); then
    heavy_selection_mode=manifest
    selection_log "$now whole reason=corvint-selection:$digest$sf pwd=$PWD cmd=$*"
    return 0
  fi
  if [[ -z ${HEAVY_WHOLE_REASON-} ]]; then
    printf '%s\n' "heavy.sh: refused: whole-package go test without HEAVY_WHOLE_REASON: $cause (V1-4064, ASD-V0-822). Run only Corvint's selection: corvint test --base <origin/main sha> --dry-run --manifest M, then script/heavy.sh --plan M prints one command per package, each with HEAVY_SELECTION=M, which admits a package the manifest selected whole (ASD-V0-891). If Corvint reported UNKNOWN/FALLBACK for it, rerun with HEAVY_WHOLE_REASON='<that reason>' in heavy.sh's own environment or as a leading NAME=VALUE word (HEAVY_WHOLE_REASON=R script/heavy.sh go test ..., or script/heavy.sh env HEAVY_WHOLE_REASON=R go test ...). A tools/ or conformance/ package with at most ${HEAVY_SMALL_TEST_BYTES:-49152} bytes of tests needs no reason; a brand-new package (no Go file at the merge base of HEAD and origin/main, ASD-V0-2400) needs none either; any other internal/ or cmd/ package needs a selection or a reason." >&2
    selection_log "$now refused$sf pwd=$PWD cmd=$*"
    return 1
  fi
  selection_log "$now whole reason=$(printf %q "$HEAVY_WHOLE_REASON")$sf pwd=$PWD cmd=$*"
}

# env_reasons COMMAND...: ASD-V0-910 (V1-3739). The lane reasons given as leading NAME=VALUE words
# of an `env` command (`script/heavy.sh env HEAVY_WHOLE_REASON=R go test ...`, also the form a
# leading NAME=VALUE word becomes) count as set in heavy.sh's environment. An env option is skipped,
# and so is the operand of one that takes it (-u/--unset NAME, -C/--chdir DIR, -P PATH), not read as
# the command.
env_reasons() {
  local a skip=
  [[ ${1-} == env ]] || return 0
  shift
  for a; do
    if [[ -n $skip ]]; then
      skip=
      continue
    fi
    case $a in
      -u | --unset | -C | --chdir | -P) skip=1 && continue ;;
      -*) continue ;;
    esac
    [[ $a =~ ^[A-Za-z_][A-Za-z0-9_]*= ]] || return 0
    case $a in
      HEAVY_WHOLE_REASON=*) HEAVY_WHOLE_REASON=${a#*=} ;;
      HEAVY_LOCAL_REASON=*) HEAVY_LOCAL_REASON=${a#*=} ;;
    esac
  done
}

# self_path: this script's absolute physical path.
self_path() { printf '%s/%s\n' "$(cd "${BASH_SOURCE[0]%/*}" 2> /dev/null && pwd -P)" "${BASH_SOURCE[0]##*/}"; }

# selection_manifest_path: ASD-V0-2401 (V1-4358). The manifest path the rerun line suggests: a file
# `corvint test --dry-run --manifest` accepts, so never under the Git directory (it refuses every
# name there but its own receipts) and never in the worktree (an unignored file is a dirty path):
# ${TMPDIR:-/tmp}/corvint-heavy-selection-UID-CKSUM.json, CKSUM the cksum of this directory's
# physical path so concurrent checkouts do not share one; /tmp when TMPDIR cannot be resolved or
# lies inside the worktree, its Git directory or the common Git directory, including via symlinks.
selection_manifest_path() {
  local tmp=${TMPDIR:-/tmp} top here sum git_dir common_dir root
  tmp=$(cd "$tmp" 2> /dev/null && pwd -P) || tmp=/tmp
  here=$(pwd -P)
  top=$(git rev-parse --show-toplevel 2> /dev/null) || top=$here
  git_dir=$(git rev-parse --absolute-git-dir 2> /dev/null) || git_dir=''
  common_dir=$(git rev-parse --path-format=absolute --git-common-dir 2> /dev/null) || common_dir=''
  for root in "$top" "$git_dir" "$common_dir"; do
    [[ -n $root ]] || continue
    root=$(cd "$root" 2> /dev/null && pwd -P) || { tmp=/tmp; break; }
    case "$tmp/" in "$root/"*) tmp=/tmp; break ;; esac
  done
  sum=$(printf '%s' "$here" | cksum | awk '{ print $1 }')
  printf '%s/corvint-heavy-selection-%s-%s.json\n' "$tmp" "$(id -u 2> /dev/null || echo 0)" "$sum"
}

# rerun_lines MISSING... -- COMMAND...: ASD-V0-730 (NEW-B3). After a reason refusal, the exact
# commands that rerun COMMAND from any directory: with each missing reason as a leading NAME=VALUE
# word and, for a missing HEAVY_WHOLE_REASON, Corvint's selection, whose manifest --plan prints each
# package's command with HEAVY_SELECTION set (ASD-V0-891).
rerun_lines() {
  local reasons=() missing='' self base manifest
  while [[ $# -gt 0 && $1 != -- ]]; do
    missing+=" $1"
    shift
  done
  shift
  [[ $missing != *whole-reason-missing* ]] || reasons+=("HEAVY_WHOLE_REASON='<reason>'")
  [[ $missing != *local-reason-missing* ]] || reasons+=("HEAVY_LOCAL_REASON='<why it needs this host>'")
  self=$(self_path)
  # A leading `env NAME=VALUE` word that sets a reason the line adds would override it, so it is
  # dropped, and so is an `env` left with no assignment.
  if [[ ${1-} == env ]]; then
    local kept=(env)
    shift
    while [[ $# -gt 0 && $1 =~ ^[A-Za-z_][A-Za-z0-9_]*= ]]; do
      case $1 in
        HEAVY_WHOLE_REASON=*) [[ $missing == *whole-reason-missing* ]] || kept+=("$1") ;;
        HEAVY_LOCAL_REASON=*) [[ $missing == *local-reason-missing* ]] || kept+=("$1") ;;
        *) kept+=("$1") ;;
      esac
      shift
    done
    ((${#kept[@]} == 1)) && kept=()
    set -- ${kept[@]+"${kept[@]}"} "$@"
  fi
  printf 'heavy.sh: rerun: cd %q && %s %q%s\n' "$PWD" "${reasons[*]-}" "$self" "$(printf ' %q' "$@")" >&2
  [[ $missing == *whole-reason-missing* ]] || return 0
  base=$(git rev-parse --verify -q origin/main 2> /dev/null) || base='<origin/main sha>'
  manifest=$(selection_manifest_path)
  printf 'heavy.sh: rerun with Corvint selection (writes manifest M, then prints each package command with HEAVY_SELECTION=M; runs no test): cd %q && corvint test --base %s --dry-run --manifest %q && %q --plan %q\n' \
    "$PWD" "$base" "$manifest" "$self" "$manifest" >&2
}

# local_policy COMMAND...: refuse an offloadable command under HEAVY_REMOTE=0 without
# HEAVY_LOCAL_REASON (ASD-V0-030). Returns 1 on refusal.
local_policy() {
  [[ ${HEAVY_REMOTE:-1} == 0 ]] && offloadable "$@" || return 0
  [[ -n ${HEAVY_LOCAL_REASON-} ]] && return 0
  printf '%s\n' "heavy.sh: refused: HEAVY_REMOTE=0 without HEAVY_LOCAL_REASON. Drop HEAVY_REMOTE=0 so the run offloads (flake reruns and -count=N included). Only a test that needs this host may run locally: rerun with HEAVY_LOCAL_REASON='<why it needs this host>'." >&2
  fallback_log refused-local "$@"
  return 1
}

# load1: the 1-minute load average as an integer (sysctl, else /proc/loadavg); empty when unreadable.
load1() {
  local l
  l=$(sysctl -n vm.loadavg 2> /dev/null | awk '{ print int($2) }')
  [[ -n $l ]] || l=$(awk '{ print int($1) }' /proc/loadavg 2> /dev/null)
  printf '%s' "$l"
}

# load_wait CPUS: before a local run, wait while the load exceeds the threshold, for at most
# HEAVY_LOAD_WAIT seconds (ASD-V0-030), and put the wait in heavy_load_wait (ASD-V0-935). The
# threshold is HEAVY_MAX_LOAD, else floor(HEAVY_LOAD_PER_CPU x CPUS) (ASD-V0-932). It says so when
# the wait starts; the slot holder samples the starting load itself (ASD-V0-970).
load_wait() {
  local cpus=$1 max per=${HEAVY_LOAD_PER_CPU:-1.0} src limit=${HEAVY_LOAD_WAIT:-120} t0=$SECONDS l slept=
  if [[ -n ${HEAVY_MAX_LOAD-} ]]; then
    max=$HEAVY_MAX_LOAD src="HEAVY_MAX_LOAD=$max"
    [[ $max =~ ^[0-9]{1,6}$ ]] || refuse "invalid-max-load HEAVY_MAX_LOAD=$max (want 0..999999)"
  else
    [[ $per =~ ^[0-9]{1,2}(\.[0-9]{1,3})?$ ]] && awk -v m="$per" 'BEGIN { exit !(m <= 64) }' ||
      refuse "invalid-load-per-cpu HEAVY_LOAD_PER_CPU=$per (want 0..64)"
    max=$(awk -v m="$per" -v c="$cpus" 'BEGIN { printf "%d", m * c }')
    src="HEAVY_LOAD_PER_CPU=$per x $cpus CPUs = $max"
  fi
  [[ $limit =~ ^[0-9]{1,5}$ ]] || refuse "invalid-load-wait HEAVY_LOAD_WAIT=$limit (want 0..99999 seconds)"
  t0=$SECONDS # after the validation, so its own time never eats into a short bound
  l=$(load1)
  [[ $l =~ ^[0-9]+$ ]] && ((l > max && limit > 0)) &&
    printf 'heavy.sh: queued for host load %s > %s (at most %ss)\n' "$l" "$src" "$limit" >&2
  while l=$(load1) && [[ $l =~ ^[0-9]+$ ]] && ((l > max && SECONDS - t0 < limit)); do
    # Never sleep past the bound (V1-3232): a 1-second bound waits 1 second, not one 5-second poll.
    sleep $((limit - (SECONDS - t0) < 5 ? limit - (SECONDS - t0) : 5))
    slept=1
  done
  # Only a gate that slept reports a wait: SECONDS can tick over during a gate that never waited.
  [[ -n $slept ]] && heavy_load_wait=$((SECONDS - t0))
  ((heavy_load_wait > 0)) && printf 'heavy.sh: waited %ss for host load %s (%s)\n' "$heavy_load_wait" "$(load1)" "$src" >&2
  return 0
}

# free_gb PATH: whole GiB free on the file system of PATH (its nearest existing directory); empty
# when df cannot say (ASD-V0-937). A relative PATH is resolved against $PWD first, and the walk stops
# at / or ., so a missing relative path cannot loop (DTL-V0-014).
free_gb() {
  local d=$1 parent
  [[ -z $d || $d == /* ]] || d=$PWD/$d
  # DTL-V0-018: every iteration must shorten the path or reach a terminal.
  # Keep this invariant even when a caller supplies an unavailable/relative PWD.
  while [[ -n $d && $d != / && $d != . && ! -d $d ]]; do
    parent=${d%/*}
    [[ $parent != "$d" ]] || parent=.
    d=${parent:-/}
  done
  df -Pk "${d:-/}" 2> /dev/null | awk 'NR == 2 && $4 ~ /^[0-9]+$/ { printf "%d", $4 / 1048576 }'
}

# disk_floor: HEAVY_MIN_FREE_GB and HEAVY_REFUSE_FREE_GB, validated, into heavy_min_free and
# heavy_refuse_free (ASD-V0-937, ASD-V0-062).
disk_floor() {
  heavy_min_free=${HEAVY_MIN_FREE_GB:-3}
  [[ $heavy_min_free =~ ^[0-9]{1,6}$ ]] || refuse "invalid-min-free HEAVY_MIN_FREE_GB=$heavy_min_free (want whole GiB, 0 disables)"
  heavy_min_free=$((10#$heavy_min_free))
  heavy_refuse_free=${HEAVY_REFUSE_FREE_GB:-1}
  [[ $heavy_refuse_free =~ ^[0-9]{1,6}$ ]] || refuse "invalid-refuse-free HEAVY_REFUSE_FREE_GB=$heavy_refuse_free (want whole GiB, 0 disables)"
  heavy_refuse_free=$((10#$heavy_refuse_free))
}

# tmp_fstype: the file-system type of /tmp, HEAVY_TMP_FSTYPE when set; empty off Linux or when stat
# cannot say (macOS `stat -f` means something else).
tmp_fstype() {
  if [[ -n ${HEAVY_TMP_FSTYPE-} ]]; then
    printf '%s' "$HEAVY_TMP_FSTYPE"
  elif [[ $(uname -s 2> /dev/null) == Linux ]]; then
    stat -f -c %T "$(tmp_root)" 2> /dev/null
  fi
}

# tmp_root: the directory whose file system tmp_fstype names, HEAVY_TMP_ROOT or /tmp, without a
# trailing slash (ASD-V0-061, V1-2691).
tmp_root() {
  local root=${HEAVY_TMP_ROOT:-/tmp}
  [[ $root == / ]] || root=${root%/}
  printf '%s' "$root"
}

# on_tmp_root PATH: whether PATH is the tmpfs root or lies below it, compared as written.
on_tmp_root() {
  local root
  root=$(tmp_root)
  [[ -n $1 && ($1 == "$root" || $1 == "$root"/*) ]]
}

# tmpfs_defaults: ASD-V0-061 (V1-3824, V1-2904). On a tmpfs /tmp, a local run's Go cache and
# temporary files default to the home disk, where the remote half keeps them, so a host that is
# both a lane host and an offload host has one Go cache and RAM is not filled by builds.
tmpfs_defaults() {
  [[ -n ${CORVINT_SCRATCH_ROOT-} || $(tmp_fstype) == tmpfs ]] || return 0
  local base=${CORVINT_SCRATCH_ROOT:-${XDG_CACHE_HOME:-$HOME/.cache}} moved=''
  # DTL-V0-014: a relative root is resolved against $PWD, so the disk check and the command agree.
  [[ $base == /* ]] || base=$PWD/$base
  if [[ -z ${GOCACHE-} && -z ${CORVINT_GOCACHE-} ]]; then
    CORVINT_GOCACHE=$base/corvint-go-build-cache
    export CORVINT_GOCACHE
    moved="GOCACHE=$CORVINT_GOCACHE"
  fi
  if [[ -z ${TMPDIR-} ]]; then
    TMPDIR=$base/corvint-tmp
    export TMPDIR
    moved="${moved:+$moved }TMPDIR=$TMPDIR"
  fi
  if [[ -n $moved ]]; then
    if [[ -n ${CORVINT_SCRATCH_ROOT-} ]]; then
      printf 'heavy.sh: CORVINT_SCRATCH_ROOT; this run uses %s\n' "$moved" >&2
    else
      printf 'heavy.sh: /tmp is a tmpfs; this run uses %s\n' "$moved" >&2
    fi
  fi
  # V1-2691: a Go cache the caller put on the tmpfs (the per-lane /tmp/<lane>-go-cache copies
  # that filled a 16 GiB WSL /tmp), and a CORVINT_GOCACHE a Makefile recipe would derive from a
  # TMPDIR there, move to the home-disk cache too, each named on its own line, as the remote half
  # moves an env-file cache (ASD-V0-2120). A TMPDIR there stays: the run's scratch is private and
  # removed when the run ends. Only a tmpfs /tmp moves them; CORVINT_SCRATCH_ROOT alone does not.
  [[ $(tmp_fstype) == tmpfs ]] || return 0
  local name path cache=$base/corvint-go-build-cache
  for name in GOCACHE CORVINT_GOCACHE; do
    path=${!name-}
    on_tmp_root "$path" || continue
    export "$name=$cache"
    printf 'heavy.sh: /tmp is a tmpfs; the caller'"'"'s %s=%s moves to %s (V1-2691)\n' "$name" "$path" "$cache" >&2
  done
  if [[ -z ${CORVINT_GOCACHE-} ]] && on_tmp_root "$TMPDIR"; then
    export CORVINT_GOCACHE=$cache
    printf 'heavy.sh: /tmp is a tmpfs; CORVINT_GOCACHE moves from below TMPDIR=%s to %s (V1-2691)\n' "$TMPDIR" "$cache" >&2
  fi
  return 0
}

# writable_dir PATH: mkdir alone succeeds for an existing read-only directory. Actually create,
# write and remove a private file, so sandbox mounts/ACLs are checked as well as Unix mode bits.
writable_dir() {
  local probe
  mkdir -p "$1" 2> /dev/null && probe=$(mktemp "$1/.heavy-write.XXXXXX" 2> /dev/null) || return 1
  if ! printf x > "$probe"; then /bin/rm -f "$probe"; return 1; fi
  /bin/rm -f "$probe"
}

# writable_paths control|local COMMAND...: ASD-V0-1972. Control paths precede logging and remote
# packing; effective local paths precede a local scratch index, load wait or lock acquisition.
# Never silently choose a private semaphore: that would bypass the host limit.
writable_paths() {
  local mode=$1 bad=() name path slot scratch=${TMPDIR:-/tmp} cache=${GOCACHE-} corvint=${CORVINT_GOCACHE-} gotmp=${GOTMPDIR-}
  local transport=${TMPDIR:-/tmp} disk_scratch='' disk_corvint='' set_scratch=0 set_corvint=0
  shift
  if [[ $mode == control ]]; then
    # DTL-V0-014: the local defaults main applies once it chooses to run here (tmpfs_defaults, then
    # the TMPDIR-derived cache), resolved in a subshell so nothing is exported or announced yet.
    # Only the disk check uses them; the writable check still covers heavy.sh's own TMPDIR.
    { IFS= read -r disk_scratch; IFS= read -r disk_corvint; } < <(
      tmpfs_defaults 2> /dev/null
      path=${TMPDIR:-/tmp}
      printf '%s\n%s\n' "$path" "${CORVINT_GOCACHE:-${path%/}/corvint-go-build-cache}"
    )
  fi
  # Also check paths the wrapped command explicitly overrides through env (or leading NAME=V).
  if [[ ${1-} == env ]]; then
    shift
    # env options precede assignments; -u consumes a name, while -- ends option parsing.
    while (($#)); do
      case $1 in
        -u)
          (($# >= 2)) || break
          name=$2; shift 2 ;;
        -u?*) name=${1#-u}; shift ;;
        --unset=*) name=${1#--unset=}; shift ;;
        -i|-) scratch=/tmp; cache=; corvint=; gotmp=; set_scratch=1; set_corvint=1; shift; continue ;;
        --) shift; break ;;
        *) break ;;
      esac
      case $name in
        TMPDIR) scratch=/tmp; set_scratch=1 ;;
        GOCACHE) cache= ;;
        CORVINT_GOCACHE) corvint=; set_corvint=1 ;;
        GOTMPDIR) gotmp= ;;
      esac
    done
    for path; do
      [[ $path =~ ^[A-Za-z_][A-Za-z0-9_]*= ]] || break
      case $path in
        TMPDIR=*) scratch=${path#*=}; scratch=${scratch:-/tmp}; set_scratch=1 ;;
        GOCACHE=*) cache=${path#*=} ;;
        CORVINT_GOCACHE=*) corvint=${path#*=}; set_corvint=1 ;;
        GOTMPDIR=*) gotmp=${path#*=} ;;
      esac
    done
  fi
  # DTL-V0-014: check the effective local paths (argv overrides over the resolved defaults) before
  # any probe or scratch-index build. Before host choice heavy.sh's own TMPDIR also carries the
  # offload transport, so it is checked as well, separately from the command's argv overrides.
  local extra=()
  if [[ $mode == control ]]; then
    extra=("$transport")
    ((set_scratch)) || scratch=$disk_scratch
    ((set_corvint)) || corvint=$disk_corvint
  fi
  if ! TMPDIR="$scratch" GOTMPDIR="$gotmp" GOCACHE="${cache:-${corvint:-${XDG_CACHE_HOME:-$HOME/.cache}/corvint-go-build-cache}}" CORVINT_GOCACHE="$corvint" local_disk refuse-only ${extra[@]+"${extra[@]}"}; then
    printf 'fix: choose scratch and cache directories with at least HEAVY_REFUSE_FREE_GB free (CORVINT_SCRATCH_ROOT=DIR moves both), then rerun\n' >&2
    printf 'heavy.sh: REFUSED low-disk (exit 2)\n'
    heavy_cause=refused-low-disk
    heavy_exit 2
  fi
  if [[ $mode == control ]]; then
    ((set_scratch)) || scratch=$transport
    ((set_corvint)) || corvint=${CORVINT_GOCACHE-}
  fi
  if ! writable_dir "$lock_dir"; then
    bad+=("HEAVY_LOCK_DIR=$lock_dir")
  else
    for slot in "$lock_dir"/slot*; do
      [[ -e $slot ]] || continue
      if ! { : >> "$slot"; } 2> /dev/null; then bad+=("HEAVY_LOCK_DIR=$lock_dir ($slot)"); break; fi
    done
  fi
  for name in HEAVY_SELECTION_LOG HEAVY_FALLBACK_LOG; do
    case $name in
      HEAVY_SELECTION_LOG) path=${HEAVY_SELECTION_LOG:-$lock_dir/selection.log} ;;
      HEAVY_FALLBACK_LOG) path=${HEAVY_FALLBACK_LOG:-$lock_dir/fallback.log} ;;
    esac
    { mkdir -p "$(dirname "$path")" && : >> "$path"; } 2> /dev/null || bad+=("$name=$path")
  done
  for name in TMPDIR GOTMPDIR GOCACHE CORVINT_GOCACHE; do
    [[ $mode == local || $name == TMPDIR ]] || continue
    case $name in TMPDIR) path=$scratch ;; GOTMPDIR) path=$gotmp ;; GOCACHE) path=$cache ;; CORVINT_GOCACHE) path=$corvint ;; esac
    [[ -n $path ]] || continue
    writable_dir "$path" || bad+=("$name=$path")
  done
  ((${#bad[@]})) || return 0
  printf 'heavy.sh: unwritable %s\n' ${bad[@]+"${bad[@]}"} >&2
  path=$PWD/.lane-tmp
  printf 'fix: mkdir -p %q %q %q && export HEAVY_LOCK_DIR=%q HEAVY_SELECTION_LOG=%q HEAVY_FALLBACK_LOG=%q TMPDIR=%q GOTMPDIR=%q GOCACHE=%q CORVINT_GOCACHE=%q # rerun with the same overrides in any env arguments; coordinate HEAVY_LOCK_DIR with the host lanes\n' \
    "$path/locks" "$path/tmp" "$path/gocache" "$path/locks" "$path/selection.log" "$path/fallback.log" "$path/tmp" "$path/tmp" "$path/gocache" "$path/gocache" >&2
  refuse "unwritable-paths ${bad[*]}; set the overrides on the fix: line above"
}

# local_disk [refuse-only] [PATH...]: before a local run, name a TMPDIR or GOCACHE file system (and
# each extra PATH) below the warning floor (the run still goes ahead, ASD-V0-937) or below the
# refusal floor (status 1, ASD-V0-062), each followed by one cleanup hint.
local_disk() {
  local p g low='' refused='' mode=${1-}
  (($#)) && shift
  for p in /tmp "${TMPDIR:-/tmp}" "${GOTMPDIR:-${TMPDIR:-/tmp}}" "${GOCACHE:-${CORVINT_GOCACHE:-${XDG_CACHE_HOME:-$HOME/.cache}/corvint-go-build-cache}}" "${CORVINT_GOCACHE:-${GOCACHE:-${XDG_CACHE_HOME:-$HOME/.cache}/corvint-go-build-cache}}" "$@"; do
    g=$(free_gb "$p")
    [[ $g =~ ^[0-9]+$ ]] || continue
    if ((heavy_refuse_free > 0 && g < heavy_refuse_free)); then
      printf 'heavy.sh: low disk here: %s free=%sG refuse-floor=%sG\n' "$p" "$g" "$heavy_refuse_free" >&2
      selection_log "$(date -u +%Y-%m-%dT%H:%M:%SZ) lowdisk-refused path=$p free=${g}G floor=${heavy_refuse_free}G pwd=$PWD"
      refused=1
    elif [[ $mode != refuse-only ]] && ((heavy_min_free > 0 && g < heavy_min_free)); then
      printf 'heavy.sh: low disk here: %s free=%sG floor=%sG\n' "$p" "$g" "$heavy_min_free" >&2
      selection_log "$(date -u +%Y-%m-%dT%H:%M:%SZ) lowdisk-local path=$p free=${g}G floor=${heavy_min_free}G pwd=$PWD"
    else
      continue
    fi
    low=1
  done
  [[ -z $low ]] || printf 'heavy.sh: to free space: make go-cache-trim (dry run, then APPLY=1) and make scratch-sweep (docs/LANE-ORCHESTRATION.md section 6); on a tmpfs /tmp point TMPDIR and CORVINT_GOCACHE at %s\n' "${XDG_CACHE_HOME:-$HOME/.cache}" >&2
  [[ -z $refused ]]
}

# cache_trim: at most once per HEAVY_CACHE_TRIM_HOURS per lock dir, bound the local run's Go cache
# with go-cache-trim.sh before the run (ASD-V0-104, V1-3787). Nothing trimmed the shared caches
# automatically, so they grew to tens of GiB per host between manual trims. The stamp is touched
# before the trim, so concurrent runs do not all scan; a missing tool or failed trim only warns.
cache_trim() {
  local hours=${HEAVY_CACHE_TRIM_HOURS:-6} stamp=$lock_dir/cache-trim.stamp tool=${BASH_SOURCE[0]%/*}/go-cache-trim.sh out rc line
  [[ $hours =~ ^[0-9]{1,4}$ ]] || refuse "invalid-cache-trim HEAVY_CACHE_TRIM_HOURS=$hours (want whole hours, 0 disables)"
  hours=$((10#$hours))
  ((hours > 0)) || return 0
  [[ -e $stamp && -z $(find "$stamp" -mmin +$((hours * 60)) 2> /dev/null) ]] && return 0
  touch "$stamp" 2> /dev/null || return 0
  [[ -x $tool ]] || { printf 'heavy.sh: cache trim skipped: %s missing\n' "$tool" >&2; return 0; }
  out=$("$tool" --apply --cache "$GOCACHE" --temp-root "${TMPDIR:-/tmp}" 2>&1)
  rc=$?
  while IFS= read -r line; do
    case $line in TRIMMED\ * | SUMMARY\ * | WARN\ *) printf 'heavy.sh: cache trim: %s\n' "$line" >&2 ;; esac
  done <<< "$out"
  ((rc == 0)) || printf 'heavy.sh: cache trim failed (exit %s); the run goes ahead\n' "$rc" >&2
  # V1-2691: on a tmpfs /tmp, `make windows-vet` and every make recipe run outside this wrapper
  # still default their cache to <tmp root>/corvint-go-build-cache (the Makefile's CORVINT_GOCACHE,
  # whose form STR-V0-908 pins). Bound that RAM-backed copy tightly: HEAVY_TMPFS_CACHE_GIB (default
  # 2) GiB of entries older than an hour. go-cache-trim.sh touches only a directory with Go's cache
  # README marker, and Go rebuilds a removed entry.
  local tmpfs_cache gib=${HEAVY_TMPFS_CACHE_GIB:-2}
  tmpfs_cache=$(tmp_root)/corvint-go-build-cache
  [[ $(tmp_fstype) == tmpfs && -d $tmpfs_cache && $tmpfs_cache != "$GOCACHE" ]] || return 0
  [[ $gib =~ ^[0-9]{1,4}$ ]] || { printf 'heavy.sh: tmpfs cache trim skipped: HEAVY_TMPFS_CACHE_GIB=%s is not whole GiB\n' "$gib" >&2; return 0; }
  out=$("$tool" --apply --max-gib "$((10#$gib))" --min-age-hours 1 --cache "$tmpfs_cache" 2>&1)
  rc=$?
  while IFS= read -r line; do
    case $line in TRIMMED\ * | SUMMARY\ * | WARN\ *) printf 'heavy.sh: tmpfs cache trim: %s\n' "$line" >&2 ;; esac
  done <<< "$out"
  ((rc == 0)) || printf 'heavy.sh: tmpfs cache trim failed (exit %s); the run goes ahead\n' "$rc" >&2
}

# unwrap_perl STRING: the words of a simple shell command, NUL-terminated; exit 3 for anything a
# shell would expand or treat as an operator (ASD-V0-939).
IFS= read -r -d '' unwrap_perl << 'PERL' || :
my ($s, $cur, $have, $q) = (shift, "", 0, "");
my @words;
for (my $i = 0; $i < length $s; $i++) {
    my $c = substr $s, $i, 1;
    if ($q eq "'") { if ($c eq "'") { $q = "" } else { $cur .= $c } next }
    if ($q eq '"') { exit 3 if $c =~ /[\$`\\]/; if ($c eq '"') { $q = "" } else { $cur .= $c } next }
    if ($c eq "'" || $c eq '"') { ($q, $have) = ($c, 1); next }
    if ($c eq "\\") {
        exit 3 if ++$i >= length $s;
        next if substr($s, $i, 1) eq "\n"; # a line continuation: the shell removes the pair
        ($cur, $have) = ($cur . substr($s, $i, 1), 1);
        next;
    }
    if ($c eq " " || $c eq "\t") { push @words, $cur if $have; ($cur, $have) = ("", 0); next }
    exit 3 if $c =~ /[|&;<>()\$`*?\[\]{}~#!\n]/; # bash32: allow
    ($cur, $have) = ($cur . $c, 1);
}
exit 3 if length $q;
push @words, $cur if $have;
print map { "$_\0" } @words;
PERL

# unwrap_shell COMMAND...: the argv to run into heavy_argv. `sh -c STRING` or `bash -c STRING` with
# a go test or go vet inside becomes STRING's words when STRING is a simple command (leading
# NAME=VALUE words through env) and is refused otherwise; any other command is kept (ASD-V0-939).
unwrap_shell() {
  local word words=()
  heavy_argv=("$@")
  case ${1##*/} in sh | bash) ;; *) return 0 ;; esac
  [[ ${2-} == -c && $# -ge 3 && " $3 " =~ [[:space:]]go[[:space:]]+(test|vet)[[:space:]] ]] || return 0
  if (($# > 3)) || ! perl -e "$unwrap_perl" "$3" > /dev/null; then
    refuse "wrapped-compound $1 -c '$3': heavy.sh cannot tell where its go command runs; run it directly, for example script/heavy.sh env K=V go test -run X ./pkg"
  fi
  while IFS= read -r -d '' word; do words+=("$word"); done < <(perl -e "$unwrap_perl" "$3")
  [[ ${words[0]-} =~ ^[A-Za-z_][A-Za-z0-9_]*= ]] && words=(env ${words[@]+"${words[@]}"})
  printf 'heavy.sh: unwrapped %s -c: %s\n' "${1##*/}" "${words[*]-}" >&2
  heavy_argv=(${words[@]+"${words[@]}"})
}

# go_test_timeout COMMAND...: the argv into heavy_argv with `-timeout HEAVY_GO_TEST_TIMEOUT`
# (default 30m) after `go test` when the command and GOFLAGS name no timeout (ASD-V0-938).
go_test_timeout() {
  local t=${HEAVY_GO_TEST_TIMEOUT:-30m} a prev='' at=-1 i=0 out=()
  heavy_argv=("$@")
  [[ $t == off ]] && return 0
  [[ $t =~ ^[0-9]+(\.[0-9]+)?(ns|us|ms|s|m|h)$ ]] || refuse "invalid-go-test-timeout HEAVY_GO_TEST_TIMEOUT=$t (want a Go duration such as 30m, or off)"
  [[ " ${GOFLAGS-} " == *" -timeout"* || " ${GOFLAGS-} " == *" -test.timeout"* ]] && return 0
  for a; do
    case $a in -timeout | -timeout=* | -test.timeout | -test.timeout=* | GOFLAGS=*-timeout*) return 0 ;; esac
    ((at < 0)) && [[ $a == test && $prev == go ]] && at=$i
    prev=${a##*/} i=$((i + 1))
  done
  ((at >= 0)) || return 0
  i=0
  for a; do
    out+=("$a")
    ((i == at)) && out+=(-timeout "$t")
    i=$((i + 1))
  done
  heavy_argv=(${out[@]+"${out[@]}"})
}

# remote_list: the configured offload hosts into remote_hosts, HEAVY_REMOTE_HOSTS (whitespace or
# comma separated) winning over HEAVY_REMOTE_HOST (ASD-V0-933); HEAVY_REMOTE_HOST becomes the first.
remote_list() {
  local list=${HEAVY_REMOTE_HOSTS:-${HEAVY_REMOTE_HOST-}}
  [[ -n ${heavy_remote_off-} ]] && list=
  read -r -a remote_hosts <<< "${list//,/ }"
  HEAVY_REMOTE_HOST=${remote_hosts[0]-}
}

# probe: the remote half of pick_remote; one line with this host's 1-minute load and CPU count.
probe() {
  local l f
  l=$(sysctl -n vm.loadavg 2> /dev/null | awk '{ print $2 }')
  [[ -n $l ]] || l=$(awk '{ print $1 }' /proc/loadavg 2> /dev/null)
  # ASD-V0-937: the smaller free space of the default scratch and Go-cache file systems.
  f=$( { free_gb "${HEAVY_REMOTE_TMPDIR:-$HOME/.cache/corvint-heavy/tmp}"; echo; free_gb "${HEAVY_REMOTE_GOCACHE:-${XDG_CACHE_HOME:-$HOME/.cache}/corvint-go-build-cache}"; echo; } | sort -n | awk 'NF { print; exit }')
  printf 'heavy.sh: probe load=%s cpus=%s free=%s\n' "${l:-unknown}" "$(cpu_count)" "${f:-unknown}"
}

# pick_remote COMMAND...: with two or more remote_hosts, probe each (bounded by
# HEAVY_REMOTE_PROBE_TIMEOUT seconds, default 15) and reorder them by load per CPU, unreachable
# hosts last; log the choice (ASD-V0-933).
pick_remote() {
  ((${#remote_hosts[@]} > 1)) || return 0
  local h out i=0 t0 ranked=() low=() down=() desc='' bound=${HEAVY_REMOTE_PROBE_TIMEOUT:-15}
  [[ $bound =~ ^[1-9][0-9]{0,2}$ ]] || refuse "invalid-probe-timeout HEAVY_REMOTE_PROBE_TIMEOUT=$bound (want 1..999 seconds)"
  t0=$(heavy_now)
  for h in ${remote_hosts[@]+"${remote_hosts[@]}"}; do
    i=$((i + 1))
    # shellcheck disable=SC2086 # HEAVY_REMOTE_SSH may carry ssh arguments, as in offload
    out=$({ printf '__heavy_probe=1\n'; cat "${BASH_SOURCE[0]}"; } | perl -e 'alarm shift; exec @ARGV or exit 127' "$bound" \
      ${HEAVY_REMOTE_SSH:-ssh} -o BatchMode=yes -o ConnectTimeout=5 "$h" "${HEAVY_REMOTE_SHELL:-bash -s}" 2> /dev/null)
    if [[ $out =~ heavy\.sh:\ probe\ load=[0-9.]+\ cpus=[0-9]+\ free=([0-9]+) ]] && ((heavy_min_free > 0 && BASH_REMATCH[1] < heavy_min_free)); then
      low+=("$h")
      desc+="${desc:+,}$h:lowdisk:${BASH_REMATCH[1]}G"
    elif [[ $out =~ heavy\.sh:\ probe\ load=([0-9]+(\.[0-9]+)?)\ cpus=([1-9][0-9]*) ]]; then
      ranked+=("$(awk -v l="${BASH_REMATCH[1]}" -v c="${BASH_REMATCH[3]}" 'BEGIN { printf "%.4f", l / c }') $i $h")
      desc+="${desc:+,}$h:${BASH_REMATCH[1]}/${BASH_REMATCH[3]}"
    else
      down+=("$h")
      desc+="${desc:+,}$h:down"
    fi
  done
  remote_hosts=()
  while read -r _ _ h; do [[ -n $h ]] && remote_hosts+=("$h"); done < <(printf '%s\n' ${ranked[@]+"${ranked[@]}"} | LC_ALL=C sort -k1,1n -k2,2n)
  remote_hosts+=(${low[@]+"${low[@]}"} ${down[@]+"${down[@]}"})
  HEAVY_REMOTE_HOST=${remote_hosts[0]}
  printf 'heavy.sh: remote hosts by load per CPU: %s; trying %s first\n' "$desc" "$HEAVY_REMOTE_HOST" >&2
  selection_log "$(date -u +%Y-%m-%dT%H:%M:%SZ) pick hosts=$desc chose=$HEAVY_REMOTE_HOST probe=$(heavy_secs "$t0" "$(heavy_now)")s pwd=$PWD cmd=$*"
}

# darwin_local COMMAND...: on a Darwin host, true (after logging the admission) when the command's
# packages hold darwin-only files, which then never offload (ASD-V0-934).
darwin_local() {
  local files n first
  [[ $(uname -s 2> /dev/null) == Darwin ]] || return 1
  files=$(darwin_only "$@")
  [[ -n $files ]] || return 1
  n=$(grep -c . <<< "$files") first=$(head -n 1 <<< "$files")
  printf 'heavy.sh: %s darwin-only file(s), first %s: running on this darwin host, not offloading\n' "$n" "$first" >&2
  fallback_log "darwin-local n=$n first=$first" "$@"
  selection_log "$(date -u +%Y-%m-%dT%H:%M:%SZ) darwin-local n=$n first=$first pwd=$PWD cmd=$*"
}

# foreign_notice COMMAND...: on a host that is not Darwin, before a local run, name the darwin-only
# files under the command's packages, which this run neither builds nor runs, so its pass is never
# read as darwin evidence (V1-4063, ASD-V0-823).
foreign_notice() {
  local files os
  os=$(uname -s 2> /dev/null) || os=unknown
  [[ $os != Darwin ]] || return 0
  files=$(darwin_only "$@")
  [[ -n $files ]] || return 0
  printf 'heavy.sh: this %s host neither builds nor runs %s darwin-only file(s), first %s; this run is no darwin evidence (run it on a darwin host)\n' \
    "$os" "$(grep -c . <<< "$files")" "$(head -n 1 <<< "$files")" >&2
}

# script_hash FILE: FILE's SHA-256 in hex, or unknown.
script_hash() {
  local h
  h=$({ shasum -a 256 "$1" || sha256sum "$1"; } 2> /dev/null | awk 'NR == 1 { print $1 }')
  [[ $h =~ ^[0-9a-f]{64}$ ]] || h=unknown
  printf '%s' "$h"
}

# fallback_alert: after a fallback to a local run, alert when the last HEAVY_FALLBACK_ALERT
# fallbacks for this host had no successful offload between them (ASD-V0-037).
fallback_alert() {
  local n
  ((fallback_limit > 0)) || return 0
  n=$(tail -n 2000 "${HEAVY_SELECTION_LOG:-$lock_dir/selection.log}" 2> /dev/null | awk -v h="host=$HEAVY_REMOTE_HOST" '
    $3 != h { next }
    $2 == "fallback" { n++; next }
    $2 == "offload" {
      rc = ""
      for (i = 4; i <= NF; i++) if ($i ~ /^rc=/) { rc = substr($i, 4); break }
      if (rc != 97 && rc != 255) n = 0
    }
    END { print n + 0 }')
  ((n >= fallback_limit)) || return 0
  printf 'heavy.sh: ALERT remote-unavailable streak=%s host=%s: the last %s offloads ran locally; check the host (for a WSL box, script/wsl-keepalive-check.sh)\n' \
    "$n" "$HEAVY_REMOTE_HOST" "$n" >&2
  selection_log "$(date -u +%Y-%m-%dT%H:%M:%SZ) alert remote-unavailable streak=$n host=$HEAVY_REMOTE_HOST pwd=$PWD"
}

main() {
  if [[ -n ${__heavy_serve-} ]]; then
    serve
    return
  fi
  if [[ -n ${__heavy_fetch-} ]]; then
    fetch
    return
  fi
  if [[ -n ${__heavy_probe-} ]]; then
    probe
    return
  fi
  if [[ $# -eq 0 || $1 == -h || $1 == --help ]]; then
    awk 'NR > 1 && /^#/ { sub(/^# ?/, ""); print; next } NR > 1 { exit }' "${BASH_SOURCE[0]}"
    [[ $# -eq 0 ]] && return 2
    return 0
  fi
  # ASD-V0-070 (V1-3233): with no HOME and no XDG_CONFIG_HOME there is no default config file.
  local config_home=${XDG_CONFIG_HOME:-${HOME:+$HOME/.config}} host_src=environment config_file
  config_file=${HEAVY_CONFIG:-${config_home:+$config_home/corvint/heavy.env}}
  [[ -n ${HEAVY_REMOTE_HOST-}${HEAVY_REMOTE_HOSTS-} ]] || host_src="config ${config_file:-(none)}"
  # ASD-V0-933: an empty HEAVY_REMOTE_HOST in the environment keeps every command local.
  heavy_remote_off=
  [[ -n ${HEAVY_REMOTE_HOST+set} && -z $HEAVY_REMOTE_HOST ]] && heavy_remote_off=1
  # ASD-V0-731 (NEW-B6): the class is the caller's explicit choice; a config file cannot set it.
  local heavy_class=${HEAVY_CLASS:-heavy}
  load_config "$config_file"
  local cpus slots par nice_level lock_dir rc retry
  lock_dir=${HEAVY_LOCK_DIR:-/tmp/corvint-heavy-$(id -u)}
  if [[ $1 == --plan ]]; then
    [[ $# -eq 2 ]] || refuse "invalid-arguments --plan takes one manifest path"
    print_plan "$2"
    return
  fi
  # ASD-V0-930: --admit-only takes a slot for COMMAND without reading its arguments.
  heavy_admit_only=
  if [[ $1 == --admit-only ]]; then
    shift
    (($#)) || refuse "invalid-arguments --admit-only needs a command"
    heavy_admit_only=1
  fi
  if [[ $1 == --print-lock-dir ]]; then
    [[ $# -eq 1 ]] || refuse "invalid-arguments --print-lock-dir takes no command"
    printf '%s\n' "$lock_dir"
    return 0
  fi
  local asked_cmd=("$@")
  # ASD-V0-830 (V1-3256): leading NAME=VALUE words are environment, as for env(1), so
  # `heavy.sh GOTOOLCHAIN=local go test ...` runs `env GOTOOLCHAIN=local go test ...` locally and
  # remotely instead of failing with `cannot run` after the load wait.
  [[ $1 =~ ^[A-Za-z_][A-Za-z0-9_]*= ]] && set -- env "$@"
  heavy_script=$(script_hash "${BASH_SOURCE[0]}")
  printf 'heavy.sh: script sha256=%s %s\n' "$heavy_script" "${BASH_SOURCE[0]}" >&2
  cpus=$(cpu_count)
  slot_limits "$cpus"
  # GOC-V0-095: GO_TEST_P sizes a command's -p, never an admission's, whose GOFLAGS a ledger key binds.
  local go_p=$par
  if [[ -z $heavy_admit_only && -z ${HEAVY_P-} && -n ${GO_TEST_P-} ]]; then
    [[ $GO_TEST_P =~ ^[1-9][0-9]{0,3}$ ]] || refuse "invalid-parallelism GO_TEST_P=$GO_TEST_P (want a positive integer)"
    go_p=$((GO_TEST_P < cpus ? GO_TEST_P : cpus))
  fi
  disk_floor
  writable_paths control "$@"
  # ASD-V0-931: one spelling of the lock dir, so a nested HEAVY_HELD always matches its holder.
  lock_dir=$(cd -P "$lock_dir" 2> /dev/null && pwd -P) || refuse "lock-dir-unavailable $lock_dir"
  # ASD-V0-731 (NEW-B6): HEAVY_CLASS=light admits on its own small pool under a hard run-time cap;
  # a nested admission takes its holder's class, so it never waits for a slot its holder keeps.
  [[ $heavy_class == heavy || $heavy_class == light ]] || refuse "invalid-class HEAVY_CLASS=$heavy_class (want heavy or light)"
  case ${HEAVY_HELD-} in
    "$lock_dir"/light/slot*) heavy_class=light ;;
    "$lock_dir"/slot*)
      [[ $heavy_class == light ]] && printf 'heavy.sh: HEAVY_CLASS=light runs on the enclosing heavy slot\n' >&2
      heavy_class=heavy
      ;;
  esac
  local slot_dir=$lock_dir pool=$slots light_cap=
  if [[ $heavy_class == light ]]; then
    pool=${HEAVY_LIGHT_SLOTS:-2} light_cap=${HEAVY_LIGHT_MAX_SECS:-300}
    if ! [[ $pool =~ ^[1-9][0-9]?$ ]] || ((pool > 16)); then
      refuse "invalid-light-slots HEAVY_LIGHT_SLOTS=$pool (want 1..16)"
    fi
    if ! [[ $light_cap =~ ^[1-9][0-9]{0,4}$ ]] || ((light_cap > 86400)); then
      refuse "invalid-light-max-secs HEAVY_LIGHT_MAX_SECS=$light_cap (want 1..86400)"
    fi
    slot_dir=$lock_dir/light
    mkdir -p "$slot_dir" 2> /dev/null || refuse "lock-dir-unavailable $slot_dir"
    export HEAVY_CLASS=light
  else
    unset HEAVY_CLASS
  fi
  local remote_hosts=() h heavy_selection_mode= heavy_selection_scope=
  if [[ -n $heavy_admit_only ]]; then
    # A make dry run (-n) still executes $(MAKE) recipe lines; it takes no slot.
    [[ ${MAKEFLAGS-} =~ ^-?[A-Za-z]*n[A-Za-z]*([[:space:]]|$) ]] && exec "$@"
  else
    unwrap_shell "$@"
    set -- ${heavy_argv[@]+"${heavy_argv[@]}"}
    # ASD-V0-890 (V1-3506): evaluate both reason rules, then refuse once naming every missing reason.
    local missing=()
    env_reasons "$@"
    local asked=("$@")
    if ! selection_scope "$@"; then
      selection_log "$(date -u +%Y-%m-%dT%H:%M:%SZ) refused pwd=$PWD cmd=$*"
      printf 'heavy.sh: REFUSED selection-scope-mismatch (exit 2)\n' # stdout marker (V1-3213)
      heavy_cause=refused
      return 2
    fi
    selection_policy "$@" || missing+=(whole-reason-missing)
    go_test_timeout "$@"
    set -- ${heavy_argv[@]+"${heavy_argv[@]}"}
    local_policy "$@" || missing+=(local-reason-missing)
    if ((${#missing[@]})); then
      ((${#missing[@]} > 1)) && printf 'heavy.sh: refused: set both HEAVY_WHOLE_REASON and HEAVY_LOCAL_REASON\n' >&2
      rerun_lines ${missing[@]+"${missing[@]}"} -- ${asked[@]+"${asked[@]}"}
      printf 'heavy.sh: REFUSED %s (exit 2)\n' "$(IFS=+; printf '%s' "${missing[*]}")" # stdout marker (V1-3213)
      heavy_cause=refused
      return 2
    fi
    remote_list
    host_choice "$@"
    if [[ -n ${HEAVY_REMOTE_HOST-} ]] && offloadable "$@"; then
      if [[ ${HEAVY_REMOTE:-1} == 0 ]]; then
        fallback_log "HEAVY_REMOTE=0 local_reason=$(printf %q "$HEAVY_LOCAL_REASON")" "$@"
      elif writes_files "$@" "GOFLAGS=${GOFLAGS-}"; then
        fallback_log writes-files "$@"
      elif darwin_local "$@"; then
        :
      elif ci_busy; then
        ci_local "$@"
      else
        retry=${HEAVY_REMOTE_RETRY:-15}
        [[ $retry =~ ^[0-9]{1,3}$ ]] || refuse "invalid-retry HEAVY_REMOTE_RETRY=$retry (want 0..999 seconds)"
        fallback_limit=${HEAVY_FALLBACK_ALERT:-3}
        [[ $fallback_limit =~ ^[0-9]{1,3}$ ]] && ((10#$fallback_limit <= 100)) || refuse "invalid-fallback-alert HEAVY_FALLBACK_ALERT=$fallback_limit (want 0..100)"
        [[ ${HEAVY_REMOTE_GOMAXPROCS:-0} =~ ^(0|[1-9][0-9]{0,3})$ ]] || refuse "invalid-remote-gomaxprocs HEAVY_REMOTE_GOMAXPROCS=$HEAVY_REMOTE_GOMAXPROCS (want 0..9999)"
        pick_remote "$@"
        darwin_notice "$@"
        offload_traps
        # ASD-V0-933: each host once, in load order; the single retry only when all were unavailable.
        for h in ${remote_hosts[@]+"${remote_hosts[@]}"}; do
          HEAVY_REMOTE_HOST=$h
          try_offload "$@"
          ((rc == 97)) && [[ -z ${heavy_noretry-} ]] || break
          [[ $h != "${remote_hosts[${#remote_hosts[@]} - 1]}" ]] && printf 'heavy.sh: offload to %s unavailable; trying the next host\n' "$h" >&2
        done
        if ((rc == 97)) && [[ -z ${heavy_noretry-} ]]; then
          HEAVY_REMOTE_HOST=${remote_hosts[0]}
          printf 'heavy.sh: offload to %s unavailable; retrying in %ss\n' "$HEAVY_REMOTE_HOST" "$retry" >&2
          sleep "$retry" &
          wait $!
          try_offload "$@"
        fi
        trap - EXIT INT TERM HUP
        ((rc == 97)) || { heavy_cause="offload host=$HEAVY_REMOTE_HOST"; return "$rc"; }
        printf 'heavy.sh: offload to %s unavailable; running locally (logged)\n' "$HEAVY_REMOTE_HOST" >&2
        fallback_log offload-unavailable "$@"
        selection_log "$(date -u +%Y-%m-%dT%H:%M:%SZ) fallback host=$HEAVY_REMOTE_HOST pwd=$PWD cmd=$*"
        fallback_alert
      fi
    elif [[ -n ${HEAVY_REMOTE_HOST-} && ${HEAVY_REMOTE:-1} != 0 && ${HEAVY_BUILD_OFFLOAD:-1} != 0 ]] && buildable "$@"; then
      build_offload "$@" && { heavy_cause="offload host=$HEAVY_REMOTE_HOST"; return "$rc"; }
    fi
  fi
  # Resolve local defaults before the first local scratch index or load wait. An offload discards
  # the caller's cache paths, so do not check or create them before choosing to run locally.
  tmpfs_defaults
  local cache_tmp=${TMPDIR:-/tmp}
  : "${GOCACHE:=${CORVINT_GOCACHE:-${cache_tmp%/}/corvint-go-build-cache}}"
  # ASD-V0-734: the command's TMPDIR is private to the run, so a Makefile recipe would derive its
  # CORVINT_GOCACHE inside it; the shared cache it derived from the caller's TMPDIR stays set.
  : "${CORVINT_GOCACHE:=${cache_tmp%/}/corvint-go-build-cache}"
  export GOCACHE CORVINT_GOCACHE
  writable_paths local "$@"
  # DTL-V0-014: refuse before load waiting or a scratch-index selection can consume space.
  if ! local_disk; then
    printf 'heavy.sh: REFUSED low-disk (exit 2)\n'
    heavy_cause=refused-low-disk
    return 2
  fi
  # ASD-V0-931: a nested admission skips the load gate its holder already passed.
  heavy_load_wait=0
  [[ ${HEAVY_HELD-} == "$slot_dir"/slot* ]] || load_wait "$cpus"
  pin_go
  bound_parallelism "$go_p" "$@"
  # Local toolchain/default setup must not weaken the automatic or manifest admission.
  if [[ -n $heavy_selection_mode ]] && ! source_tests_unfiltered "$heavy_selection_mode" "$@"; then
    selection_policy "$@"
    rerun_lines whole-reason-missing -- ${asked[@]+"${asked[@]}"}
    printf 'heavy.sh: REFUSED whole-reason-missing (exit 2)\n'
    heavy_cause=refused
    return 2
  fi
  # ASD-V0-2477: -p bounds package builds, not the runtime inside each test binary.
  [[ ${GOMAXPROCS+x} ]] || export GOMAXPROCS=$par
  [[ -n $heavy_admit_only ]] || { foreign_notice "$@"; local_identity "$@"; }
  # ASD-V0-038 (V1-2904): one Go build cache per host. Unless the caller sets GOCACHE, a local run
  # uses the cache the Makefile uses (CORVINT_GOCACHE, default ${TMPDIR:-/tmp}/corvint-go-build-cache
  # with TMPDIR's trailing slash dropped, ASD-V0-914), so a plain go test and a make target do not
  # fill two caches. ASD-V0-061: on a tmpfs /tmp both move to the home disk first.
  cache_trim
  if ! local_disk refuse-only; then
    printf 'heavy.sh: REFUSED low-disk (exit 2)\n' # stdout marker (V1-3213)
    heavy_cause=refused-low-disk
    return 2
  fi
  # exec, as before: killing the wrapper kills the semaphore holder while the workload keeps the
  # inherited slot (ASD-V0-014). The holder appends the run's status line (ASD-V0-037).
  local run_tag=" script=${heavy_script:0:12}"
  if [[ $heavy_class == light ]]; then
    run_tag=" class=light$run_tag"
    export HEAVY_RUN_CLASS=light HEAVY_RUN_CAP=$light_cap
    HEAVY_RUN_CAP_HINT="heavy.sh: rerun as heavy: cd $(printf %q "$PWD") && HEAVY_CLASS=heavy $(printf %q "$(self_path)")${heavy_admit_only:+ --admit-only}$(printf ' %q' ${asked_cmd[@]+"${asked_cmd[@]}"}) (a make target: HEAVY_CLASS=heavy make TARGET)"
    export HEAVY_RUN_CAP_HINT
  fi
  HEAVY_RUN_LOG=${HEAVY_SELECTION_LOG:-$lock_dir/selection.log} HEAVY_RUN_TAG=$run_tag HEAVY_RUN_LOAD=$heavy_load_wait \
    exec perl -e "$slot_perl" "$slot_dir" "$pool" "$nice_level" "$@"
}

# host_choice COMMAND...: ASD-V0-920 (V1-3518). One stderr line names the host this command is
# routed to first and why, including where HEAVY_REMOTE_HOST came from (the environment or the config
# file) or that neither set it; a later fallback (unavailable, CI busy) prints its own line.
host_choice() {
  local cfg=${config_file:-(none)} host=local why target=${HEAVY_REMOTE_HOST-} src="HEAVY_REMOTE_HOST from $host_src"
  [[ $cfg != '(none)' && ! -r $cfg ]] && cfg="$cfg (absent)"
  # V1-3518: with several hosts the load probe picks the first one tried, so name the whole list
  # rather than the configured first host, which the probe may not try first.
  if ((${#remote_hosts[@]} > 1)); then
    target=$(IFS=,; printf '%s' "${remote_hosts[*]}")
    src="HEAVY_REMOTE_HOSTS from $host_src, ordered by the load probe"
  fi
  if [[ -z ${HEAVY_REMOTE_HOST-} ]]; then
    why="HEAVY_REMOTE_HOST unset in the environment and in config $cfg"
  elif ! offloadable "$@"; then
    why="not an offloadable command"
    if [[ ${HEAVY_REMOTE:-1} != 0 && ${HEAVY_BUILD_OFFLOAD:-1} != 0 ]] && buildable "$@"; then
      host=$target why="build offload, $src"
    fi
  elif [[ ${HEAVY_REMOTE:-1} == 0 ]]; then
    why="HEAVY_REMOTE=0"
  elif writes_files "$@" "GOFLAGS=${GOFLAGS-}"; then
    why="file-writing flag"
  else
    host=$target why="offloadable command, $src"
  fi
  printf 'heavy.sh: host=%s why=%s\n' "$host" "$why" >&2
}

# heavy_exit RC: ASD-V0-940. The calling shell names the cause of a non-zero main; the remote half
# leaves that to its slot holder, whose line is relayed.
heavy_exit() {
  if (($1 != 0)) && [[ -z ${__heavy_serve-}${__heavy_fetch-} ]]; then
    printf 'heavy.sh: exit rc=%d cause=%s\n' "$1" "${heavy_cause:-wrapper}" >&2
  fi
  exit "$1"
}

main "$@"; heavy_exit $?
