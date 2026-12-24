// SPDX-License-Identifier: Apache-2.0

// Package reviewcheck is the corvint-review-check/0 body of `corvint review` (change
// review-evidence-check): its members, the one verdict rule and the one way a consumer reads it.
// It computes nothing about a repository; cmd/corvint fills the body.
package reviewcheck

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/Beamfall/corvint/internal/gokernel"
)

// Profile names the body.
const Profile = "corvint-review-check/0"

// The verdicts and their exit codes (RVE-V1-007).
const (
	VerdictClean      = "CLEAN"
	VerdictFindings   = "FINDINGS"
	VerdictIncomplete = "INCOMPLETE"

	ExitClean      = 0
	ExitFindings   = 1
	ExitIncomplete = 3
)

// The input states. NOT_COUNTED is one receipt that says nothing about the head tree (another
// tree, a dirty source): it neither proves nor blocks anything, because the receipts input says
// whether any receipt counted.
const (
	StateObserved    = "OBSERVED"
	StateNotObserved = "NOT_OBSERVED"
	StateNotCounted  = "NOT_COUNTED"
)

// The input kinds. Plan, Checks, Receipts, Flows and Inventory are in every body.
const (
	InputPlan      = "plan"
	InputChecks    = "checks"
	InputReceipts  = "receipts"
	InputReceipt   = "receipt"
	InputFlows     = "flows"
	InputInventory = "inventory"
	InputDocs      = "docs"
	InputCriteria  = "criteria"
)

// The finding kinds (RVE-V1-002 to RVE-V1-006).
const (
	FindingSelectedNotRun    = "selected-not-run"
	FindingUntestedVariation = "untested-variation"
	FindingUnassignedE2E     = "unassigned-e2e"
	FindingStaleDocs         = "stale-docs"
	FindingCriterion         = "criterion-without-evidence"
)

// MaxFindings bounds the listed findings; the totals count every one.
const MaxFindings = 4096

// MaxBodyBytes bounds a body a consumer reads.
const MaxBodyBytes = 16 << 20

// Input is one input the check looked at.
type Input struct {
	Kind   string `json:"kind"`
	Path   string `json:"path,omitempty"`
	Reason string `json:"reason,omitempty"`
	State  string `json:"state"`
}

// Finding is one gap. Advisory is true exactly for stale-docs, which never changes the verdict
// (RVE-V1-005).
type Finding struct {
	Advisory bool   `json:"advisory,omitempty"`
	Evidence string `json:"evidence,omitempty"`
	Kind     string `json:"kind"`
	Reason   string `json:"reason"`
	Subject  string `json:"subject"`
}

// Totals count the whole answer, dropped findings included. Selected and Passed count the units of
// the recomputed plan.
type Totals struct {
	Findings map[string]int `json:"findings"`
	Passed   int            `json:"passed"`
	Selected int            `json:"selected"`
}

// Body is the corvint-review-check/0 document. Advisory and Preview are always true.
type Body struct {
	Advisory  bool      `json:"advisory"`
	Base      string    `json:"base"`
	Findings  []Finding `json:"findings"`
	Head      string    `json:"head"`
	Inputs    []Input   `json:"inputs"`
	Preview   bool      `json:"preview"`
	Profile   string    `json:"profile"`
	Totals    Totals    `json:"totals"`
	Truncated bool      `json:"truncated"`
	Verdict   string    `json:"verdict"`
}

// New orders and bounds what the check found and sets the verdict. Findings that count towards the
// verdict come first, so the bound never drops one in favour of an advisory one.
func New(base, head string, inputs []Input, findings []Finding, selected, passed int) Body {
	body := Body{Advisory: true, Preview: true, Profile: Profile, Base: base, Head: head, Inputs: slices.Clone(inputs), Findings: []Finding{},
		Totals: Totals{Findings: map[string]int{}, Selected: selected, Passed: passed}}
	all := slices.Clone(findings)
	for i := range all {
		all[i].Advisory = all[i].Kind == FindingStaleDocs
	}
	slices.SortFunc(all, func(a, b Finding) int {
		if a.Advisory != b.Advisory {
			if b.Advisory {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Subject, b.Subject), cmp.Compare(a.Reason, b.Reason), cmp.Compare(a.Evidence, b.Evidence))
	})
	for _, finding := range slices.Compact(all) {
		body.Totals.Findings[finding.Kind]++
		if len(body.Findings) == MaxFindings {
			body.Truncated = true
			continue
		}
		body.Findings = append(body.Findings, finding)
	}
	body.Verdict = verdict(body)
	return body
}

