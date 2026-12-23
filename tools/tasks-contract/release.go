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
	reasonVersionPair        = "version-pair-mismatch"
	reasonManifestInvalid    = "release-manifest-invalid"
	reasonCommandListMissing = "supported-command-list-missing"
	reasonCommandUnlisted    = "tasks-command-unlisted"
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
	corvint   fs.FS
	exempt    map[string][]string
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
	refusals, err := callerRefusals(c, in.corvint, in.exempt)
	if err != nil {
		return nil, err
	}
	stable, more := checkManifest(in.manifest)
	refusals = append(refusals, more...)
	tag, more := pairedTag(ctx, in.tasksRepo, stable)
	refusals = append(refusals, more...)
	if tag.name != "" {
		refusals = append(refusals, checkPinAtTag(ctx, in.tasksRepo, tag, c.pin)...)
	}
	r, bad := readRecord(in.record)
	if bad != nil {
		return append(refusals, *bad), nil
	}
	return append(refusals, checkRecord(r, c, tag)...), nil
}

func callerRefusals(c contract, corvint fs.FS, exempt map[string][]string) ([]refusal, error) {
	if len(c.commands) == 0 {
		return []refusal{{reasonCommandListMissing, "no " + commandsFile + " is vendored, so the caller check did not run"}}, nil
	}
	uses, err := callerUses(corvint)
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
	return os.ReadFile(name)
}

// checkManifest checks the version pair the release manifest names. stable reports a Corvint version
// without a prerelease part.
func checkManifest(name string) (stable bool, refusals []refusal) {
	raw, err := readInput(name)
	if err != nil {
		return false, []refusal{{reasonManifestInvalid, err.Error()}}
	}
	// tools/release-binary owns and verifies the manifest; only the version pair is read here.
	var m struct {
		Schema   string `json:"schema"`
		Binaries map[string]struct {
			Version string `json:"version"`
		} `json:"binaries"`
		CompatibleTasks string `json:"compatibleTasks"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return false, []refusal{{reasonManifestInvalid, err.Error()}}
	}
	text := m.Binaries["corvint"].Version
	if m.Schema != manifestSchema || text == "" {
		return false, []refusal{{reasonManifestInvalid, fmt.Sprintf("want schema %s with a corvint version", manifestSchema)}}
	}
	v, ok := parseVersion(text)
	if !ok || v.minor != 0 || m.CompatibleTasks != compatibleTasks {
		refusals = append(refusals, refusal{reasonVersionPair, fmt.Sprintf("the manifest pairs corvint %s with corvint-tasks %q; only corvint 1.0.z with corvint-tasks %s is paired", text, m.CompatibleTasks, compatibleTasks)})
	}
	return ok && v.pre == "", refusals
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
	cmd := exec.CommandContext(ctx, "git", append([]string{"--no-optional-locks", "-C", repo}, args...)...)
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

// checkPinAtTag compares each pinned file with the same file at the paired tag (TIN-V1-004).
func checkPinAtTag(ctx context.Context, repo string, tag tasksTag, pin pinDocument) []refusal {
	var refusals []refusal
	for _, f := range pin.Files {
		raw, err := git(ctx, repo, "show", tag.commit+":"+f.Source)
		if err != nil {
			refusals = append(refusals, refusal{reasonSchemaMismatch, fmt.Sprintf("%s is not in corvint-tasks %s: %v", f.Source, tag.name, err)})
		} else if got := digest(raw); got != f.SHA256 {
			refusals = append(refusals, refusal{reasonSchemaMismatch, fmt.Sprintf("%s is %s in corvint-tasks %s, but this repository pins %s", f.File, got, tag.name, f.SHA256)})
		}
	}
	return refusals
}
