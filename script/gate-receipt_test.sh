#!/bin/sh
set -eu

# GOC-V0-010: `make gate` clears the private full-gate receipt before its first step and records it
# only after every step passed, from a clean worktree whose archive witness is PASS for HEAD. The
# archive status command is stubbed on PATH because the property under test is the receipt's
# binding and refusals, not the archive semantics release-artifact-integrity-v0.md owns.

source_root=$(CDPATH='' cd -- "$(dirname "$0")/.." && pwd -P)
test_root=$(mktemp -d "${TMPDIR:-/tmp}/corvint-gate-receipt-test.XXXXXX")
cleanup() { rm -rf "$test_root"; }
trap cleanup EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM
fail() { printf 'FAIL: %s\n' "$1" >&2; exit 1; }

repository="$test_root/repo"
mkdir -p "$repository/script" "$test_root/bin"
cp "$source_root/script/gate-receipt" "$repository/script/"
printf 'fixture\n' > "$repository/README"
git -C "$repository" init -q -b main
git -C "$repository" -c user.name=test -c user.email=test@example.invalid add .
git -C "$repository" -c user.name=test -c user.email=test@example.invalid commit -qm fixture
witness="$repository/.git/corvint/release-go-archive-report.json"
receipt="$repository/.git/corvint/release-gate-receipt"
revision=$(git -C "$repository" rev-parse 'HEAD^{commit}')
tree=$(git -C "$repository" rev-parse 'HEAD^{tree}')

# Stands in for `go run ./conformance/release-artifact-v0 archive-status`: the fixture witness is
# one "revision tree verdict" line.
cat > "$test_root/bin/go" <<'STUB'
#!/bin/sh
set -eu
[ "$3" = archive-status ] || exit 2
if [ -n "${CORVINT_FIXTURE_STATUS_WAIT:-}" ]; then
    printf '%s\n' "$$" > "$CORVINT_FIXTURE_STATUS_WAIT"
    while [ ! -e "$CORVINT_FIXTURE_STATUS_WAIT.release" ]; do sleep 0.05; done
fi
shift 3
path=; revision=; tree=
while [ $# -gt 0 ]; do
    case $1 in
    --witness) path=$2; shift 2 ;;
    --revision) revision=$2; shift 2 ;;
    --tree) tree=$2; shift 2 ;;
    *) shift ;;
    esac
done
[ -f "$path" ] || { printf 'INVALID\n'; exit 1; }
read -r recorded_revision recorded_tree verdict < "$path"
if [ "$recorded_revision" = "$revision" ] && [ "$recorded_tree" = "$tree" ]; then
    printf '%s\n' "$verdict"
else
    printf 'STALE\n'
fi
STUB
chmod +x "$test_root/bin/go"

run() {
    set +e
    (cd "$repository" && PATH="$test_root/bin:$PATH" script/gate-receipt "$@") > "$test_root/out" 2>&1
    status=$?
    set -e
}
write_witness() {
    mkdir -p "$(dirname "$witness")"
    printf '%s %s %s\n' "$1" "$tree" "$2" > "$witness"
}

# GOC-V0-010 binding: a PASS witness for HEAD from a clean worktree records the canonical receipt.
write_witness "$revision" PASS
run clear
run record
[ "$status" -eq 0 ] || fail "record refused a clean PASS: $(cat "$test_root/out")"
digest=$(shasum -a 256 "$witness" | awk '{print $1}')
[ "$(cat "$receipt")" = "corvint-gate-receipt/0 $revision $tree $digest" ] || fail "receipt is not canonical: $(cat "$receipt")"
[ "$(wc -l < "$receipt" | tr -d ' ')" = 1 ] || fail "receipt is not one LF-terminated line"
# GNU form first: GNU `stat -f` prints file-system status and exits 1, which would prefix the
# fallback's mode; BSD `stat -c` fails without output.
mode=$(stat -c '%a' "$receipt" 2>/dev/null || stat -f '%Lp' "$receipt")
[ "$mode" = 600 ] || fail "receipt mode is $mode"

