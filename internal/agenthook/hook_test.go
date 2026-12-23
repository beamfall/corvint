// SPDX-License-Identifier: Apache-2.0

package agenthook

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Beamfall/corvint/internal/sessiontest"
)

// everyEvent calls visit once for each event of each host.
func everyEvent(visit func(host hostSpec, event string, kind Kind)) {
	for _, host := range hosts {
		for _, event := range host.Events {
			visit(host, event.Name, event.Kind)
		}
	}
}

// eventPayload is a well-formed payload of the event, with one edit where it has edits.
func eventPayload(host hostSpec, event string) string {
	if !host.Decision {
		return `{"session_id":"s","event":{"tool":"edit","toolName":"edit","status":"completed","input":{"path":"a/a.go"}}}`
	}
	return `{"session_id":"s","hook_event_name":"` + event + `","tool_name":"Edit","tool_input":{"file_path":"a/a.go"}}`
}

// unknownWith checks that output is the event's UNKNOWN reply with reason and no block.
func unknownWith(t *testing.T, host hostSpec, kind Kind, output, reason string) {
	t.Helper()
	text := strings.TrimSuffix(output, "\n")
	if host.Decision && kind == KindEndOfTurn {
		block := false
		if block, text = decision(t, output); block {
			t.Errorf("blocked without the loop guard: %q", output)
		}
	}
	if !strings.HasPrefix(text, "corvint: UNKNOWN, run all (reason: "+reason+")") {
		t.Errorf("output %q, want reason %s", output, reason)
	}
}

// TestAGTV1015FailureOfEveryEvent plants each failure under each event of each host. The
// reply is the readiness line, nothing, or UNKNOWN with the reason.
func TestAGTV1015FailureOfEveryEvent(t *testing.T) {
	short := func(Kind) time.Duration { return 500 * time.Millisecond }
	failures := []struct {
		name   string
		reason string
		plant  func(*bench)
		stdin  func(payload string) io.Reader
	}{
		{"malformed", ReasonPayloadInvalid, nil, func(string) io.Reader { return strings.NewReader("{") }},
		{"empty", ReasonPayloadInvalid, nil, func(string) io.Reader { return strings.NewReader("") }},
		{"oversized", ReasonPayloadTooLarge, nil, func(payload string) io.Reader {
			return strings.NewReader(payload + strings.Repeat(" ", MaxPayloadBytes))
		}},
		{"stdin error", ReasonPayloadInvalid, nil, func(string) io.Reader { return failingReader{} }},
		{"stdin never closes", ReasonTimeout, func(b *bench) { b.budget = short }, func(string) io.Reader {
			reader, _ := io.Pipe()
			return reader
		}},
		{"stdin panics", ReasonInternalError, nil, func(string) io.Reader { return panickingReader{} }},
		{"repository unreadable", ReasonRepository, func(b *bench) { b.openErr = errors.New("git is broken") }, nil},
	}
	for _, failure := range failures {
		everyEvent(func(host hostSpec, event string, kind Kind) {
			t.Run(failure.name+"/"+host.Name+"/"+event, func(t *testing.T) {
				b := newBench(t)
				if failure.plant != nil {
					failure.plant(b)
				}
				payload := eventPayload(host, event)
				stdin := io.Reader(strings.NewReader(payload))
				if failure.stdin != nil {
					stdin = failure.stdin(payload)
				}
				output := b.stream(host.Name, event, stdin)
				switch kind {
				case KindAfterEdit:
					if output != "" {
						t.Errorf("after an edit printed %q", output)
					}
				case KindSessionStart:
					if output != "" && !strings.HasPrefix(output, "corvint 1.0.0; index ") {
						t.Errorf("session start printed %q", output)
					}
				default:
					unknownWith(t, host, kind, output, failure.reason)
				}
			})
		})
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("broken pipe") }

type panickingReader struct{}

func (panickingReader) Read([]byte) (int, error) { panic("planted") }

// TestAGTV1015SlowPlan plants a plan that ignores its deadline and stays stuck until the hook
// has replied and returned.
func TestAGTV1015SlowPlan(t *testing.T) {
	everyEvent(func(host hostSpec, event string, kind Kind) {
		if kind != KindEndOfTurn && kind != KindCompaction {
			return
		}
		t.Run(host.Name+"/"+event, func(t *testing.T) {
			b := newBench(t)
			b.budget = func(Kind) time.Duration { return 700 * time.Millisecond }
			release := make(chan struct{})
			defer close(release)
			b.repository.beforePlan = func(context.Context) { <-release }
			b.store().Begin("s", startCommit, false)
			output := b.run(host.Name, event, eventPayload(host, event))
			if !strings.Contains(output, "UNKNOWN, run all (reason: timeout)") {
				t.Errorf("output %q", output)
			}
		})
	})
}

func TestAGTV1015Budgets(t *testing.T) {
	want := map[Kind]time.Duration{KindSessionStart: 3 * time.Second, KindAfterEdit: time.Second, KindEndOfTurn: 3 * time.Second, KindCompaction: 3 * time.Second}
	for kind, budget := range want {
		if Budget(kind) != budget {
			t.Errorf("%s: %v, want %v", kind, Budget(kind), budget)
		}
	}
}

func TestAGTV1015PlannerFailures(t *testing.T) {
	tests := []struct {
		name  string
		plant func(*fakeRepository)
		want  string
	}{
		{"plan fails", func(f *fakeRepository) { f.planErr = errors.New("exit 1") }, ReasonPlanFailed},
		{"plan refuses", func(f *fakeRepository) { f.planErr = &CodedError{Code: "self-binary-stale"} }, "self-binary-stale"},
		{"plan panics", func(f *fakeRepository) { f.beforePlan = func(context.Context) { panic("planted") } }, ReasonInternalError},
		{"plan runs everything", func(f *fakeRepository) { f.plan.Full = "unowned-path README.md" }, "unowned-path README.md"},
		{"diff fails", func(f *fakeRepository) { f.changesErr = errors.New("bad object") }, ReasonRepository},
		{"start commit gone", func(f *fakeRepository) { f.changesErr = &CodedError{Code: ReasonStartUnavailable} }, ReasonStartUnavailable},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			b := newBench(t)
			b.store().Begin("s", startCommit, false)
			test.plant(b.repository)
			_, text := decision(t, b.run(HostClaudeCode, "Stop", claudeStop))
			if !strings.HasPrefix(text, "corvint: UNKNOWN, run all (reason: "+test.want+")\nrun: CORVINT_SELECTION=full corvint test --base "+startCommit) {
				t.Errorf("text %q", text)
			}
		})
	}
}

