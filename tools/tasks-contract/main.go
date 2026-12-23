// SPDX-License-Identifier: Apache-2.0

// Command tasks-contract checks Corvint's side of the 1.0 contract with corvint-tasks
// (docs/specs/tasks-integration-v1.md). It ships in no release.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"

	"github.com/Beamfall/corvint/internal/appflows"
)

const usage = `usage: tasks-contract <command> [flags]

Check Corvint's side of the 1.0 contract with corvint-tasks. Every command reads local files and
committed Git objects only: none writes, signs, tags or opens a network connection.

commands:
  callers        [--root DIR]
                 Compare every corvint-tasks command that the examples, integrations, skills and
                 documentation name with the vendored supported-command list.
  cite           --ticket ID --commit SHA [--root DIR] CITATION...
                 Check a ticket's flow citations, FLOW or FLOW/VARIATION, against the flows
                 declared at the ticket's recorded commit.
  release-check  --manifest FILE --record FILE --tasks-repo DIR [--root DIR]
                 Before signing a Corvint release candidate, check the version pair in the release
                 manifest, the corvint-tasks tag in the local repository DIR and the conformance
                 record made at that tag. Prints every reason to refuse.

example:
  go run ./tools/tasks-contract cite --ticket V1-1 --commit HEAD checkout checkout/checkout.happy

exit status: 0 success; 2 refusal or usage error, with the reasons on stderr; 3 not run, because no
supported-command list is vendored.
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
		if flags.Parse(rest) != nil || !complete(flags, stderr, 0) {
			return exitRefused
		}
		return runCallers(*root, stdout, stderr)
	case "cite":
		ticket := flags.String("ticket", "", "ticket ID")
		commit := flags.String("commit", "", "the ticket's recorded commit")
		if flags.Parse(rest) != nil || !complete(flags, stderr, -1) {
			return exitRefused
		}
		if err := appflows.ResolveCitations(ctx, *root, *ticket, *commit, flags.Args()); err != nil {
			return refuse(stderr, command, err.Error())
		}
		fmt.Fprintf(stdout, "tasks-contract cite: PASS ticket %s, %d citation(s) at %s\n", *ticket, flags.NArg(), *commit)
		return exitOK
	case "release-check":
		in := releaseInputs{contract: vendored()}
		flags.StringVar(&in.manifest, "manifest", "", "release-manifest.json of the release candidate")
		flags.StringVar(&in.record, "record", "", "corvint-tasks conformance record")
		flags.StringVar(&in.tasksRepo, "tasks-repo", "", "local corvint-tasks repository that holds the paired tag")
		if flags.Parse(rest) != nil || !complete(flags, stderr, 0) {
			return exitRefused
		}
		in.corvint = os.DirFS(*root)
		return runReleaseCheck(ctx, in, stdout, stderr)
	}
	fmt.Fprintf(stderr, "tasks-contract: unknown command %q\n%s", command, usage)
	return exitRefused
}

// complete refuses an empty flag, a stray argument (positional 0) and a missing one (positional -1).
func complete(flags *flag.FlagSet, stderr io.Writer, positional int) bool {
	ok := true
	flags.VisitAll(func(f *flag.Flag) {
		if f.Value.String() == "" {
			fmt.Fprintf(stderr, "%s: pass --%s\n", flags.Name(), f.Name)
			ok = false
		}
	})
	if positional == 0 && flags.NArg() > 0 {
		fmt.Fprintf(stderr, "%s: unexpected arguments %q\n", flags.Name(), flags.Args())
		return false
	}
	if positional < 0 && flags.NArg() == 0 {
		fmt.Fprintf(stderr, "%s: pass at least one citation\n", flags.Name())
		return false
	}
	return ok
}

func refuse(stderr io.Writer, command, reason string) int {
	fmt.Fprintf(stderr, "tasks-contract %s: REFUSE %s\n", command, reason)
	return exitRefused
}

func runCallers(root string, stdout, stderr io.Writer) int {
	c, err := loadContract(vendored())
	if err != nil {
		return refuse(stderr, "callers", err.Error())
	}
	refusals, err := callerRefusals(c, os.DirFS(root))
	if err != nil {
		return refuse(stderr, "callers", err.Error())
	}
	return reportCallers(refusals, stdout, stderr)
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
	fmt.Fprintln(stdout, "tasks-contract release-check: PASS")
	return exitOK
}
