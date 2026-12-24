// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/Beamfall/corvint/internal/testid"
)

// refused prints a refusal and returns exit 1.
func refused(w io.Writer, err error) int {
	if refusalCode(err) != "" {
		fmt.Fprintf(w, "refused: %v\n", err)
		return 1
	}
	fmt.Fprintln(w, err)
	return 2
}

func runCheckCommand(_ context.Context, args []string, w io.Writer) int {
	fs := flags("check", "--preregistration FILE --hash FILE", "--preregistration go.prereg.json --hash go.prereg.json.sha256", w)
	prereg := fs.String("preregistration", "", "pre-registration file (FIH-V1-001)")
	hash := fs.String("hash", "", "committed SHA-256 file of the pre-registration")
	if code := parse(fs, args, prereg); code >= 0 {
		return code
	}
	p, err := loadPreregistration(*prereg, *hash)
	if err != nil {
		return refused(w, err)
	}
	fmt.Fprintf(w, "preregistration %s runner=%s repository=%s@%s overSample=%d\n", p.SHA256, p.Runner, p.Repository.Name, p.Repository.SHA, p.OverSample)
	return 0
}

func runSelectRevertsCommand(_ context.Context, args []string, w io.Writer) int {
	fs := flags("select-reverts", "--preregistration FILE --hash FILE --rule FILE --candidates FILE [--out FILE]",
		"--preregistration go.prereg.json --hash go.prereg.json.sha256 --rule revert-rule.json --candidates go.candidates.json", w)
	prereg := fs.String("preregistration", "", "pre-registration file")
	hash := fs.String("hash", "", "committed SHA-256 file of the pre-registration")
	rule := fs.String("rule", "", "reverted-fix rule file whose SHA-256 the pre-registration holds (A17)")
	cands := fs.String("candidates", "", "observed facts about merged PRs ("+candidatesProfile+")")
	out := fs.String("out", "", "write the selection JSON (default stdout)")
	if code := parse(fs, args, prereg, rule, cands); code >= 0 {
		return code
	}
	p, err := loadPreregistration(*prereg, *hash)
	if err != nil {
		return refused(w, err)
	}
	sel, err := selectFromFiles(p, *rule, *cands)
	if err != nil {
		return refused(w, err)
	}
	if err := report(w, *out, sel); err != nil {
		return refused(w, err)
	}
	return 0
}

func selectFromFiles(p loadedPreregistration, rulePath, candidatesPath string) (revertSelection, error) {
	r, ruleSHA, err := loadRule(rulePath, p.RevertRule.SHA256)
	if err != nil {
		return revertSelection{}, err
	}
	prs, err := loadCandidates(candidatesPath)
	if err != nil {
		return revertSelection{}, err
	}
	return selectReverts(r, ruleSHA, p.Repository.PinDate, prs)
}

func runGenerateGoCommand(ctx context.Context, args []string, w io.Writer) int {
	return runGenerateMutants(ctx, "generate-go", true, args, w)
}

func runGenerateMutantsCommand(ctx context.Context, args []string, w io.Writer) int {
	return runGenerateMutants(ctx, "generate-mutants", false, args, w)
}

func runGenerateMutants(ctx context.Context, name string, goOnly bool, args []string, w io.Writer) int {
	fs := flags(name, "--preregistration FILE --hash FILE --root DIR --pr N --base SHA --head SHA [--fills-shortfall]",
		"--preregistration go.prereg.json --hash go.prereg.json.sha256 --root REPO_DIR --pr 1234 --base BASE_SHA --head HEAD_SHA", w)
	prereg := fs.String("preregistration", "", "pre-registration file")
	hash := fs.String("hash", "", "committed SHA-256 file of the pre-registration")
	root := fs.String("root", "", "repository holding both commits (read only)")
	pr := fs.String("pr", "", "PR number")
	base := fs.String("base", "", "the PR's base commit")
	head := fs.String("head", "", "the PR's merged commit")
	fills := fs.Bool("fills-shortfall", false, "mark the case as filling the reverted-fix shortfall")
	if code := parse(fs, args, prereg, root, pr, base, head); code >= 0 {
		return code
	}
	p, err := loadPreregistration(*prereg, *hash)
	if err != nil {
		return refused(w, err)
	}
	if goOnly && p.Language != "go" {
		return refused(w, refuse("runner-adapter-missing", "generate-go cannot generate %s mutants", p.Language))
	}
	n, err := strconv.Atoi(*pr)
	if err != nil || n <= 0 || !hexSHA1.MatchString(*base) || !hexSHA1.MatchString(*head) {
		fs.Usage()
		return 2
	}
	var faults []fault
	if goOnly {
		faults, err = generateGoMutants(ctx, *root, *base, *head, n, p.Seeds["mutants"], p.Operators["go"])
	} else {
		faults, err = generateMutants(ctx, *root, p.Language, p.Runner, *base, *head, n, p.Seeds["mutants"], p.Operators[p.Language])
	}
	if err != nil {
		return refused(w, err)
	}
	c := harnessCase{ID: fmt.Sprintf("pr%d", n), Kind: "mutants", PR: n, BaseSHA: *base, HeadSHA: *head, FillsShortfall: *fills, Faults: faults}
	if err := report(w, "", c); err != nil {
		return refused(w, err)
	}
	return 0
}

