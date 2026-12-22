package appflows

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Beamfall/corvint/internal/secretscreen"
	"github.com/Beamfall/corvint/internal/tcq"
)

// Wire identity, authorities and bounds of test-run-evidence/0 (AFU-V1-011, AFU-V1-014, AFU-V1-037).
const (
	RunEvidenceSchema        = "test-run-evidence/0"
	AuthorityIngested        = "INGESTED"
	AuthorityLocallyObserved = "LOCALLY_OBSERVED"
	AuthorityStatic          = "STATIC"
	maxRunRecords            = 8192
	maxRunAttempts           = 32
	maxRunLinks              = 256
	maxRunDepth              = 64
)

// Named codes of an incomplete run-evidence ingest; each names the bound that was exceeded (AFU-V1-037).
const (
	BoundBytes     = "run-evidence-byte-bound"
	BoundRecords   = "run-evidence-record-bound"
	BoundAttempts  = "run-evidence-attempt-bound"
	BoundLinks     = "run-evidence-link-bound"
	BoundTraversal = "run-evidence-traversal-bound"
)

var (
	attemptOutcomes = []string{"passed", "failed", "timedOut", "skipped", "interrupted"}
	cleanupStates   = []string{"done", "failed", "not-declared"}
	// runResults are the per-test classifications: an attempt outcome, flaky, or not-run.
	runResults = append(slices.Clone(attemptOutcomes), "flaky", "not-run")
)

// TestRunEvidence is one closed test-run-evidence/0 record: one test key in one run (AFU-V1-011).
type TestRunEvidence struct {
	Schema              string            `json:"schema"`
	Authority           string            `json:"authority"`
	RunID               string            `json:"run_id"`
	Runner              RunRunner         `json:"runner"`
	Source              RunSource         `json:"source"`
	BuildArtifactDigest string            `json:"build_artifact_digest"`
	Environment         RunDigestRef      `json:"environment"`
	Fixture             RunDigestRef      `json:"fixture"`
	TestKey             string            `json:"test_key"`
	Project             string            `json:"project,omitempty"`
	Attempts            []RunAttempt      `json:"attempts"`
	Cleanup             string            `json:"cleanup"`
	NegativeControls    []NegativeControl `json:"negative_controls"`
	// CoverageArtifacts pins the coverage files this run wrote by sha256, so a coverage
	// ingest can prove a coverage input belongs to this run (AFU-V1-120).
	CoverageArtifacts []RunDigestRef `json:"coverage_artifacts,omitempty"`
	// granularity is a converted corvint-test-run/0 row's: file when the runner reported the
	// file's or package's tests only together (RVD-V1-006). It is never encoded; a decoded
	// test-run-evidence/0 record names one test (AFL-V1-002).
	granularity string
	// slice is a converted receipt row's slice of its unit, "" for a whole one (RVD-V1-006).
	slice string
	// record names the store record or named file this record was read from, so rows of one record
	// are told apart from a newer record's (RVD-V1-007). It is never encoded.
	record string
	// unit is a converted receipt row's Go unit when the receipt gave no testId; TestKey is then the
	// unit's canonical package ID, or the unit itself when it has none, and such a record joins no
	// link (CTI-V1-012). unresolved says its module could not be established. Neither is encoded.
	unit       string
	unresolved bool
}

type RunRunner struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type RunSource struct {
	Commit string `json:"commit"`
	Tree   string `json:"tree"`
	Clean  bool   `json:"clean"`
}

type RunDigestRef struct {
	ID     string `json:"id"`
	Digest string `json:"digest"`
}

