#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# held-out-run.sh: one held-out repository's two runs and its verdict (PRR-V1-007 to 009).
#
# Usage: held-out-run.sh FAMILY TAG CHECKOUT INPUTS WORK
#   CHECKOUT  clean checkout of the drawn repository at its pin
#   INPUTS    directory with prereg.json, manifest.json (the PRR-V1 manifest), both files'
#             .sha256, faults.json, seal.json and either e2e.txt (one E2E test ID per line)
#             or no-e2e-reason.txt
#   WORK      existing, empty, private directory for clones and outputs
# Environment: BOX (required) names the benchmark box. FAULT_HARNESS and PROOF_REPOSITORIES are
#   the two tools, CORVINT the binary under test built from TAG. HARNESS_ARGS holds
#   space-separated extra flags of `fault-harness run`, such as --pytest or --unrunnable. An
#   --observe command there must be one word, such as imageDigest=/path/to/script.
#   HELD_OUT_LIST is the frozen drawn list.
# Run from the root of a full Corvint clone with TAG checked out. The gate refuses before any run.
# A run with a failed measurement stops the script, since its verdict could only block.
# Exit: the held-out verdict's (0 PASS, 1 BLOCK or a refusal), 2 for an invocation error.
set -euo pipefail

if (($# != 5)) || [[ -z ${BOX-} ]]; then
  sed -n '3,18p' "$0" >&2
  exit 2
fi
family=$1 tag=$2 checkout=$3 inputs=$4 work=$5
harness=${FAULT_HARNESS:-fault-harness} proof=${PROOF_REPOSITORIES:-proof-repositories} corvint=${CORVINT:-corvint}
list=${HELD_OUT_LIST:-benchmarks/proof-repositories/heldout/list.json}
read -r -a extra <<<"${HARNESS_ARGS-}"
if [[ ! -d $work || -n $(ls -A "$work") ]]; then
  echo "held-out-run.sh: $work must be an existing empty directory" >&2
  exit 2
fi

"$proof" gate-heldout --list "$list" --tag "$tag" --family "$family" --checkout "$checkout" --box "$BOX" --out "$work/gate.json"

if [[ -f $inputs/e2e.txt ]]; then
  "$proof" plan-e2e --tests "$inputs/e2e.txt" --out "$work/e2e.json"
  e2e=(--e2e "$work/e2e.json")
else
  e2e=(--no-e2e-reason "$(<"$inputs/no-e2e-reason.txt")")
fi

sealed=(--preregistration "$inputs/prereg.json" --hash "$inputs/prereg.json.sha256" --set "$inputs/faults.json" --seal "$inputs/seal.json")
for n in 1 2; do
  mkdir -m 700 "$work/clones-$n"
  measured=(--record "$work/run-$n.json")
  "$harness" run "${sealed[@]}" "${measured[@]}" --root "$checkout" --clones "$work/clones-$n" --corvint "$corvint" \
    --manifest "$inputs/manifest.json" --manifest-hash "$inputs/manifest.json.sha256" \
    ${extra[@]+"${extra[@]}"} --out "$work/results-$n.json"
  measured+=(--results "$work/results-$n.json")
  # The harness verdict allows no miss and PRR-V1-008 allows three, so its exit 1 is reported here
  # and the last command decides.
  "$harness" verdict "${sealed[@]}" "${measured[@]}" --out "$work/harness-verdict-$n.json" || (($? == 1))
  "$harness" held-out-run "${sealed[@]}" "${measured[@]}" --gate "$work/gate.json" --run-id "$family-$tag-$n" "${e2e[@]}" \
    --out "$work/held-out-$n.json"
done
"$proof" verdict --first "$work/held-out-1.json" --second "$work/held-out-2.json" --gate "$work/gate.json" --out "$work/verdict.json"
