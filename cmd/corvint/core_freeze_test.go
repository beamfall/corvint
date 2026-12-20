package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Beamfall/corvint/internal/cem/gitauth"
	"github.com/Beamfall/corvint/internal/execfile"
	"github.com/Beamfall/corvint/internal/gitrun"
)

// frozenCoreVerbs is the CCF-V1-001 Core boundary from decision 0332, in the order root help lists it.
var frozenCoreVerbs = []string{"init", "adopt", "index", "context", "impact", "affected", "cem"}

// hookPlumbingVerbs are the CCF-V1-003 adapter plumbing verbs runContext dispatches before the
// topLevelCommands check. None remain: native-hook, authority-event and qualified-event retired
// with decision 0594.
var hookPlumbingVerbs = []string{}

// absentMember marks a wanted member that the frozen document must not carry.
type absentMember struct{}

// coreFreezeParent returns the full id of HEAD's first parent, the committed range base the
// --base modes need.
func coreFreezeParent(t *testing.T, root string) string {
	t.Helper()
	return strings.TrimSpace(affectedGit(t, root, "rev-parse", "HEAD~1"))
}

// coreFreezeCommit commits files on top of a fixture, so a frozen mode reaches a CCF-V1-007 (d)
// register row its base fixture never writes (proposed, V1-0350).
func coreFreezeCommit(t *testing.T, root string, files map[string]string) string {
	t.Helper()
	for relative, content := range files {
		if err := os.MkdirAll(filepath.Join(root, filepath.Dir(relative)), 0o755); err != nil {
			t.Fatal(err)
		}
		writeFixtureFile(t, root, relative, content)
	}
	affectedGit(t, root, "add", ".")
	affectedGit(t, root, "commit", "-qm", "add frozen enumeration fixture")
	return root
}

// coreFreezeNonUTF8 commits a Latin-1 path, so impact reaches the `unsafe-or-non-utf8-path`
// exclusion reason (V1-0350). The path goes through the index because APFS refuses to create it.
func coreFreezeNonUTF8(t *testing.T, root string) string {
	t.Helper()
	blob := strings.TrimSpace(affectedGit(t, root, "hash-object", "-w", "pkg/main.go"))
	command := fixtureGitCommand("-C", root, "update-index", "--index-info")
	command.Stdin = strings.NewReader("100644 blob " + blob + "\tlatin/caf\xe9.go\n")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("update-index: %v\n%s", err, output)
	}
	affectedGit(t, root, "commit", "-qm", "add a non-UTF-8 path")
	affectedGit(t, root, "update-index", "--skip-worktree", "latin/caf\xe9.go")
	return root
}

// jsonMember reads one dotted member path from a decoded JSON object.
func jsonMember(document map[string]any, path string) (any, bool) {
	var value any = document
	for _, name := range strings.Split(path, ".") {
		object, ok := value.(map[string]any)
		if !ok {
			return nil, false
		}
		if value, ok = object[name]; !ok {
			return nil, false
		}
	}
	return value, true
}

// coreCEMArguments builds a committed cem/1.0 map with one cited hunk and returns the read
// arguments of one cem mode against it. Decision 0525 §6 supersedes decision 0357: the frozen cem
// status and verify goldens describe the cem/1.0 stable read, which needs the artifact root
// (CEM-V1-219).
func coreCEMArguments(t *testing.T, mode string) []string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cemGit(t, root, "init", "-q", "-b", "main")
	cemWrite(t, root, "docs/rule.txt", "widget renderer authority\n")
	cemWrite(t, root, "docs/intent.md", "# Intent\n\n## Requirements\n\n- `LRF-CLI-001`: Widget renderer changes remain relevant.\n\n## Next\n")
	cemWrite(t, root, "src/app.txt", "alpha\n")
	cemWrite(t, root, "tests/widget_test.go", "package tests\n\nimport \"testing\"\n\nfunc TestWidget(t *testing.T) {\n\t_ = []struct{ name string }{{name: \"LRF-CLI-001 widget renderer\"}}\n}\n")
	cemGit(t, root, "add", ".")
	cemGit(t, root, "commit", "-qm", "base")
	base := cemGit(t, root, "rev-parse", "HEAD")
	cemWrite(t, root, "src/app.txt", "alpha\nwidget renderer\n")
	cemGit(t, root, "add", ".")
	cemGit(t, root, "commit", "-qm", "target")
	target := cemGit(t, root, "rev-parse", "HEAD")
	repository, err := gitauth.Open(root, gitrun.NewDefaultBudget())
	if err != nil {
		t.Fatal(err)
	}
	patchBytes, err := repository.CanonicalDiff(context.Background(), base, target)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "change.patch"), patchBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	mapPath := ".corvint/change.cem.json"
	if code, _, stderr := runCLI(t, "--root", root, "cem", "prepare", "--base", base, "--target", target); code != 0 {
		t.Fatalf("prepare: %s", stderr)
	}
	if code, _, stderr := runCLI(t, "--root", root, "cem", "cite", "--map", mapPath, "--hunk", "1", "--evidence-path", "docs/rule.txt", "--lines", "1:1", "--relation", "specification"); code != 0 {
		t.Fatalf("cite: %s", stderr)
	}
	return []string{"--root", root, "cem", mode, "--artifacts", root, "--map", mapPath, "--expected-base", base, "--target", target}
}