// RunAttempt is one attempt, in run order, with its ordinal starting at 1 (AFU-V1-011, AFU-V1-012).
type RunAttempt struct {
	Ordinal          int             `json:"ordinal"`
	Outcome          string          `json:"outcome"`
	DurationMS       int64           `json:"duration_ms"`
	AssertionAnchors []RunAnchor     `json:"assertion_anchors"`
	Failure          string          `json:"failure,omitempty"`
	Attachments      []RunAttachment `json:"attachments"`
	// durationNotMeasured marks an attempt converted from a stored receipt row that names no
	// measured time: its DurationMS is the wire format's zero, not a measurement (PTD-V1-003,
	// PTD-V1-008). It is never encoded.
	durationNotMeasured bool
}

// DurationMeasured reports whether DurationMS is a measured time. Every attempt decoded from
// test-run-evidence/0 is measured; one converted from a NOT_MEASURED receipt row is not.
func (a RunAttempt) DurationMeasured() bool {
	return !a.durationNotMeasured
}

type RunAnchor struct {
	Path string `json:"path"`
	Line int    `json:"line"`
}

// RunAttachment is the path the runner recorded, never the attachment's content.
type RunAttachment struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// NegativeControl is a control test with the outcome it must show and the classification it showed.
type NegativeControl struct {
	TestKey  string `json:"test_key"`
	Expected string `json:"expected"`
	Observed string `json:"observed"`
}

// ValidateRunEvidence checks one record's closed shape (AFU-V1-011, AFU-V1-014).
func ValidateRunEvidence(r TestRunEvidence) error {
	if r.Schema != RunEvidenceSchema {
		return errors.New("schema must be " + RunEvidenceSchema)
	}
	if !flowText(r.TestKey) || (r.Project != "" && !flowText(r.Project)) {
		return errors.New("invalid test_key or project")
	}
	if r.Attempts == nil || r.NegativeControls == nil {
		return errors.New("attempts and negative_controls must be arrays")
	}
	if r.Authority == AuthorityStatic {
		return validateStatic(r)
	}
	if r.Authority != AuthorityIngested && r.Authority != AuthorityLocallyObserved {
		return errors.New("authority must be INGESTED, LOCALLY_OBSERVED or STATIC")
	}
	if err := validateRunHeader(r); err != nil {
		return err
	}
	if len(r.Attempts) < 1 || len(r.Attempts) > maxRunAttempts {
		return errors.New("attempt count outside bound")
	}
	for i, a := range r.Attempts {
		if err := validateAttempt(a, i+1); err != nil {
			return fmt.Errorf("attempts[%d]: %v", i, err)
		}
	}
	return validateControls(r.NegativeControls)
}

// validateStatic accepts a source mapping alone: a test key with no run, attempt or control (AFU-V1-014).
func validateStatic(r TestRunEvidence) error {
	bad := errors.New("a STATIC record carries no run, attempt, cleanup or negative control")
	if len(r.Attempts) != 0 || len(r.NegativeControls) != 0 || r.Cleanup != "not-declared" {
		return bad
	}
	if r.RunID != "" || r.Runner != (RunRunner{}) || r.Source != (RunSource{}) || r.BuildArtifactDigest != "" {
		return bad
	}
	if r.Environment != (RunDigestRef{}) || r.Fixture != (RunDigestRef{}) || len(r.CoverageArtifacts) != 0 {
		return bad
	}
	return nil
}

func validateRunHeader(r TestRunEvidence) error {
	if !memberPattern.MatchString(r.RunID) {
		return errors.New("invalid run_id")
	}
	if !flowText(r.Runner.Name) || !flowText(r.Runner.Version) {
		return errors.New("invalid runner")
	}
	if !oidPattern.MatchString(r.Source.Commit) || !oidPattern.MatchString(r.Source.Tree) {
		return errors.New("source commit and tree must be full object IDs")
	}
	if !sha256Pattern.MatchString(r.BuildArtifactDigest) {
		return errors.New("invalid build_artifact_digest")
	}
	if !validDigestRef(r.Environment) || !validDigestRef(r.Fixture) {
		return errors.New("invalid environment or fixture")
	}
	if !slices.Contains(cleanupStates, r.Cleanup) {
		return errors.New("cleanup must be done, failed or not-declared")
	}
	return validateCoverageArtifacts(r.CoverageArtifacts)
}

