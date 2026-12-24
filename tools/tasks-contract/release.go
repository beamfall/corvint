// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Beamfall/corvint/internal/gokernel"
)

// The refusal codes of the release check (docs/specs/tasks-integration-v1.md, Failure modes).
const (
	reasonRecordMissing      = "tasks-record-missing"
	reasonRecordInvalid      = "tasks-record-invalid"
	reasonRecordFixture      = "tasks-record-fixture"
	reasonRecordPartial      = "tasks-record-partial"
	reasonRecordStale        = "tasks-record-stale"
	reasonCheckFailed        = "tasks-check-failed"
	reasonConcurrency        = "concurrency-below-minimum"
	reasonSchemaMismatch     = "tasks-schema-mismatch"
	reasonTagMissing         = "tasks-tag-missing"
	reasonRepository         = "tasks-repository-unreadable"
	reasonOrigin             = "tasks-repository-unofficial"
	reasonPinCommit          = "tasks-pin-unverified"
	reasonCheckout           = "release-checkout-mismatch"
	reasonVersionPair        = "version-pair-mismatch"
	reasonManifestInvalid    = "release-manifest-invalid"
	reasonCommandListMissing = "supported-command-list-missing"
	reasonCommandUnlisted    = "tasks-command-unlisted"
	reasonCommandUnread      = "tasks-command-unreadable"
)

const (
	manifestSchema = "corvint.release-manifest/1"
	// compatibleTasks is the version line Corvint 1.0.z is paired with (TIN-V1-003).
	compatibleTasks = "1.0.x"
	// maxInput bounds the record and the manifest; both are small.
	maxInput = 16 << 20
)

// refusal is one reason the RC must not be signed.
type refusal struct{ code, detail string }

func (r refusal) String() string { return r.code + ": " + r.detail }

// releaseInputs are the files and repositories the release check reads. It writes nothing, opens no
// network connection and signs nothing.
type releaseInputs struct {
	contract  fs.FS
	corvint   string
	exempt    exemptions
	manifest  string
	record    string
	tasksRepo string
}

// checkRelease returns every reason to refuse the Corvint RC; none means it may be signed
// (TIN-V1-001 to 003).
func checkRelease(ctx context.Context, in releaseInputs) ([]refusal, error) {
	c, err := loadContract(in.contract)
	if err != nil {
		return []refusal{{reasonSchemaMismatch, "the vendored contract does not verify: " + err.Error()}}, nil
	}
	refusals, err := callerRefusals(ctx, c, in.corvint, in.exempt)
	if err != nil {
		return nil, err
	}
	stable, source, more := checkManifest(in.manifest)
	refusals = append(refusals, more...)
	if source != "" {
		refusals = append(refusals, checkCheckout(ctx, in.corvint, source)...)
	}
	refusals = append(refusals, checkOrigin(ctx, in.tasksRepo)...)
	tag, more := pairedTag(ctx, in.tasksRepo, stable)
	refusals = append(refusals, more...)
	if tag.name != "" {
		refusals = append(refusals, checkPinAt(ctx, in.tasksRepo, tag.commit, tag.name, c.pin)...)
		unverified, more := checkPinCommit(ctx, in.tasksRepo, c.pin)
		refusals = append(refusals, more...)
		if unverified == "" {
			if _, err := git(ctx, in.tasksRepo, "merge-base", "--is-ancestor", c.pin.Commit, tag.commit); err != nil {
				unverified = fmt.Sprintf("the pinned commit %s is not part of %s", c.pin.Commit, tag.name)
			}
		}
		if unverified != "" {
			refusals = append(refusals, refusal{reasonPinCommit, unverified})
		}
	}
	r, bad := readRecord(in.record)
	if bad != nil {
		return append(refusals, *bad), nil
	}
	return append(refusals, checkRecord(r, c, tag)...), nil
}