// TestCoreVerbsEmitTheFrozenProfiles pins CCF-V1-002: every frozen Core mode exits with its
// frozen code and emits one JSON document carrying the exact envelope and profile identifiers the
// freeze lists. Unless a case says otherwise the envelope is ok=true, mutates=false and exit 0. A
// change to any value here is a breaking change under CCF-V1-006 and needs a new profile version,
// an N-1 reader and a decision.
func TestCoreVerbsEmitTheFrozenProfiles(t *testing.T) {
	t.Parallel()
	genesis := "genesis-inventory/0.1-experimental"
	genesisSummary := "genesis-inventory-summary/0.1-experimental"
	excluded := map[string]string{
		"vendor/lib/lib.go":                 "package lib\n\nfunc StableValue() string { return \"vendored\" }\n",
		"pkg/value_string.go":               "// Code generated by stringer. DO NOT EDIT.\n\npackage main\n",
		"internal/store/migrate/migrate.go": "package migrate\n",
		"gen/values.go":                     "package gen\n",
		"pkg/huge.go":                       "package main\n\n//" + strings.Repeat("x", 1_000_000) + "\n",
		"pkg/model.go":                      "version https://git-lfs.github.com/spec/v1\noid sha256:" + strings.Repeat("0", 64) + "\nsize 4096\n",
	}
	cases := []struct {
		name   string
		invoke func(*testing.T) []string
		exit   int
		want   map[string]any
	}{
		{"init summary", func(t *testing.T) []string {
			return activationArguments(newActivationFixture(t, "sha1"), "init", false)
		}, 0,
			map[string]any{"tool": "init", "inventory.profile": genesis, "inventory.summaryProfile": genesisSummary}},
		{"init full receipt", func(t *testing.T) []string { return activationArguments(newActivationFixture(t, "sha1"), "init", true) }, 0,
			map[string]any{"tool": "init", "inventory.profile": genesis}},
		{"adopt summary", func(t *testing.T) []string {
			return activationArguments(newActivationFixture(t, "sha1"), "adopt", false)
		}, 0,
			map[string]any{"tool": "adopt", "inventory.profile": genesis, "inventory.summaryProfile": genesisSummary}},
		{"index write", func(t *testing.T) []string { return []string{"--root", impactCLIRepository(t), "index"} }, 0,
			map[string]any{"command": "index", "profile": "corvint-index-snapshot/1", "mutates": true}},
		{"index if stale when fresh", func(t *testing.T) []string {
			root := impactCLIRepository(t)
			if code, _, stderr := runCLI(t, "--root", root, "index"); code != 0 {
				t.Fatalf("index: exit %d, stderr=%s", code, stderr)
			}
			return []string{"--root", root, "index", "--if-stale"}
		}, 0, map[string]any{"state": "fresh", "ok": absentMember{}, "profile": absentMember{}, "command": absentMember{}}},
		{"context path", func(t *testing.T) []string {
			return []string{"--root", impactCLIRepository(t), "context", "--path", "pkg/main.go"}
		}, 0,
			map[string]any{"profile": "corvint-path-brief/1", "ok": absentMember{}, "mutates": absentMember{}}},
		{"impact path", func(t *testing.T) []string {
			return []string{"--root", impactCLIRepository(t), "impact", "pkg/main.go"}
		}, 0,
			map[string]any{"tool": "impact", "context.schema_version": float64(1), "context.mode": "impact"}},
		{"impact path excluded sources", func(t *testing.T) []string {
			return []string{"--root", coreFreezeCommit(t, impactCLIRepository(t), excluded), "impact", "pkg/main.go"}
		}, 0,
			map[string]any{"tool": "impact", "context.schema_version": float64(1), "context.mode": "impact"}},
		{"impact path non-utf8 source", func(t *testing.T) []string {
			return []string{"--root", coreFreezeNonUTF8(t, impactCLIRepository(t)), "impact", "pkg/main.go"}
		}, 0,
			map[string]any{"tool": "impact", "context.schema_version": float64(1), "context.mode": "impact"}},
		{"impact committed range", func(t *testing.T) []string {
			root := impactCLIRepository(t)
			return []string{"--root", root, "impact", "--base", coreFreezeParent(t, root)}
		}, 0, map[string]any{"tool": "impact", "context.profile": "corvint-range-impact/0"}},
		{"affected worktree", func(t *testing.T) []string { return []string{"--root", impactCLIRepository(t), "affected"} }, 0,
			map[string]any{"tool": "affected", "profile": "affected-plan/1"}},
		{"affected committed range", func(t *testing.T) []string {
			root := impactCLIRepository(t)
			return []string{"--root", root, "affected", "--base", coreFreezeParent(t, root)}
		}, 0, map[string]any{"tool": "affected", "profile": "affected-plan/1"}},
		{"affected full worktree", func(t *testing.T) []string { return []string{"--root", impactCLIRepository(t), "affected", "--full"} }, 0,
			map[string]any{"tool": "affected", "profile": "affected-plan/0"}},
		{"affected full committed range", func(t *testing.T) []string {
			root := impactCLIRepository(t)
			return []string{"--root", root, "affected", "--full", "--base", coreFreezeParent(t, root)}
		}, 0, map[string]any{"tool": "affected", "profile": "affected-plan/0"}},
		{"cem status", func(t *testing.T) []string { return coreCEMArguments(t, "status") }, 0,
			map[string]any{"tool": "cem-status", "stableVerification.spec": "cem/1.0"}},
		{"cem verify", func(t *testing.T) []string { return coreCEMArguments(t, "verify") }, 0,
			map[string]any{"tool": "cem-verify", "stableVerification.spec": "cem/1.0"}},
	}
	register := observeCoreEnumerations(t, len(cases))
	previous := os.Getenv("CORVINT_CORE_N1_BINARY")
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			document := runCoreMode(t, test.invoke, test.exit)
			register.observe(t, document)
			register.modeRan()
			golden := filepath.Join("testdata", "core-freeze", strings.ReplaceAll(test.name, " ", "-")+".json")
			if os.Getenv("CORVINT_UPDATE_GOLDEN") == "1" {
				time.Sleep(1100 * time.Millisecond) // a later second gives the second fixture new commit ids
				merged := mergeCoreRuns(t, "$", document, runCoreMode(t, test.invoke, test.exit))
				if prior, err := os.ReadFile(golden); err == nil {
					var old any
					if json.Unmarshal(prior, &old) == nil {
						merged = keepCoreVaries(old, merged)
					}
				}
				writeCoreGolden(t, golden, merged)
			}
			compareCoreGolden(t, "$", readCoreGolden(t, golden), document)
			want := map[string]any{"ok": true, "mutates": false}
			for path, value := range test.want {
				want[path] = value
			}
			checkCoreWant(t, document, want)
			if previous != "" {
				// Keep N-1 exceptions independent of the enclosing test's name.
				caseKey := "TestCoreVerbsEmitTheFrozenProfiles/" + strings.ReplaceAll(test.name, " ", "_")
				t.Run("N-1", func(t *testing.T) {
					replayCoreModeN1(t, caseKey, previous, test.invoke, test.exit, document, want, register)
				})
			}
		})
	}
}

// checkCoreWant checks the CCF-V1-002 identifiers one frozen mode must carry or must omit.
func checkCoreWant(t *testing.T, document map[string]any, want map[string]any) {
	t.Helper()
	for path, value := range want {
		got, present := jsonMember(document, path)
		if _, absent := value.(absentMember); absent == present || !absent && got != value {
			t.Errorf("%s = %#v (present %v), want %#v", path, got, present, value)
		}
	}
}

// coreN1Skips names the modes the N-1 replay cannot run, and why.
var coreN1Skips = map[string]string{
	"TestCoreVerbsEmitTheFrozenProfiles/index_if_stale_when_fresh":   "its setup writes the snapshot with this build, and an engine mismatch is a miss by design (CCF-V1-007 (a))",
	"TestCoreVerbsEmitTheFrozenProfiles/context_path":                "0.8.1 has no path brief; TBC-V1-009 added context --path after it, and decision 0597 removed the task packet it froze",
	"TestCoreVerbsEmitTheFrozenProfiles/impact_path_non-utf8_source": "0.8.1 refused a repository with a non-UTF-8 path; IDX-SNAP-V0-024 added the exclusion after it",
	"TestCoreVerbsEmitTheFrozenProfiles/cem_status":                  coreN1CEMOnlySkip,
	"TestCoreVerbsEmitTheFrozenProfiles/cem_verify":                  coreN1CEMOnlySkip,
}

