// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"io"
	"slices"
	"strings"

	"github.com/Beamfall/corvint/internal/agenthook"
)

const agentHelp = `Serve the coding agent packages: hooks, manifest and doctor (experimental, AGT-V1).

Usage:
  corvint [--root PATH] agent hook EVENT --host HOST [--supported MIN..MAX]
  corvint agent manifest [--json]
  corvint [--root PATH] agent doctor [--host HOST] [--package DIR]
      [--agent-version VERSION] [--json]

Required: hook, manifest or doctor; hook also needs EVENT and --host.
HOST is claude-code, codex, opencode or pi. A package's shim calls hook; people
call doctor.

hook  Read one host event as JSON on stdin and print what the host shows. EVENT
is the host's own event name; corvint agent manifest lists the names. A session
start prints one readiness line. An edit records its path and prints nothing. The
end of a turn names the tests corvint affected selects for the session's changes,
which of them have no receipt for this tree, and one corvint test command. After
a compaction the pending tests are printed again. When any of that cannot be
known the answer is "UNKNOWN, run all" and a reason code; it counts only receipts
of a full run. No receipt counts at all while the working tree has files no
receipt covers (a submodule, a nested repository, hidden index entries) or the
session has an edit Git does not show. The report then gives that reason, and a
passing run does not clear it. Git-ignored files such as node_modules do not stop
a receipt from counting; the report then says that they were not checked
(AGT-V1-014). A hook never runs a test and never refuses a tool call. On Claude
Code and Codex the end-of-turn answer holds the turn open once per state of the
tree, unless every selected test has a receipt that counts. A make target or
a CI job never has one, so the report marks it as not run.
--supported is the version range the package declares. Outside it the session
start says so and every other event prints nothing.
Budgets: 1 s for an edit, 3 s for every other event (AGT-V1-015).
CORVINT_HOOKS=off turns every hook off (AGT-V1-021).
Exit: 0 whatever happens, because a host reads another code as an order to hold
the turn open. A malformed command line prints agent-invalid-arguments on stderr
and nothing on stdout; stdin is not read. It exits 2 only when it has undefined
options and nothing else, which no host sends.
Writes: one file per session under corvint/agent-sessions in the user cache
directory, holding paths, commit SHAs, tree digests and timestamps, for 24 hours
(AGT-V1-022).

manifest  Print the agent manifest as one JSON object: the binary version, each
host's events, the MCP servers and tools, skill names, budgets and reason codes.
Writes nothing.

doctor  Report for each agent found on this machine, or for --host, whether the
binary, MCP registration, hooks, skills, kill switch, instruction file and agent
version are as a package needs. --package DIR checks against the descriptor of
that package. --agent-version is the version you state; no agent is run and no
network is used. A result is OK, WARN, INACTIVE, NOT_VERIFIED or FAIL.
Exit: 0, or 1 when a check is FAIL. Writes nothing.

Refusals (exit 2, except hook): agent-invalid-arguments, with nothing on stdout.

Example:
  corvint agent doctor --host claude-code
`

const agentUsage = "usage: corvint [--root PATH] agent hook EVENT --host HOST | agent manifest [--json] | agent doctor [--host HOST] [--json]"

// agentInvocation recognises `[--root PATH] agent ARGS...`.
func agentInvocation(args []string) (string, []string, bool) {
	root := ""
	for len(args) > 0 {
		if args[0] == "--root" {
			if !rootPreambleValue(args, 1) {
				return "", nil, false
			}
			root = args[1]
			args = args[2:]
			continue
		}
		if strings.HasPrefix(args[0], "--root=") {
			root = strings.TrimPrefix(args[0], "--root=")
			args = args[1:]
			continue
		}
		break
	}
	if len(args) == 0 || args[0] != "agent" {
		return "", nil, false
	}
	return root, args[1:], true
}

func agentRefuse(stderr io.Writer, message string) int {
	return inventoryRefuse(stderr, "agent-invalid-arguments", message+"; "+agentUsage)
}

// agentOptions splits args into option values and positionals. It takes `--name value` and
// `--name=value` for the names in valued, and bare names in switches. problem is what is
// wrong with args, or empty.
func agentOptions(args, valued, switches []string) (options map[string]string, positionals []string, problem string) {
	options = map[string]string{}
	for index := 0; index < len(args); index++ {
		argument := args[index]
		if !strings.HasPrefix(argument, "-") {
			positionals = append(positionals, argument)
			continue
		}
		name, value, inline := splitWitnessFlag(argument)
		if _, repeated := options[name]; repeated {
			return nil, nil, name + " is given twice"
		}
		switch {
		case slices.Contains(switches, name) && !inline:
			value = "true"
		case !slices.Contains(valued, name):
			return nil, nil, "unknown option " + name
		case !inline:
			if index++; index >= len(args) || strings.HasPrefix(args[index], "-") {
				return nil, nil, name + " needs a value"
			}
			value = args[index]
		}
		if value == "" {
			return nil, nil, name + " needs a value"
		}
		options[name] = value
	}
	return options, positionals, ""
}

// runAgent is `corvint agent` (AGT-V1-003, AGT-V1-004, AGT-V1-009).
func runAgent(ctx context.Context, root string, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return agentRefuse(stderr, "a subcommand is required")
	}
	switch args[0] {
	case "hook":
		return runAgentHook(ctx, root, args[1:], stdin, stdout, stderr)
	case "manifest":
		_, positionals, problem := agentOptions(args[1:], nil, []string{"--json"})
		if problem == "" && len(positionals) != 0 {
			problem = "agent manifest takes no argument"
		}
		if problem != "" {
			return agentRefuse(stderr, problem)
		}
		return agentEmit(stdout, stderr, agenthook.NewManifest(version))
	case "doctor":
		return runAgentDoctor(ctx, root, args[1:], stdout, stderr)
	}
	return agentRefuse(stderr, "the subcommand is not hook, manifest or doctor")
}

func agentEmit(stdout, stderr io.Writer, value any) int {
	if err := emit(stdout, value); err != nil {
		emitError(stderr, err)
		return 2
	}
	return 0
}
