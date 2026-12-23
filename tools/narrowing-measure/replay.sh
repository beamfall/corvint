#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# usage: tools/narrowing-measure/replay.sh --corvint BIN --out DIR [--limit N] [--timeout D]
#          [--bar FILE --runner NAME | --timings-only [--sample K]] JOB...
#
# Records the run evidence that `narrowing-measure measure` reads (NMS-V1-001, 002, 006): for each
# PR of a `narrowing-measure list` file, one `corvint test` run of the plan and one full run
# (CORVINT_SELECTION=full) at the PR's head. Jobs run side by side; the PRs of one job run in order.
#
# JOB is NAME,CLONE,LIST[,I/N]. CLONE is a private clone of the listed repository that this script
# checks out and cleans. It must start with no modified, untracked or ignored file, and it is left
# clean. NAME starts with a letter or digit and names the job's results in OUT. No two jobs share a
# NAME or a CLONE, in one call or in two. OUT/.NAME.list holds the SHA-256 of NAME's list: another
# list under the same NAME is refused, because runs are resumed by PR number. I/N takes every Nth PR
# from the Ith, so several clones can split one list.
#
#   --limit N       replay only the newest N PRs of each list (default all)
#   --timeout D     wall bound of one run, as `timeout` reads it (default 90m)
#   --bar FILE --runner NAME
#                   every JOB is for this runner of the bar file. When its baselineForm is
#                   command-report, each full run also keeps, in OUT/manifests/NAME/PR.full.report,
#                   the report its command wrote and the suite list of `corvint inventory refresh`
#                   at that head. A report path that exists before the run is left alone and its
#                   report refused. The path is added to the clone's info/exclude, because a new
#                   file that git does not ignore ends the run as incomplete. A resumed run is not repeated: without --bar it has no report.
#   --timings-only  a rehearsal: record wall time and exit status, delete every manifest, receipt
#                   and log, and print no result. It leaves nothing that `measure` can read, and
#                   no corvint/test-run.json (the last receipt of `corvint test`). It needs clones
#                   without either one and an OUT without real runs.
#   --sample K      with --timings-only, K evenly spaced PRs instead of all
#
# Receipts go to CLONE's Git directory, corvint/evidence: pass each clone's store to `measure` as
# --evidence and OUT/manifests/NAME as --manifests.
#
# Each run takes a script/heavy.sh slot, so the host's HEAVY_SLOTS bounds how many run at once.
# OUT/timings.tsv holds one line per run: job, PR, head, plan|full, seconds, exit status. The
# seconds leave out the wait for a slot. A run whose manifest is already in OUT/manifests/NAME is
# not repeated (a rehearsal goes by OUT/timings.tsv instead). OUT/corvint-commit names the build of
# the runs in OUT: another build, or one with uncommitted changes, is refused. Exit 0: every run
# ended with a result (exit 0 or 1); 1: some run did not, or gave no report or suite list; 2: usage, or a refusal before any run;
# 129, 130, 143: stopped by HUP, INT or TERM, with its runs. After a kill -9 the clone may hold
# files of the run; clean it by hand.
set -euo pipefail

die() {
  printf 'replay.sh: %s\n' "$1" >&2
  exit 2
}

heavy=${REPLAY_HEAVY:-$(cd "$(dirname "$0")/../.." && pwd)/script/heavy.sh}
corvint='' out='' limit=0 timeout=90m timings='' sample=0 bar='' runner='' report='' format='' jobs=()
while (($#)); do
  case $1 in
    --corvint | --out | --limit | --timeout | --sample | --bar | --runner)
      (($# > 1)) || die "$1 needs a value"
      case $1 in
        --corvint) corvint=$2 ;;
        --out) out=$2 ;;
        --limit) limit=$2 ;;
        --timeout) timeout=$2 ;;
        --sample) sample=$2 ;;
        --bar) bar=$2 ;;
        --runner) runner=$2 ;;
      esac
      shift
      ;;
    --timings-only) timings=' (rehearsal)' ;;
    -h | --help)
      sed -n '3,/^set -/{/^set -/d;s/^# \{0,1\}//;p;}' "$0"
      exit 0
      ;;
    -*) die "unknown flag $1" ;;
    *) jobs+=("$1") ;;
  esac
  shift