// RunHeaderProblem is one run-header field a record built from the header would refuse, with the
// value format the field accepts (AFU-V1-904, V1-3937).
type RunHeaderProblem struct {
	// Field is the run-header member, such as "run_id" or "environment_digest".
	Field string
	// Missing is true when the field is empty, false when it is set but invalid.
	Missing bool
	// Format is the accepted value format.
	Format string
}

// Run-header value formats (AFU-V1-904).
const (
	runIDFormat     = "1-128 letters, digits, '.', '_' or '-', starting with a letter or digit"
	runOIDFormat    = "a full 40- or 64-character lowercase hex object ID"
	runDigestFormat = "a bare 64-character lowercase hex sha256 digest, without a sha256: prefix"
)

// CheckRunHeader returns every run-header field that validateRunHeader would refuse in a record
// built from h, in header order, so one refusal can name them all (AFU-V1-904). The runner name
// comes from the report format and coverage artifacts from their own flag, so neither is checked.
func CheckRunHeader(h RunHeader) []RunHeaderProblem {
	var problems []RunHeaderProblem
	check := func(field, value, format string, ok bool) {
		if !ok {
			problems = append(problems, RunHeaderProblem{Field: field, Missing: value == "", Format: format})
		}
	}
	check("run_id", h.RunID, runIDFormat, memberPattern.MatchString(h.RunID))
	check("runner_version", h.RunnerVersion, "non-empty printable text of at most 4096 bytes", flowText(h.RunnerVersion))
	check("source_commit", h.Source.Commit, runOIDFormat, oidPattern.MatchString(h.Source.Commit))
	check("source_tree", h.Source.Tree, runOIDFormat, oidPattern.MatchString(h.Source.Tree))
	check("build_artifact_digest", h.BuildArtifactDigest, runDigestFormat, sha256Pattern.MatchString(h.BuildArtifactDigest))
	check("environment_id", h.Environment.ID, runIDFormat, memberPattern.MatchString(h.Environment.ID))
	check("environment_digest", h.Environment.Digest, runDigestFormat, sha256Pattern.MatchString(h.Environment.Digest))
	check("fixture_id", h.Fixture.ID, runIDFormat, memberPattern.MatchString(h.Fixture.ID))
	check("fixture_digest", h.Fixture.Digest, runDigestFormat, sha256Pattern.MatchString(h.Fixture.Digest))
	check("cleanup", h.Cleanup, "done, failed or not-declared", slices.Contains(cleanupStates, h.Cleanup))
	return problems
}

// maxCoverageArtifacts bounds the coverage files one run record may pin (AFU-V1-120).
const maxCoverageArtifacts = 64

func validateCoverageArtifacts(refs []RunDigestRef) error {
	if len(refs) > maxCoverageArtifacts {
		return fmt.Errorf("more than %d coverage_artifacts", maxCoverageArtifacts)
	}
	seen := map[string]bool{}
	for _, d := range refs {
		if !validDigestRef(d) {
			return errors.New("invalid coverage_artifacts entry")
		}
		if seen[d.ID] {
			return fmt.Errorf("coverage artifact %q repeats", d.ID)
		}
		seen[d.ID] = true
	}
	return nil
}

func validDigestRef(d RunDigestRef) bool {
	return memberPattern.MatchString(d.ID) && sha256Pattern.MatchString(d.Digest)
}

