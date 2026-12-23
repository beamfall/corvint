// SPDX-License-Identifier: Apache-2.0

package agenthook

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/sessiontest"
)

// TestAGTV1014Receipts decides from run records alone which selected units are open.
func TestAGTV1014Receipts(t *testing.T) {
	const unit = "go:m/a"
	with := func(change func(*sessiontest.Receipt)) sessiontest.Receipt {
		receipt := passing("t1", unit)
		change(&receipt)
		return receipt
	}
	outcome := func(result, slice string) sessiontest.Receipt {
		return with(func(r *sessiontest.Receipt) {
			r.Invocations[0].Outcomes[0].Outcome, r.Invocations[0].Outcomes[0].Slice = result, slice
		})
	}
	dirty := []sessiontest.PathDigest{{Path: "a", Digest: "1"}, {Path: "b", Digest: "2"}}
	tests := []struct {
		name     string
		receipts []sessiontest.Receipt
		current  *sessiontest.SourceIdentity
		pending  bool
	}{
		{"none", nil, &sessiontest.SourceIdentity{Tree: "t1"}, true},
		{"passed", []sessiontest.Receipt{passing("t1", unit)}, &sessiontest.SourceIdentity{Tree: "t1"}, false},
		{"another tree", []sessiontest.Receipt{passing("t2", unit)}, &sessiontest.SourceIdentity{Tree: "t1"}, true},
		{"no tree", []sessiontest.Receipt{passing("", unit)}, &sessiontest.SourceIdentity{}, true},
		{"unknown current tree", []sessiontest.Receipt{passing("t1", unit)}, nil, true},
		{"another unit", []sessiontest.Receipt{passing("t1", "go:m/b")}, &sessiontest.SourceIdentity{Tree: "t1"}, true},
		{"same dirty bytes in another order", []sessiontest.Receipt{with(func(r *sessiontest.Receipt) {
			r.Source.Paths = []sessiontest.PathDigest{dirty[1], dirty[0]}
		})}, &sessiontest.SourceIdentity{Tree: "t1", Paths: dirty}, false},
		{"other dirty bytes", []sessiontest.Receipt{with(func(r *sessiontest.Receipt) { r.Source.Paths = dirty[:1] })}, &sessiontest.SourceIdentity{Tree: "t1", Paths: dirty}, true},
		{"failed", []sessiontest.Receipt{outcome("FAIL", sessiontest.SliceWhole)}, &sessiontest.SourceIdentity{Tree: "t1"}, true},
		{"not run", []sessiontest.Receipt{outcome(sessiontest.OutcomeNotRun, sessiontest.SliceWhole)}, &sessiontest.SourceIdentity{Tree: "t1"}, true},
		{"passed then failed", []sessiontest.Receipt{passing("t1", unit), outcome("FAIL", sessiontest.SliceWhole)}, &sessiontest.SourceIdentity{Tree: "t1"}, true},
		{"failed then passed", []sessiontest.Receipt{outcome("FAIL", sessiontest.SliceWhole), passing("t1", unit)}, &sessiontest.SourceIdentity{Tree: "t1"}, false},
		{"one part of two", []sessiontest.Receipt{outcome(sessiontest.OutcomePass, "1/2")}, &sessiontest.SourceIdentity{Tree: "t1"}, true},
		{"selected slice of this base", []sessiontest.Receipt{outcome(sessiontest.OutcomePass, sessiontest.SliceSelected)}, &sessiontest.SourceIdentity{Tree: "t1"}, false},
		{"selected slice of another base", []sessiontest.Receipt{with(func(r *sessiontest.Receipt) {
			r.Base, r.Invocations[0].Outcomes[0].Slice = nextCommit, sessiontest.SliceSelected
		})}, &sessiontest.SourceIdentity{Tree: "t1"}, true},
		{"whole passing run without outcomes", []sessiontest.Receipt{with(func(r *sessiontest.Receipt) {
			r.Scope, r.ShardCount, r.Invocations = sessiontest.ScopeFull, 1, nil
		})}, &sessiontest.SourceIdentity{Tree: "t1"}, false},
		{"whole narrowed run of this base", []sessiontest.Receipt{with(func(r *sessiontest.Receipt) {
			r.ShardCount, r.Invocations = 1, nil
		})}, &sessiontest.SourceIdentity{Tree: "t1"}, false},
		{"whole narrowed run of another base", []sessiontest.Receipt{with(func(r *sessiontest.Receipt) {
			r.Base, r.ShardCount, r.Invocations = nextCommit, 1, nil
		})}, &sessiontest.SourceIdentity{Tree: "t1"}, true},
		{"partial full run", []sessiontest.Receipt{with(func(r *sessiontest.Receipt) {
			r.Scope, r.ShardCount, r.Invocations, r.Incomplete = sessiontest.ScopeFull, 1, nil, []string{"go:m/b"}
		})}, &sessiontest.SourceIdentity{Tree: "t1"}, true},
		{"one shard of a full run", []sessiontest.Receipt{with(func(r *sessiontest.Receipt) {
			r.Scope, r.Invocations = sessiontest.ScopeFull, nil
		})}, &sessiontest.SourceIdentity{Tree: "t1"}, true},
		{"excluded", []sessiontest.Receipt{with(func(r *sessiontest.Receipt) {
			r.Scope, r.ShardCount, r.Invocations, r.Excluded = sessiontest.ScopeFull, 1, nil, []string{unit}
		})}, &sessiontest.SourceIdentity{Tree: "t1"}, true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := pendingUnits([]string{unit}, startCommit, test.receipts, test.current)[unit]; got != test.pending {
				t.Errorf("pending %v, want %v", got, test.pending)
			}
		})
	}
}

