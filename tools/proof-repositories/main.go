// SPDX-License-Identifier: Apache-2.0
// Command proof-repositories pins, fetches, pools and draws the public
// repositories that carry the 1.0 selection proof, and gates held-out runs
// (PRR-V1). It is release-evidence tooling, not a product command. It never
// executes fetched content and never writes to a remote.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"syscall"
)

type subcommand struct {
	name, summary, line, example string
	// setup registers the flags and returns the required ones and the action.
	setup func(fs *flag.FlagSet) (required []*string, action func(context.Context, io.Writer) error)
}

const (
	dataDir      = "benchmarks/proof-repositories"
	poolsDir     = dataDir + "/heldout"
	drawFile     = poolsDir + "/draw.json"
	manifestsDir = dataDir + "/named"
	ruleFile     = dataDir + "/rule.json"
)

// errBlocked marks a completed measurement that does not pass.
var errBlocked = errors.New("blocked")

func commands() []subcommand {
	return []subcommand{
		{"check-manifest", "check a manifest against its hash and list what is not pinned (PRR-V1-003)",
			"--manifest FILE [--complete]", "--manifest " + manifestsDir + "/go.json", setupCheckManifest},
		{"check-rule", "check one manifest's measured values against the rule (PRR-V1-001, 002)",
			"[--rule FILE] --manifest FILE", "--manifest " + manifestsDir + "/rspec.json", setupCheckRule},
		{"hash-rule", "hash the rule once all seven named repositories pass (PRR-V1-001, 002)",
			"[--rule FILE] [--named DIR] [--pools DIR]", "--rule " + ruleFile, setupHashRule},
		{"check-swap", "check a replacement for a primary that fails or cannot be measured (PRR-V1-010)",
			"[--rule FILE] [--pools DIR] --manifest FILE", "--manifest " + manifestsDir + "/playwright.json", setupCheckSwap},
		{"check-flow-file", "refuse to seal the Playwright fault set before its flows are frozen (PRR-V1-003)",
			"--manifest FILE --flow-file FILE", "--manifest " + manifestsDir + "/playwright.json --flow-file .corvint/flows.json", setupCheckFlowFile},
		{"fetch", "fetch a repository at its pin into a new directory (PRR-V1-003)",
			"--manifest FILE --dest DIR [--from URL]", "--manifest " + manifestsDir + "/go.json --dest /tmp/lazygit", setupFetch},
		{"verify-checkout", "check a checkout against its pin before a run (PRR-V1-003)",
			"--manifest FILE --checkout DIR", "--manifest " + manifestsDir + "/go.json --checkout /tmp/lazygit", setupVerifyCheckout},
		{"seal-pools", "check and hash the four held-out pools (PRR-V1-005, 011)",
			"[--rule FILE] [--named DIR] [--pools DIR]", "--named " + manifestsDir, setupSealPools},
		{"draw", "draw one repository per family, once (PRR-V1-004)",
			"(--tag TAG | --fixture-seed SHA) [--pools DIR] --out FILE", "--tag " + firstCandidateTag + " --out " + poolsDir + "/draw.json", setupDraw},
		{"verify-draw", "recompute a draw from its seed and the sealed pools (PRR-V1-004)",
			"--draw FILE [--pools DIR] [--repo DIR] [--remote NAME]", "--draw " + poolsDir + "/draw.json", setupVerifyDraw},
		{"freeze-list", "write and hash the drawn list with its check results (PRR-V1-004, 005)",
			"--draw FILE --checks FILE [--rule FILE] [--pools DIR] [--repo DIR] [--remote NAME] --out FILE",
			"--draw " + poolsDir + "/draw.json --checks checks.json --out " + poolsDir + "/list.json", setupFreezeList},
		{"gate-heldout", "allow or refuse one held-out run (PRR-V1-007, 009)",
			"--tag TAG --list FILE [--rule FILE] [--pools DIR] --family FAMILY --checkout DIR --box NAME [--out FILE]",
			"--tag " + firstCandidateTag + " --list " + poolsDir + "/list.json --family go --checkout /tmp/held --box windows-wsl2", setupGateHeldout},
		{"plan-e2e", "select every E2E test of a held-out repository (PRR-V1-007)",
			"--tests FILE [--out FILE]", "--tests e2e-tests.txt", setupPlanE2E},
		{"verdict", "apply the held-out blocking conditions to two runs (PRR-V1-008)",
			"--first FILE --second FILE [--gate FILE] [--out FILE]", "--first run-1.json --second run-2.json --gate gate.json", setupVerdict},
	}
}