// TestAGTV1013EndOfTurnOfEveryHost runs start, edit and end of turn with the documented
// payloads of each host.
func TestAGTV1013EndOfTurnOfEveryHost(t *testing.T) {
	want := "corvint: 1 test selected for 1 changed path since 111111111111\n- m/a (no receipt)\n" +
		"no receipt for this tree:\n- a/a.go\nrun: corvint test --base " + startCommit
	tests := []struct{ host, start, startFile, edit, editFile, stop, stopFile string }{
		{HostClaudeCode, "SessionStart", "claude-code-SessionStart-startup", "PostToolUse", "claude-code-PostToolUse-Edit", "Stop", "claude-code-Stop"},
		{HostCodex, "SessionStart", "codex-SessionStart-startup", "PostToolUse", "codex-PostToolUse-apply_patch", "Stop", "codex-Stop"},
		{HostOpenCode, "session.created", "opencode-session.created", "execute.after", "opencode-execute.after-edit", "session.idle", "opencode-session.idle"},
		{HostPi, "session_start", "pi-session_start-startup", "tool_result", "pi-tool_result-edit", "agent_settled", "pi-agent_settled"},
	}
	for _, test := range tests {
		t.Run(test.host, func(t *testing.T) {
			b := newBench(t)
			if line := b.fixture(test.host, test.start, test.startFile); line != "corvint 1.0.0; index fresh; selection kill switch off; hooks on\n" {
				t.Errorf("start printed %q", line)
			}
			if output := b.fixture(test.host, test.edit, test.editFile); output != "" {
				t.Errorf("edit printed %q", output)
			}
			output := b.fixture(test.host, test.stop, test.stopFile)
			if host, _ := hostByName(test.host); host.Decision {
				block, text := decision(t, output)
				if !block || text != want {
					t.Errorf("block %v, text %q", block, text)
				}
			} else if output != want+"\n" {
				t.Errorf("output %q", output)
			}
			if !slices.Contains(b.repository.recorded, "a/a.go") {
				t.Errorf("the edit was not recorded: %v", b.repository.recorded)
			}
			if again := b.fixture(test.host, test.stop, test.stopFile); again != "" {
				t.Errorf("a second report for one tree state: %q", again)
			}
			b.repository.changes.Digest = "d2"
			if next := b.fixture(test.host, test.stop, test.stopFile); next == "" {
				t.Error("no report for a new tree state")
			}
		})
	}
}

