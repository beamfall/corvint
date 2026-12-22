// SPDX-License-Identifier: Apache-2.0

// Package ciplan is the plan artifact a CI pipeline computes once and every
// job of it reads (GHA-V1-018): the per-runner manifests `corvint test`
// executes, the job matrix, and the reasons, in one strict canonical
// document with its digest. It plans nothing and starts nothing; the
// selection comes from the manifest of the ordinary planner.
package ciplan

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Beamfall/corvint/internal/gokernel"
	"github.com/Beamfall/corvint/internal/jsonend"
	"github.com/Beamfall/corvint/internal/langplugin"
	"github.com/Beamfall/corvint/internal/sessiontest"
	"github.com/Beamfall/corvint/internal/testid"
	"github.com/Beamfall/corvint/internal/testrunner/contract"
)

const (
	// Profile is the artifact's schema version (GHA-V1-018).
	Profile = "corvint-ci-plan/0"
	// OutputProfile is what `corvint ci plan` prints on stdout (GHA-V1-004).
	OutputProfile = "corvint-ci-plan-output/0"
	// MaxBytes bounds one artifact: it holds one bounded manifest per runner.
	MaxBytes = 8 << 20

	// CodeUnsupported refuses a document of another profile or with a member
	// this binary does not know (GHA-V1-018).
	CodeUnsupported = "ci-plan-unsupported"
	// CodeDigestMismatch refuses a plan whose bytes are not the published ones
	// (GHA-V1-005).
	CodeDigestMismatch = "ci-plan-digest-mismatch"
	// CodeInvalid refuses a document that contradicts itself.
	CodeInvalid = "ci-plan-invalid"
)

// Document is the artifact. PlanDigest is the SHA-256 of Plan's canonical
// JSON, so the digest is inside the file it identifies.
type Document struct {
	Plan       Plan   `json:"plan"`
	PlanDigest string `json:"planDigest"`
	Profile    string `json:"profile"`
}

// Plan is what one pipeline run executes.
type Plan struct {
	Base string `json:"base"`
	// Checks are the checks the plan names and no shard runs.
	Checks []string `json:"checks"`
	// Consumers are the selected declared-consumer commands the planner added
	// to the declared scope; a shard adds the same ones back, since it does
	// not plan (GHA-V1-005).
	Consumers []sessiontest.LanguageCommand `json:"consumers"`
	// EstimatedSavedMilliseconds is the recorded duration of the Go packages
	// left out; null when the durations do not cover them (GHA-V1-011).
	EstimatedSavedMilliseconds *int64 `json:"estimatedSavedMilliseconds"`
	// Full is true when the plan as a whole selects the full scope.
	Full bool `json:"full"`
	// GoUniverse is the planned Go universe a shard's runner must confirm;
	// null when there was no plan.
	GoUniverse  []string     `json:"goUniverse"`
	Head        string       `json:"head"`
	KillSwitch  string       `json:"killSwitch"`
	Matrix      Matrix       `json:"matrix"`
	Reason      string       `json:"reason"`
	ReasonCodes []string     `json:"reasonCodes"`
	Reasons     []Reason     `json:"reasons"`
	Runners     []RunnerPlan `json:"runners"`
	// SourceDigest binds the tree the plan was computed for.
	SourceDigest string `json:"sourceDigest"`
	// Version names the corvint that planned.
	Version string `json:"version"`
}

// Reason is one fallback, unknown or widening the plan states.
type Reason struct {
	Code string `json:"code"`
	Text string `json:"text"`
}

// Matrix is a GitHub Actions matrix: `fromJSON` of it is a valid `matrix`.
type Matrix struct {
	Include []Entry `json:"include"`
}

// Entry is one run job: `corvint test --runner RUNNER --shard SHARD`.
type Entry struct {
	Runner string `json:"runner"`
	Shard  string `json:"shard"`
}

// RunnerPlan is one runner's selection. Manifest is an ordinary
// corvint-test manifest holding only this runner's units, so its receipts
// verify with `corvint test verify-shards`.
type RunnerPlan struct {
	Full           bool                 `json:"full"`
	Manifest       sessiontest.Manifest `json:"manifest"`
	ManifestDigest string               `json:"manifestDigest"`
	Reason         string               `json:"reason"`
	Runner         string               `json:"runner"`
	Selected       int                  `json:"selected"`
	// Total is null when nothing recorded lists the runner's tests.
	Total *int `json:"total"`
}

// Output is the one line `corvint ci plan` prints for the pipeline.
type Output struct {
	Full        bool     `json:"full"`
	Jobs        int      `json:"jobs"`
	Matrix      Matrix   `json:"matrix"`
	Plan        string   `json:"plan"`
	PlanDigest  string   `json:"planDigest"`
	Profile     string   `json:"profile"`
	ReasonCodes []string `json:"reasonCodes"`
}