func usage(w io.Writer) {
	fmt.Fprint(w, "Usage: proof-repositories COMMAND [FLAGS]\n\nCommands:\n")
	for _, c := range commands() {
		fmt.Fprintf(w, "  %-16s %s\n", c.name, c.summary)
	}
	fmt.Fprint(w, `
Run "proof-repositories COMMAND --help" for a command's flags and an example.
Exit 0 means the check passed; 1 a named refusal or a blocking result; 2 an invocation or input error.
`)
}

func run(ctx context.Context, args []string, w io.Writer) int {
	if len(args) == 0 {
		usage(w)
		return 2
	}
	if slices.Contains([]string{"-h", "--help", "help"}, args[0]) {
		usage(w)
		return 0
	}
	i := slices.IndexFunc(commands(), func(c subcommand) bool { return c.name == args[0] })
	if i < 0 {
		fmt.Fprintf(w, "proof-repositories: unknown command %q\n", args[0])
		usage(w)
		return 2
	}
	c := commands()[i]
	fs := flag.NewFlagSet("proof-repositories "+c.name, flag.ContinueOnError)
	fs.SetOutput(w)
	fs.Usage = func() {
		fmt.Fprintf(w, "Usage: proof-repositories %s %s\nExample: proof-repositories %s %s\n", c.name, c.line, c.name, c.example)
		fs.PrintDefaults()
	}
	required, action := c.setup(fs)
	if err := fs.Parse(args[1:]); errors.Is(err, flag.ErrHelp) {
		return 0
	} else if err != nil {
		return 2
	}
	if fs.NArg() != 0 || slices.ContainsFunc(required, func(s *string) bool { return *s == "" }) {
		fs.Usage()
		return 2
	}
	err := action(ctx, w)
	var r *refusal
	switch {
	case err == nil:
		return 0
	case errors.Is(err, errBlocked):
		return 1
	case errors.As(err, &r):
		fmt.Fprintf(w, "refused: %v\n", err)
		return 1
	}
	fmt.Fprintf(w, "proof-repositories: %v\n", err)
	return 2
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	os.Exit(run(ctx, os.Args[1:], os.Stdout))
}

func manifestFlag(fs *flag.FlagSet) *string {
	return fs.String("manifest", "", "manifest file; its hash file is FILE.sha256")
}
func ruleFlag(fs *flag.FlagSet) *string {
	return fs.String("rule", ruleFile, "selection rule; its hash file is FILE.sha256")
}
func poolsFlag(fs *flag.FlagSet) *string {
	return fs.String("pools", poolsDir, "directory of the four pool files")
}

// fixtureNotice marks the output of every command that ran on a fixture.
const fixtureNotice = "FIXTURE %s; not release evidence\n"

// candidateFlags name where the first candidate tag is read.
func candidateFlags(fs *flag.FlagSet, q *drawRequest) {
	fs.StringVar(&q.Repo, "repo", ".", "Corvint repository that holds the tag and the pools")
	fs.StringVar(&q.Remote, "remote", "origin", "remote that must have the tag")
	fs.StringVar(&q.Pools, "pools", poolsDir, "directory of the four pool files")
}

// emit writes v as indented JSON to out, or to w when out is empty.
func emit(w io.Writer, out string, v any) error {
	body, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if out == "" {
		_, err = fmt.Fprintf(w, "%s\n", body)
		return err
	}
	return os.WriteFile(out, append(body, '\n'), 0o644) //nolint:gosec // G306: a public JSON record the operator asked for
}

func setupCheckManifest(fs *flag.FlagSet) ([]*string, func(context.Context, io.Writer) error) {
	path := manifestFlag(fs)
	complete := fs.Bool("complete", false, "refuse while a required pin is missing")
	return []*string{path}, func(_ context.Context, w io.Writer) error {
		m, err := loadManifest(*path)
		if err != nil {
			return err
		}
		fmt.Fprintf(w, "%s: %s at %s\n", m.Runner, m.Repository.Slug, m.Repository.SHA)
		unpinned, reported := m.open()
		for _, o := range append(slices.Clone(unpinned), reported...) {
			fmt.Fprintf(w, "open: %s\n", o)
		}
		if *complete && len(unpinned) > 0 {
			return refuse("manifest-incomplete", "%d required pins are missing, first %s", len(unpinned), unpinned[0])
		}
		return nil
	}
}