func TestAGTV1013StopHookActiveIsSilent(t *testing.T) {
	for host, file := range map[string]string{HostClaudeCode: "claude-code-Stop-active", HostCodex: "codex-Stop-active"} {
		b := newBench(t)
		if output := b.fixture(host, "Stop", file); output != "" || b.repository.planned != 0 {
			t.Errorf("%s: %q after %d plans", host, output, b.repository.planned)
		}
	}
}

func TestAGTV1013SilentWithoutChanges(t *testing.T) {
	b := newBench(t)
	b.repository.changes = Changes{Digest: "clean"}
	if output := b.run(HostClaudeCode, "Stop", claudeStop); output != "" {
		t.Errorf("output %q", output)
	}
	b.noRepo = true
	everyEvent(func(host hostSpec, event string, kind Kind) {
		output := b.run(host.Name, event, eventPayload(host, event))
		if kind == KindSessionStart {
			if output != "corvint 1.0.0; index unavailable; selection kill switch off; hooks on\n" {
				t.Errorf("%s %s without a repository: %q", host.Name, event, output)
			}
		} else if output != "" {
			t.Errorf("%s %s without a repository: %q", host.Name, event, output)
		}
	})
}

// TestAGTV1013UnknownSelectionValue checks that a misspelled CORVINT_SELECTION is named and
// never narrows, and that a known value reaches the planner.
func TestAGTV1013UnknownSelectionValue(t *testing.T) {
	b := newBench(t)
	b.store().Begin("s", startCommit, false)
	b.environment["CORVINT_SELECTION"] = "go=full"
	_, text := decision(t, b.run(HostClaudeCode, "Stop", claudeStop))
	if !strings.HasPrefix(text, `corvint: UNKNOWN, run all (reason: kill-switch-value-unknown: CORVINT_SELECTION="go=full")`) || b.repository.planned != 0 {
		t.Errorf("text %q", text)
	}
	b.environment["CORVINT_SELECTION"] = "full:go"
	b.repository.changes.Digest = "d2"
	b.repository.plan.Full = "kill-switch"
	if _, text = decision(t, b.run(HostClaudeCode, "Stop", claudeStop)); !strings.Contains(text, "(reason: kill-switch)") {
		t.Errorf("text %q", text)
	}
}

func TestAGTV1013StartCommitReasons(t *testing.T) {
	b := newBench(t)
	if _, text := decision(t, b.run(HostClaudeCode, "Stop", claudeStop)); text != "corvint: UNKNOWN, run all (reason: no-start-commit)\n"+
		"no receipt counts for this tree: the session has no recorded start commit, so its changes have no base (reason: no-start-commit):\n"+
		"- a/a.go\na passing run of the tests does not clear this" {
		t.Errorf("no session start: %q", text)
	}
	b = newBench(t)
	b.repository.head = ""
	b.run(HostClaudeCode, "SessionStart", claudeStart)
	if _, text := decision(t, b.run(HostClaudeCode, "Stop", claudeStop)); !strings.Contains(text, "(reason: unborn-head)") {
		t.Errorf("unborn HEAD: %q", text)
	}
}

// TestAGTV1013EditsOutsideTheDiff covers a recorded edit Git does not show. It may confirm
// the plan; anything else is UNKNOWN.
func TestAGTV1013EditsOutsideTheDiff(t *testing.T) {
	tests := []struct {
		name string
		plan Plan
		err  error
		want string
	}{
		{"same unit", Plan{Tests: []Test{{Unit: "go:m/a"}}}, nil, "corvint: 1 test selected for 2 changed paths"},
		{"another unit", Plan{Tests: []Test{{Unit: "go:m/b"}}}, nil, "(reason: recorded-path-outside-diff)"},
		{"full", Plan{Full: "unowned-path"}, nil, "(reason: recorded-path-outside-diff)"},
		{"error", Plan{}, errors.New("exit 2"), "(reason: recorded-path-outside-diff)"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			b := newBench(t)
			b.store().Begin("s", startCommit, false)
			b.repository.changes.Outside = []string{"ignored.go"}
			b.repository.pathPlan, b.repository.pathErr = test.plan, test.err
			if _, text := decision(t, b.run(HostClaudeCode, "Stop", claudeStop)); !strings.Contains(text, test.want) {
				t.Errorf("text %q", text)
			}
		})
	}
}

// TestAGTV1013ConcurrentStops registers the hook many times over. One of them reports.
func TestAGTV1013ConcurrentStops(t *testing.T) {
	b := newBench(t)
	b.store().Begin("s", startCommit, false)
	outputs := make([]string, 8)
	var group sync.WaitGroup
	for index := range outputs {
		group.Go(func() {
			var output strings.Builder
			repository := *b.repository
			runner := b.runner()
			runner.Open = func(context.Context, string) (Repository, error) { return &repository, nil }
			runner.Run(t.Context(), Request{Host: HostClaudeCode, Event: "Stop"}, strings.NewReader(claudeStop), &output)
			outputs[index] = output.String()
		})
	}
	group.Wait()
	if reports := len(slices.DeleteFunc(outputs, func(output string) bool { return output == "" })); reports != 1 {
		t.Errorf("%d reports, want 1", reports)
	}
}