// coreN1CEMOnlySkip is why the N-1 replay skips the cem read modes (V1-0285): their fixture is a
// cem/1.0 map, which 0.8.1 cannot read (cem status/verify refuse --artifacts), and decision 0525 §6
// superseded the cem/0.2 freeze and its N-1 reader.
const coreN1CEMOnlySkip = "decision 0525 §6 superseded the cem/0.2 freeze and its N-1 reader; the cem/1.0 fixture map is unreadable to 0.8.1"

// coreN1WithoutFull names the modes whose N-1 equivalent, when N-1 predates `affected --full`
// (0.8.1), is the same command line without `--full`: such an N-1 emitted the affected-plan/0 wire
// by default (AFP-V0-035).
var coreN1WithoutFull = map[string]bool{
	"TestCoreVerbsEmitTheFrozenProfiles/affected_full_worktree":        true,
	"TestCoreVerbsEmitTheFrozenProfiles/affected_full_committed_range": true,
}

// coreN1PlanZeroSkips names the affected-plan/1 default modes an N-1 that predates `affected --full`
// cannot replay; its affected-plan/0 default replays against the affected full modes instead.
var coreN1PlanZeroSkips = map[string]string{
	"TestCoreVerbsEmitTheFrozenProfiles/affected_worktree":        "the affected-plan/1 default is newer than this N-1 (AFP-V0-035); the N-1 affected-plan/0 default replays against the affected full worktree mode",
	"TestCoreVerbsEmitTheFrozenProfiles/affected_committed_range": "the affected-plan/1 default is newer than this N-1 (AFP-V0-035); the N-1 affected-plan/0 default replays against the affected full committed range mode",
}

// coreN1HasAffectedFull reports whether the N-1 binary's `affected` usage offers `--full`. From
// 1.0.0-rc.3, the first release of this repository, the default is affected-plan/1 and `--full`
// keeps affected-plan/0, so every affected mode replays unchanged (CCF-V1-007, V1-3177).
func coreN1HasAffectedFull(binary string) bool {
	output, _ := exec.Command(binary, "affected", "--help").CombinedOutput()
	return bytes.Contains(output, []byte("affected [--full"))
}

// replayCoreModeN1 is the opt-in CCF-V1-007 N-1 replay (accepted 2026-09-26, decision 0422; from
// decision 0398): the N-1 release binary runs the same mode over a fresh fixture. It must exit alike
// and keep the identifiers; every member it emits must still be emitted here with the same JSON type;
// and every value it writes at a registered path must be in this register, so no registered value
// was removed or renamed.
func replayCoreModeN1(t *testing.T, caseKey, binary string, invoke func(*testing.T) []string, exit int, current, want map[string]any, register *coreEnumerationObserver) {
	if reason, skipped := coreN1Skips[caseKey]; skipped {
		t.Skip(reason)
	}
	planZero := false
	if _, affected := coreN1PlanZeroSkips[caseKey]; affected || coreN1WithoutFull[caseKey] {
		planZero = !coreN1HasAffectedFull(binary)
	}
	if reason, skipped := coreN1PlanZeroSkips[caseKey]; skipped && planZero {
		t.Skip(reason)
	}
	var stdout, stderr bytes.Buffer
	arguments := invoke(t)
	if planZero && coreN1WithoutFull[caseKey] {
		arguments = slices.DeleteFunc(arguments, func(argument string) bool { return argument == "--full" })
	}
	command := exec.Command(binary, arguments...)
	command.Stdout, command.Stderr = &stdout, &stderr
	var exited *exec.ExitError
	if err := command.Run(); err != nil && !errors.As(err, &exited) {
		t.Fatalf("N-1 binary %s did not run: %v", binary, err)
	}
	if code := command.ProcessState.ExitCode(); code != exit {
		t.Fatalf("N-1 exit %d, want %d, stderr=%s", code, exit, stderr.String())
	}
	var document map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &document); err != nil {
		t.Fatalf("N-1 stdout is not one JSON document: %v\n%s", err, stdout.String())
	}
	checkCoreWant(t, document, want)
	register.observe(t, document)
	kinds := map[string]string{}
	coreMemberKinds("$", current, kinds)
	previous := map[string]string{}
	coreMemberKinds("$", document, previous)
	for _, path := range slices.Sorted(maps.Keys(previous)) {
		if kind, kept := kinds[path]; !kept || kind != previous[path] {
			t.Errorf("N-1 member %s (%s) is %q here: removed or retyped", path, previous[path], kind)
		}
	}
}

// coreMemberKinds records the JSON type of every member path of a document, spreading arrays as [].
func coreMemberKinds(path string, value any, kinds map[string]string) {
	kinds[path] = jsonKind(value)
	switch value := value.(type) {
	case map[string]any:
		for name, member := range value {
			coreMemberKinds(path+"."+name, member, kinds)
		}
	case []any:
		for _, element := range value {
			coreMemberKinds(path+"[]", element, kinds)
		}
	}
}

// TestCoreRefusalsKeepTheFrozenEnvelope pins CCF-V1-004 with one refusal per Core verb: a Core
// refusal exits 2 with empty stdout and one stderr JSON envelope whose ok is false and whose code
// keeps its frozen family, including the codeless repository envelope.
func TestCoreRefusalsKeepTheFrozenEnvelope(t *testing.T) {
	t.Parallel()
	cases := []struct {
		verb, name string
		arguments  func(string) []string
		code       string
		// profile, when set, is the frontier-error/0 document: exactly code and profile.
		profile string
	}{
		{"init", "init with an unrecognized argument", func(root string) []string { return []string{"--root", root, "init", "--bogus"} }, "invalid-arguments", ""},
		{"adopt", "adopt with an unrecognized argument", func(root string) []string { return []string{"--root", root, "adopt", "--bogus"} }, "invalid-arguments", ""},
		{"index", "index with an unrecognized argument", func(root string) []string { return []string{"--root", root, "index", "--bogus"} }, "invalid-arguments", ""},
		{"context", "context without a path", func(root string) []string { return []string{"--root", root, "context"} }, "invalid-arguments", ""},
		{"impact", "impact of an untracked path", func(root string) []string { return []string{"--root", root, "impact", "pkg/absent.go"} }, "", ""},
		{"affected", "affected with an abbreviated base", func(root string) []string { return []string{"--root", root, "affected", "--base", "abc1234"} }, "invalid-arguments", ""},
		{"cem", "cem status without a map", func(root string) []string { return []string{"--root", root, "cem", "status"} }, "invalid-arguments", ""},
	}
	covered := []string{}
	previous := os.Getenv("CORVINT_CORE_N1_BINARY")
	for _, test := range cases {
		covered = append(covered, test.verb)
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			root := impactCLIRepository(t)
			code, stdout, stderr := runCLI(t, test.arguments(root)...)
			envelope := decodeCoreRefusal(t, code, stdout, stderr)
			checkCoreRefusal(t, envelope, test.code, test.profile)
			if previous != "" {
				t.Run("N-1", func(t *testing.T) {
					replayCoreRefusalN1(t, previous, test.arguments(impactCLIRepository(t)), envelope, test.profile)
				})
			}
		})
	}
	if !slices.Equal(covered, frozenCoreVerbs) {
		t.Errorf("refusal cases cover %v, want one per Core verb %v", covered, frozenCoreVerbs)
	}
}