func runSealCommand(_ context.Context, args []string, w io.Writer) int {
	fs := flags("seal", "--preregistration FILE --hash FILE --rule FILE --candidates FILE --set FILE [--out FILE]",
		"--preregistration go.prereg.json --hash go.prereg.json.sha256 --rule revert-rule.json --candidates go.candidates.json --set go.faults.json --out go.seal.json", w)
	prereg := fs.String("preregistration", "", "pre-registration file")
	hash := fs.String("hash", "", "committed SHA-256 file of the pre-registration")
	rule := fs.String("rule", "", "reverted-fix rule file")
	cands := fs.String("candidates", "", "observed facts about merged PRs")
	setPath := fs.String("set", "", "fault set ("+faultSetProfile+")")
	out := fs.String("out", "", "write the seal record (default stdout)")
	if code := parse(fs, args, prereg, rule, cands, setPath); code >= 0 {
		return code
	}
	p, err := loadPreregistration(*prereg, *hash)
	if err != nil {
		return refused(w, err)
	}
	sel, err := selectFromFiles(p, *rule, *cands)
	if err != nil {
		return refused(w, err)
	}
	set, setSHA, err := loadFaultSet(*setPath)
	if err != nil {
		return refused(w, err)
	}
	rec, errs := seal(p, sel, set, setSHA)
	if len(errs) > 0 {
		fmt.Fprint(w, formatRefusals(errs))
		return 1
	}
	if sel.Shortfall > 0 {
		fmt.Fprintf(w, "reverted-fix shortfall: %d qualifying fixes, %d reverts, shortfall %d filled with changed-line mutants\n", sel.Qualifying, len(sel.Reverts), sel.Shortfall)
	}
	if err := report(w, *out, rec); err != nil {
		return refused(w, err)
	}
	return 0
}

func loadFaultSet(path string) (faultSet, string, error) {
	var set faultSet
	body, err := boundedRead(path, 64<<20)
	if err != nil {
		return set, "", err
	}
	if err := decodeStrict(body, &set); err != nil {
		return set, "", refuse("fault-set-invalid", "%v", err)
	}
	return set, sha(body), nil
}

// loadSealed reads a fault set and its seal record and refuses a set or
// pre-registration that is not the sealed one.
func loadSealed(p loadedPreregistration, setPath, sealPath string) (faultSet, string, sealRecord, error) {
	var rec sealRecord
	set, setSHA, err := loadFaultSet(setPath)
	if err != nil {
		return set, "", rec, err
	}
	sealBody, err := boundedRead(sealPath, 1<<20)
	if err != nil {
		return set, "", rec, err
	}
	if err := decodeStrict(sealBody, &rec); err != nil {
		return set, "", rec, refuse("fault-set-invalid", "seal record: %v", err)
	}
	if err := checkSealed(p, set, setSHA, rec); err != nil {
		return set, "", rec, err
	}
	return set, setSHA, rec, nil
}

const resultsProfile = "fault-harness-results/1"