func TestAGTV1012AfterEditRecordsOnlyPathsInside(t *testing.T) {
	b := newBench(t)
	root := b.repository.root
	outside := filepath.Join(filepath.Dir(root), "elsewhere.go")
	for _, edit := range []string{"a/a.go", filepath.Join(root, "a", "b.go"), "../escape.go", outside, ".git/config"} {
		if output := b.run(HostPi, "tool_result", `{"session_id":"s","cwd":"`+filepath.ToSlash(root)+`","event":{"toolName":"write","input":{"path":"`+filepath.ToSlash(edit)+`"}}}`); output != "" {
			t.Errorf("printed %q", output)
		}
	}
	if paths := b.state("s").Paths; !slices.Equal(paths, []string{"a/a.go", "a/b.go"}) {
		t.Errorf("recorded %v", paths)
	}
}

func TestAGTV1006VersionOutOfRange(t *testing.T) {
	supported := &Range{Low: "1.1.0", High: "1.1.x"}
	everyEvent(func(host hostSpec, event string, kind Kind) {
		b := newBench(t)
		b.supported = supported
		for _, payload := range []string{eventPayload(host, event), "{"} {
			output := b.run(host.Name, event, payload)
			want := ""
			if kind == KindSessionStart {
				want = "corvint: version 1.0.0 found, this package supports 1.1.0 to 1.1.x; hooks are inactive\n"
			}
			if output != want {
				t.Errorf("%s %s: %q", host.Name, event, output)
			}
		}
		if _, err := os.Stat(b.cache); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s %s wrote state", host.Name, event)
		}
	})
}

func TestAGTV1021KillSwitch(t *testing.T) {
	everyEvent(func(host hostSpec, event string, _ Kind) {
		b := newBench(t)
		b.environment[KillSwitch] = "off"
		if output := b.stream(host.Name, event, panickingReader{}); output != "" {
			t.Errorf("%s %s: %q", host.Name, event, output)
		}
		if _, err := os.Stat(b.cache); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s %s wrote state", host.Name, event)
		}
	})
}

func TestAGTV1003UnknownHostOrEventIsSilent(t *testing.T) {
	b := newBench(t)
	if output := b.run("cursor", "Stop", claudeStop) + b.run(HostClaudeCode, "PreToolUse", claudeStop); output != "" {
		t.Errorf("output %q", output)
	}
}

func TestAGTV1017ReadinessLine(t *testing.T) {
	for _, test := range []struct{ index, selection, want string }{
		{"fresh", "", "index fresh; selection kill switch off"},
		{"stale", "full", "index stale (run: corvint index --if-stale); selection kill switch on, full"},
		{"absent", "go=full", `index absent (run: corvint index --if-stale); selection kill switch unknown value, CORVINT_SELECTION="go=full"`},
		{"unavailable", "", "index unavailable; selection kill switch off"},
	} {
		b := newBench(t)
		b.repository.index = test.index
		b.environment["CORVINT_SELECTION"] = test.selection
		if output := b.run(HostClaudeCode, "SessionStart", claudeStart); output != "corvint 1.0.0; "+test.want+"; hooks on\n" {
			t.Errorf("output %q", output)
		}
	}
}

// TestAGTV1018Compaction restates pending tests, and only those.
func TestAGTV1018Compaction(t *testing.T) {
	events := []struct{ host, event, file, session string }{
		{HostClaudeCode, "SessionStart", "claude-code-SessionStart-compact", "abc123"},
		{HostCodex, "SessionStart", "codex-SessionStart-compact", "0199a213"},
		{HostOpenCode, "session.compacted", "opencode-session.compacted", "ses_01"},
		{HostOpenCode, "session.compaction.ended", "opencode-session.compaction.ended", "ses_01"},
		{HostPi, "session_compact", "pi-session_compact", "ses_01"},
	}
	for _, test := range events {
		t.Run(test.host+"/"+test.event, func(t *testing.T) {
			b := newBench(t)
			b.store().Begin(test.session, startCommit, false)
			b.repository.plan.Tests = append(b.repository.plan.Tests, Test{Unit: "go:m/b", Name: "m/b", Path: "b/b.go"})
			b.repository.receipts = []sessiontest.Receipt{passing("t1", "go:m/b")}
			want := "corvint: 1 selected test pending, no receipt for this tree\n- m/a\n" + ignoredText + "\nrun: corvint test --base " + startCommit + "\n"
			if output := b.fixture(test.host, test.event, test.file); output != want {
				t.Errorf("output %q", output)
			}
			b.repository.receipts = append(b.repository.receipts, passing("t1", "go:m/a"))
			if output := b.fixture(test.host, test.event, test.file); output != "" {
				t.Errorf("nothing is pending, printed %q", output)
			}
			b.repository.plan.Full = "unowned-path"
			if output := b.fixture(test.host, test.event, test.file); !strings.HasPrefix(output, "corvint: UNKNOWN, run all (reason: unowned-path)") {
				t.Errorf("output %q", output)
			}
			b.repository.changes = Changes{}
			if output := b.fixture(test.host, test.event, test.file); output != "" {
				t.Errorf("no change, printed %q", output)
			}
		})
	}
}