func reportRule(w io.Writer, hashed bool) {
	if !hashed {
		fmt.Fprintln(w, "rule: not hashed yet")
	}
}

func setupCheckRule(fs *flag.FlagSet) ([]*string, func(context.Context, io.Writer) error) {
	rulePath, path := ruleFlag(fs), manifestFlag(fs)
	return []*string{rulePath, path}, func(ctx context.Context, w io.Writer) error {
		r, hashed, err := loadRule(ctx, *rulePath)
		if err != nil {
			return err
		}
		m, err := loadManifest(*path)
		if err != nil {
			return err
		}
		reportRule(w, hashed)
		for _, c := range evaluate(r, m) {
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", c.Result, c.Name, c.Value, c.Source)
		}
		return requirePass(r, m)
	}
}

func setupHashRule(fs *flag.FlagSet) ([]*string, func(context.Context, io.Writer) error) {
	rulePath, pools := ruleFlag(fs), poolsFlag(fs)
	named := fs.String("named", manifestsDir, "directory of the seven named manifests")
	return []*string{rulePath, pools, named}, func(ctx context.Context, w io.Writer) error {
		r, _, err := loadRule(ctx, *rulePath)
		if err != nil {
			return err
		}
		ms, err := loadNamed(*named)
		if err != nil {
			return err
		}
		ps, err := loadPools(boundedRead, *pools)
		if err != nil {
			return err
		}
		if err := checkRuleReady(r, ms, ps); err != nil {
			return err
		}
		if err := writeHashFile(*rulePath); err != nil {
			return err
		}
		fmt.Fprintf(w, "hashed %s\n", *rulePath)
		return nil
	}
}

func setupCheckSwap(fs *flag.FlagSet) ([]*string, func(context.Context, io.Writer) error) {
	rulePath, path, pools := ruleFlag(fs), manifestFlag(fs), poolsFlag(fs)
	return []*string{rulePath, path, pools}, func(ctx context.Context, w io.Writer) error {
		r, hashed, err := loadRule(ctx, *rulePath)
		if err != nil {
			return err
		}
		// A swap is chosen before the rule is hashed; the hash then binds it.
		m, err := loadManifest(*path)
		if err != nil {
			return err
		}
		if hashed && r.Named[m.Runner] != m.Repository.Slug {
			return refuse("rule-already-hashed", "the hashed rule names %s for %s", r.Named[m.Runner], m.Runner)
		}
		ps, err := loadPools(boundedRead, *pools)
		if err != nil {
			return err
		}
		if err := checkSwap(r, m, ps); err != nil {
			return err
		}
		if s := m.Swap; s.unmeasurable() {
			fmt.Fprintf(w, "%s: %s cannot be measured by the rule: %s (%s, %s)\n",
				s.Replaces, s.FailedCriterion, s.Evidence.Reason, s.Evidence.Source, s.Evidence.Date)
		}
		fmt.Fprintf(w, "%s replaces %s for %s\n", m.Repository.Slug, m.Swap.Replaces, m.Runner)
		return nil
	}
}

func setupCheckFlowFile(fs *flag.FlagSet) ([]*string, func(context.Context, io.Writer) error) {
	path := manifestFlag(fs)
	flows := fs.String("flow-file", "", "the frozen flow declaration file")
	return []*string{path, flows}, func(_ context.Context, w io.Writer) error {
		m, err := loadManifest(*path)
		if err != nil {
			return err
		}
		if err := checkFlowFile(m, *flows); err != nil {
			return err
		}
		fmt.Fprintf(w, "flow file frozen at %s\n", m.FlowFile.SHA256)
		return nil
	}
}

func setupFetch(fs *flag.FlagSet) ([]*string, func(context.Context, io.Writer) error) {
	path := manifestFlag(fs)
	dest := fs.String("dest", "", "directory to create")
	from := fs.String("from", "", "fetch from this mirror or local clone instead of the repository URL; the pin is checked either way")
	return []*string{path, dest}, func(ctx context.Context, w io.Writer) error {
		m, err := loadManifest(*path)
		if err != nil {
			return err
		}
		if *from == "" {
			*from = m.Repository.URL
		}
		if err := fetchPin(ctx, m, *from, *dest); err != nil {
			return err
		}
		fmt.Fprintf(w, "fetched %s at %s into %s\n", m.Repository.Slug, m.Repository.SHA, *dest)
		return nil
	}
}

