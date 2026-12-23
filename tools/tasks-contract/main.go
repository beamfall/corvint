// SPDX-License-Identifier: Apache-2.0

// Command tasks-contract checks Corvint's side of the 1.0 contract with corvint-tasks
// (docs/specs/tasks-integration-v1.md). It ships in no release.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"

	"github.com/Beamfall/corvint/internal/appflows"
)

const usage = `usage: tasks-contract <command> [flags]

Check Corvint's side of the 1.0 contract with corvint-tasks. Every command reads local files and
committed Git objects only: none writes, signs, tags or opens a network connection.

commands:
  callers        [--root DIR]
                 Compare the corvint-tasks commands that tracked documentation, examples,
                 integrations, skills, scripts and code start with the vendored supported-command
                 list. Refuses a place where the command cannot be read. Does not see a command
                 written as plain prose, split over two code spans, with only the name in backticks,
                 in a heading or comment inside a Markdown code block, in a code comment, or behind
                 a word such as "and" in a quoted string.
  pin            --tasks-repo DIR
                 Compare the vendored contract files with the corvint-tasks commit that
                 contract/pin.json names, read from the local repository DIR.
  cite           --ticket ID --commit SHA [--root DIR] CITATION...
                 Check a ticket's flow citations, FLOW or FLOW/VARIATION, against the flows
                 declared at the ticket's recorded commit. DIR must declare flows in
                 .corvint/flows.json; this repository does not.
  release-check  --manifest FILE --record FILE --tasks-repo DIR [--root DIR]
                 Before signing a Corvint release candidate, check the version pair in the release
                 manifest, the corvint-tasks tag in the local repository DIR and the conformance
                 record made at that tag. Run it in a checkout of the candidate's commit. The
                 record is trusted input. Prints every reason to refuse.

example:
  go run ./tools/tasks-contract callers

exit status: 0 success; 2 refusal or usage error, with the reasons on stderr; 3 not run, because no
supported-command list is vendored or DIR does not hold the pinned commit.
`

const (
	exitOK      = 0
	exitRefused = 2
	exitNotRun  = 3
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	os.Exit(run(ctx, os.Args[1:], os.Stdout, os.Stderr))
}

func run(ctx context.Context, arguments []string, stdout, stderr io.Writer) int {
	if len(arguments) == 0 {
		fmt.Fprint(stderr, usage)
		return exitRefused
	}
	command, rest := arguments[0], arguments[1:]
	flags := flag.NewFlagSet("tasks-contract "+command, flag.ContinueOnError)
	flags.SetOutput(stderr)
	root := flags.String("root", ".", "Corvint repository root")
	switch command {
	case "help", "--help", "-h":
		fmt.Fprint(stdout, usage)
		return exitOK
	case "callers":
		if flags.Parse(rest) != nil || !complete(flags, stderr, false) {
			return exitRefused
		}
		return runCallers(ctx, *root, stdout, stderr)
	case "pin":
		repo := flags.String("tasks-repo", "", "local corvint-tasks repository that holds the pinned commit")
		if flags.Parse(rest) != nil || !complete(flags, stderr, false) {
			return exitRefused
		}
		return runPin(ctx, vendored(), *repo, stdout, stderr)
	case "cite":
		ticket := flags.String("ticket", "", "ticket ID")
		commit := flags.String("commit", "", "the ticket's recorded commit")
		if flags.Parse(rest) != nil || !complete(flags, stderr, true) {
			return exitRefused
		}
		directory, err := filepath.Abs(*root)
		if err != nil {
			return refuse(stderr, command, err.Error())
		}
		if err := appflows.ResolveCitations(ctx, directory, *ticket, *commit, flags.Args()); err != nil {
			return refuse(stderr, command, err.Error())
		}
		fmt.Fprintf(stdout, "tasks-contract cite: PASS ticket %s, %d citation(s) at %s\n", *ticket, flags.NArg(), *commit)
		return exitOK
	case "release-check":
		in := releaseInputs{contract: vendored(), exempt: outsideList}
		flags.StringVar(&in.manifest, "manifest", "", "release-manifest.json of the release candidate")
		flags.StringVar(&in.record, "record", "", "corvint-tasks conformance record")
		flags.StringVar(&in.tasksRepo, "tasks-repo", "", "local corvint-tasks repository that holds the paired tag")
		if flags.Parse(rest) != nil || !complete(flags, stderr, false) {
			return exitRefused
		}
		in.corvint = *root
		return runReleaseCheck(ctx, in, stdout, stderr)
	}
	fmt.Fprintf(stderr, "tasks-contract: unknown command %q\n%s", command, usage)
	return exitRefused
}