// decodeCoreRefusal checks the CCF-V1-004 refusal frame, exit 2 with empty stdout and one stderr
// JSON line, and returns the decoded envelope.
func decodeCoreRefusal(t *testing.T, exit int, stdout, stderr string) map[string]any {
	t.Helper()
	if exit != 2 || stdout != "" {
		t.Fatalf("exit %d stdout %q, want 2 and empty", exit, stdout)
	}
	var envelope map[string]any
	if err := json.Unmarshal([]byte(stderr), &envelope); err != nil || strings.Count(strings.TrimSpace(stderr), "\n") != 0 {
		t.Fatalf("stderr is not one JSON line: %v\n%s", err, stderr)
	}
	return envelope
}

// checkCoreRefusal checks one envelope: exactly the frontier-error/0 document when profile is set,
// otherwise ok=false with error and the wanted code, where an empty code means the codeless envelope.
func checkCoreRefusal(t *testing.T, envelope map[string]any, code, profile string) {
	t.Helper()
	if profile != "" {
		if len(envelope) != 2 || envelope["code"] != code || envelope["profile"] != profile {
			t.Fatalf("envelope %v, want exactly code %q and profile %q", envelope, code, profile)
		}
		return
	}
	if envelope["ok"] != false || envelope["error"] == nil {
		t.Fatalf("envelope %v lacks ok=false and error", envelope)
	}
	got, present := envelope["code"]
	if code == "" && present || code != "" && got != code {
		t.Fatalf("code = %#v (present %v), want %q", got, present, code)
	}
}

// replayCoreRefusalN1 is the CCF-V1-010 N-1 refusal replay: the N-1 release binary runs the same
// refusal over a fresh fixture. It must keep the CCF-V1-004 exit class, empty stdout and one-line
// envelope; a code it emits must be the code emitted here (a codeless N-1 refusal may gain one, which
// CCF-V1-004 makes compatible); and every envelope member it emits must still be emitted here with
// the same JSON type.
func replayCoreRefusalN1(t *testing.T, binary string, arguments []string, current map[string]any, profile string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	command := exec.Command(binary, arguments...)
	command.Stdout, command.Stderr = &stdout, &stderr
	var exited *exec.ExitError
	if err := command.Run(); err != nil && !errors.As(err, &exited) {
		t.Fatalf("N-1 binary %s did not run: %v", binary, err)
	}
	previous := decodeCoreRefusal(t, command.ProcessState.ExitCode(), stdout.String(), stderr.String())
	code, _ := current["code"].(string)
	if _, coded := previous["code"]; !coded && profile == "" {
		code = "" // CCF-V1-004: adding code to a codeless refusal is compatible
	}
	checkCoreRefusal(t, previous, code, profile)
	kinds := map[string]string{}
	coreMemberKinds("$", current, kinds)
	before := map[string]string{}
	coreMemberKinds("$", previous, before)
	for _, path := range slices.Sorted(maps.Keys(before)) {
		if kind, kept := kinds[path]; !kept || kind != before[path] {
			t.Errorf("N-1 refusal member %s (%s) is %q here: removed or retyped", path, before[path], kind)
		}
	}
}

// coreRootRefusal runs one Core verb without --root from directory in a fresh process and
// decodes its one-line stderr refusal.
func coreRootRefusal(t *testing.T, directory string, arguments ...string) map[string]any {
	t.Helper()
	command := candidateCommand(arguments...)
	command.Dir = directory
	var stdout, stderr strings.Builder
	command.Stdout, command.Stderr = &stdout, &stderr
	err := command.Run()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 2 || stdout.Len() != 0 {
		t.Fatalf("%v: %v stdout %q stderr %s, want exit 2 and empty stdout", arguments, err, stdout.String(), stderr.String())
	}
	var envelope map[string]any
	if err := json.Unmarshal([]byte(stderr.String()), &envelope); err != nil {
		t.Fatalf("%v: stderr is not one JSON document: %v\n%s", arguments, err, stderr.String())
	}
	return envelope
}

// coreRootRefusingVerbs are the Core modes that read the repository at the working directory
// when --root is omitted.
var coreRootRefusingVerbs = [][]string{
	{"index"}, {"context", "--path", "pkg/main.go"}, {"impact", "pkg/main.go"},
	{"affected"},
}

// TestCoreVerbsRefuseAWorkingDirectoryOutsideTheRootAlike pins CCF-V1-004: with --root omitted,
// a subdirectory of a repository and a directory outside any repository are each refused with
// the same invalid-arguments diagnostic by every Core verb that reads the repository, and the
// subdirectory refusal names the top level instead of claiming no repository exists.
func TestCoreVerbsRefuseAWorkingDirectoryOutsideTheRootAlike(t *testing.T) {
	t.Parallel()
	root := impactCLIRepository(t)
	topLevel, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	for _, arguments := range coreRootRefusingVerbs {
		t.Run(arguments[0], func(t *testing.T) {
			t.Parallel()
			nested := coreRootRefusal(t, filepath.Join(root, "pkg"), arguments...)
			message, _ := nested["error"].(string)
			named, _ := strings.CutPrefix(message, "not the repository root; top level is ")
			if resolved, _ := filepath.EvalSymlinks(named); nested["code"] != "invalid-arguments" || resolved != topLevel {
				t.Errorf("subdirectory refusal %v, want invalid-arguments naming top level %s", nested, topLevel)
			}
			absent := coreRootRefusal(t, outside, arguments...)
			message, _ = absent["error"].(string)
			if absent["code"] != "invalid-arguments" || !strings.HasPrefix(message, "not a Git repository: ") {
				t.Errorf("outside refusal %v, want invalid-arguments not a Git repository", absent)
			}
			for _, envelope := range []map[string]any{nested, absent} {
				if fixes, _ := envelope["supported_fixes"].([]any); len(fixes) != 1 || fixes[0] != "cli.use-git-repository-root" {
					t.Errorf("supported_fixes = %v, want [cli.use-git-repository-root]", envelope["supported_fixes"])
				}
			}
		})
	}
}

