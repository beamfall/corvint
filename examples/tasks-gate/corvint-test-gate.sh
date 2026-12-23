#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# A corvint-tasks gate step: run the tests Corvint selects for this change and store the test receipt
# with the ticket store. The exit status is that of corvint test, or 2 with a reason on stderr:
#   corvint-not-installed       there is no corvint on PATH
#   corvint-receipt-missing     corvint test wrote no receipt file
#   corvint-receipt-not-stored  corvint-tasks refused the receipt
set -u

refuse() {
	echo "corvint-test-gate: $1: $2" >&2
	exit 2
}

base=${1:-}
[ $# -eq 1 ] && [ -n "$base" ] || refuse usage "usage: corvint-test-gate.sh BASE-COMMIT"
command -v corvint >/dev/null 2>&1 || refuse corvint-not-installed "this gate runs corvint; install it, or remove the gate from the policy"

directory=$(mktemp -d) || refuse corvint-receipt-missing "there is no temporary directory for the receipt"
trap 'rm -rf "$directory"' EXIT
trap 'exit 130' HUP INT TERM
receipt=$directory/corvint-test-receipt.json

corvint affected --base "$base" || exit $?
corvint test --base "$base" --receipt "$receipt"
result=$?
[ -s "$receipt" ] || refuse corvint-receipt-missing "corvint test exited $result and wrote no receipt"
# The printed sha256 is the receipt ID: the SHA-256 of the file as corvint test wrote it.
corvint-tasks receipt put "$receipt" || refuse corvint-receipt-not-stored "corvint test exited $result"
exit "$result"