// results is what `run` measures and `verdict` reads.
type results struct {
	Profile               string           `json:"profile"`
	Runner                string           `json:"runner"`
	PreregistrationSHA256 string           `json:"preregistrationSha256"`
	FaultSetSHA256        string           `json:"faultSetSha256"`
	ExclusionBudget       int              `json:"exclusionBudget"`
	Baselines             []baselineRecord `json:"baselines"`
	Cases                 []caseResult     `json:"cases"`
	// CostMeasures is how many FIH-V1-010 measures the run applied, in their
	// order; absent when none.
	CostMeasures int `json:"costMeasures,omitempty"`
	// Pins is the FIH-V1-009 check; absent when the run was given no manifest.
	Pins *pinReport `json:"pins,omitempty"`
	// RunnerArgv is the argv prefix the suite ran with, and MinitestScope the
	// --minitest-scope patterns, which change what the whole suite is.
	RunnerArgv    []string `json:"runnerArgv,omitempty"`
	MinitestScope []string `json:"minitestScope,omitempty"`
}

const runRecordProfile = "fault-harness-run/1"

// runRecord is written by `run` beside its results and read by `verdict`. It
// binds the results to the sealed fault set and the pre-registration through
// the SHA-256 of the results' canonical bytes (review P2-B). The digest is
// unkeyed: it refuses results edited after the run without the record being
// rewritten to match, and is not tamper resistance against whoever can
// rewrite both files.
type runRecord struct {
	Profile               string `json:"profile"`
	Runner                string `json:"runner"`
	PreregistrationSHA256 string `json:"preregistrationSha256"`
	FaultSetSHA256        string `json:"faultSetSha256"`
	ResultsSHA256         string `json:"resultsSha256"`
	// CorvintCommit is the clean commit the planner binary was built from, by
	// its own report. It is left out when the binary names none, and the digest
	// does not cover it.
	CorvintCommit string `json:"corvintCommit,omitempty"`
}

// plannerCommit asks the planner binary which commit built it. The answer is
// empty unless the binary reports a clean build of a full commit ID: a proof
// that names no commit is never taken for one about a release candidate.
func plannerCommit(ctx context.Context, cfg runConfig) string {
	raw, err := command(ctx, cfg.Clones, time.Minute, cfg.Binary, "--version", "--json")
	var build struct {
		Commit      string `json:"commit"`
		CommitState string `json:"commitState"`
	}
	if err != nil || json.Unmarshal(raw, &build) != nil || build.CommitState != "clean" || !hexSHA1.MatchString(build.Commit) {
		return ""
	}
	return build.Commit
}

// resultsDigest is the SHA-256 of the compact JSON encoding of res. Results
// are decoded strictly into the same struct before the digest is recomputed,
// so whitespace and key order do not change it and every field is covered.
func resultsDigest(res results) (string, error) {
	body, err := json.Marshal(res)
	if err != nil {
		return "", err
	}
	return sha(body), nil
}

// checkRunRecord refuses results that are not the ones the run recorded for
// this pre-registration and sealed set.
func checkRunRecord(p loadedPreregistration, seal sealRecord, rec runRecord, res results) error {
	if rec.Profile != runRecordProfile || rec.Runner != p.Runner || rec.PreregistrationSHA256 != p.SHA256 || rec.FaultSetSHA256 != seal.FaultSetSHA256 {
		return refuse("results-digest-mismatch", "the run record is %s for runner %q, pre-registration %s and fault set %s, not %s, %q, %s and the sealed %s",
			rec.Profile, rec.Runner, rec.PreregistrationSHA256, rec.FaultSetSHA256, runRecordProfile, p.Runner, p.SHA256, seal.FaultSetSHA256)
	}
	digest, err := resultsDigest(res)
	if err != nil {
		return err
	}
	if digest != rec.ResultsSHA256 {
		return refuse("results-digest-mismatch", "the results have canonical SHA-256 %s, the run recorded %s", digest, rec.ResultsSHA256)
	}
	return nil
}