# GOC-V0-010 clear: the gate's first step removes an earlier receipt, so a failing run leaves none.
run clear
[ "$status" -eq 0 ] || fail "clear failed"
[ ! -e "$receipt" ] || fail "clear left the receipt"

# GOC-V0-010 refusals: each leaves no receipt, including one an earlier record wrote.
refuses() {
    expected=$1
    run record
    [ "$status" -ne 0 ] || fail "record accepted: $expected"
    [ ! -e "$receipt" ] || fail "record left a receipt: $expected"
    grep -q "gate-receipt: REFUSE $expected" "$test_root/out" || fail "missing reason $expected: $(cat "$test_root/out")"
}
run record
[ -f "$receipt" ] || fail "re-record failed"
printf 'untracked\n' > "$repository/stray"
refuses worktree-not-clean
rm "$repository/stray"
write_witness 0000000000000000000000000000000000000000 PASS
refuses archive-witness-not-pass
write_witness "$revision" FAIL
refuses archive-witness-not-pass
rm "$witness"
refuses archive-witness-absent

# GOC-V0-010 run binding: the receipt names the HEAD the gate started at from a clean worktree. A
# worktree dirty when the gate started, or a commit made while it ran, refuses even though HEAD's
# witness is PASS and the worktree is clean at the end.
printf 'untracked\n' > "$repository/stray"
run clear
rm "$repository/stray"
write_witness "$revision" PASS
refuses worktree-not-clean-at-start
run clear
printf 'moved\n' > "$repository/README"
git -C "$repository" -c user.name=test -c user.email=test@example.invalid commit -qam moved
revision=$(git -C "$repository" rev-parse 'HEAD^{commit}')
tree=$(git -C "$repository" rev-parse 'HEAD^{tree}')
write_witness "$revision" PASS
refuses head-moved-during-gate
run clear
run record
[ "$status" -eq 0 ] || fail "record refused a gate started at the new HEAD: $(cat "$test_root/out")"
# An unreadable worktree state is not a clean one: a corrupt index makes `git status` fail.
cp "$repository/.git/index" "$test_root/index"
printf 'corrupt' > "$repository/.git/index"
refuses worktree-not-clean
cp "$test_root/index" "$repository/.git/index"

# A change `git status` does not report is still a change: a tracked file edited under
# skip-worktree or assume-unchanged, or an ignored `.go` file the gate would compile, refuses.
printf 'hidden\n' > "$repository/README"
git -C "$repository" update-index --skip-worktree README
refuses worktree-not-clean
git -C "$repository" update-index --no-skip-worktree README
git -C "$repository" update-index --assume-unchanged README
refuses worktree-not-clean
git -C "$repository" update-index --no-assume-unchanged README
git -C "$repository" checkout -q -- README
mkdir -p "$repository/build" "$repository/.cache"
printf 'build/\n.cache/\n' > "$repository/.git/info/exclude"
printf 'package cache\n' > "$repository/.cache/cache.go"
run clear
run record
[ "$status" -eq 0 ] || fail "record refused an ignored .go file under a directory Go skips: $(cat "$test_root/out")"
printf 'package build\n' > "$repository/build/build.go"
refuses worktree-not-clean
rm -r "$repository/build" "$repository/.cache"

# GOC-V0-010 signal: TERM to record alone while its status check still reports PASS exits 143 and
# leaves no receipt, instead of resuming after cleanup to record one.
write_witness "$revision" PASS
run clear
status_wait="$test_root/waiting-status"
(cd "$repository" && PATH="$test_root/bin:$PATH" CORVINT_FIXTURE_STATUS_WAIT="$status_wait" \
    exec script/gate-receipt record) > "$test_root/out" 2>&1 &
record_pid=$!
attempt=0
while [ ! -s "$status_wait" ] && [ "$attempt" -lt 600 ]; do
    sleep 0.05
    attempt=$((attempt + 1))
done
[ -s "$status_wait" ] || fail "signal fixture did not reach the status check"
kill -TERM "$record_pid"
: > "$status_wait.release"
status=0
wait "$record_pid" || status=$?
[ "$status" -eq 143 ] || fail "a record signalled during a passing status check exited $status, not 143"
[ ! -e "$receipt" ] || fail "a signalled record left a receipt"