// Runner names the matrix runner that executes unit: one of the qualified
// runners when the unit identifies one, otherwise the unit's language,
// build tool or declared consumer. A language command names its runner only
// when every detected instance of the language is of that one runner.
func Runner(unit sessiontest.Unit, instances []contract.Instance) string {
	name, declared := strings.CutPrefix(unit.Unit, "declared:")
	if !declared {
		if head, _, _ := strings.Cut(unit.Unit, ":"); head == "go" || head == "go-module" {
			return testid.Go
		} else if testid.KnownRunner(head) {
			return head
		}
		// A provider unit is `<language>:<runner>:<path>`.
		parts := strings.SplitN(unit.Unit, ":", 3)
		if len(parts) == 3 && testid.KnownRunner(parts[1]) {
			return parts[1]
		}
		return languageRunner(parts[0], instances)
	}
	if strings.HasPrefix(name, "declared-consumer:") {
		return name
	}
	if runner, _, instance := strings.Cut(name, "@"); instance {
		return runner
	}
	language, _, _ := strings.Cut(name, ":")
	if language == "swift-target" || language == "swift-package" {
		return "swift"
	}
	return languageRunner(language, instances)
}

func languageRunner(language string, instances []contract.Instance) string {
	found := ""
	for _, instance := range instances {
		if owner, ok := langplugin.RunnerLanguage(instance.Runner); !ok || owner != language {
			continue
		}
		if found != "" && found != instance.Runner {
			return language
		}
		found = instance.Runner
	}
	if found == "" {
		return language
	}
	return found
}

// Split divides one manifest into one manifest per runner. Every unit is
// kept, in exactly one of them; the shards a runner uses are renumbered from
// 0 so that every matrix entry has work. An obligation the planner could
// not place stays in every manifest, so no runner of it can pass.
func Split(m sessiontest.Manifest, instances []contract.Instance) ([]RunnerPlan, error) {
	units := map[string][]sessiontest.Unit{}
	for _, unit := range m.Units {
		runner := Runner(unit, instances)
		units[runner] = append(units[runner], unit)
	}
	names := make([]string, 0, len(units))
	for name := range units {
		names = append(names, name)
	}
	slices.Sort(names)
	plans := make([]RunnerPlan, 0, len(names))
	for _, name := range names {
		plan, err := runnerPlan(m, name, units[name])
		if err != nil {
			return nil, err
		}
		plans = append(plans, plan)
	}
	return plans, nil
}

func runnerPlan(m sessiontest.Manifest, name string, units []sessiontest.Unit) (RunnerPlan, error) {
	used := []int{}
	for _, unit := range units {
		used = append(used, unit.Shard)
	}
	slices.Sort(used)
	used = slices.Compact(used)
	own := map[string]bool{}
	selected := map[string]bool{}
	full, reason := m.Scope == sessiontest.ScopeFull, ""
	for i := range units {
		units[i].Shard, _ = slices.BinarySearch(used, units[i].Shard)
		own[units[i].Key()] = true
		selected[units[i].Unit] = true
		if declared, ok := strings.CutPrefix(units[i].Unit, "declared:"); ok && !strings.HasPrefix(declared, "declared-consumer:") {
			full = true
			if reason == "" {
				reason = units[i].Reason
			}
		}
	}
	if m.Scope == sessiontest.ScopeFull || reason == "" {
		reason = m.Reason
	}
	part := m
	part.Units, part.ShardCount = units, len(used)
	part.Listed = nil
	for _, listed := range m.Listed {
		if own[listed.Unit+" "+listed.Slice] {
			part.Listed = append(part.Listed, listed)
		}
	}
	if name != testid.Go {
		part.Excluded = nil
	}
	digest, err := sessiontest.Digest(part)
	if err != nil {
		return RunnerPlan{}, err
	}
	return RunnerPlan{Full: full, Manifest: part, ManifestDigest: digest, Reason: reason, Runner: name, Selected: len(selected)}, nil
}

// MatrixOf lists one entry for each shard of each runner.
func MatrixOf(runners []RunnerPlan) Matrix {
	matrix := Matrix{Include: []Entry{}}
	for _, runner := range runners {
		for shard := range runner.Manifest.ShardCount {
			matrix.Include = append(matrix.Include, Entry{Runner: runner.Runner, Shard: fmt.Sprintf("%d/%d", shard, runner.Manifest.ShardCount)})
		}
	}
	return matrix
}