// TestIndexedCoreVerbsCodeAnUnbornHead pins CCF-V1-004: a repository with no commit yet is
// refused with the coded repository-head-unborn diagnostic, not the codeless Git error text.
func TestIndexedCoreVerbsCodeAnUnbornHead(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	affectedGit(t, root, "init", "-q")
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	affectedGit(t, root, "add", "main.go")
	for _, arguments := range [][]string{{"index"}, {"instructions", "--subject", "main.go", "--host", "codex", "--host-version", "0.153.2", "--cwd", ".", "--profile", "default"}, {"impact", "main.go"}} {
		t.Run(arguments[0], func(t *testing.T) {
			t.Parallel()
			code, stdout, stderr := runCLI(t, append([]string{"--root", root}, arguments...)...)
			var envelope map[string]any
			if err := json.Unmarshal([]byte(stderr), &envelope); err != nil || code != 2 || stdout != "" {
				t.Fatalf("exit %d stdout %q stderr %s, want 2, empty stdout and one JSON line", code, stdout, stderr)
			}
			fixes, _ := envelope["supported_fixes"].([]any)
			if envelope["code"] != "repository-head-unborn" || len(fixes) != 1 || fixes[0] != "git.create-head-commit" {
				t.Fatalf("envelope %v, want repository-head-unborn with git.create-head-commit", envelope)
			}
		})
	}
}

// TestIndexedCoreVerbsCodeAPromisorObjectWithoutFetching pins the proposed CCF-V1-004 partial
// clone clause: a blob a --filter=blob:none clone left on its promisor remote is refused with the
// coded repository-object-unavailable diagnostic, and no Core read starts a fetch.
func TestIndexedCoreVerbsCodeAPromisorObjectWithoutFetching(t *testing.T) {
	t.Parallel()
	checkPromisorObjectRefusals(t)
}

