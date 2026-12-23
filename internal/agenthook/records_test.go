// SPDX-License-Identifier: Apache-2.0

package agenthook

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Beamfall/corvint/internal/runevidence"
	"github.com/Beamfall/corvint/internal/sessiontest"
)

const claudeCompact = `{"session_id":"s","hook_event_name":"SessionStart","source":"compact"}`

// changed returns receipt after change.
func changed(receipt sessiontest.Receipt, change func(*sessiontest.Receipt)) sessiontest.Receipt {
	change(&receipt)
	return receipt
}

// incomplete is a receipt of the unit's pass that names reason.
func incomplete(unit, reason string) sessiontest.Receipt {
	return changed(ran(unit, sessiontest.OutcomePass), func(r *sessiontest.Receipt) {
		r.Incomplete, r.Result = []string{reason}, sessiontest.ResultIncomplete
	})
}

// TestAGTV1013QuietReportKeepsTheBlock ends several turns on one tree (V1-5840). A report that
// every selected test passed is printed once and leaves the one block of the tree for a later
// failure.
func TestAGTV1013QuietReportKeepsTheBlock(t *testing.T) {
	pass, fail := ran("go:m/a", sessiontest.OutcomePass), ran("go:m/a", sessiontest.OutcomeFail)
	const quiet, block, silent = "quiet", "block", "silent"
	tests := []struct {
		name string
		runs []sessiontest.Receipt
		want []string
	}{
		{"pass, fail, fail", []sessiontest.Receipt{pass, fail, fail}, []string{quiet, block, silent}},
		{"pass, pass, fail", []sessiontest.Receipt{pass, pass, fail}, []string{quiet, silent, block}},
		{"fail, pass, fail", []sessiontest.Receipt{fail, pass, fail}, []string{block, silent, silent}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			b := newBench(t)
			b.store().Begin("s", startCommit, false)
			for index, receipt := range test.runs {
				b.repository.receipts = append(b.repository.receipts, receipt)
				output, got := b.run(HostClaudeCode, "Stop", claudeStop), silent
				if output != "" {
					got = quiet
					if blocked, _ := decision(t, output); blocked {
						got = block
					}
				}
				if got != test.want[index] {
					t.Errorf("turn %d is %s, want %s: %q", index+1, got, test.want[index], output)
				}
			}
		})
	}
	t.Run("a continued turn", func(t *testing.T) {
		b := newBench(t)
		b.store().Begin("s", startCommit, false)
		b.repository.receipts = []sessiontest.Receipt{fail}
		if output := b.run(HostClaudeCode, "Stop", `{"session_id":"s","hook_event_name":"Stop","stop_hook_active":true}`); output != "" {
			t.Errorf("printed %q", output)
		}
		if block, _ := decision(t, b.run(HostClaudeCode, "Stop", claudeStop)); !block {
			t.Error("the continued turn used up the block")
		}
	})
	t.Run("a repeated pass records nothing", func(t *testing.T) {
		b := newBench(t)
		b.store().Begin("s", startCommit, false)
		b.repository.receipts = []sessiontest.Receipt{pass}
		b.run(HostClaudeCode, "Stop", claudeStop)
		before, err := os.ReadFile(b.store().file("s"))
		if err != nil {
			t.Fatal(err)
		}
		b.run(HostClaudeCode, "Stop", claudeStop)
		if after, err := os.ReadFile(b.store().file("s")); err != nil || !bytes.Equal(before, after) {
			t.Errorf("the state grew from %d to %d bytes: %v", len(before), len(after), err)
		}
	})
	t.Run("a slow plan after a pass", func(t *testing.T) {
		b := newBench(t)
		b.store().Begin("s", startCommit, false)
		b.repository.receipts = []sessiontest.Receipt{pass}
		b.run(HostClaudeCode, "Stop", claudeStop)
		b.budget = func(Kind) time.Duration { return 700 * time.Millisecond }
		release := make(chan struct{})
		defer close(release)
		b.repository.beforePlan = func(context.Context) { <-release }
		if block, text := decision(t, b.run(HostClaudeCode, "Stop", claudeStop)); !block || !strings.Contains(text, "(reason: timeout)") {
			t.Errorf("block %v, text %q", block, text)
		}
		if again := b.run(HostClaudeCode, "Stop", claudeStop); again != "" {
			t.Errorf("the same tree holds the turn again: %q", again)
		}
	})
}

