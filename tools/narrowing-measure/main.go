// SPDX-License-Identifier: Apache-2.0

// Command narrowing-measure measures how much Corvint narrows each runner's
// tests, against a bar the owner froze before the release candidate (NMS-V1).
// It reads run evidence and computes no plan, runs no test and trusts no
// verdict it is handed: a missing, partial, stale or self-reported input is
// NOT_RUN and never a pass.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
)

const usage = `Usage: narrowing-measure COMMAND [FLAGS]

Commands:
  list       build a repository's replay PR list from its history (NMS-V1-005, 010)
  bar-check  check that a bar file is the frozen one (NMS-V1-005)
  measure    measure one runner at one Corvint commit against the frozen bar
             (NMS-V1-001 to 004, 006, 009)
  replay     report the selection size of a replayed list (NMS-V1-010)
  agreement  compare narrowed and full outcomes over a list (NMS-V1-011)
  release    judge the seven runners at the candidate and RC commits (NMS-V1-007)

Run "narrowing-measure COMMAND --help" for a command's flags and an example.
Exit 0: the list is OK, the bar is frozen, or the runner is PASS or PUBLISH-ONLY,
the replay or agreement report is complete, or the release verdict is SHIP.
Exit 1: any other status, or a refusal. Exit 2: an invocation error.
`

// repeated is a flag that may be given more than once.
type repeated []string

func (r *repeated) String() string { return strings.Join(*r, ",") }

func (r *repeated) Set(value string) error {
	*r = append(*r, value)
	return nil
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "-h", "--help", "help":
		fmt.Fprint(stdout, usage)
		return 0
	case "list":
		return runList(ctx, args[1:], stdout, stderr)
	case "bar-check":
		return runBarCheck(ctx, args[1:], stdout, stderr)
	case "measure":
		return runMeasure(ctx, args[1:], stdout, stderr)
	case "replay", "agreement":
		return runReplay(ctx, args[0], args[1:], stdout, stderr)
	case "release":
		return runRelease(args[1:], stdout, stderr)
	}
	fmt.Fprintf(stderr, "narrowing-measure: unknown command %q\n%s", args[0], usage)
	return 2
}

// flags builds a flag set whose usage prints the form and an example.
func flags(name, line, example string, stderr io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet("narrowing-measure "+name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), "Usage: narrowing-measure %s %s\nExample: narrowing-measure %s %s\n", name, line, name, example)
		fs.PrintDefaults()
	}
	return fs
}