func runRunCommand(ctx context.Context, args []string, w io.Writer) int {
	fs := flags("run", "--preregistration FILE --hash FILE --set FILE --seal FILE --root DIR --clones DIR --record FILE [--corvint BIN] [--RUNNER ARGV] [--unrunnable ID]... [--manifest FILE --manifest-hash FILE [--observe NAME=COMMAND]...] [--cost-measures N] [--out FILE]",
		"--preregistration go.prereg.json --hash go.prereg.json.sha256 --set go.faults.json --seal go.seal.json --root REPO_DIR --clones /tmp/fh-clones --record go.run.json --out go.results.json", w)
	prereg := fs.String("preregistration", "", "pre-registration file")
	hash := fs.String("hash", "", "committed SHA-256 file of the pre-registration")
	setPath := fs.String("set", "", "sealed fault set")
	sealPath := fs.String("seal", "", "seal record written by `fault-harness seal`")
	root := fs.String("root", "", "pinned source repository (read only)")
	clones := fs.String("clones", "", "existing private clone parent; each case is removed after execution")
	binary := fs.String("corvint", "corvint", "planner binary path or PATH name")
	goTest := fs.String("go-test", "go test", "space-separated argv prefix that runs `go test`")
	pytest := fs.String("pytest", "python -m pytest", "space-separated argv prefix that runs pytest (the pytest adapter, PYR-V1-010)")
	moreRunners := addRunnerFlags(fs)
	timeout := fs.Duration("timeout", 30*time.Minute, "wall bound per adapter command")
	out := fs.String("out", "", "write the results JSON (default stdout)")
	manifest := fs.String("manifest", "", "PRR-V1 manifest whose pins this host must offer (FIH-V1-009); required for a held-out set")
	manifestHash := fs.String("manifest-hash", "", "committed SHA-256 file of the manifest")
	measures := fs.Int("cost-measures", 0, "FIH-V1-010 measures to apply, in order: 1 one baseline per repository pin; 2 also confirms kills by rerunning only the failing tests")
	recordPath := fs.String("record", "", "write the run record ("+runRecordProfile+") holding the results' SHA-256")
	var unrunnable multiFlag
	fs.Var(&unrunnable, "unrunnable", "test ID declared unrunnable in the pinned image (repeatable)")
	var observe multiFlag
	fs.Var(&observe, "observe", "NAME=COMMAND that prints this host's value of a manifest pin: a toolchain name, "+browserBuildPin+" or "+imageDigestPin+" (repeatable; the toolchain that runs the suite has a default)")
	if code := parse(fs, args, prereg, setPath, sealPath, root, clones, recordPath); code >= 0 {
		return code
	}
	if *measures < 0 || *measures > maxCostMeasures {
		fs.Usage()
		return 2
	}
	// Every refusal below happens before any case is cloned or any test runs.
	// The pin check clones the pin to ask the versions there.
	p, err := loadPreregistration(*prereg, *hash)
	if err != nil {
		return refused(w, err)
	}
	set, setSHA, _, err := loadSealed(p, *setPath, *sealPath)
	if err != nil {
		return refused(w, err)
	}
	opt := moreRunners.apply(adapterOptions{GoTest: strings.Fields(*goTest), Pytest: strings.Fields(*pytest), Timeout: *timeout})
	adapter, err := adapterFor(p.Runner, opt)
	if err != nil {
		return refused(w, err)
	}
	cfg, err := resolveRun(*root, *clones, *binary)
	if err != nil {
		fmt.Fprintln(w, err)
		return 2
	}
	notes := w
	if *out == "" {
		notes = io.Discard // w holds the results JSON
	}
	pins, err := pinsForRun(ctx, notes, p, cfg, set.Cases, opt, *manifest, *manifestHash, observe)
	if err != nil {
		return refused(w, err)
	}
	if pins == nil {
		fmt.Fprintln(notes, "pins: NOT_CHECKED, no --manifest given")
	}
	cfg.Adapter, cfg.Unrunnable = adapter, unrunnable
	if *measures >= 1 {
		cfg.PinSHA = p.Repository.SHA
	}
	cfg.ConfirmFailingOnly = *measures >= 2
	h := newHarness(cfg)
	planner := plannerCommit(ctx, cfg)
	res := results{Profile: resultsProfile, Runner: p.Runner, PreregistrationSHA256: p.SHA256, FaultSetSHA256: setSHA, ExclusionBudget: p.ExclusionBudget, Cases: []caseResult{}, CostMeasures: *measures, Pins: pins, RunnerArgv: runnerArgv(p.Runner, opt)}
	if p.Runner == testid.Minitest {
		res.MinitestScope = opt.MinitestScope
	}
	code := 0
	for _, c := range set.Cases {
		r := caseResult{ID: c.ID, Kind: c.Kind, PR: c.PR, HeadSHA: c.HeadSHA, Status: caseError, Error: "not run", Faults: []faultResult{}}
		if ctx.Err() == nil {
			r = h.runCase(ctx, c)
		}
		if r.Status == caseError {
			code = 1
		}
		if *out != "" {
			fmt.Fprintf(w, "%s %s faults=%d\n", r.ID, r.Status, len(r.Faults))
		}
		res.Cases = append(res.Cases, r)
	}
	res.Baselines = h.baselineRecords()
	digest, err := resultsDigest(res)
	if err != nil {
		fmt.Fprintln(w, err)
		return 2
	}
	if err := report(w, *out, res); err != nil {
		fmt.Fprintln(w, err)
		return 2
	}
	record := runRecord{Profile: runRecordProfile, Runner: p.Runner, PreregistrationSHA256: p.SHA256, FaultSetSHA256: setSHA, ResultsSHA256: digest}
	// A binary replaced during the run did not compute every plan.
	if planner != "" && planner == plannerCommit(ctx, cfg) {
		record.CorvintCommit = planner
	} else if *out != "" {
		fmt.Fprintln(w, "the planner names no single clean commit for this run, so the run record has no corvintCommit")
	}
	if err := report(w, *recordPath, record); err != nil {
		fmt.Fprintln(w, err)
		return 2
	}
	return code
}