// TestAGTV1013ConcurrentMixedStops ends one turn in eight processes at once, of which half see a
// newer failure. One of them holds the turn, and the pass is reported once at most.
func TestAGTV1013ConcurrentMixedStops(t *testing.T) {
	b := newBench(t)
	b.store().Begin("s", startCommit, false)
	outputs := make([]string, 8)
	var group, loaded sync.WaitGroup
	loaded.Add(len(outputs))
	for index := range outputs {
		group.Go(func() {
			repository := *b.repository
			// Each of them has read the session state before the first one records a report.
			repository.beforePlan = func(context.Context) { loaded.Done(); loaded.Wait() }
			repository.receipts = []sessiontest.Receipt{ran("go:m/a", sessiontest.OutcomePass)}
			if index%2 == 0 {
				repository.receipts = append(repository.receipts, ran("go:m/a", sessiontest.OutcomeFail))
			}
			runner := b.runner()
			runner.Open = func(context.Context, string) (Repository, error) { return &repository, nil }
			var output strings.Builder
			runner.Run(t.Context(), Request{Host: HostClaudeCode, Event: "Stop"}, strings.NewReader(claudeStop), &output)
			outputs[index] = output.String()
		})
	}
	group.Wait()
	blocks, reports := 0, 0
	for _, output := range outputs {
		if output == "" {
			continue
		}
		if block, _ := decision(t, output); block {
			blocks++
		} else {
			reports++
		}
	}
	if blocks != 1 || reports > 1 {
		t.Errorf("%d blocks and %d reports, want 1 and at most 1", blocks, reports)
	}
}

// TestAGTV1014RunsThatProveNoPass gives the selected unit a receipt whose passing outcome, or whose
// silence, is no pass (V1-5840).
func TestAGTV1014RunsThatProveNoPass(t *testing.T) {
	const unit, web = "go:m/a", "typescript:vitest:web/w.test.ts"
	pass := ran(unit, sessiontest.OutcomePass)
	exit := func(receipt sessiontest.Receipt, adapter string) sessiontest.Receipt {
		return changed(receipt, func(r *sessiontest.Receipt) {
			r.Result, r.Invocations[0].Exit, r.Invocations[0].Adapter = sessiontest.ResultFail, 1, adapter
		})
	}
	narrowed := func(outcome, slice string) sessiontest.Receipt {
		return changed(ran(unit, outcome), func(r *sessiontest.Receipt) {
			r.Invocations[0].Outcomes[0].Slice, r.LineNarrowed = slice, []string{unit + ": no test runs a changed line"}
		})
	}
	drift := "source drift after the last adapter launch"
	tests := []struct {
		name           string
		unit           string
		receipts       []sessiontest.Receipt
		pending, unrun bool
	}{
		{"source drift, whole", unit, []sessiontest.Receipt{incomplete(unit, drift)}, true, false},
		{"source drift, selected", unit, []sessiontest.Receipt{changed(incomplete(unit, drift), func(r *sessiontest.Receipt) {
			r.Invocations[0].Outcomes[0].Slice = sessiontest.SliceSelected
		})}, true, false},
		{"source drift, watch", unit, []sessiontest.Receipt{changed(incomplete(unit, "source drift after the last run"), func(r *sessiontest.Receipt) {
			r.Tool = sessiontest.ToolWatch
		})}, true, false},
		{"source identity unavailable", unit, []sessiontest.Receipt{incomplete(unit, "source identity unavailable (git)")}, true, false},
		{"a pass, then source drift", unit, []sessiontest.Receipt{pass, incomplete(unit, drift)}, false, false},
		{"a pass, then a failure with source drift", unit, []sessiontest.Receipt{pass, changed(incomplete(unit, drift), func(r *sessiontest.Receipt) {
			r.Invocations[0].Outcomes[0].Outcome = sessiontest.OutcomeFail
		})}, true, false},
		{"another incomplete reason", unit, []sessiontest.Receipt{incomplete(unit, "go:m/b: did not run")}, false, false},
		{"line index leaves its tests out", unit, []sessiontest.Receipt{narrowed(sessiontest.OutcomePass, sessiontest.SliceSelected)}, true, true},
		{"line index leaves tests out after a pass", unit, []sessiontest.Receipt{pass, narrowed(sessiontest.OutcomePass, sessiontest.SliceSelected)}, true, true},
		{"line index leaves tests out, one fails", unit, []sessiontest.Receipt{narrowed(sessiontest.OutcomeFail, sessiontest.SliceSelected)}, true, false},
		{"line index narrows another unit", unit, []sessiontest.Receipt{changed(pass, func(r *sessiontest.Receipt) { r.LineNarrowed = []string{unit + "b: x"} })}, false, false},
		{"outcomes too large to store", unit, []sessiontest.Receipt{pass, changed(incomplete(unit, sessiontestDropped()), func(r *sessiontest.Receipt) {
			r.Invocations[0].Outcomes = nil
		})}, true, false},
		{"outcomes too large to store, then a pass", unit, []sessiontest.Receipt{changed(incomplete(unit, sessiontestDropped()), func(r *sessiontest.Receipt) {
			r.Invocations[0].Outcomes = nil
		}), pass}, false, false},
		{"a failed command without an outcome", unit, []sessiontest.Receipt{pass, changed(ran("go:m/b", sessiontest.OutcomeFail), func(r *sessiontest.Receipt) {
			r.Invocations[0].Outcomes = nil
		})}, true, false},
		{"an exit code no outcome explains", web, []sessiontest.Receipt{exit(ran("vitest:web/w.test.ts", sessiontest.OutcomePass), "")}, true, false},
		{"a pass, then an exit code no outcome explains", web, []sessiontest.Receipt{ran("declared:typescript", sessiontest.OutcomePass), exit(ran("vitest:web/w.test.ts", sessiontest.OutcomePass), "")}, true, false},
		{"an exit code another package explains", unit, []sessiontest.Receipt{exit(ran(unit, sessiontest.OutcomePass, "go:m/b", sessiontest.OutcomeFail), sessiontest.AdapterGo)}, false, false},
		{"an exit code a package that did not run explains", unit, []sessiontest.Receipt{exit(ran(unit, sessiontest.OutcomePass, "go:m/b", sessiontest.OutcomeNotRun), sessiontest.AdapterGo)}, false, false},
		{"an exit code beside a file that did not run", web, []sessiontest.Receipt{exit(ran("vitest:web/w.test.ts", sessiontest.OutcomePass, "vitest:web/x.test.ts", sessiontest.OutcomeNotRun), "")}, true, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			pending, unrun, damaged := pendingUnits([]string{test.unit}, startCommit, intact(test.receipts...), &sessiontest.SourceIdentity{Tree: "t1"})
			if pending[test.unit] != test.pending || unrun[test.unit] != test.unrun || damaged {
				t.Errorf("pending %v, not run %v, damaged %v, want %v, %v, false", pending[test.unit], unrun[test.unit], damaged, test.pending, test.unrun)
			}
		})
	}
}