// verdict is the one rule of RVE-V1-007. Anything it does not recognise is INCOMPLETE: a missing
// input kind, an unknown state and an unknown finding kind never read as clean.
func verdict(body Body) string {
	seen := map[string]bool{}
	for _, input := range body.Inputs {
		seen[input.Kind] = true
		if input.Kind == InputDocs || input.State == StateObserved || (input.Kind == InputReceipt && input.State == StateNotCounted) {
			continue
		}
		return VerdictIncomplete
	}
	for _, kind := range []string{InputPlan, InputChecks, InputReceipts, InputFlows, InputInventory} {
		if !seen[kind] {
			return VerdictIncomplete
		}
	}
	for kind, count := range body.Totals.Findings {
		if kind != FindingStaleDocs && count != 0 {
			return VerdictFindings
		}
	}
	for _, finding := range body.Findings {
		if finding.Kind != FindingStaleDocs {
			return VerdictFindings
		}
	}
	if body.Totals.Passed != body.Totals.Selected {
		return VerdictIncomplete
	}
	return VerdictClean
}

// totalsMatch reports whether the totals count exactly the listed findings, or at least those when
// the list is truncated.
func totalsMatch(body Body) bool {
	listed, dropped := map[string]int{}, 0
	for _, finding := range body.Findings {
		listed[finding.Kind]++
	}
	for kind, count := range body.Totals.Findings {
		if count < max(1, listed[kind]) {
			return false
		}
		dropped += count - listed[kind]
		delete(listed, kind)
	}
	return len(listed) == 0 && (dropped > 0) == body.Truncated
}

// Exit is the verdict's exit code; anything unknown exits as INCOMPLETE.
func (b Body) Exit() int {
	switch b.Verdict {
	case VerdictClean:
		return ExitClean
	case VerdictFindings:
		return ExitFindings
	}
	return ExitIncomplete
}

// Encode is the body's canonical bytes with a final newline.
func Encode(body Body) ([]byte, error) {
	raw, err := gokernel.CanonicalJSON(body)
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}

// Use is how a consumer is configured. The zero value is the default: advisory.
type Use struct {
	// OptIn makes any verdict but CLEAN block, and stale-docs findings with it (RVE-V1-005,
	// RVE-V1-008).
	OptIn bool
	// ReleaseBlocking says the consumer is a release gate or a release-blocking report. It is
	// refused: such a consumer reads `corvint affected` and the receipt (RVE-V1-009).
	ReleaseBlocking bool
}

// ErrReleaseBlocking refuses a release-blocking consumer.
var ErrReleaseBlocking = errors.New("corvint review is a preview and may not be required by a release-blocking gate or report; read corvint affected and the receipt instead")

// Reading is what a consumer stores and acts on.
type Reading struct {
	Body   Body
	Digest string // sha256 of the body's bytes
	Blocks bool   // always false without the opt-in
}

// Consume is the one reader of a body for a consumer (RVE-V1-008). It refuses bytes that are not
// one canonical body, and a body whose verdict its own inputs and findings do not give, so a
// consumer never reports a verdict the check did not reach.
func Consume(raw []byte, use Use) (Reading, error) {
	if use.ReleaseBlocking {
		return Reading{}, ErrReleaseBlocking
	}
	if len(raw) > MaxBodyBytes {
		return Reading{}, fmt.Errorf("%s body exceeds %d bytes", Profile, MaxBodyBytes)
	}
	var body Body
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil {
		return Reading{}, fmt.Errorf("not a %s body: %w", Profile, err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return Reading{}, fmt.Errorf("not one %s body", Profile)
	}
	canonical, err := Encode(body)
	if err != nil {
		return Reading{}, err
	}
	if body.Profile != Profile || !body.Preview || !body.Advisory || !bytes.Equal(canonical, raw) {
		return Reading{}, fmt.Errorf("not a canonical %s body", Profile)
	}
	if body.Verdict != verdict(body) {
		return Reading{}, fmt.Errorf("%s body states verdict %s, which its inputs and findings do not give", Profile, body.Verdict)
	}
	if !totalsMatch(body) {
		return Reading{}, fmt.Errorf("%s body has totals that do not count its findings", Profile)
	}
	sum := sha256.Sum256(raw)
	reading := Reading{Body: body, Digest: hex.EncodeToString(sum[:])}
	reading.Blocks = use.OptIn && (body.Verdict != VerdictClean || len(body.Findings) != 0)
	return reading, nil
}