# GOC-V0-010 wiring: the clear is the gate's first prerequisite and the record is its recipe.
awk '
    /^gate: gate-receipt-clear/ { split($0, parts, " "); first = parts[2]; ingate = 1; next }
    ingate && /^\t/ { recipe = recipe $0 "\n"; next }
    ingate { ingate = 0 }
    END {
        if (first != "gate-receipt-clear") exit 1
        if (recipe !~ /command -v node/ || recipe !~ /\t@script\/gate-receipt record\n$/) exit 1
    }
' "$source_root/Makefile" || fail "Makefile gate does not clear first and record last"

# GOC-V0-010 ordering: under `make -j` no gate step starts before the clear finished, and a step run
# on its own does not clear. The real Makefile's graph runs with every recipe replaced by a logger;
# the ledger is off so its wrappers run the logger recipes and record nothing.
order_log="$test_root/order.log"
cat > "$test_root/order.mk" <<'MK'
gate-receipt-clear:
	@sleep 1; echo clear >> "$(ORDER_LOG)"
$(GATE_STEPS):
	@echo step >> "$(ORDER_LOG)"
gate:
	@echo record >> "$(ORDER_LOG)"
MK
# The gate steps' own prerequisites (lane-scripts-test, which needs perl, and the rest of
# their closure) get an empty recipe too, so the probe runs no real recipe on any host
# (scripts-w5 friction, 2026-11-01).
make -pq -C "$source_root" -f "$source_root/Makefile" gate 2>/dev/null | awk '
    /^# Files/ { files = 1 }
    /^GATE_STEPS = / { for (i = 3; i <= NF; i++) step[$i] = 1 }
    files && /^[A-Za-z0-9_.\/-]+:( |$)/ && $0 !~ /:=| = / {
        target = substr($1, 1, length($1) - 1); rest = substr($0, index($0, ":") + 1)
        sub(/\|.*/, "", rest); deps[target] = rest
    }
    END {
        for (s in step) queue[++n] = s
        for (i = 1; i <= n; i++) {
            m = split(deps[queue[i]], d, " ")
            for (j = 1; j <= m; j++) if (!(d[j] in seen) && !(d[j] in step)) { seen[d[j]] = 1; queue[++n] = d[j] }
        }
        for (t in seen) print t ":\n\t@:"
    }' >> "$test_root/order.mk"
CORVINT_GATE_LEDGER=off make -s -C "$source_root" -f "$source_root/Makefile" -f "$test_root/order.mk" -j8 gate ORDER_LOG="$order_log" > "$test_root/order.out" 2>&1 ||
    fail "ordering probe make failed: $(cat "$test_root/order.out")"
[ "$(sed -n 1p "$order_log")" = clear ] || fail "a gate step started before gate-receipt-clear finished"
[ "$(sed -n '$p' "$order_log")" = record ] || fail "gate recorded before its last step"
rm "$order_log"
make -s -C "$source_root" -f "$source_root/Makefile" -f "$test_root/order.mk" -j8 go-version ORDER_LOG="$order_log" 2>/dev/null ||
    fail "standalone probe make failed"
[ "$(cat "$order_log")" = step ] || fail "a standalone gate step ran gate-receipt-clear"

# GOC-V0-090 to GOC-V0-092: the static steps run before every other gate step, and one that fails
# stops the gate before go-test starts, serially and under `make -j`. The same graph runs with
# recipes that log their own step name, and STATIC_FAIL names the step that fails.
static_log="$test_root/static.log"
{
    cat <<'MK'
gate-receipt-clear:
	@:
$(GATE_STEPS):
	@echo $@ >> "$(STATIC_LOG)"; test $@ != "$(STATIC_FAIL)"
gate:
	@echo record >> "$(STATIC_LOG)"
print-gate-sets:
	@echo $(sort $(GATE_STEPS)) > "$(STATIC_LOG).steps"
	@echo $(sort $(GATE_STATIC_STEPS)) > "$(STATIC_LOG).static"
	@echo $(sort $(filter %-check go-version go-vet go-lint cross-vet,$(GATE_STEPS))) > "$(STATIC_LOG).expected"
MK
    sed '1,/^gate:$/d' "$test_root/order.mk" | sed 1d
} > "$test_root/static.mk"
static_make() {
    rm -f "$static_log"
    CORVINT_GATE_LEDGER=off make -s -C "$source_root" -f "$source_root/Makefile" -f "$test_root/static.mk" \
        STATIC_LOG="$static_log" "$@" > "$test_root/static.out" 2>&1
}
static_make print-gate-sets || fail "static set probe: $(cat "$test_root/static.out")"
cmp -s "$static_log.static" "$static_log.expected" ||
    fail "GATE_STATIC_STEPS is not GATE_STEPS' go-version, go-vet, go-lint, cross-vet and *-check steps"