// TestAGTV1014ReportNamesOpenPaths flags the paths that select a test without a receipt and
// leaves out the ones whose tests passed.
func TestAGTV1014ReportNamesOpenPaths(t *testing.T) {
	b := newBench(t)
	b.store().Begin("s", startCommit, false)
	b.repository.changes.Paths = []string{"a/a.go", "b/b.go"}
	b.repository.plan.Tests = []Test{{Unit: "go:m/b", Name: "m/b", Path: "b/b.go"}, {Unit: "go:m/a", Name: "m/a", Path: "a/a.go"}}
	b.repository.pathUnits = map[string][]string{"a/a.go": {"go:m/a"}, "b/b.go": {"go:m/b"}}
	b.repository.receipts = []sessiontest.Receipt{passing("t1", "go:m/b")}
	_, text := decision(t, b.run(HostClaudeCode, "Stop", claudeStop))
	want := "corvint: 2 tests selected for 2 changed paths since 111111111111\n- m/a (no receipt)\n- m/b\nno receipt for this tree:\n- a/a.go\nrun: corvint test --base " + startCommit
	if text != want {
		t.Errorf("text %q", text)
	}
	if strings.Contains(text, "never ran") {
		t.Error("a missing receipt does not say the test never ran")
	}
	b.repository.receipts = append(b.repository.receipts, passing("t1", "go:m/a"))
	b.repository.changes.Digest = "d2"
	if _, text = decision(t, b.run(HostClaudeCode, "Stop", claudeStop)); !strings.Contains(text, "every selected test has a passing receipt for this tree") {
		t.Errorf("text %q", text)
	}
}

