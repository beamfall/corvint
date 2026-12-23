// SPDX-License-Identifier: Apache-2.0

package reviewcheck

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

const testBase, testHead = "1111111111111111111111111111111111111111", "2222222222222222222222222222222222222222"

// observed is every required input, observed, with docs left out of the request.
func observed() []Input {
	return []Input{{Kind: InputPlan, State: StateObserved}, {Kind: InputChecks, State: StateObserved}, {Kind: InputReceipts, State: StateObserved},
		{Kind: InputReceipt, Path: "a.json", State: StateObserved}, {Kind: InputFlows, State: StateObserved}, {Kind: InputInventory, State: StateObserved},
		{Kind: InputDocs, State: StateNotObserved, Reason: "not-requested"}}
}

func body(t *testing.T, inputs []Input, kinds ...string) Body {
	t.Helper()
	findings := []Finding{}
	for i, kind := range kinds {
		findings = append(findings, Finding{Kind: kind, Subject: fmt.Sprint(i), Reason: "r"})
	}
	return New(testBase, testHead, inputs, findings, 1, 1)
}

// RVE-V1-007: every required input observed and no counted finding is the only way to CLEAN.
func TestRVEV1007Verdict(t *testing.T) {
	if b := body(t, observed()); b.Verdict != VerdictClean || b.Exit() != ExitClean {
		t.Fatalf("complete evidence: %+v", b)
	}
	for _, kind := range []string{FindingSelectedNotRun, FindingUntestedVariation, FindingUnassignedE2E, FindingCriterion, "a-later-kind"} {
		if b := body(t, observed(), kind); b.Verdict != VerdictFindings || b.Exit() != ExitFindings || b.Findings[0].Advisory {
			t.Errorf("%s: %+v", kind, b)
		}
	}
	// RVE-V1-005: stale docs are listed and never change the verdict.
	if b := body(t, observed(), FindingStaleDocs); b.Verdict != VerdictClean || len(b.Findings) != 1 || !b.Findings[0].Advisory {
		t.Errorf("stale docs: %+v", b)
	}
	// A counted finding the list lost still counts.
	if got := verdict(Body{Inputs: observed(), Totals: Totals{Findings: map[string]int{FindingSelectedNotRun: 1}}}); got != VerdictFindings {
		t.Errorf("counted finding out of the list: %s", got)
	}
	for i, input := range observed() {
		if input.Kind == InputDocs {
			continue
		}
		for _, state := range []string{StateNotObserved, "", "LATER"} {
			inputs := observed()
			inputs[i].State = state
			if b := body(t, inputs, FindingSelectedNotRun); b.Verdict != VerdictIncomplete || b.Exit() != ExitIncomplete || len(b.Findings) != 1 {
				t.Errorf("%s %q: %+v", input.Kind, state, b)
			}
		}
		if input.Kind == InputReceipt {
			continue
		}
		inputs := observed()
		inputs[i].State = StateNotCounted
		if b := body(t, inputs); b.Verdict != VerdictIncomplete {
			t.Errorf("%s NOT_COUNTED: %s", input.Kind, b.Verdict)
		}
		if b := body(t, slices.Delete(observed(), i, i+1)); b.Verdict != VerdictIncomplete {
			t.Errorf("no %s input: %s", input.Kind, b.Verdict)
		}
	}
	if b := body(t, append(observed(), Input{Kind: InputCriteria, State: StateNotObserved})); b.Verdict != VerdictIncomplete {
		t.Errorf("criteria: %s", b.Verdict)
	}
	if b := body(t, append(observed(), Input{Kind: InputReceipt, State: StateNotCounted})); b.Verdict != VerdictClean {
		t.Errorf("a foreign receipt beside a counted one: %s", b.Verdict)
	}
	if b := New(testBase, testHead, observed(), nil, 2, 1); b.Verdict != VerdictIncomplete {
		t.Errorf("a selected unit neither passed nor listed: %s", b.Verdict)
	}
	if b := (Body{Verdict: "FINE"}); b.Exit() != ExitIncomplete {
		t.Errorf("unknown verdict exits %d", b.Exit())
	}
}