func callerRefusals(ctx context.Context, c contract, root string, exempt exemptions) ([]refusal, error) {
	if len(c.commands) == 0 {
		return []refusal{{reasonCommandListMissing, "no " + commandsFile + " is vendored, so the caller check did not run"}}, nil
	}
	list, err := trackedFiles(ctx, root)
	if err != nil {
		return nil, err
	}
	uses, err := callerUses(os.DirFS(root), list)
	if err != nil {
		return nil, err
	}
	var refusals []refusal
	for _, failure := range checkCallers(c.commands, exempt, uses) {
		code, detail, _ := strings.Cut(failure, ": ")
		refusals = append(refusals, refusal{code, detail})
	}
	return refusals, nil
}

func readInput(name string) ([]byte, error) {
	info, err := os.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxInput {
		return nil, fmt.Errorf("%s is not a regular file of at most %d bytes", name, maxInput)
	}
	return os.ReadFile(name) //nolint:gosec // G304: the caller's own input path, a bounded regular file
}

// checkManifest checks the version pair the release manifest names. stable reports a Corvint version
// without a prerelease part, and source is the commit corvint was built from.
func checkManifest(name string) (stable bool, source string, refusals []refusal) {
	raw, err := readInput(name)
	if err != nil {
		return false, "", []refusal{{reasonManifestInvalid, err.Error()}}
	}
	// tools/release-binary owns and verifies the manifest; only the pair and its commit are read here.
	var m struct {
		Schema   string `json:"schema"`
		Binaries map[string]struct {
			Version      string `json:"version"`
			SourceCommit string `json:"sourceCommit"`
		} `json:"binaries"`
		CompatibleTasks string `json:"compatibleTasks"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return false, "", []refusal{{reasonManifestInvalid, err.Error()}}
	}
	text, source := m.Binaries["corvint"].Version, m.Binaries["corvint"].SourceCommit
	if m.Schema != manifestSchema || text == "" || !fullCommit.MatchString(source) {
		return false, "", []refusal{{reasonManifestInvalid, fmt.Sprintf("want schema %s with a corvint version and source commit", manifestSchema)}}
	}
	v, ok := parseVersion(text)
	if !ok || v.minor != 0 || m.CompatibleTasks != compatibleTasks {
		refusals = append(refusals, refusal{reasonVersionPair, fmt.Sprintf("the manifest pairs corvint %s with corvint-tasks %q; only corvint 1.0.z with corvint-tasks %s is paired", text, m.CompatibleTasks, compatibleTasks)})
	}
	return ok && v.pre == "", source, refusals
}

// checkCheckout refuses a checkout other than the commit the candidate was built from: the callers are
// read from it. The pins are those this program was built with, so build it from the same checkout, as
// "make tasks-release-check" does.
func checkCheckout(ctx context.Context, root, source string) []refusal {
	head, err := git(ctx, root, "rev-parse", "HEAD")
	if err != nil {
		return []refusal{{reasonCheckout, err.Error()}}
	}
	if got := strings.TrimSpace(string(head)); got != source {
		return []refusal{{reasonCheckout, fmt.Sprintf("the candidate was built from %s, but this checkout is at %s; check out the candidate's commit", source, got)}}
	}
	changed, err := git(ctx, root, "status", "--porcelain", "--untracked-files=no")
	if err != nil {
		return []refusal{{reasonCheckout, err.Error()}}
	}
	if len(changed) > 0 {
		return []refusal{{reasonCheckout, "this checkout has changed tracked files"}}
	}
	return nil
}

// version is a 1.MINOR.PATCH version with an optional -rc.N part.
type version struct {
	minor, patch int
	pre          string
	rc           int
}

var versionText = regexp.MustCompile(`^1\.(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})(-rc\.(0|[1-9][0-9]{0,5}))?$`)

func parseVersion(text string) (version, bool) {
	m := versionText.FindStringSubmatch(text)
	if m == nil {
		return version{}, false
	}
	v := version{pre: m[3]}
	v.minor, _ = strconv.Atoi(m[1])
	v.patch, _ = strconv.Atoi(m[2])
	v.rc, _ = strconv.Atoi(m[4])
	return v, true
}

// newer orders 1.0 versions: a release is newer than its candidates.
func (v version) newer(than version) bool {
	if v.patch != than.patch {
		return v.patch > than.patch
	}
	if (v.pre == "") != (than.pre == "") {
		return v.pre == ""
	}
	return v.rc > than.rc
}

type tasksTag struct{ name, version, commit string }

func git(ctx context.Context, repo string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"--no-optional-locks", "-C", repo}, args...)...) //nolint:gosec // G204: a fixed tool and arguments this program builds, no shell
	cmd.Env = gokernel.SanitizedGitEnvironment()
	out, err := cmd.Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return nil, fmt.Errorf("git %s: %s", args[0], strings.TrimSpace(string(exit.Stderr)))
	}
	return out, err
}

// pairedTag is the newest v1.0.z[-rc.N] tag of the local corvint-tasks repository. A stable Corvint
// is paired with a stable tag only.
func pairedTag(ctx context.Context, repo string, stable bool) (tasksTag, []refusal) {
	out, err := git(ctx, repo, "tag", "--list", "v1.0.*")
	if err != nil {
		return tasksTag{}, []refusal{{reasonRepository, err.Error()}}
	}
	var best version
	var tag tasksTag
	for name := range strings.FieldsSeq(string(out)) {
		v, ok := parseVersion(strings.TrimPrefix(name, "v"))
		if !ok || stable && v.pre != "" || tag.name != "" && !v.newer(best) {
			continue
		}
		best, tag = v, tasksTag{name: name, version: strings.TrimPrefix(name, "v")}
	}
	if tag.name == "" {
		return tag, []refusal{{reasonTagMissing, "the corvint-tasks repository has no matching v" + compatibleTasks + " tag; tag corvint-tasks before the Corvint RC"}}
	}
	commit, err := git(ctx, repo, "rev-parse", "--verify", "refs/tags/"+tag.name+"^{commit}")
	if err != nil {
		return tasksTag{}, []refusal{{reasonRepository, err.Error()}}
	}
	tag.commit = strings.TrimSpace(string(commit))
	return tag, nil
}

// officialOrigin matches the ways to write the address of tasksRepository on GitHub.
var officialOrigin = regexp.MustCompile(`(?i)^(?:https://|ssh://)?(?:[^@/\s]+@)?github\.com[:/]` + tasksRepository + `(?:\.git)?/?$`)

// checkOrigin refuses a corvint-tasks repository whose origin is not the official one. The setting is
// local, so this catches a wrong checkout and no forged one.
func checkOrigin(ctx context.Context, repo string) []refusal {
	out, err := git(ctx, repo, "config", "--local", "--get", "remote.origin.url")
	if err != nil {
		return []refusal{{reasonOrigin, "the corvint-tasks repository names no origin; want " + tasksRepository}}
	}
	if !officialOrigin.MatchString(strings.TrimSpace(string(out))) {
		return []refusal{{reasonOrigin, "the corvint-tasks repository's origin is not " + tasksRepository + " on github.com"}}
	}
	return nil
}

// checkPinCommit compares each pinned file with the commit the pin names (TIN-V1-004). unverified says
// why the comparison could not run.
func checkPinCommit(ctx context.Context, repo string, pin pinDocument) (unverified string, refusals []refusal) {
	if _, err := git(ctx, repo, "cat-file", "-e", pin.Commit+"^{commit}"); err != nil {
		return fmt.Sprintf("the corvint-tasks repository does not hold the pinned commit %s", pin.Commit), nil
	}
	return "", checkPinAt(ctx, repo, pin.Commit, "at the pinned commit "+pin.Commit, pin)
}

// checkPinAt compares each pinned file with the same file at one commit.
func checkPinAt(ctx context.Context, repo, commit, where string, pin pinDocument) []refusal {
	var refusals []refusal
	for _, f := range pin.Files {
		raw, err := git(ctx, repo, "show", commit+":"+f.Source)
		if err != nil {
			refusals = append(refusals, refusal{reasonSchemaMismatch, fmt.Sprintf("%s is not in corvint-tasks %s: %v", f.Source, where, err)})
		} else if got := digest(raw); got != f.SHA256 {
			refusals = append(refusals, refusal{reasonSchemaMismatch, fmt.Sprintf("%s is %s in corvint-tasks %s, but this repository pins %s", f.File, got, where, f.SHA256)})
		}
	}
	return refusals
}