// parse returns -1 to continue, else the exit code. Help goes to stdout.
func parse(fs *flag.FlagSet, args []string, stdout io.Writer, required ...*string) int {
	if slices.ContainsFunc(args, func(a string) bool { return a == "-h" || a == "-help" || a == "--help" }) {
		fs.SetOutput(stdout)
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 0 || slices.ContainsFunc(required, func(s *string) bool { return *s == "" }) {
		fs.Usage()
		return 2
	}
	return -1
}

// failed prints err. A typed refusal exits 1, anything else 2.
func failed(stderr io.Writer, err error) int {
	fmt.Fprintf(stderr, "narrowing-measure: %v\n", err)
	if refusalCode(err) != "" {
		return 1
	}
	return 2
}

func runList(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flags("list", "--root DIR --repository NAME --pin FULL_SHA [--limit N | --held-out-draw FILE] [--out FILE]",
		"--root ../vite --repository vitejs/vite --pin 0123456789012345678901234567890123456789 --out vitest.pulls.json", stderr)
	root := fs.String("root", "", "full clone of the pinned repository (read only)")
	repository := fs.String("repository", "", "repository name to record")
	pin := fs.String("pin", "", "pinned commit, a full SHA")
	limit := fs.Int("limit", 0, "keep the newest N PRs of the 12-month window, at least 100; 0 keeps all")
	draw := fs.String("held-out-draw", "", "committed draw record; builds the 50 newest PRs of a drawn repository instead")
	out := fs.String("out", "", "write the list to this file (default stdout)")
	if code := parse(fs, args, stdout, root, repository, pin); code >= 0 {
		return code
	}
	if !hexSHA1.MatchString(*pin) || *limit != 0 && (*limit < minimumWindow || *draw != "") {
		fs.Usage()
		return 2
	}
	request := listRequest{Root: *root, Repository: *repository, Pin: *pin, Mode: modeWindow, Limit: *limit}
	if *draw != "" {
		request.Mode = modeHeldOut
		if err := checkDrawn(ctx, *draw, *repository); err != nil {
			return failed(stderr, err)
		}
	}
	list, err := buildList(ctx, request)
	if err != nil {
		return failed(stderr, err)
	}
	if err := writeReport(stdout, *out, list); err != nil {
		return failed(stderr, err)
	}
	fmt.Fprintf(stderr, "narrowing-measure: %s %s: %d merged PRs found, %d kept, %d commits name no PR %s\n",
		list.Repository, list.Status, list.Found, len(list.PullRequests), list.Unnumbered, list.Reason)
	if list.Status != "OK" {
		return 1
	}
	return 0
}

func runBarCheck(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flags("bar-check", "--bar FILE --hash FILE", "--bar tools/narrowing-measure/bar.json --hash tools/narrowing-measure/bar.json.sha256", stderr)
	name := fs.String("bar", "", "bar file")
	hash := fs.String("hash", "", "file holding the bar file's SHA-256")
	if code := parse(fs, args, stdout, name, hash); code >= 0 {
		return code
	}
	bar, err := loadBar(ctx, *name, *hash)
	if err != nil {
		return failed(stderr, err)
	}
	for _, entry := range bar.Runners {
		if _, err := bar.list(ctx, entry.Runner); err != nil {
			return failed(stderr, err)
		}
	}
	fmt.Fprintf(stdout, "frozen %s in commit %s\n", bar.SHA256, bar.FreezeCommit)
	return 0
}

func runMeasure(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flags("measure", "--bar FILE --hash FILE --runner NAME --commit FULL_SHA --evidence DIR... --manifests DIR..."+
		" --preregistration FILE --preregistration-hash FILE --set FILE --seal FILE --results FILE --record FILE [--fault-harness BIN] [--out FILE]",
		"--bar bar.json --hash bar.json.sha256 --runner go --commit 0123456789012345678901234567890123456789 --evidence repo/.git/corvint/evidence"+
			" --manifests manifests --preregistration go.prereg.json --preregistration-hash go.prereg.json.sha256 --set go.faults.json"+
			" --seal go.seal.json --results go.results.json --record go.run.json --out go.narrowing.json", stderr)
	name := fs.String("bar", "", "frozen bar file")
	hash := fs.String("hash", "", "file holding the bar file's SHA-256")
	runner := fs.String("runner", "", "runner to measure")
	commit := fs.String("commit", "", "Corvint commit under measurement, a full SHA")
	var stores, manifests repeated
	fs.Var(&manifests, "manifests", "directory of the runs' corvint test --manifest files (repeatable)")
	fs.Var(&stores, "evidence", "run evidence store, <git-dir>/corvint/evidence (repeatable)")
	files := proofFiles{}
	fs.StringVar(&files.Binary, "fault-harness", "fault-harness", "fault-harness binary that recomputes the verdict")
	fs.StringVar(&files.Preregistration, "preregistration", "", "fault-harness pre-registration")
	fs.StringVar(&files.Hash, "preregistration-hash", "", "committed SHA-256 of the pre-registration")
	fs.StringVar(&files.Set, "set", "", "sealed fault set")
	fs.StringVar(&files.Seal, "seal", "", "seal record")
	fs.StringVar(&files.Results, "results", "", "fault-harness run results")
	fs.StringVar(&files.Record, "record", "", "fault-harness run record")
	out := fs.String("out", "", "write the report to this file (default stdout)")
	if code := parse(fs, args, stdout, name, hash, runner, commit); code >= 0 {
		return code
	}
	if !hexSHA1.MatchString(*commit) || len(stores) == 0 || len(manifests) == 0 {
		fs.Usage()
		return 2
	}
	bar, err := loadBar(ctx, *name, *hash)
	if err != nil {
		return failed(stderr, err)
	}
	list, err := bar.list(ctx, *runner)
	if err != nil {
		return failed(stderr, err)
	}
	found, err := loadEvidence(stores, manifests, *commit)
	if err != nil {
		return failed(stderr, err)
	}
	entry, _ := bar.runner(*runner)
	report := measureRunner(bar, entry, list, found, recomputeProof(ctx, files, entry, *commit), *commit)
	if err := writeReport(stdout, *out, report); err != nil {
		return failed(stderr, err)
	}
	printSummary(stderr, report)
	if report.Status != statusPass && report.Status != statusPublishOnly {
		return 1
	}
	return 0
}

// printSummary prints the status and every full-suite fallback (NMS-V1-009).
func printSummary(w io.Writer, report runnerReport) {
	fmt.Fprintf(w, "narrowing-measure: %s %s %s\n", report.Runner, report.Status, strings.Join(report.Reasons, " "))
	fmt.Fprintf(w, "narrowing-measure: %d of %d measured PRs narrowed; %d listed, %d excluded, %d NOT_RUN; cost ratio %s\n",
		report.NarrowedPullRequests, report.MeasuredPullRequests, report.ListedPullRequests,
		len(report.ExcludedPullRequests), len(report.NotRunPullRequests), report.CostStatus)
	for _, entry := range report.Fallbacks {
		fmt.Fprintf(w, "narrowing-measure: %s ran in full on %d PRs: %s\n", report.Runner, len(entry.PullRequests), entry.Reason)
	}
	for _, problem := range report.InputProblems {
		fmt.Fprintf(w, "narrowing-measure: input %s\n", problem)
	}
}