// sessiontestDropped is the reason of a receipt that was stored without its outcomes.
func sessiontestDropped() string {
	return fmt.Sprintf("the receipt exceeded %d bytes; argv and outcomes dropped", sessiontest.MaxDocumentBytes)
}

// TestAGTV1014DamagedRecords puts a record that cannot be read beside a pass (RVD-V1-010, V1-5840).
func TestAGTV1014DamagedRecords(t *testing.T) {
	const unit = "go:m/a"
	pass := Record{Receipt: ran(unit, sessiontest.OutcomePass)}
	damaged := func(tree string, held ...string) Record {
		return Record{Damaged: true, Tree: tree, Holds: holder(held, nil)}
	}
	contract := func(held ...string) Record {
		return Record{Damaged: true, Tree: "t1", Holds: holder(held, func(string) (string, bool) { return "a", true })}
	}
	tests := []struct {
		name             string
		records          []Record
		pending, damaged bool
	}{
		{"after a pass", []Record{pass, damaged("t1")}, true, true},
		{"of an unknown tree", []Record{pass, damaged("")}, true, true},
		{"of another tree", []Record{pass, damaged("t2")}, false, false},
		{"before a pass", []Record{damaged("t1"), pass}, false, false},
		{"before a failure", []Record{damaged("t1"), {Receipt: ran(unit, sessiontest.OutcomeFail)}}, true, false},
		{"of this unit", []Record{pass, contract("go:a")}, true, true},
		{"of another unit", []Record{pass, contract("go:b", "vitest:web/w.test.ts")}, false, false},
		{"before a pass with source drift", []Record{damaged("t1"), {Receipt: incomplete(unit, "source drift")}}, true, true},
		{"without any other record", []Record{damaged("t1")}, true, true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			pending, unrun, damaged := pendingUnits([]string{unit, "driver:make:Makefile#check"}, startCommit, test.records, &sessiontest.SourceIdentity{Tree: "t1"})
			if pending[unit] != test.pending || damaged != test.damaged || unrun[unit] {
				t.Errorf("pending %v, damaged %v, not run %v, want %v, %v, false", pending[unit], damaged, unrun[unit], test.pending, test.damaged)
			}
		})
	}
	const reason = "(reason: " + ReasonRunEvidenceCorrupt + ")"
	t.Run("the report names it", func(t *testing.T) {
		b := newBench(t)
		b.store().Begin("s", startCommit, false)
		b.repository.records = []Record{pass, damaged("t1")}
		compaction := b.run(HostClaudeCode, "SessionStart", claudeCompact)
		block, text := decision(t, b.run(HostClaudeCode, "Stop", claudeStop))
		if !block || !strings.Contains(text, "\n- m/a (no receipt)\n") || strings.Count(text, reason) != 1 || strings.Count(compaction, reason) != 1 {
			t.Errorf("block %v, text %q, after compaction %q", block, text, compaction)
		}
		b.repository.records = append(b.repository.records, pass)
		b.repository.changes.Digest = "d2"
		if block, text := decision(t, b.run(HostClaudeCode, "Stop", claudeStop)); block || strings.Contains(text, reason) {
			t.Errorf("a newer pass does not clear it: block %v, text %q", block, text)
		}
	})
	t.Run("an unknown selection", func(t *testing.T) {
		full := pass
		full.Receipt.Scope = sessiontest.ScopeFull
		for _, newer := range []bool{true, false} {
			b := newBench(t)
			b.store().Begin("s", startCommit, false)
			b.repository.plan.Full = "unowned-path"
			b.repository.records = []Record{damaged("t1"), full}
			if newer {
				b.repository.records = []Record{full, damaged("t1")}
			}
			compaction := b.run(HostClaudeCode, "SessionStart", claudeCompact)
			_, text := decision(t, b.run(HostClaudeCode, "Stop", claudeStop))
			for _, report := range []string{compaction, text} {
				if strings.Contains(report, fullRunText) == newer || strings.Contains(report, reason) != newer {
					t.Errorf("newer %v: %q", newer, report)
				}
			}
		}
	})
}