// RVE-V1-007: the bound drops advisory findings first, and the totals keep what it drops.
func TestRVEV1007FindingBound(t *testing.T) {
	kinds := slices.Repeat([]string{FindingStaleDocs}, MaxFindings+1)
	b := body(t, observed(), append(kinds, FindingSelectedNotRun)...)
	if !b.Truncated || len(b.Findings) != MaxFindings || b.Findings[0].Kind != FindingSelectedNotRun || b.Verdict != VerdictFindings || b.Totals.Findings[FindingStaleDocs] != MaxFindings+1 {
		t.Fatalf("truncated %v, %d listed, first %+v, %s, totals %v", b.Truncated, len(b.Findings), b.Findings[0], b.Verdict, b.Totals.Findings)
	}
	if reading, err := Consume(encoded(t, b), Use{OptIn: true}); err != nil || !reading.Blocks {
		t.Fatalf("truncated body: blocks %v, %v", reading.Blocks, err)
	}
}

func encoded(t *testing.T, b Body) []byte {
	t.Helper()
	raw, err := Encode(b)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// RVE-V1-008, RVE-V1-009: a consumer is advisory unless it opts in, and is never release-blocking.
func TestRVEV1008Consumer(t *testing.T) {
	missing := observed()
	missing[2] = Input{Kind: InputReceipts, State: StateNotObserved, Reason: "no-receipt"}
	for name, test := range map[string]struct {
		body   Body
		blocks bool
	}{
		"clean":      {body(t, observed()), false},
		"findings":   {body(t, observed(), FindingSelectedNotRun), true},
		"incomplete": {body(t, missing), true},
		"stale docs": {body(t, observed(), FindingStaleDocs), true},
	} {
		raw := encoded(t, test.body)
		advisory, err := Consume(raw, Use{})
		if err != nil || advisory.Blocks || len(advisory.Digest) != 64 {
			t.Errorf("%s, default: %+v %v", name, advisory, err)
		}
		strict, err := Consume(raw, Use{OptIn: true})
		if err != nil || strict.Blocks != test.blocks || strict.Digest != advisory.Digest {
			t.Errorf("%s, opt-in: blocks %v %v", name, strict.Blocks, err)
		}
		if _, err := Consume(raw, Use{OptIn: true, ReleaseBlocking: true}); !errors.Is(err, ErrReleaseBlocking) {
			t.Errorf("%s, release-blocking: %v", name, err)
		}
	}
}

// RVE-V1-008: a consumer refuses bytes that are not the one body the check wrote.
func TestRVEV1008ConsumerRefusesOtherBytes(t *testing.T) {
	raw := encoded(t, body(t, observed(), FindingSelectedNotRun))
	replace := func(old, new string) []byte {
		if !bytes.Contains(raw, []byte(old)) {
			t.Fatalf("no %s in %s", old, raw)
		}
		return bytes.Replace(raw, []byte(old), []byte(new), 1)
	}
	for name, raw := range map[string][]byte{
		"empty":            nil,
		"not JSON":         []byte("CLEAN\n"),
		"verdict changed":  replace(`"verdict":"FINDINGS"`, `"verdict":"CLEAN"`),
		"finding removed":  replace(`{"kind":"selected-not-run","reason":"r","subject":"0"}`, ``),
		"finding count":    replace(`"selected-not-run":1`, `"selected-not-run":2`),
		"other profile":    replace(Profile, "corvint-review-check/1"),
		"not preview":      replace(`"preview":true`, `"preview":false`),
		"not advisory":     replace(`"advisory":true`, `"advisory":false`),
		"unknown member":   replace(`"preview":true`, `"preview":true,"probably":true`),
		"duplicate member": replace(`"verdict":"FINDINGS"`, `"verdict":"FINDINGS","verdict":"FINDINGS"`),
		"no final newline": bytes.TrimSpace(raw),
		"trailing data":    append(slices.Clone(raw), []byte("{}")...),
		"oversize":         append(slices.Clone(raw), []byte(strings.Repeat(" ", MaxBodyBytes))...),
	} {
		if reading, err := Consume(raw, Use{}); err == nil {
			t.Errorf("%s: read as %s", name, reading.Body.Verdict)
		}
	}
}