func validateAttempt(a RunAttempt, ordinal int) error {
	if a.Ordinal != ordinal {
		return errors.New("ordinals must run 1..n in order")
	}
	if !slices.Contains(attemptOutcomes, a.Outcome) {
		return errors.New("outcome must be passed, failed, timedOut, skipped or interrupted")
	}
	if a.DurationMS < 0 {
		return errors.New("duration_ms must not be negative")
	}
	if a.AssertionAnchors == nil || a.Attachments == nil || len(a.AssertionAnchors)+len(a.Attachments) > maxRunLinks {
		return errors.New("assertion_anchors and attachments must be arrays within the link bound")
	}
	if !utf8.ValidString(a.Failure) || strings.ContainsRune(a.Failure, 0) {
		return errors.New("invalid failure detail")
	}
	for _, anchor := range a.AssertionAnchors {
		if !flowText(anchor.Path) || anchor.Line < 1 {
			return errors.New("invalid assertion anchor")
		}
	}
	for _, attachment := range a.Attachments {
		if !flowText(attachment.Name) || !flowText(attachment.Path) {
			return errors.New("invalid attachment")
		}
	}
	return nil
}

func validateControls(controls []NegativeControl) error {
	for _, c := range controls {
		if !flowText(c.TestKey) || !slices.Contains(attemptOutcomes, c.Expected) || !slices.Contains(runResults, c.Observed) {
			return fmt.Errorf("negative control %q: invalid test_key, expected or observed outcome", c.TestKey)
		}
	}
	return nil
}

// EncodeRunEvidence is the canonical encoding and the last step before any write: it validates the
// record, then refuses secret-shaped content and an encoding over the byte bound (AFU-V1-037, AFU-V1-038).
func EncodeRunEvidence(r TestRunEvidence) ([]byte, error) {
	if err := ValidateRunEvidence(r); err != nil {
		return nil, err
	}
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if err := e.Encode(r); err != nil {
		return nil, err
	}
	if b.Len() > MaxBytes {
		return nil, boundError(BoundBytes)
	}
	if secretscreen.MatchString(b.String()) {
		return nil, errors.New("run evidence contains secret-shaped data")
	}
	return b.Bytes(), nil
}

// DecodeRunEvidence reads one record strictly and accepts only its canonical encoding.
func DecodeRunEvidence(raw []byte) (TestRunEvidence, error) {
	var r TestRunEvidence
	if err := Decode(raw, &r); err != nil {
		return r, err
	}
	canonical, err := EncodeRunEvidence(r)
	if err != nil {
		return r, err
	}
	if !bytes.Equal(canonical, raw) {
		return r, errors.New("run evidence is not canonically encoded")
	}
	return r, nil
}

// tcqReport maps an attempt outcome onto the TCQ report vocabulary of the shared tcq.Flaky rule.
var tcqReport = map[string]string{"passed": tcq.ReportPassed, "failed": tcq.ReportFailed, "timedOut": tcq.ReportError, "skipped": tcq.ReportSkipped, "interrupted": tcq.ReportSkipped}

// Classify is the per-test result of one run: the last attempt's outcome, except that a passed last
// attempt after a failed or timed-out one is flaky, never passed (AFU-V1-013).
func Classify(attempts []RunAttempt) string {
	if len(attempts) == 0 {
		return "not-run"
	}
	statuses := []string{}
	for _, a := range attempts {
		statuses = append(statuses, tcqReport[a.Outcome])
	}
	last := attempts[len(attempts)-1].Outcome
	if last == "passed" && tcq.Flaky(statuses) {
		return "flaky"
	}
	return last
}

// Verified reports whether a record may be shown as verified. An invalid or STATIC record never is
// (AFU-V1-014); any other needs a passed classification, cleanup done and every negative control
// observed failing.
func Verified(r TestRunEvidence) bool {
	if ValidateRunEvidence(r) != nil || r.Authority == AuthorityStatic {
		return false
	}
	if Classify(r.Attempts) != "passed" || r.Cleanup != "done" {
		return false
	}
	return !slices.ContainsFunc(r.NegativeControls, func(c NegativeControl) bool { return !controlFailed(c) })
}

// controlFailed reports whether a negative control was observed failing, as failed or timedOut, and
// as its expected outcome; a control that passed never supports verification.
func controlFailed(c NegativeControl) bool {
	return (c.Observed == "failed" || c.Observed == "timedOut") && c.Observed == c.Expected
}