// TestAGTV1014DecodeRecords gives every state of a run evidence store its place in the write order.
func TestAGTV1014DecodeRecords(t *testing.T) {
	const receipt = runevidence.ProfileReceipt
	entry := func(id, profile string) runevidence.Entry {
		return runevidence.Entry{ID: id, Profile: profile, Tree: "t-" + id, Tests: []string{"go:" + id}}
	}
	line := func(entry runevidence.Entry) string {
		data, err := json.Marshal(entry)
		if err != nil {
			t.Fatal(err)
		}
		return string(data) + "\n"
	}
	stored := func(id, profile, data string) runevidence.Record {
		return runevidence.Record{Entry: entry(id, profile), Data: []byte(data)}
	}
	first, second := stored("a", receipt, `{"tool":"a"}`), stored("b", receipt, `{"tool":"b"}`)
	list := line(entry("a", receipt)) + line(entry("b", receipt))
	// A damaged record is written as its tree and whether it holds go:a and go:b.
	tests := []struct {
		name     string
		log      string
		snapshot runevidence.Snapshot
		want     string
	}{
		{"intact", list, runevidence.Snapshot{Records: []runevidence.Record{first, second}}, "a b"},
		{"damaged, older", list, runevidence.Snapshot{Records: []runevidence.Record{second}, Corrupt: []runevidence.Corrupt{{ID: "a", Tests: []string{"go:a"}}}}, "[t-a true false] b"},
		{"damaged, newer", list, runevidence.Snapshot{Records: []runevidence.Record{first}, Corrupt: []runevidence.Corrupt{{ID: "b", Tests: []string{"go:b"}}}}, "a [t-b false true]"},
		{"gone or past the read bounds", list, runevidence.Snapshot{Records: []runevidence.Record{first}}, "a [t-b false true]"},
		{"not a receipt", list, runevidence.Snapshot{Records: []runevidence.Record{first, stored("b", receipt, `{`)}}, "a [t-b false true]"},
		{"an ingested report", line(entry("r", "junit")) + line(entry("g", "junit")) + list, runevidence.Snapshot{Records: []runevidence.Record{stored("r", "junit", `<`), first, second}}, "a b"},
		{"last line cut", list[:len(list)-9], runevidence.Snapshot{Records: []runevidence.Record{first}}, "a [ true true]"},
		{"stored after the log was read", line(entry("a", receipt)), runevidence.Snapshot{Records: []runevidence.Record{first, second}}, "a b"},
		{"damaged without a log", "", runevidence.Snapshot{Records: []runevidence.Record{first}, Corrupt: []runevidence.Corrupt{{ID: "b", Tests: []string{"go:b"}}}}, "a [ false true]"},
		{"damaged and names no test", "", runevidence.Snapshot{Records: []runevidence.Record{first}, Corrupt: []runevidence.Corrupt{{ID: "b"}}}, "a [ true true]"},
		{"log unreadable", "x\n" + list, runevidence.Snapshot{LogUnreadable: true, Records: []runevidence.Record{first, second}}, "a b [ true true]"},
		{"empty", "", runevidence.Snapshot{}, ""},
	}
	goDir := func(path string) (string, bool) { return path, true }
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var got []string
			for _, record := range DecodeRecords([]byte(test.log), test.snapshot, goDir) {
				if !record.Damaged {
					got = append(got, record.Receipt.Tool)
					continue
				}
				holds := func(unit string) bool { return record.Holds == nil || record.Holds(unit) }
				got = append(got, fmt.Sprintf("[%s %v %v]", record.Tree, holds("go:a"), holds("go:b")))
			}
			if text := strings.Join(got, " "); text != test.want {
				t.Errorf("records %q, want %q", text, test.want)
			}
		})
	}
}