// TestIndexedCoreVerbsRefuseAPromisorFetchGitStartsAnyway runs the same reads through a git that
// drops GIT_NO_LAZY_FETCH, as Git before 2.46 does for a diff's blob prefetch, so the empty
// GIT_ALLOW_PROTOCOL alone must keep the fetch from reaching the remote. It sets PATH, so it
// cannot run in parallel.
func TestIndexedCoreVerbsRefuseAPromisorFetchGitStartsAnyway(t *testing.T) {
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	shim := t.TempDir()
	script := "#!/bin/sh\nunset GIT_NO_LAZY_FETCH\nexec '" + strings.ReplaceAll(realGit, "'", `'\''`) + "' \"$@\"\n"
	if err := execfile.WriteFile(filepath.Join(shim, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", shim+string(os.PathListSeparator)+os.Getenv("PATH"))
	checkPromisorObjectRefusals(t)
}

// checkPromisorObjectRefusals runs every Core read over a partial clone missing the objects it
// needs and asserts each is refused without a fetch. The promisor source is removed and its
// upload-pack command touches a sentinel first, so a fetch would leave the sentinel even though it
// could not succeed; the clone allows the file transport, so only Corvint's environment can stop
// one. Two controls then show the sentinel records a fetch: one Git read with lazy fetch on and
// no transport allowed leaves it absent, and the same read with the transport allowed creates it.
func checkPromisorObjectRefusals(t *testing.T) {
	source := impactCLIRepository(t)
	base := strings.TrimSpace(affectedGit(t, source, "rev-parse", "HEAD"))
	if err := os.WriteFile(filepath.Join(source, "pkg", "main.go"), []byte("package main\n\nfunc StableValue() string { return \"changed\" }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	affectedGit(t, source, "commit", "-qam", "change StableValue")
	affectedGit(t, source, "config", "uploadpack.allowFilter", "true")
	// The sparse clone lacks every blob outside its root-only cone; the full clone lacks only the
	// replaced base blob.
	outsideCone := strings.Fields(affectedGit(t, source, "rev-parse", "HEAD:pkg/main.go", "HEAD:pkg/main_test.go", "HEAD:testing/features.yaml", "HEAD:testing/scenarios.yaml"))
	baseBlob := []string{strings.TrimSpace(affectedGit(t, source, "rev-parse", base+":pkg/main.go"))}
	sentinel := filepath.Join(t.TempDir(), "fetch-attempted")
	clone := func(flags ...string) string {
		root := filepath.Join(t.TempDir(), "clone")
		affectedGit(t, t.TempDir(), append(append([]string{"clone", "-q", "-c", "protocol.file.allow=always", "--filter=blob:none"}, flags...), "file://"+source, root)...)
		affectedGit(t, root, "config", "remote.origin.uploadpack", "touch '"+strings.ReplaceAll(sentinel, "'", `'\''`)+"' && git-upload-pack")
		return root
	}
	sparse, full := clone("--sparse"), clone()
	if err := os.RemoveAll(source); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		root               string
		objects, arguments []string
	}{
		{sparse, outsideCone, []string{"index"}},
		{sparse, outsideCone, []string{"instructions", "--subject", "pkg/main.go", "--host", "codex", "--host-version", "0.153.2", "--cwd", ".", "--profile", "default"}}, {sparse, outsideCone, []string{"impact", "pkg/main.go"}},
		{full, baseBlob, []string{"impact", "--base", base}},
	}
	for _, test := range cases {
		code, stdout, stderr := runCLI(t, append([]string{"--root", test.root}, test.arguments...)...)
		var envelope map[string]any
		if err := json.Unmarshal([]byte(stderr), &envelope); err != nil || code != 2 || stdout != "" {
			t.Fatalf("%v: exit %d stdout %q stderr %s, want 2, empty stdout and one JSON line", test.arguments, code, stdout, stderr)
		}
		fixes, _ := envelope["supported_fixes"].([]any)
		namesMissingObject := func(object string) bool {
			return fmt.Sprint(envelope["evidence"]) == "[map[name:object value:"+object+"]]"
		}
		if envelope["code"] != "repository-object-unavailable" || len(fixes) != 1 || fixes[0] != "git.fetch-promisor-objects" || !slices.ContainsFunc(test.objects, namesMissingObject) {
			t.Errorf("%v: envelope %v, want repository-object-unavailable naming one of %v with git.fetch-promisor-objects", test.arguments, envelope, test.objects)
		}
	}
	// affected reads only tree-level Git data and the checked-out files, never a blob, so it plans
	// rather than refuses (V1-0349). The sparse clone has no pkg/ checked out, so its plan stays
	// UNKNOWN instead of claiming a selection.
	for root, scope := range map[string]string{sparse: "UNKNOWN", full: ""} {
		code, stdout, stderr := runCLI(t, "--root", root, "affected", "--base", base)
		var report struct {
			OK   bool `json:"ok"`
			Plan struct {
				Scope string `json:"scope"`
			} `json:"plan"`
		}
		if err := json.Unmarshal([]byte(stdout), &report); err != nil || code != 0 || !report.OK || scope != "" && report.Plan.Scope != scope {
			t.Errorf("affected over %s: exit %d stdout %s stderr %s, want a plan with scope %q", root, code, stdout, stderr, scope)
		}
	}
	lazyRead := func(environment ...string) {
		command := fixtureGitCommand("-C", full, "cat-file", "-p", baseBlob[0])
		command.Env = append(fixtureGitEnvironment(), append([]string{"GIT_NO_LAZY_FETCH=0"}, environment...)...)
		_ = command.Run()
	}
	if _, err := os.Stat(sentinel); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a Core read reached the promisor remote (sentinel stat: %v)", err)
	}
	lazyRead("GIT_ALLOW_PROTOCOL=")
	if _, err := os.Stat(sentinel); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("an empty GIT_ALLOW_PROTOCOL did not stop a lazy fetch (sentinel stat: %v)", err)
	}
	lazyRead()
	if _, err := os.Stat(sentinel); err != nil {
		t.Fatalf("a lazy fetch with the file transport allowed left no sentinel, so the sentinel proves nothing: %v", err)
	}
}

// maturityLabel matches one Experimental line of the root-help Commands list: the verb or a
// " | "-joined verb family, its gloss, and the owning spec prefix in trailing parentheses.
var maturityLabel = regexp.MustCompile(`^    ([a-z][a-z-]*(?: \| [a-z][a-z-]*)*)(?: event)?  .* \(([A-Z][A-Z0-9-]*)\)$`)

// rootHelpGroups splits the root-help Commands list into its group headers, in order, and the
// lines each heads.
func rootHelpGroups(t *testing.T) ([]string, map[string][]string) {
	t.Helper()
	commands, _, _ := strings.Cut(strings.SplitN(rootHelp, "\nCommands:\n", 2)[1], "\nGlobal options:")
	headers, lines := []string{}, map[string][]string{}
	for _, line := range strings.Split(strings.TrimSuffix(commands, "\n"), "\n") {
		if !strings.HasPrefix(line, "    ") {
			if !strings.HasPrefix(line, "  ") || !strings.HasSuffix(line, ":") {
				t.Fatalf("Commands line %q is neither a group header nor a verb line", line)
			}
			headers = append(headers, line)
			continue
		}
		if len(headers) == 0 {
			t.Fatalf("verb line %q precedes every group header", line)
		}
		lines[headers[len(headers)-1]] = append(lines[headers[len(headers)-1]], line)
	}
	return headers, lines
}

// TestRootHelpLabelsEveryVerbWithMaturityAndOwner pins CCF-V1-008 as amended by V1-3730: the
// root-help Commands list opens with the Core group, which holds exactly the frozen Core verbs,
// then groups every other listed verb by job under Experimental headers, each verb or verb family
// carrying an owning spec prefix that docs/specs/INDEX.json indexes. Every dispatched verb is
// exactly one of Core, labelled experimental, or a hiddenCommands verb, which root help omits
// and whose catalog line names an indexed owner too.
func TestRootHelpLabelsEveryVerbWithMaturityAndOwner(t *testing.T) {
	t.Parallel()
	headers, lines := rootHelpGroups(t)
	if len(headers) < 2 || !strings.HasPrefix(headers[0], "  Core (decision 0332;") {
		t.Fatalf("Commands has no leading Core group and Experimental groups: %q", headers)
	}
	coreVerbs := []string{}
	for _, line := range lines[headers[0]] {
		coreVerbs = append(coreVerbs, strings.Fields(line)[0])
	}
	if !slices.Equal(coreVerbs, frozenCoreVerbs) {
		t.Fatalf("Core verbs = %q, want %q", coreVerbs, frozenCoreVerbs)
	}

	raw, err := os.ReadFile(filepath.Join(moduleRoot(t), "docs", "specs", "INDEX.json"))
	if err != nil {
		t.Fatal(err)
	}
	var entries []struct {
		ReqPrefix string `json:"reqPrefix"`
	}
	if err := json.Unmarshal(raw, &entries); err != nil {
		t.Fatal(err)
	}
	indexed := map[string]bool{}
	for _, entry := range entries {
		indexed[entry.ReqPrefix] = true
	}
	if !indexed["CCF-V1"] {
		t.Error("the Core contract prefix CCF-V1 is not indexed")
	}

	labelled := map[string]string{}
	label := func(verbs, owner, line string) {
		for _, verb := range strings.Split(verbs, " | ") {
			if _, repeated := labelled[verb]; repeated {
				t.Errorf("verb %q is labelled twice", verb)
			}
			labelled[verb] = owner
		}
		if !indexed[owner] {
			t.Errorf("line %q names owner %q, which docs/specs/INDEX.json does not index", line, owner)
		}
	}
	for _, header := range headers[1:] {
		if !strings.HasPrefix(header, "  Experimental, ") {
			t.Errorf("group header %q is not an Experimental job group", header)
		}
		for _, line := range lines[header] {
			match := maturityLabel.FindStringSubmatch(line)
			if match == nil {
				t.Errorf("experimental line %q carries no owning spec prefix", line)
				continue
			}
			label(match[1], match[2], line)
		}
	}
	hidden := map[string]bool{}
	for verb, line := range hiddenCommands {
		match := maturityLabel.FindStringSubmatch("    " + verb + "  " + line)
		if match == nil {
			t.Errorf("hidden verb %q line %q carries no owning spec prefix", verb, line)
			continue
		}
		hidden[verb] = true
		if !indexed[match[2]] {
			t.Errorf("hidden verb %q names owner %q, which docs/specs/INDEX.json does not index", verb, match[2])
		}
	}
	for _, command := range topLevelCommands {
		_, isExperimental := labelled[command]
		kinds := 0
		for _, is := range []bool{slices.Contains(frozenCoreVerbs, command), isExperimental, hidden[command]} {
			if is {
				kinds++
			}
		}
		if kinds != 1 {
			t.Errorf("verb %q must be exactly one of Core, labelled experimental or hidden", command)
		}
	}
	if len(labelled)+len(frozenCoreVerbs)+len(hidden) != len(topLevelCommands) {
		t.Errorf("%d labelled + %d Core + %d hidden verbs, want the %d dispatched verbs", len(labelled), len(frozenCoreVerbs), len(hidden), len(topLevelCommands))
	}
}

var preDispatchVerb = regexp.MustCompile(`arguments\[0\] == "([a-z][a-z-]*)"`)

// TestOnlyThePinnedHookPlumbingVerbsBypassRootHelp pins CCF-V1-003 and CCF-V1-008: the verbs
// runContext compares literally are either listed in topLevelCommands, and so labelled in root
// help, or exactly the pinned hook-plumbing verbs (none since decision 0594), which stay out of root
// help and outside the freeze. Any other verb dispatched this way fails here until it is listed or
// deliberately pinned.
func TestOnlyThePinnedHookPlumbingVerbsBypassRootHelp(t *testing.T) {
	t.Parallel()
	source, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	_, body, found := strings.Cut(string(source), "\nfunc runContext(")
	if !found {
		t.Fatal("main.go has no runContext")
	}
	body, _, _ = strings.Cut(body, "\n}\n")
	unlisted := []string{}
	for _, match := range preDispatchVerb.FindAllStringSubmatch(body, -1) {
		if !slices.Contains(topLevelCommands, match[1]) {
			unlisted = append(unlisted, match[1])
		}
	}
	if !slices.Equal(unlisted, hookPlumbingVerbs) {
		t.Fatalf("runContext dispatches unlisted verbs %q, want exactly the pinned plumbing %q", unlisted, hookPlumbingVerbs)
	}
	for _, verb := range hookPlumbingVerbs {
		if strings.Contains(rootHelp, verb) {
			t.Errorf("plumbing verb %q appears in root help", verb)
		}
	}
}

// coreEnumeration is one row of the CCF-V1-007 (d) frozen enumeration register.
type coreEnumeration struct {
	member string
	tools  []string
	values []string
	status string
}

// coreEnumerationObserver checks every string a frozen Core mode emits at a registered member
// against the register row the spec states, and records which rows some mode reached.
type coreEnumerationObserver struct {
	rows    []coreEnumeration
	mu      sync.Mutex
	reached map[int]bool
	// modes is how many frozen modes the parent declares and ran how many observed a document; the
	// coverage check needs them equal, since a -run filter or an earlier failure leaves rows unseen.
	modes, ran int
}

var registerCell = regexp.MustCompile("`([^`]+)`")

// coreEnumerationRegister reads the register table from CCF-V1-007 (d) in the Core contract, the
// single statement of every frozen enumeration, its values and its closed or open status.
func coreEnumerationRegister(t *testing.T) []coreEnumeration {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(moduleRoot(t), "docs", "specs", "core-compatibility-freeze-v1.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, clause, _ := strings.Cut(string(raw), "- **CCF-V1-007:**")
	clause, _, _ = strings.Cut(clause, "- **CCF-V1-008:**")
	rows := []coreEnumeration{}
	for _, line := range strings.Split(clause, "\n") {
		cells := strings.Split(strings.TrimSpace(line), " | ")
		if len(cells) != 5 || !strings.HasPrefix(cells[0], "| `") {
			continue
		}
		row := coreEnumeration{member: strings.Trim(cells[0], "| `"), status: cells[3]}
		for _, match := range registerCell.FindAllStringSubmatch(cells[1], -1) {
			row.tools = append(row.tools, match[1])
		}
		for _, match := range registerCell.FindAllStringSubmatch(cells[2], -1) {
			row.values = append(row.values, match[1])
		}
		if row.status != "closed" && row.status != "open" || len(row.tools) == 0 || len(row.values) == 0 {
			t.Fatalf("malformed CCF-V1-007 register row: %s", line)
		}
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		t.Fatal("CCF-V1-007 has no frozen enumeration register")
	}
	return rows
}

// observeCoreEnumerations pins CCF-V1-007 (d) and the CCF-V1-006 enumeration rule: a value outside
// its register row fails the observing mode, and once every mode has run, a row no mode reached
// fails the parent test, so the register cannot list a member the frozen modes never emit. When
// fewer than all modes observed a document (a filtered -run such as a golden regeneration of two
// modes, or a mode that already failed), the coverage half is skipped with a log line (V1-3908).
func observeCoreEnumerations(t *testing.T, modes int) *coreEnumerationObserver {
	t.Helper()
	observer := &coreEnumerationObserver{rows: coreEnumerationRegister(t), reached: map[int]bool{}, modes: modes}
	t.Cleanup(func() {
		unreached, complete := observer.unreached()
		if !complete {
			t.Logf("CCF-V1-007 register coverage skipped: %d of %d frozen Core modes ran (filtered -run or an earlier failure)", observer.ran, observer.modes)
			return
		}
		for _, row := range unreached {
			t.Errorf("CCF-V1-007 register row %s (%v) is reached by no frozen Core mode", row.member, row.tools)
		}
	})
	return observer
}

// unreached lists the register rows no mode reached; complete is false, and the list empty, when
// fewer than all declared modes ran, since then an unreached row proves nothing.
func (observer *coreEnumerationObserver) unreached() (rows []coreEnumeration, complete bool) {
	observer.mu.Lock()
	defer observer.mu.Unlock()
	if observer.ran < observer.modes {
		return nil, false
	}
	for index, row := range observer.rows {
		if !observer.reached[index] {
			rows = append(rows, row)
		}
	}
	return rows, true
}

// V1-3908: register coverage is judged only when every declared frozen mode ran, so a filtered
// golden regeneration passes, while a full run still names each unreached row.
func TestCoreEnumerationCoverageNeedsEveryMode(t *testing.T) {
	t.Parallel()
	observer := &coreEnumerationObserver{rows: []coreEnumeration{{member: "a"}, {member: "b"}}, reached: map[int]bool{0: true}, modes: 2}
	observer.modeRan()
	if rows, complete := observer.unreached(); complete || len(rows) != 0 {
		t.Fatalf("filtered run: rows=%v complete=%v, want skipped", rows, complete)
	}
	observer.modeRan()
	if rows, complete := observer.unreached(); !complete || len(rows) != 1 || rows[0].member != "b" {
		t.Fatalf("full run: rows=%v complete=%v, want row b", rows, complete)
	}
}

// modeRan records that one declared frozen mode observed its document.
func (observer *coreEnumerationObserver) modeRan() {
	observer.mu.Lock()
	observer.ran++
	observer.mu.Unlock()
}

func (observer *coreEnumerationObserver) observe(t *testing.T, document map[string]any) {
	t.Helper()
	tool, _ := document["tool"].(string)
	observer.observeAs(t, tool, document)
}

func (observer *coreEnumerationObserver) observeAs(t *testing.T, tool string, document map[string]any) {
	t.Helper()
	for index, row := range observer.rows {
		if !slices.Contains(row.tools, tool) {
			continue
		}
		emitted := jsonMembers(document, strings.Split(row.member, "."))
		for _, value := range emitted {
			if text, ok := value.(string); !ok || !slices.Contains(row.values, text) {
				t.Errorf("%s %s = %#v, outside the CCF-V1-007 register values %q", tool, row.member, value, row.values)
			}
		}
		if len(emitted) != 0 {
			observer.mu.Lock()
			observer.reached[index] = true
			observer.mu.Unlock()
		}
	}
}

// jsonMembers reads every value at a dotted member path, where a name ending in [] spreads over
// the elements of that array.
func jsonMembers(value any, names []string) []any {
	if len(names) == 0 {
		return []any{value}
	}
	object, ok := value.(map[string]any)
	if !ok {
		return nil
	}
	name, spread := strings.CutSuffix(names[0], "[]")
	member, present := object[name]
	if !present {
		return nil
	}
	if !spread {
		return jsonMembers(member, names[1:])
	}
	elements, _ := member.([]any)
	found := []any{}
	for _, element := range elements {
		found = append(found, jsonMembers(element, names[1:])...)
	}
	return found
}

// coreFreezeVaries prefixes a golden leaf whose value differs between two independent fixture
// builds (commit ids, temporary paths and digests over them); the golden pins its JSON type only.
const coreFreezeVaries = "<varies:"

// runCoreMode runs one frozen Core mode, checks its exit code and decodes its one JSON document.
func runCoreMode(t *testing.T, invoke func(*testing.T) []string, exit int) map[string]any {
	t.Helper()
	code, stdout, stderr := runCLI(t, invoke(t)...)
	if code != exit {
		t.Fatalf("exit %d, want %d, stderr=%s", code, exit, stderr)
	}
	var document map[string]any
	if err := json.Unmarshal([]byte(stdout), &document); err != nil {
		t.Fatalf("stdout is not one JSON document: %v\n%s", err, stdout)
	}
	return document
}

// jsonKind names the JSON type of one decoded value.
func jsonKind(value any) string {
	switch value.(type) {
	case map[string]any:
		return "object"
	case []any:
		return "array"
	case string:
		return "string"
	case float64:
		return "number"
	case bool:
		return "boolean"
	}
	return "null"
}

// mergeCoreRuns folds two independent runs of one mode into its golden (CCF-V1-002): an equal value
// stays, and a scalar that differs becomes a type placeholder. A difference in members, array length
// or type is output that cannot be frozen, and fails.
func mergeCoreRuns(t *testing.T, path string, first, second any) any {
	t.Helper()
	kind := jsonKind(first)
	if kind != jsonKind(second) {
		t.Fatalf("%s is %s in one run and %s in another: not deterministic, cannot freeze", path, kind, jsonKind(second))
	}
	switch kind {
	case "object":
		return mergeCoreObjects(t, path, first.(map[string]any), second.(map[string]any))
	case "array":
		return mergeCoreArrays(t, path, first.([]any), second.([]any))
	}
	if first == second && !slices.Contains(coreExecutableMembers, path) {
		return first
	}
	return coreFreezeVaries + kind + ">"
}

// keepCoreVaries keeps every placeholder leaf of the previous golden whose path the merged golden
// pins to a value of the same JSON type (CCF-V1-620): two runs can agree on a value that varies, such
// as a build time in milliseconds, and the regenerated golden must not then freeze it.
func keepCoreVaries(previous, merged any) any {
	switch value := merged.(type) {
	case map[string]any:
		old, ok := previous.(map[string]any)
		if !ok {
			return merged
		}
		for name, member := range value {
			if prior, found := old[name]; found {
				value[name] = keepCoreVaries(prior, member)
			}
		}
		return value
	case []any:
		old, ok := previous.([]any)
		if !ok || len(old) != len(value) {
			return merged
		}
		for index := range value {
			value[index] = keepCoreVaries(old[index], value[index])
		}
		return value
	}
	if placeholder, ok := previous.(string); ok && placeholder == coreFreezeVaries+jsonKind(merged)+">" {
		return placeholder
	}
	return merged
}

// coreExecutableMembers carry a digest of the running executable, which changes with every build of
// the test binary, so their goldens pin the JSON type only.
var coreExecutableMembers = []string{"$.engine"}

func mergeCoreObjects(t *testing.T, path string, first, second map[string]any) map[string]any {
	t.Helper()
	names := slices.Sorted(maps.Keys(first))
	if !slices.Equal(names, slices.Sorted(maps.Keys(second))) {
		t.Fatalf("%s has members %q in one run and %q in another: not deterministic, cannot freeze", path, names, slices.Sorted(maps.Keys(second)))
	}
	merged := make(map[string]any, len(first))
	for _, name := range names {
		merged[name] = mergeCoreRuns(t, path+"."+name, first[name], second[name])
	}
	return merged
}

func mergeCoreArrays(t *testing.T, path string, first, second []any) []any {
	t.Helper()
	if len(first) != len(second) {
		t.Fatalf("%s has %d elements in one run and %d in another: not deterministic, cannot freeze", path, len(first), len(second))
	}
	merged := make([]any, len(first))
	for index := range first {
		merged[index] = mergeCoreRuns(t, fmt.Sprintf("%s[%d]", path, index), first[index], second[index])
	}
	return merged
}

// writeCoreGolden writes a merged golden as indented JSON with sorted members.
func writeCoreGolden(t *testing.T, path string, golden any) {
	t.Helper()
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(golden); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buffer.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readCoreGolden(t *testing.T, path string) any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v: every frozen Core mode needs a golden; generate it with CORVINT_UPDATE_GOLDEN=1", err)
	}
	var golden any
	if err := json.Unmarshal(data, &golden); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return golden
}

// compareCoreGolden reports every structural or value difference between a frozen mode's document
// and its golden. A placeholder leaf pins only the JSON type.
func compareCoreGolden(t *testing.T, path string, golden, got any) {
	t.Helper()
	placeholder, _ := golden.(string)
	if strings.HasPrefix(placeholder, coreFreezeVaries) {
		golden = strings.TrimSuffix(strings.TrimPrefix(placeholder, coreFreezeVaries), ">")
		if jsonKind(got) != golden {
			t.Errorf("%s is %s, the golden pins %s: retyping is breaking under CCF-V1-006", path, jsonKind(got), golden)
		}
		return
	}
	if jsonKind(got) != jsonKind(golden) {
		t.Errorf("%s is %s, the golden has %s: retyping is breaking under CCF-V1-006", path, jsonKind(got), jsonKind(golden))
		return
	}
	switch golden := golden.(type) {
	case map[string]any:
		compareCoreObjects(t, path, golden, got.(map[string]any))
	case []any:
		compareCoreArrays(t, path, golden, got.([]any))
	default:
		// V1-5408 stage B: the runtime goVersion is the live toolchain, go1.27.3 or go1.27.4
		// while the pin moves; the golden records go1.27.3. Stage C re-pins the golden.
		// V1-5796 stage B: go1.27.5 joins while the pin moves from go1.27.4.
		if (got == "go1.27.4" || got == "go1.27.5") && golden == "go1.27.3" && strings.HasSuffix(path, ".runtime.goVersion") {
			return
		}
		if got != golden {
			t.Errorf("%s = %#v, the golden has %#v", path, got, golden)
		}
	}
}

func compareCoreObjects(t *testing.T, path string, golden, got map[string]any) {
	t.Helper()
	for name, value := range golden {
		member, present := got[name]
		if !present {
			t.Errorf("%s.%s is missing: removing or renaming a member is breaking under CCF-V1-006", path, name)
			continue
		}
		compareCoreGolden(t, path+"."+name, value, member)
	}
	for name := range got {
		if _, known := golden[name]; !known {
			t.Errorf("%s.%s is not in the golden: an optional member is compatible under CCF-V1-006 but the same change regenerates the golden (CORVINT_UPDATE_GOLDEN=1)", path, name)
		}
	}
}

func compareCoreArrays(t *testing.T, path string, golden, got []any) {
	t.Helper()
	if len(got) != len(golden) {
		t.Errorf("%s has %d elements, the golden has %d", path, len(got), len(golden))
		return
	}
	for index := range golden {
		compareCoreGolden(t, fmt.Sprintf("%s[%d]", path, index), golden[index], got[index])
	}
}
