#!/bin/sh
# Resolve the CCF-V1-007 N-1 release for the Release gates workflow (decision 2026-10-30, V1-3177).
# usage: core-n1-source.sh [--replay]
# Reads SHA, PREVIOUS_RELEASE_TAG, PREVIOUS_RELEASE_OID and GITHUB_REPOSITORY; gh must be
# authenticated. N-1 is script/select-previous-release.sh's tag, and it must be a published (not
# draft) release of GITHUB_REPOSITORY. Exit 0 prints that tag; exit 3 is FIRST_RELEASE: no tag
# precedes SHA and no published release of the repository could be its predecessor (stdout empty,
# the reason on stderr and in GITHUB_STEP_SUMMARY when set); exit 2 is any refusal, so a predecessor
# that exists but cannot be selected or verified fails closed. --replay runs
# `make core-n1-replay CORE_N1_TAG=<tag>`, or reports FIRST_RELEASE not applicable and exits 0.
# A published release that is not reachable from SHA is a predecessor only when
# core-n1-preserved-releases.tsv beside this script pins its tag and direct tag OID: with no tag
# reachable, the last such pinned release is selected in select-previous-release.sh's explicit mode.
# Any other unreachable published release still refuses.
set -euf
export LC_ALL=C GIT_NO_REPLACE_OBJECTS=1
refuse() { printf 'core-n1-source: %s\n' "$*" >&2; exit 2; }
replay=false
case $# in
  0) ;;
  1) [ "$1" = --replay ] || refuse 'usage: core-n1-source.sh [--replay]'; replay=true ;;
  *) refuse 'usage: core-n1-source.sh [--replay]' ;;
esac
repo=${GITHUB_REPOSITORY-}
printf '%s\n' "$repo" | grep -Eqx '[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+' || refuse 'GITHUB_REPOSITORY must be OWNER/NAME'
candidate=${SHA-}
script_dir=$(cd "$(dirname "$0")" && pwd -P)
code=0
# accept TAG: a tag alone is not a release, so require the published release of that exact tag.
accept() {
  view=$(gh release view "$1" --repo "$repo" --json tagName,isDraft --jq '"\(.tagName) \(.isDraft)"') ||
    refuse "N-1 tag $1 has no readable published release in $repo"
  [ "$view" = "$1 false" ] || refuse "N-1 tag $1 is not a published release in $repo ($view)"
  printf 'core-n1-source: N-1 %s is a published release of %s\n' "$1" "$repo" >&2
  if [ "$replay" = true ]; then exec make core-n1-replay CORE_N1_TAG="$1"; fi
  printf '%s\n' "$1"
  exit 0
}
pins=$script_dir/core-n1-preserved-releases.tsv
tab=$(printf '\t')
# pinned TAG: print TAG's pinned direct tag OID, or nothing when the pin file does not name it.
pinned() {
  [ -f "$pins" ] || return 0
  while IFS=$tab read -r pin_tag pin_oid pin_rest || [ -n "$pin_tag" ]; do
    case $pin_tag in '' | '#'*) continue ;; esac
    if [ "$pin_tag" = "$1" ]; then printf '%s\n' "$pin_oid"; return 0; fi
  done <"$pins"
}
tag=$("$script_dir/select-previous-release.sh" "$candidate" "${PREVIOUS_RELEASE_TAG-}" "${PREVIOUS_RELEASE_OID-}") || code=$?
case $code in
  0) accept "$tag" ;;
  3) ;;
  *) refuse "previous release selection refused (exit $code)" ;;
esac
# The pin file is checked whole before any line is trusted: TAG<TAB>OID, nothing else.
if [ -f "$pins" ]; then
  while IFS=$tab read -r pin_tag pin_oid pin_rest || [ -n "$pin_tag" ]; do
    case $pin_tag in '' | '#'*) continue ;; esac
    [ -z "$pin_rest" ] && printf '%s\n' "$pin_oid" | grep -Eqx '[0-9a-f]{40}' ||
      refuse "$pins: the line for $pin_tag is malformed; want TAG<TAB>DIRECT_TAG_OID"
  done <"$pins"
fi
# No reachable tag. Every published release must then be the candidate itself, a descendant or a
# pinned preserved release; any other is a predecessor this run cannot verify, so it fails closed.
published=$(gh release list --repo "$repo" --exclude-drafts --limit 1000 --json tagName --jq '.[].tagName') ||
  refuse "cannot list published releases of $repo"
preserved=''
for release in $published; do
  peeled=$(git rev-parse -q --verify "refs/tags/$release^{commit}") ||
    refuse "published release $release of $repo has no local tag; supply previous_release_tag and previous_release_oid"
  [ "$peeled" = "$candidate" ] && continue
  status=0
  git merge-base --is-ancestor "$candidate" "$peeled" || status=$?
  case $status in
    0) continue ;;
    1)
      if [ -n "$(pinned "$release")" ]; then preserved="$preserved $release "; continue; fi
      refuse "published release $release of $repo is not a reachable predecessor of $candidate and $pins does not pin it; supply previous_release_tag and previous_release_oid"
      ;;
    *) refuse "ancestry check of $release failed (exit $status)" ;;
  esac
done
if [ -n "$preserved" ]; then
  # The last pinned line that is a published, unreachable release; its pinned OID must still be
  # the direct tag OID, which the explicit selection proves.
  chosen='' chosen_oid=''
  while IFS=$tab read -r pin_tag pin_oid pin_rest || [ -n "$pin_tag" ]; do
    case $pin_tag in '' | '#'*) continue ;; esac
    case $preserved in *" $pin_tag "*) chosen=$pin_tag chosen_oid=$pin_oid ;; esac
  done <"$pins"
  code=0
  tag=$("$script_dir/select-previous-release.sh" "$candidate" "$chosen" "$chosen_oid") || code=$?
  [ "$code" -eq 0 ] || refuse "preserved release $chosen pinned in $pins: selection refused (exit $code); run script/select-previous-release.sh $candidate $chosen $chosen_oid to see why"
  printf 'core-n1-source: N-1 %s is a preserved release pinned in %s\n' "$tag" "$pins" >&2
  accept "$tag"
fi
reason="FIRST_RELEASE: no published release of $repo precedes $candidate; the N-1 checks are not applicable"
printf 'core-n1-source: %s\n' "$reason" >&2
if [ -n "${GITHUB_STEP_SUMMARY-}" ]; then printf -- '- N-1 %s\n' "$reason" >>"$GITHUB_STEP_SUMMARY"; fi
if [ "$replay" = true ]; then
  printf '::notice title=core-n1-replay::%s\n' "$reason"
  printf 'core-n1-replay: NOT_APPLICABLE %s\n' "$reason"
  exit 0
fi
exit 3