static_count=$(wc -w < "$static_log.static" | tr -d ' ')
for jobs in -j1 -j8; do
    static_make "$jobs" gate STATIC_FAIL= || fail "static order probe $jobs: $(cat "$test_root/static.out")"
    # Every step runs and the record is last. A step that is also another step's prerequisite runs
    # once more in that step's own make, so only its first run is compared.
    awk '!seen[$0]++' "$static_log" > "$static_log.first"
    mv "$static_log.first" "$static_log"
    [ "$(sed '$d' "$static_log" | sort | tr '\n' ' ')" = "$(tr ' ' '\n' < "$static_log.steps" | sort | tr '\n' ' ')" ] ||
        fail "the gate's step set changed under $jobs: $(tr ' ' '\n' < "$static_log.steps" | sort > "$static_log.want"; sed '$d' "$static_log" | sort | diff "$static_log.want" - || :)"
    [ "$(sed -n '$p' "$static_log")" = record ] || fail "gate recorded before its last step under $jobs"
    [ "$(sed "${static_count}q" "$static_log" | sort | tr '\n' ' ')" = "$(tr ' ' '\n' < "$static_log.static" | sort | tr '\n' ' ')" ] ||
        fail "a gate step ran before the static steps finished under $jobs"
    for step in go-format-check go-lint cross-vet; do
        if static_make "$jobs" gate STATIC_FAIL="$step"; then fail "gate passed with $step failing under $jobs"; fi
        grep -qx "$step" "$static_log" || fail "the probe never ran $step under $jobs"
        while read -r ran; do
            grep -qw -- "$ran" "$static_log.static" || fail "$ran started after $step failed under $jobs"
        done < "$static_log"
    done
done
static_make -j1 gate-static STATIC_FAIL= || fail "gate-static probe: $(cat "$test_root/static.out")"
[ "$(sort -u "$static_log" | tr '\n' ' ')" = "$(tr ' ' '\n' < "$static_log.static" | sort | tr '\n' ' ')" ] ||
    fail "gate-static did not run exactly the static steps"

# GOC-V0-092 with the ledger on and private to this case: gate reuses gate-static's pass of a step
# with a declared input scope and runs a step without one again. The caller leaves Node optional,
# unset or set empty, whatever an enclosing gate exported; a shared digest would stage the passes.
for optional in unset empty; do
    ledger_make() {
        rm -f "$static_log"
        env -u MAKEFLAGS -u MAKEOVERRIDES -u CORVINT_REQUIRE_NODE -u GATE_LEDGER_SHARED_DIGEST \
            CORVINT_GATE_LEDGER=on CORVINT_GATE_LEDGER_DIR="$test_root/ledger-$optional" \
            make -s -C "$source_root" -f "$source_root/Makefile" -f "$test_root/static.mk" -j1 \
            GATE_STEPS='go-format-check stray-backups-check gate-receipt-test' \
            STATIC_LOG="$static_log" STATIC_FAIL= "$@" > "$test_root/static.out" 2>&1
    }
    if [ "$optional" = empty ]; then set -- CORVINT_REQUIRE_NODE=; else set --; fi
    ledger_make "$@" gate-static || fail "ledger gate-static probe: $(cat "$test_root/static.out")"
    [ "$(tr '\n' ' ' < "$static_log")" = "go-format-check stray-backups-check " ] ||
        fail "gate-static on an empty ledger ran: $(cat "$static_log")"
    ledger_make "$@" gate || fail "ledger gate probe: $(cat "$test_root/static.out")"
    grep -q 'HIT go-format-check ' "$test_root/static.out" ||
        fail "gate did not reuse gate-static's go-format-check (Node $optional): $(cat "$test_root/static.out")"
    grep -q 'RUN stray-backups-check: no declared input scope' "$test_root/static.out" ||
        fail "gate reused a step without a declared scope: $(cat "$test_root/static.out")"
    [ "$(tr '\n' ' ' < "$static_log")" = "stray-backups-check gate-receipt-test record " ] ||
        fail "gate after gate-static ran: $(cat "$static_log")"