// TestAGTV1014UnprovenTree gives every test a passing receipt for the tree Git shows, then
// removes one reason to believe that tree is the whole of what changed. Both reports say which,
// and whether a passing run would clear the flag.
func TestAGTV1014UnprovenTree(t *testing.T) {
	full := passing("t1", "go:m/a")
	full.Scope, full.ShardCount = sessiontest.ScopeFull, 1
	tests := []struct {
		name  string
		start string
		plant func(*bench)
		// reason is empty when the receipt counts.
		reason string
		rerun  bool
	}{
		{"complete state", startCommit, func(*bench) {}, "", false},
		{"an edit Git does not show", startCommit, func(b *bench) {
			b.repository.changes.Outside = []string{"ignored.go"}
			b.repository.pathPlan = b.repository.plan
		}, ReasonPathOutsideDiff, false},
		{"an edit that was not kept", startCommit, func(b *bench) { b.store().Record("s", nil, true) }, ReasonPathsIncomplete, false},
		{"no start commit", "", func(*bench) {}, ReasonNoStartCommit, false},
		{"a file no receipt binds", startCommit, func(b *bench) {
			b.repository.receiptErr = &CodedError{Code: ReasonReceiptsNotAccountable}
		}, ReasonReceiptsNotAccountable, false},
		{"a tree without an identity", startCommit, func(b *bench) { b.repository.changes.Source = nil }, ReasonReceiptsNotAccountable, false},
		{"unreadable receipts", startCommit, func(b *bench) { b.repository.receiptErr = errors.New("planted") }, ReasonReceiptsUnreadable, true},
	}
	for _, test := range tests {
		for _, plan := range []string{"trusted", "unknown"} {
			t.Run(test.name+"/"+plan, func(t *testing.T) {
				b := newBench(t)
				b.store().Begin("s", test.start, false)
				b.repository.receipts = []sessiontest.Receipt{full}
				if plan == "unknown" {
					b.repository.plan.Full = "unowned-path"
				}
				test.plant(b)
				compaction := b.run(HostClaudeCode, "SessionStart", `{"session_id":"s","hook_event_name":"SessionStart","source":"compact"}`)
				_, text := decision(t, b.run(HostClaudeCode, "Stop", claudeStop))
				clean := test.reason == ""
				if passed := strings.Contains(text, "passing receipt for this tree"); passed != clean {
					t.Errorf("end of turn %q", text)
				}
				if quiet := compaction == "" || strings.Contains(compaction, "passing receipt for this tree"); quiet != clean {
					t.Errorf("after compaction %q", compaction)
				}
				if clean {
					return
				}
				why := "no receipt counts for this tree: " + meaning(test.reason) + " (reason: " + test.reason + ")"
				for _, report := range []string{text, compaction} {
					if !strings.Contains(report, why) || strings.Contains(report, "planted") {
						t.Errorf("the report does not say %q: %q", why, report)
					}
					if strings.Contains(report, "no receipt for this tree") || strings.Contains(report, "(no receipt)") {
						t.Errorf("the report says a run left no receipt: %q", report)
					}
					if rerun := !strings.Contains(report, "a passing run of the tests does not clear this"); rerun != test.rerun {
						t.Errorf("a run clears the flag: %v, want %v: %q", rerun, test.rerun, report)
					}
				}
			})
		}
	}
}