// resultFiles are the six inputs that bind results to a sealed set.
type resultFiles struct {
	prereg, hash, set, seal, results, record *string
}

func resultFlags(fs *flag.FlagSet) resultFiles {
	return resultFiles{
		prereg:  fs.String("preregistration", "", "pre-registration file"),
		hash:    fs.String("hash", "", "committed SHA-256 file of the pre-registration"),
		set:     fs.String("set", "", "sealed fault set the results were measured on"),
		seal:    fs.String("seal", "", "seal record written by `fault-harness seal`"),
		results: fs.String("results", "", "results written by `fault-harness run`"),
		record:  fs.String("record", "", "run record written by `fault-harness run` beside the results"),
	}
}

// load reads results and refuses any that are not the recorded measurement of
// exactly the sealed set.
func (f resultFiles) load() (loadedPreregistration, results, error) {
	var res results
	p, err := loadPreregistration(*f.prereg, *f.hash)
	if err != nil {
		return p, res, err
	}
	set, setSHA, rec, err := loadSealed(p, *f.set, *f.seal)
	if err != nil {
		return p, res, err
	}
	body, err := boundedRead(*f.results, 256<<20)
	if err != nil {
		return p, res, err
	}
	if err := decodeStrict(body, &res); err != nil || res.Profile != resultsProfile {
		return p, res, fmt.Errorf("results: want %s: %v", resultsProfile, err)
	}
	if res.PreregistrationSHA256 != p.SHA256 || res.Runner != p.Runner || res.ExclusionBudget != p.ExclusionBudget {
		return p, res, refuse("preregistration-changed", "the results were measured under pre-registration %s, not %s", res.PreregistrationSHA256, p.SHA256)
	}
	recBody, err := boundedRead(*f.record, 1<<20)
	if err != nil {
		return p, res, err
	}
	var runRec runRecord
	if err := decodeStrict(recBody, &runRec); err != nil {
		return p, res, refuse("results-digest-mismatch", "run record: %v", err)
	}
	if err := checkResultsSealed(set, setSHA, rec, res); err != nil {
		return p, res, err
	}
	return p, res, checkRunRecord(p, rec, runRec, res)
}

func runVerdictCommand(_ context.Context, args []string, w io.Writer) int {
	fs := flags("verdict", "--preregistration FILE --hash FILE --set FILE --seal FILE --results FILE --record FILE [--out FILE]",
		"--preregistration go.prereg.json --hash go.prereg.json.sha256 --set go.faults.json --seal go.seal.json --results go.results.json --record go.run.json --out go.verdict.json", w)
	files := resultFlags(fs)
	out := fs.String("out", "", "also write the verdict JSON to this file")
	if code := parse(fs, args, files.prereg, files.set, files.seal, files.results, files.record); code >= 0 {
		return code
	}
	_, res, err := files.load()
	if err != nil {
		return refused(w, err)
	}
	v := buildVerdict(res)
	printVerdict(w, v)
	if *out != "" {
		if err := report(w, *out, v); err != nil {
			fmt.Fprintln(w, err)
			return 2
		}
	}
	if v.Status != statusZeroMiss {
		return 1
	}
	return 0
}