done

# Run the real final gate recipe with cheap stand-ins for its expensive steps.
# The fake ledger launcher emulates recursive make; on a cached pass it launches
# nothing, proving the uncached availability check still protects the receipt.
probe="$test_root/mandatory"
mkdir -p "$probe/bin" "$probe/script"
# Keep system bin directories out of PATH so removing the Node stub really hides
# Node on hosts that install it in /usr/bin or /bin (including Linux CI).
for tool in env make stat; do
    ln -s "$(command -v "$tool")" "$probe/bin/$tool"
done
cp "$source_root/Makefile" "$probe/Makefile"
cat > "$probe/script/gate-receipt" <<'SH'
#!/bin/sh
echo receipt >> "$PROBE_LOG"
SH
cat > "$probe/bin/go" <<'SH'
#!/bin/sh
[ "$CORVINT_REQUIRE_NODE" = 1 ] || exit 71
[ "${PROBE_CACHED:-}" != 1 ] || exit 0
# go run ./tools/gate-ledger run STEP -- make ...
while [ "$1" != -- ]; do shift; done
shift
exec "$@"
SH
cat > "$probe/bin/node" <<'SH'
#!/bin/sh
exit 0
SH
chmod +x "$probe/script/gate-receipt" "$probe/bin/go" "$probe/bin/node"
cat > "$probe/override.mk" <<'MK'
gate-receipt-clear:
	@:
lane-screen-test:
	@:
lane-scripts-test go-test:
	@echo "$@:$${CORVINT_REQUIRE_NODE:-optional}" >> "$(PROBE_LOG)"
	@$(MAKE) -s -f override.mk child
child:
	@echo "child:$${CORVINT_REQUIRE_NODE:-optional}" >> "$(PROBE_LOG)"
MK
probe_make() {
    (cd "$probe" && PATH="$probe/bin" PROBE_LOG="$probe/log" \
        "$probe/bin/make" -s -f Makefile -f override.mk GATE_STEPS=lane-scripts-test \
        HEAVY_NICE_PREFIX= "$@") > "$test_root/probe.out" 2>&1
}
for mode in off on; do
    rm -f "$probe/log"
    probe_make CORVINT_GATE_LEDGER="$mode" CORVINT_REQUIRE_NODE= gate || fail "mandatory Node probe $mode: $(cat "$test_root/probe.out")"
    [ "$(cat "$probe/log")" = "lane-scripts-test:1
child:1
receipt" ] || fail "gate lost mandatory Node through $mode prerequisites or recursion: $(cat "$probe/log")"
done
rm -f "$probe/log"
probe_make CORVINT_REQUIRE_NODE= go-test || fail "standalone optional probe"
[ "$(cat "$probe/log")" = "go-test:optional
child:optional" ] || fail "standalone Go tests unexpectedly require Node"
rm "$probe/bin/node" "$probe/log"
if (PATH="$probe/bin" command -v node >/dev/null 2>&1); then
    fail "missing Node fixture still resolves node"
fi
for mode in off on; do
    rm -f "$probe/log"
    if PROBE_CACHED=1 probe_make CORVINT_GATE_LEDGER="$mode" CORVINT_REQUIRE_NODE= gate; then
        fail "gate $mode passed after Node disappeared"
    fi
    if [ -e "$probe/log" ]; then
        grep -q '^receipt$' "$probe/log" && fail "missing Node wrote a receipt"
    fi
    grep -q 'required node is not on PATH' "$test_root/probe.out" || fail "missing Node diagnostic"
done

printf 'gate-receipt: binding, clear, refusals and gate wiring pass\n'