func setupVerifyCheckout(fs *flag.FlagSet) ([]*string, func(context.Context, io.Writer) error) {
	path := manifestFlag(fs)
	checkout := fs.String("checkout", "", "fetched directory")
	return []*string{path, checkout}, func(ctx context.Context, w io.Writer) error {
		m, err := loadManifest(*path)
		if err != nil {
			return err
		}
		if err := verifyCheckout(ctx, *checkout, m); err != nil {
			return err
		}
		fmt.Fprintf(w, "%s is at its pin\n", *checkout)
		return nil
	}
}

func setupSealPools(fs *flag.FlagSet) ([]*string, func(context.Context, io.Writer) error) {
	rulePath, pools := ruleFlag(fs), poolsFlag(fs)
	named := fs.String("named", "", "directory of the named manifests, whose alternates are kept out as well")
	return []*string{rulePath, pools}, func(ctx context.Context, w io.Writer) error {
		r, hashed, err := loadRule(ctx, *rulePath)
		if err != nil {
			return err
		}
		var also []string
		if *named != "" {
			ms, err := loadNamed(*named)
			if err != nil {
				return err
			}
			for _, m := range ms {
				also = append(append(also, m.Repository.Slug), m.Alternates...)
			}
		}
		sums, err := sealPools(ctx, *pools, r, also)
		if err != nil {
			return err
		}
		reportRule(w, hashed)
		for _, f := range families {
			fmt.Fprintf(w, "sealed %s %s\n", filepath.Base(poolPath(*pools, f.Name)), sums[f.Name])
		}
		return nil
	}
}

func reportDraw(w io.Writer, d draw) {
	if d.Fixture {
		fmt.Fprintf(w, fixtureNotice, "draw")
	}
	for _, f := range d.Families {
		fmt.Fprintf(w, "%s\t%d of %d\t%s\n", f.Family, f.Index, f.PoolSize, f.Slug)
	}
}

func setupDraw(fs *flag.FlagSet) ([]*string, func(context.Context, io.Writer) error) {
	var q drawRequest
	candidateFlags(fs, &q)
	fs.StringVar(&q.Tag, "tag", "", "first pushed candidate tag, whose commit is the seed")
	seed := fs.String("fixture-seed", "", "rehearse with this 40-digit seed; the record is marked as a fixture")
	fs.StringVar(&q.Out, "out", "", "draw record to create")
	return []*string{&q.Pools, &q.Out}, func(ctx context.Context, w io.Writer) error {
		if (q.Tag == "") == (*seed == "") {
			return errors.New("give one of --tag and --fixture-seed")
		}
		var d draw
		var err error
		if *seed != "" {
			if d, err = computeDraw(boundedRead, q.Pools, *seed); err == nil {
				d.Fixture = true
				err = createJSON(q.Out, "held-out-already-drawn", d)
			}
		} else {
			d, err = drawFromTag(ctx, q)
		}
		if err != nil {
			return err
		}
		reportDraw(w, d)
		return nil
	}
}

func setupVerifyDraw(fs *flag.FlagSet) ([]*string, func(context.Context, io.Writer) error) {
	var q drawRequest
	candidateFlags(fs, &q)
	path := fs.String("draw", "", "draw record")
	return []*string{&q.Pools, path}, func(ctx context.Context, w io.Writer) error {
		var d draw
		if err := readEvidence(*path, &d); err != nil {
			return err
		}
		if _, err := proveDraw(ctx, q, d); err != nil {
			return err
		}
		reportDraw(w, d)
		return nil
	}
}

