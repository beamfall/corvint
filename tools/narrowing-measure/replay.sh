#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# usage: tools/narrowing-measure/replay.sh --corvint BIN --out DIR [--limit N] [--timeout D]
#          [--timings-only [--sample K]] JOB...
#
# Records the run evidence that `narrowing-measure measure` reads (NMS-V1-001, 002, 006): for each
# PR of a `narrowing-measure list` file, one `corvint test` run of the plan and one full run
# (CORVINT_SELECTION=full) at the PR's head. Jobs run side by side; the PRs of one job run in order.
#
# JOB is NAME,CLONE,LIST[,I/N]. CLONE is a private clone of the listed repository that this script
# may check out and clean; two jobs never share one. I/N takes every Nth PR from the Ith, so
# several clones can split one list.
#
#   --limit N       replay only the newest N PRs of each list (default all)
#   --timeout D     wall bound of one run, as `timeout` reads it (default 90m)
#   --timings-only  a rehearsal: record wall time and exit status, delete every manifest, receipt
#                   and log, and print no result. It leaves nothing that `measure` can read.
#   --sample K      with --timings-only, K evenly spaced PRs instead of all
#
# Receipts go to CLONE's Git directory, corvint/evidence: pass each clone's store to `measure` as
# --evidence and OUT/manifests/NAME as --manifests.
#
# Each run takes a script/heavy.sh slot, so the host's HEAVY_SLOTS bounds how many run at once.
# OUT/timings.tsv holds one line per run: job, PR, head, plan|full, seconds, exit status. The
# seconds leave out the wait for a slot. A run whose manifest is already in OUT/manifests/NAME is
# not repeated (a rehearsal goes by
# OUT/timings.tsv instead). Exit 0: every run ended with a result (exit 0 or 1); 1: some run did
# not; 2: usage.
set -euo pipefail

die() {
  printf 'replay.sh: %s\n' "$1" >&2
  exit 2
}

heavy=${REPLAY_HEAVY:-$(cd "$(dirname "$0")/../.." && pwd)/script/heavy.sh}
corvint='' out='' limit=0 timeout=90m timings='' sample=0 jobs=()
while (($#)); do
  case $1 in
    --corvint | --out | --limit | --timeout | --sample)
      (($# > 1)) || die "$1 needs a value"
      case $1 in
        --corvint) corvint=$2 ;;
        --out) out=$2 ;;
        --limit) limit=$2 ;;
        --timeout) timeout=$2 ;;
        --sample) sample=$2 ;;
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
corvint=$(command -v "$corvint") || die 'the corvint binary was not found'
corvint=$(cd "$(dirname "$corvint")" && pwd)/$(basename "$corvint")
mkdir -p "$out"
out=$(cd "$out" && pwd)

# pulls LIST PART prints "NUMBER BASE HEAD" for each PR of the job.
pulls() {
  python3 -I - "$1" "$2" "$limit" "$sample" <<'PY'
import json, re, sys
path, part, limit, sample = sys.argv[1], sys.argv[2], int(sys.argv[3]), int(sys.argv[4])
source = json.load(open(path))
if source.get("status") != "OK":
    sys.exit(f"{path}: status {source.get('status')}, not OK")
prs = source["pullRequests"]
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

# replay NAME CLONE LIST PART runs one job.
replay() {
  local name=$1 clone=$2 list=$3 part=$4 bad=0 number base head kind manifests log status listed
  manifests=$out/manifests/$name
  log=$out/logs/$name
  mkdir -p "$manifests" "$log"
  listed=$(pulls "$list" "$part") || return 2
  while read -r number base head; do
    for kind in plan full; do
      [[ ! -s $manifests/$number.$kind.json ]] || continue
      [[ -z $timings ]] || ! grep -qs "^$name	$number	$head	$kind	" "$out/timings.tsv" || continue
      git -C "$clone" checkout --quiet --force --detach "$head" && git -C "$clone" clean -ffdxq || return 2
      status=0
      # The inner shell times the plan and the run, after heavy.sh gave it the slot. The run saves
      # its receipts in the clone's own evidence store. timeout leads its own process group, so the
      # inner shell passes a stop on to it.
      "$heavy" --admit-only bash -c '
        cd "$1" && if [[ $2 == plan ]]; then unset CORVINT_SELECTION; else export CORVINT_SELECTION=full; fi
        pid=
        trap "[[ -z \$pid ]] || kill -TERM \$pid 2>/dev/null; wait; exit 143" TERM
        run() {
          timeout "$3" "$4" test --base "$5" --accept-stale-binary --manifest "$6" "${@:8}" >>"$7.log" 2>&1 &
          pid=$!
          wait "$pid"
        }
        start=$(date +%s.%N) status=0
        run "$@" --dry-run && run "$@" || status=$?
        awk -v a="$start" -v b="$(date +%s.%N)" -v s="$status" "BEGIN{printf \"%.1f\t%d\n\", b-a, s}" >"$7.time"
        exit 0' replay "$clone" "$kind" "$timeout" "$corvint" "$base" "$log/$number.$kind.manifest" \
        "$log/$number.$kind" >"$log/$number.$kind.heavy" 2>&1 || status=$?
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
        mv "$log/$number.$kind.manifest" "$manifests/$number.$kind.json"
      fi
      if [[ -n $timings ]]; then
        rm -rf "${log:?}/$number.$kind".* "$(git -C "$clone" rev-parse --absolute-git-dir)/corvint/evidence"
      fi
    done
  done <<<"$listed"
  return "$bad"
}

clones=$'\n'
for job in "${jobs[@]}"; do
  IFS=, read -r name clone list part rest <<<"$job"
  [[ $name =~ ^[A-Za-z0-9._-]+$ && -n $list && -z $rest ]] || die "JOB $job is not NAME,CLONE,LIST[,I/N]"
  [[ ${part:-1/1} =~ ^[1-9][0-9]*/[1-9][0-9]*$ ]] || die "JOB $job: $part is not I/N"
  clone=$(git -C "$clone" rev-parse --show-toplevel) || die "JOB $job: no clone"
  [[ $clones != *$'\n'"$clone"$'\n'* ]] || die "two jobs share $clone"
  clones+=$clone$'\n'
done

# Each job is its own process group, so stopping the script stops the runs too.
pids=()
stop() {
  local pid
  for pid in ${pids[@]+"${pids[@]}"}; do kill -TERM -- "-$pid" 2>/dev/null || true; done
  wait
}
trap stop EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
set -m
for job in "${jobs[@]}"; do
  IFS=, read -r name clone list part <<<"$job"
  clone=$(git -C "$clone" rev-parse --show-toplevel)
  replay "$name" "$clone" "$list" "${part:-1/1}" &
  pids+=($!)
done
failed=0
for pid in ${pids[@]+"${pids[@]}"}; do
  wait "$pid" || failed=1
done
pids=()
exit "$failed"