// Find returns the named runner's plan.
func (p Plan) Find(name string) (RunnerPlan, bool) {
	for _, runner := range p.Runners {
		if runner.Runner == name {
			return runner, true
		}
	}
	return RunnerPlan{}, false
}

// Encode validates plan and returns the artifact's bytes and its digest.
func Encode(plan Plan) ([]byte, string, error) {
	if err := plan.validate(); err != nil {
		return nil, "", err
	}
	digest, err := sessiontest.Digest(plan)
	if err != nil {
		return nil, "", err
	}
	encoded, err := gokernel.CanonicalJSON(Document{Plan: plan, PlanDigest: digest, Profile: Profile})
	if err != nil {
		return nil, "", err
	}
	if len(encoded)+1 > MaxBytes {
		return nil, "", fmt.Errorf("the plan exceeds %d bytes", MaxBytes)
	}
	return append(encoded, '\n'), digest, nil
}

// Decode reads one artifact. The profile is judged first, so a later
// version is refused by name and not by its first new member. published is
// the digest the plan job published; it must be the document's own.
func Decode(name string, raw []byte, published string) (Plan, error) {
	var head struct {
		Profile string `json:"profile"`
	}
	if err := json.Unmarshal(raw, &head); err != nil {
		return Plan{}, refusal(CodeInvalid, "%s is not a %s document: %v", name, Profile, err)
	}
	if head.Profile != Profile {
		return Plan{}, refusal(CodeUnsupported, "%s has profile %q; this corvint reads %s", name, head.Profile, Profile)
	}
	var document Document
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&document); err != nil {
		return Plan{}, refusal(CodeUnsupported, "%s is not a %s document this corvint can read: %v", name, Profile, err)
	}
	if !jsonend.Done(decoder) {
		return Plan{}, refusal(CodeInvalid, "%s has data after its %s document", name, Profile)
	}
	digest, err := sessiontest.Digest(document.Plan)
	if err != nil {
		return Plan{}, refusal(CodeInvalid, "%s: %v", name, err)
	}
	if digest != document.PlanDigest || digest != published {
		return Plan{}, refusal(CodeDigestMismatch, "%s has plan digest %s and states %q; the published digest is %q; no test runs", name, digest, document.PlanDigest, published)
	}
	canonical, err := gokernel.CanonicalJSON(document)
	if err != nil {
		return Plan{}, refusal(CodeInvalid, "%s: %v", name, err)
	}
	if !bytes.Equal(append(canonical, '\n'), raw) {
		return Plan{}, refusal(CodeInvalid, "%s is not in canonical form", name)
	}
	if err := document.Plan.validate(); err != nil {
		return Plan{}, refusal(CodeInvalid, "%s: %v", name, err)
	}
	return document.Plan, nil
}

func refusal(code, format string, args ...any) error {
	return &gokernel.Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

// validate refuses a plan whose matrix, manifests and commits disagree: a
// shard and the result job each read a different part of it.
func (p Plan) validate() error {
	names := []string{}
	for _, runner := range p.Runners {
		names = append(names, runner.Runner)
		digest, err := sessiontest.Digest(runner.Manifest)
		switch {
		case err != nil:
			return err
		case digest != runner.ManifestDigest:
			return fmt.Errorf("the manifest of runner %s is not the one its digest names", runner.Runner)
		case runner.Manifest.Profile != sessiontest.ManifestProfile:
			return fmt.Errorf("the manifest of runner %s has profile %q", runner.Runner, runner.Manifest.Profile)
		case runner.Manifest.Base != p.Base || runner.Manifest.Source.Head != p.Head || runner.Manifest.SourceDigest != p.SourceDigest:
			return fmt.Errorf("the manifest of runner %s is for other commits or another tree", runner.Runner)
		case runner.Runner == "" || len(runner.Manifest.Units) == 0:
			return errors.New("a runner has no name or no unit")
		}
		shards := make([]bool, max(0, runner.Manifest.ShardCount))
		for _, unit := range runner.Manifest.Units {
			if unit.Shard < 0 || unit.Shard >= len(shards) {
				return fmt.Errorf("the manifest of runner %s places a unit outside its shards", runner.Runner)
			}
			shards[unit.Shard] = true
		}
		if slices.Contains(shards, false) {
			return fmt.Errorf("the manifest of runner %s has a shard with no unit", runner.Runner)
		}
	}
	if !slices.IsSorted(names) || len(slices.Compact(slices.Clone(names))) != len(names) {
		return errors.New("the runners are not sorted and distinct")
	}
	if !slices.Equal(MatrixOf(p.Runners).Include, p.Matrix.Include) {
		return errors.New("the matrix does not list exactly the runners' shards")
	}
	return nil
}