func setupFreezeList(fs *flag.FlagSet) ([]*string, func(context.Context, io.Writer) error) {
	rulePath := ruleFlag(fs)
	var q drawRequest
	candidateFlags(fs, &q)
	drawPath := fs.String("draw", "", "draw record")
	checks := fs.String("checks", "", "check results of the drawn repositories")
	out := fs.String("out", "", "drawn list to create, with its hash file")
	return []*string{rulePath, &q.Pools, drawPath, checks, out}, func(ctx context.Context, w io.Writer) error {
		r, hashed, err := loadRule(ctx, *rulePath)
		if err != nil {
			return err
		}
		var d draw
		if err := readEvidence(*drawPath, &d); err != nil {
			return err
		}
		if !hashed && !d.Fixture {
			return refuse("rule-unhashed", "the rule must be hashed before a drawn list is frozen")
		}
		pools, err := proveDraw(ctx, q, d)
		if err != nil {
			return err
		}
		var c drawnChecks
		if err := readEvidence(*checks, &c); err != nil {
			return err
		}
		l, err := freezeList(d, c, r, pools)
		if err != nil {
			return err
		}
		if err := createJSON(*out, "held-out-list-frozen", l); err != nil {
			return err
		}
		if err := writeHashFile(*out); err != nil {
			return err
		}
		if l.Fixture {
			fmt.Fprintf(w, fixtureNotice, "list")
		}
		for _, e := range l.Families {
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", e.Family, e.Slug, e.Status, e.FailedCheck)
		}
		return nil
	}
}

func setupGateHeldout(fs *flag.FlagSet) ([]*string, func(context.Context, io.Writer) error) {
	q := gateRequest{OS: runtime.GOOS}
	fs.StringVar(&q.Repo, "repo", ".", "Corvint checkout under test")
	fs.StringVar(&q.Remote, "remote", "origin", "remote that must have the tag")
	fs.StringVar(&q.Tag, "tag", "", "candidate tag that is checked out")
	fs.StringVar(&q.List, "list", "", "frozen drawn list")
	fs.StringVar(&q.Pools, "pools", poolsDir, "directory of the four pool files, read at "+firstCandidateTag)
	fs.StringVar(&q.Rule, "rule", ruleFile, "hashed selection rule")
	fs.StringVar(&q.Family, "family", "", "go, js-ts, python or ruby")
	fs.StringVar(&q.Checkout, "checkout", "", "held-out repository checkout")
	fs.StringVar(&q.Box, "box", "", "benchmark box that runs it, recorded as stated")
	out := fs.String("out", "", "gate record; standard output when empty")
	return []*string{&q.List, &q.Pools, &q.Rule, &q.Family, &q.Checkout}, func(ctx context.Context, w io.Writer) error {
		rec, err := heldoutGate(ctx, q)
		if err != nil {
			return err
		}
		return emit(w, *out, rec)
	}
}

func setupPlanE2E(fs *flag.FlagSet) ([]*string, func(context.Context, io.Writer) error) {
	tests := fs.String("tests", "", "file with one E2E test ID per line")
	out := fs.String("out", "", "plan file; standard output when empty")
	return []*string{tests}, func(_ context.Context, w io.Writer) error {
		body, err := boundedRead(*tests)
		if err != nil {
			return err
		}
		p, err := planE2E(string(body))
		if err != nil {
			return err
		}
		return emit(w, *out, p)
	}
}

func setupVerdict(fs *flag.FlagSet) ([]*string, func(context.Context, io.Writer) error) {
	first := fs.String("first", "", "first run result")
	second := fs.String("second", "", "identical rerun's result")
	gate := fs.String("gate", "", "gate record that allowed the runs; required unless they are fixtures")
	out := fs.String("out", "", "verdict file; standard output when empty")
	return []*string{first, second}, func(_ context.Context, w io.Writer) error {
		var a, b heldoutRun
		if err := readEvidence(*first, &a); err != nil {
			return err
		}
		if err := readEvidence(*second, &b); err != nil {
			return err
		}
		v, err := buildHeldoutVerdict(a, b)
		if err != nil {
			return err
		}
		if !v.Fixture {
			if *gate == "" {
				return refuse("gate-record-missing", "a real verdict needs --gate")
			}
			var g gateRecord
			if err := readEvidence(*gate, &g); err != nil {
				return err
			}
			if err := checkGateRecord(a, g); err != nil {
				return err
			}
		}
		if v.Fixture {
			// A rehearsal never passes: neither its status nor its exit code
			// can be mistaken for a held-out result.
			v.Status = "FIXTURE_" + v.Status
		}
		if err := emit(w, *out, v); err != nil {
			return err
		}
		if v.Fixture && *out != "" {
			fmt.Fprintf(w, fixtureNotice, "verdict")
		}
		if v.Status != statusPass {
			return errBlocked
		}
		return nil
	}
}