// TestAGTV1022UnusableCache covers a cache directory that cannot be written. The turn ends
// with UNKNOWN and no block, because there is no loop guard.
func TestAGTV1022UnusableCache(t *testing.T) {
	plants := map[string]func(*testing.T, *bench){
		"a file": func(t *testing.T, b *bench) {
			if err := os.WriteFile(b.cache, nil, 0o600); err != nil {
				t.Fatal(err)
			}
		},
		"inside the repository": func(_ *testing.T, b *bench) { b.cache = filepath.Join(b.repository.root, "cache") },
		"relative":              func(_ *testing.T, b *bench) { b.cache = "cache" },
		"read-only": func(t *testing.T, b *bench) {
			if runtime.GOOS == "windows" || os.Getuid() == 0 {
				t.Skip("permissions do not bind here")
			}
			if err := os.Mkdir(b.cache, 0o500); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, plant := range plants {
		t.Run(name, func(t *testing.T) {
			b := newBench(t)
			plant(t, b)
			everyEvent(func(host hostSpec, event string, kind Kind) {
				output := b.run(host.Name, event, eventPayload(host, event))
				switch kind {
				case KindSessionStart:
					if output != "corvint 1.0.0; index fresh; selection kill switch off; hooks on\n" {
						t.Errorf("%s %s: %q", host.Name, event, output)
					}
				case KindAfterEdit:
					if output != "" {
						t.Errorf("%s %s: %q", host.Name, event, output)
					}
				case KindEndOfTurn:
					unknownWith(t, host, kind, output, ReasonStateUnavailable)
				default:
					if !strings.Contains(output, "UNKNOWN, run all") {
						t.Errorf("%s %s: %q", host.Name, event, output)
					}
				}
			})
			if entries, _ := os.ReadDir(filepath.Join(b.repository.root, "cache")); len(entries) != 0 {
				t.Error("state was written into the repository")
			}
		})
	}
}

// TestAGTV1016TruncationAndScreen plants 900 tests and a secret-shaped name.
func TestAGTV1016TruncationAndScreen(t *testing.T) {
	b := newBench(t)
	b.store().Begin("s", startCommit, false)
	secret := "ghp_" + strings.Repeat("a1B2", 9)
	b.repository.plan.Tests = []Test{{Unit: "go:secret", Name: "m/" + secret, Path: "a/a.go"}}
	for index := range 899 {
		name := fmt.Sprintf("m/p%03d", index)
		b.repository.plan.Tests = append(b.repository.plan.Tests, Test{Unit: "go:" + name, Name: name, Path: "a/a.go"})
	}
	output := b.run(HostClaudeCode, "Stop", claudeStop)
	_, text := decision(t, output)
	if strings.Contains(output, secret) {
		t.Error("the report shows a secret")
	}
	if !strings.Contains(text, "900 tests selected") || !strings.Contains(text, "- ...[truncated] 880 more, 900 in total\n") {
		t.Errorf("text %q", text)
	}
	if lines := strings.Count(text, "\n"); lines > 30 {
		t.Errorf("%d lines", lines)
	}
}

// passing is a receipt of one passing whole unit on tree.
func passing(tree, unit string) sessiontest.Receipt {
	return sessiontest.Receipt{
		Base: startCommit, Result: sessiontest.ResultPass, Scope: sessiontest.ScopeNarrowed, ShardCount: 2, Tool: runningTool,
		Source:      sessiontest.SourceIdentity{Tree: tree},
		Invocations: []sessiontest.Invocation{{Outcomes: []sessiontest.Outcome{{Unit: unit, Outcome: sessiontest.OutcomePass, Slice: sessiontest.SliceWhole}}}},
	}
}