done
[[ -n $corvint && -n $out && ${#jobs[@]} -gt 0 ]] || die 'needs --corvint BIN, --out DIR and a JOB (see --help)'
[[ $limit =~ ^[0-9]+$ && $sample =~ ^[0-9]+$ ]] || die '--limit and --sample take a whole number'
[[ $sample == 0 || -n $timings ]] || die '--sample is a rehearsal and needs --timings-only'
[[ -n $bar && -n $runner || -z $bar$runner ]] || die '--bar and --runner go together'
[[ -z $bar || -z $timings ]] || die '--timings-only keeps no report, so it takes no --bar'
if [[ -n $bar ]]; then
  # Prints nothing for test-durations, else the report's format and path.
  report=$(python3 -I - "$bar" "$runner" <<'PY'
import json, posixpath, sys
bar = json.load(open(sys.argv[1]))
entry = [e for e in bar.get("runners", []) if e.get("runner") == sys.argv[2]]
if bar.get("profile") != "narrowing-bar/0" or len(entry) != 1:
    sys.exit(f"{sys.argv[1]}: no bar file with one entry for {sys.argv[2]}")
form = entry[0].get("baselineForm")
if form == "command-report":
    path, kind = entry[0]["report"]["path"], entry[0]["report"]["format"]
    if not path.isprintable() or posixpath.normpath(path) != path or path in (".", "..") or path.startswith(("/", "../")):
        sys.exit(f"report path {path!r} is not a clean path inside the repository")
    print(kind, path)
elif form != "test-durations":
    sys.exit(f"baselineForm is {form!r}")
PY
  ) || die 'the bar file does not say how this runner is timed (see narrowing-measure bar-check)'
  format=${report%% *} report=${report#* }
fi
corvint=$(command -v "$corvint") || die 'the corvint binary was not found'
corvint=$(cd "$(dirname "$corvint")" && pwd)/$(basename "$corvint")
command -v flock >/dev/null || die 'needs flock'
build=$("$corvint" --version --json </dev/null | python3 -I -c '
import json, re, sys
v = json.load(sys.stdin)
if v.get("commitState") != "clean" or not re.fullmatch("[0-9a-f]{40}", v.get("commit") or ""):
    sys.exit("commit %s, state %s" % (v.get("commit"), v.get("commitState")))
print(v["commit"])') || die 'the corvint binary does not name a clean commit'
mkdir -p "$out"
out=$(cd "$out" && pwd)

# pulls LIST PART prints "NUMBER BASE HEAD" for each PR of the job.
pulls() {
  python3 -I - "$1" "$2" "$limit" "$sample" <<'PY'
import json, re, sys
path, part, limit, sample = sys.argv[1], sys.argv[2], int(sys.argv[3]), int(sys.argv[4])
source = json.load(open(path))
if source.get("profile") != "narrowing-replay-source/0" or source.get("mode") not in ("window", "held-out"):
    sys.exit(f"{path}: not a list of narrowing-measure list")
if source.get("status") != "OK":
    sys.exit(f"{path}: status {source.get('status')}, not OK")
prs = source["pullRequests"]
if len({int(pr["number"]) for pr in prs}) != len(prs):
    sys.exit(f"{path}: a PR is listed twice")
if len({pr["headSha"] for pr in prs}) != len(prs):
    sys.exit(f"{path}: two PRs name one head commit")
if limit:
    prs = prs[:limit]
if sample and sample < len(prs):
    prs = [prs[(2 * i + 1) * len(prs) // (2 * sample)] for i in range(sample)]
index, count = map(int, part.split("/"))
if not 1 <= index <= count:
    sys.exit(f"part {part} is not I/N")
for pr in prs[index - 1 :: count]:
    if not all(re.fullmatch("[0-9a-f]{40}", pr[k]) for k in ("baseSha", "headSha")):
        sys.exit(f"{path}: PR {pr['number']} has no full commits")
    print(int(pr["number"]), pr["baseSha"], pr["headSha"])
PY
}

# checksum FILE prints the file's SHA-256.
checksum() {
  python3 -I -c 'import hashlib, sys; print(hashlib.sha256(open(sys.argv[1], "rb").read()).hexdigest())' "$1"
}

# timed NAME PR HEAD KIND reports whether OUT/timings.tsv already holds the run.
timed() {
  [[ -e $out/timings.tsv ]] &&
    awk -F'\t' -v n="$1" -v p="$2" -v h="$3" -v k="$4" \
      '$1 "" == n "" && $2 "" == p "" && $3 "" == h "" && $4 "" == k "" { found = 1 } END { exit !found }' "$out/timings.tsv"
}

# store CLONE prints the clone's run evidence store.
store() {
  local dir
  # Nothing is printed when Git fails: the path goes to rm.
  dir=$(git -C "$1" rev-parse --absolute-git-dir) || return
  printf '%s/corvint/evidence\n' "$dir"
}

# receipt CLONE prints the file `corvint test` writes its last receipt to.
receipt() {
  local dir
  dir=$(git -C "$1" rev-parse --absolute-git-dir) || return
  printf '%s/corvint/test-run.json\n' "$dir"
}

# record DIR MANIFEST HEAD CLONE writes DIR/run.json, which binds what the full run reported to that
# run (reportRun in report.go), and fails when there is no report or no suite list.
record() {
  python3 -I - "$1" "$2" "$3" "$4" "$runner" "$report" "$format" <<'PY'
import hashlib, json, os, sys
directory, manifest, head, clone, runner, path, form = sys.argv[1:]
def checksum(name):
    if not os.path.exists(name):
        return ""
    with open(name, "rb") as file:
        return hashlib.sha256(file.read()).hexdigest()
state = open(os.path.join(directory, "state")).read().strip()
os.remove(os.path.join(directory, "state"))
run = {
    "profile": "narrowing-command-report/0", "runner": runner, "report": {"path": path, "format": form},
    "headSha": head, "root": os.path.realpath(clone), "manifestSha256": checksum(manifest), "state": state,
    "reportSha256": checksum(os.path.join(directory, "report")),
    "inventorySha256": checksum(os.path.join(directory, "inventory.json")),
}
with open(os.path.join(directory, "run.json"), "w") as file:
    json.dump(run, file, indent=2)
    file.write("\n")
if state != "recorded":
    sys.exit("the report at %s is %s" % (path, {"missing": "missing", "preexisting": "refused: it existed before the run"}[state]))
if not run["inventorySha256"]:
    sys.exit("corvint inventory refresh gave no suite list")
PY
}

# replay NAME CLONE LIST PART runs one job.
# ignore makes git ignore the report in CLONE. `corvint test` reads a new file that git does not
# ignore as a changed source, and the run that wrote the report would count as incomplete.
ignore() {
  local line file
  line=/$(sed 's/[][*?\\]/\\&/g; s/ $/\\ /' <<<"$report")
  file=$(cd "$1" && cd "$(git rev-parse --git-common-dir)" && pwd)/info/exclude
  grep -qxF -- "$line" "$file" 2>/dev/null && return
  mkdir -p "${file%/*}" && printf '\n%s\n' "$line" >>"$file"
}

replay() {
  local name=$1 clone=$2 list=$3 part=$4 bad=0 number base head kind manifests log status listed kept
  manifests=$out/manifests/$name
  log=$out/logs/$name
  mkdir -p "$manifests" "$log"
  [[ -z $report ]] || ignore "$clone" || return 2
  listed=$(pulls "$list" "$part") || return 2
  while read -r number base head; do
    for kind in plan full; do
      [[ ! -s $manifests/$number.$kind.json ]] || continue
      [[ -z $timings ]] || ! timed "$name" "$number" "$head" "$kind" || continue
      git -C "$clone" checkout --quiet --force --detach "$head" && git -C "$clone" clean -ffdxq || return 2
      # What an earlier attempt left must not stand for this one.
      rm -f "$log/$number.$kind.time" "$log/$number.$kind.manifest"
      rm -rf "${log:?}/$number.$kind.report"
      status=0 kept=''
      [[ $kind == plan || -z $report ]] || kept=$log/$number.$kind.report
      # The inner shell times the plan and the run, after heavy.sh gave it the slot. The run saves
      # its receipts in the clone's own evidence store. timeout leads its own process group, so the
      # inner shell passes a stop on to it. The suite list comes after the timing: a lister may need
      # what the run installed. Arguments 8 to 10 are the report path, the runner and the directory
      # for both, or empty.
      "$heavy" --admit-only bash -c '
        cd "$1" && if [[ $2 == plan ]]; then unset CORVINT_SELECTION; else export CORVINT_SELECTION=full; fi
        pid=
        trap "[[ -z \$pid ]] || kill -TERM \$pid 2>/dev/null; wait; exit 143" TERM
        bounded() {
          timeout "$@" >>"$log" 2>&1 &
          pid=$!
          wait "$pid"
        }
        run() { bounded "$3" "$4" test --base "$5" --accept-stale-binary --manifest "$6" "${@:11}"; }
        log=$7.log state=missing
        start=$(date +%s.%N) status=0
        run "$@" --dry-run && {
          [[ -z ${10} || ! -e $8 && ! -L $8 ]] || state=preexisting
          run "$@"
        } || status=$?
        awk -v a="$start" -v b="$(date +%s.%N)" -v s="$status" "BEGIN{printf \"%.1f\t%d\n\", b-a, s}" >"$7.time"
        [[ -n ${10} && $status == [01] ]] || exit 0
        mkdir -p "${10}"
        if [[ $state == missing && -f $8 && ! -L $8 ]]; then
          # One byte over the limit of report.go is enough to be refused there.
          head -c 67108865 "$8" >"${10}/report" && state=recorded
        fi
        printf "%s\n" "$state" >"${10}/state"
        unset CORVINT_SELECTION
        listed=0
        bounded "$3" "$4" inventory refresh --runner "$9" || listed=$?
        # Exit 1 is a lister that failed: the file then names the failure.
        [[ $listed != [01] || ! -f .corvint/test-inventory.json ]] || cat .corvint/test-inventory.json >"${10}/inventory.json"
        exit 0' replay "$clone" "$kind" "$timeout" "$corvint" "$base" "$log/$number.$kind.manifest" \
        "$log/$number.$kind" "${kept:+$report}" "$runner" "$kept" </dev/null >"$log/$number.$kind.heavy" 2>&1 || status=$?
      if [[ $status != 0 || ! -s $log/$number.$kind.time ]]; then
        printf 'replay.sh: %s PR %s %s did not start: %s\n' "$name" "$number" "$kind" "$(tail -n 1 "$log/$number.$kind.heavy")" >&2
        bad=1
        continue
      fi
      status=$(cut -f2 "$log/$number.$kind.time")
      printf '%s\t%s\t%s\t%s\t%s\n' "$name" "$number" "$head" "$kind" "$(cat "$log/$number.$kind.time")" >>"$out/timings.tsv"
      if [[ $status != [01] ]]; then
        # A rehearsal names no reason: the line would hold counts of selected units.
        printf 'replay.sh: %s PR %s %s exit %s%s\n' "$name" "$number" "$kind" "$status" \
          "${timings:-: $(tail -n 1 "$log/$number.$kind.log" | cut -c1-300)}" >&2
        bad=1
      elif [[ -z $timings ]]; then
        if [[ -n $kept ]]; then
          record "$kept" "$log/$number.$kind.manifest" "$head" "$clone" 2>"$log/$number.$kind.record" || {
            printf 'replay.sh: %s PR %s %s report: %s\n' "$name" "$number" "$kind" "$(tail -n 1 "$log/$number.$kind.record")" >&2
            bad=1
          }
          # Before the manifest, which marks the run as done.
          rm -rf "${manifests:?}/$number.$kind.report"
          mv "$kept" "$manifests/$number.$kind.report"
        fi
        mv "$log/$number.$kind.manifest" "$manifests/$number.$kind.json"
      fi
      if [[ -n $timings ]]; then
        rm -rf "${log:?}/$number.$kind".* "$(store "$clone")" "$(receipt "$clone")"
      fi
    done
  done <<<"$listed"
  return "$bad"
}

# hold FD FILE keeps an exclusive lock until this script and its runs end.
hold() {
  eval "exec $1>\"\$2\""
  flock -n "$1" || die "another replay.sh holds $2"
}

# Everything below is checked for every job before the first run starts.
names=$'\n' clones=() sums=() seen=$'\n' fd=20
for job in "${jobs[@]}"; do
  IFS=, read -r name clone list part rest <<<"$job"
  [[ $name =~ ^[A-Za-z0-9][A-Za-z0-9._-]*$ && -n $list && -z $rest ]] || die "JOB $job is not NAME,CLONE,LIST[,I/N]"
  [[ ${part:-1/1} =~ ^[1-9][0-9]*/[1-9][0-9]*$ ]] || die "JOB $job: $part is not I/N"
  clone=$(git -C "$clone" rev-parse --show-toplevel) || die "JOB $job: no clone"
  [[ $names != *$'\n'"$name"$'\n'* ]] || die "two jobs are named $name"
  [[ $seen != *$'\n'"$clone"$'\n'* ]] || die "two jobs share $clone"
  names+=$name$'\n' seen+=$clone$'\n' clones+=("$clone")
  pulls "$list" "${part:-1/1}" >/dev/null || die "JOB $job: unusable list"
  hold "$fd" "$out/.$name.lock"
  hold "$((fd + 1))" "$(git -C "$clone" rev-parse --absolute-git-dir)/corvint-replay.lock"
  fd=$((fd + 2))
  dirt=$(git -C "$clone" status --porcelain --ignored --untracked-files=all) || die "JOB $job: git status failed"
  [[ -z $dirt ]] || die "$clone holds files this script would delete: $(head -n 3 <<<"$dirt" | tr '\n' ' ')"
  # A rehearsal deletes the store and the receipt it makes, so it never starts with one.
  for made in "$(store "$clone")" "$(receipt "$clone")"; do
    [[ -z $timings || ! -e $made ]] || die "a rehearsal would delete $made"
  done
  sum=$(checksum "$list") || die "JOB $job: unreadable list"
  sums+=("$sum")
  if [[ -e $out/.$name.list ]]; then
    [[ $(<"$out/.$name.list") == "$sum" ]] || die "$out holds runs of $name from another list (SHA-256 $(<"$out/.$name.list")), and $list has $sum"
  elif compgen -G "$out/manifests/$name/*.json" >/dev/null || { [[ -e $out/timings.tsv ]] && awk -F'\t' -v n="$name" '$1 "" == n "" { found = 1 } END { exit !found }' "$out/timings.tsv"; }; then
    die "$out holds runs of $name and no list is recorded for them"
  fi
done

# One OUT holds the runs of one build, and never a rehearsal beside real runs.
build+=$timings
exec 9>"$out/.lock"
flock 9
if [[ -e $out/corvint-commit ]]; then
  [[ $(<"$out/corvint-commit") == "$build" ]] || die "$out holds runs of corvint $(<"$out/corvint-commit"), and this is $build"
elif [[ -e $out/timings.tsv ]] || compgen -G "$out/manifests/*/*.json" >/dev/null; then
  die "$out holds runs and no corvint-commit names their build"
else
  printf '%s\n' "$build" >"$out/corvint-commit"
fi
for at in "${!jobs[@]}"; do
  printf '%s\n' "${sums[at]}" >"$out/.${jobs[at]%%,*}.list"
done
exec 9>&-

# stop ends the running jobs and leaves each clone clean. Each job is its own process group, so
# stopping the script stops the runs too. The clones were clean at the start and are locked, so what
# is deleted came from the runs.
stop() {
  local pid clone try
  for pid in $(jobs -pr); do
    kill -TERM -- "-$pid" 2>/dev/null || true
    for ((try = 0; try < 300; try++)); do
      kill -0 -- "-$pid" 2>/dev/null || break
      sleep 0.1
    done
    if ((try == 300)); then
      printf 'replay.sh: process group %s did not stop; the clones are left as they are\n' "$pid" >&2
      return
    fi
  done
  wait
  for clone in ${clones[@]+"${clones[@]}"}; do
    git -C "$clone" reset --quiet --hard && git -C "$clone" clean -ffdxq || true
    [[ -z $timings ]] || rm -rf "$(store "$clone")" "$(receipt "$clone")"
  done
}
trap stop EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM
set -m
pids=()
for at in "${!jobs[@]}"; do
  IFS=, read -r name _ list part <<<"${jobs[at]}"
  replay "$name" "${clones[at]}" "$list" "${part:-1/1}" &
  pids+=($!)
done
failed=0
for pid in ${pids[@]+"${pids[@]}"}; do
  wait "$pid" || failed=1
done
exit "$failed"