// TestAGTV1013PassedTestsDoNotHoldTheTurn ends a turn with every selected test passed, and with one
// reason after the other for which the turn is still held open.
func TestAGTV1013PassedTestsDoNotHoldTheTurn(t *testing.T) {
	full := passing("t1", "go:m/a")
	full.Scope, full.ShardCount = sessiontest.ScopeFull, 1
	tests := []struct {
		name  string
		plant func(*bench)
		block bool
		want  string
	}{
		{"every test passed", func(*bench) {}, false, "every selected test has a passing receipt for this tree"},
		{"one test without a receipt", func(b *bench) {
			b.repository.plan.Tests = append(b.repository.plan.Tests, Test{Unit: "go:m/b", Name: "m/b", Path: "a/a.go"})
		}, true, "- m/b (no receipt)"},
		{"a receipt of another tree", func(b *bench) { b.repository.receipts = []sessiontest.Receipt{passing("t2", "go:m/a")} }, true, "- m/a (no receipt)"},
		{"no receipt counts", func(b *bench) {
			b.repository.receiptErr = &CodedError{Code: ReasonReceiptsNotAccountable}
		}, true, "(no receipt counts)"},
		{"no test selected", func(b *bench) { b.repository.plan.Tests = nil }, true, "0 tests selected"},
		{"unknown", func(b *bench) {
			b.repository.plan.Full, b.repository.receipts = "unowned-path", []sessiontest.Receipt{full}
		}, true, "UNKNOWN, run all"},
	}
	for _, host := range []string{HostClaudeCode, HostCodex} {
		for _, test := range tests {
			t.Run(host+"/"+test.name, func(t *testing.T) {
				b := newBench(t)
				b.store().Begin("s", startCommit, false)
				b.repository.receipts = []sessiontest.Receipt{passing("t1", "go:m/a")}
				test.plant(b)
				if block, text := decision(t, b.run(host, "Stop", claudeStop)); block != test.block || !strings.Contains(text, test.want) {
					t.Errorf("block %v, text %q", block, text)
				}
			})
		}
	}
}

// TestAGTV1014IgnoredFilesAreNamed has a tree with ignored files. Every report that counts a
// receipt says once that they were not checked, and no other report does.
func TestAGTV1014IgnoredFilesAreNamed(t *testing.T) {
	both := passing("t1", "go:m/a")
	both.Invocations = append(both.Invocations, passing("t1", "go:m/b").Invocations...)
	full := both
	full.Scope, full.ShardCount = sessiontest.ScopeFull, 1
	const compact = `{"session_id":"s","hook_event_name":"SessionStart","source":"compact"}`
	tests := []struct {
		name     string
		receipts []sessiontest.Receipt
		full     string
		// stop and compaction say whether the report names the ignored files.
		stop, compaction bool
	}{
		{"every test passed", []sessiontest.Receipt{both}, "", true, false},
		{"one test passed", []sessiontest.Receipt{passing("t1", "go:m/a")}, "", true, true},
		{"no receipt", nil, "", false, false},
		{"unknown after a full run", []sessiontest.Receipt{full}, "unowned-path", true, false},
		{"unknown", nil, "unowned-path", false, false},
	}
	for _, test := range tests {
		for _, ignored := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/%v", test.name, ignored), func(t *testing.T) {
				b := newBench(t)
				b.store().Begin("s", startCommit, false)
				b.repository.plan = Plan{Full: test.full, Tests: []Test{{Unit: "go:m/a", Name: "m/a", Path: "a/a.go"}, {Unit: "go:m/b", Name: "m/b", Path: "a/a.go"}}}
				b.repository.receipts, b.repository.ignored = test.receipts, ignored
				compaction := b.run(HostClaudeCode, "SessionStart", compact)
				_, stop := decision(t, b.run(HostClaudeCode, "Stop", claudeStop))
				count := func(text string) int { return strings.Count(text, "\n"+ignoredText) }
				want := func(named bool) int {
					if named && ignored {
						return 1
					}
					return 0
				}
				if count(stop) != want(test.stop) || count(compaction) != want(test.compaction) {
					t.Errorf("end of turn %q, after compaction %q", stop, compaction)
				}
			})
		}
	}
}

// TestAGTV1014UnknownCountsFullRuns has a passing receipt of a narrowed run for this very tree.
// An UNKNOWN report asks for all tests, so it says that a full run is what is missing.
func TestAGTV1014UnknownCountsFullRuns(t *testing.T) {
	b := newBench(t)
	b.store().Begin("s", startCommit, false)
	b.repository.receipts = []sessiontest.Receipt{passing("t1", "go:m/a")}
	b.repository.plan.Full = "unowned-path"
	_, text := decision(t, b.run(HostClaudeCode, "Stop", claudeStop))
	if !strings.HasSuffix(text, "\nno receipt of a full run for this tree:\n- a/a.go") {
		t.Errorf("text %q", text)
	}
}