// complete refuses an empty flag, and an argument unless the command takes arguments.
func complete(flags *flag.FlagSet, stderr io.Writer, arguments bool) bool {
	ok := true
	flags.VisitAll(func(f *flag.Flag) {
		if f.Value.String() == "" {
			fmt.Fprintf(stderr, "%s: pass --%s\n", flags.Name(), f.Name)
			ok = false
		}
	})
	if !arguments && flags.NArg() > 0 {
		fmt.Fprintf(stderr, "%s: unexpected arguments %q\n", flags.Name(), flags.Args())
		return false
	}
	return ok
}

func refuse(stderr io.Writer, command, reason string) int {
	fmt.Fprintf(stderr, "tasks-contract %s: REFUSE %s\n", command, reason)
	return exitRefused
}

func runCallers(ctx context.Context, root string, stdout, stderr io.Writer) int {
	c, err := loadContract(vendored())
	if err != nil {
		return refuse(stderr, "callers", err.Error())
	}
	refusals, err := callerRefusals(ctx, c, root, outsideList)
	if err != nil {
		return refuse(stderr, "callers", err.Error())
	}
	return reportCallers(refusals, stdout, stderr)
}

func runPin(ctx context.Context, files fs.FS, repo string, stdout, stderr io.Writer) int {
	c, err := loadContract(files)
	if err != nil {
		return refuse(stderr, "pin", err.Error())
	}
	unverified, refusals := checkPinCommit(ctx, repo, c.pin)
	if unverified != "" {
		fmt.Fprintf(stderr, "tasks-contract pin: NOT_RUN %s: %s\n", reasonPinCommit, unverified)
		return exitNotRun
	}
	refusals = append(refusals, checkOrigin(ctx, repo)...)
	for _, r := range refusals {
		refuse(stderr, "pin", r.String())
	}
	if len(refusals) > 0 {
		return exitRefused
	}
	fmt.Fprintf(stdout, "tasks-contract pin: PASS %d file(s) match %s at %s\n", len(c.pin.Files), c.pin.Repository, c.pin.Commit)
	return exitOK
}

func reportCallers(refusals []refusal, stdout, stderr io.Writer) int {
	for _, r := range refusals {
		if r.code == reasonCommandListMissing {
			fmt.Fprintf(stderr, "tasks-contract callers: NOT_RUN %s\n", r)
			return exitNotRun
		}
		refuse(stderr, "callers", r.String())
	}
	if len(refusals) > 0 {
		return exitRefused
	}
	reportExemptions("callers", outsideList, stdout)
	fmt.Fprintln(stdout, "tasks-contract callers: PASS")
	return exitOK
}

func runReleaseCheck(ctx context.Context, in releaseInputs, stdout, stderr io.Writer) int {
	refusals, err := checkRelease(ctx, in)
	if err != nil {
		return refuse(stderr, "release-check", err.Error())
	}
	for _, r := range refusals {
		refuse(stderr, "release-check", r.String())
	}
	if len(refusals) > 0 {
		return exitRefused
	}
	reportExemptions("release-check", in.exempt, stdout)
	fmt.Fprintln(stdout, "tasks-contract release-check: PASS")
	return exitOK
}
