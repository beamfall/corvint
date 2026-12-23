// SPDX-License-Identifier: Apache-2.0

package shell

import (
	"slices"
	"strings"
	"testing"
)

// shellOptions are option words that leave the operand after them the script.
var shellOptions = []string{
	"", "-e", "-euo pipefail", "-eEuo pipefail", "-eo pipefail -x", "-o pipefail -eu", "-o errexit -o nounset",
	"+o posix", "+eo posix", "-euxo pipefail --", "--", "-", "-l", "--login --norc", "+x", "-x +e",
}

// bashOptions are the ones only bash takes.
var bashOptions = []string{
	"-O extglob", "+O extglob", "-eO nullglob", "-euO nullglob -o pipefail", "-Oo extglob pipefail",
	"--rcfile rc", "--init-file rc", "--noprofile --rcfile rc -i", "--posix",
}

// AFP-V0-786 (V1-5013, review finding F2): the script a shell runs is found
// behind every option, whatever arguments the options take.
func TestShellOptionsKeepTheScript_AFPV0786(t *testing.T) {
	for _, shell := range []string{"bash", "sh", "dash", "zsh", "ksh", "/bin/bash", "env bash", "busybox sh", "\"$BASH\""} {
		options := shellOptions
		if strings.Contains(strings.ToLower(shell), "bash") {
			options = append(slices.Clone(options), bashOptions...)
		}
		for _, option := range options {
			run := shell + " " + option
			for name, job := range map[string]string{
				"direct":  run + " script/x.sh one\n",
				"written": "cat >run.sh <<EOF\nbash script/x.sh\nEOF\n" + run + " run.sh\n",
				"body":    "cat >run.sh <<EOF\n" + run + " script/x.sh\nEOF\nbash run.sh\n",
			} {
				if !selectsJob(t, job) {
					t.Errorf("%s: not selected:\n%s", name, job)
				}
			}
		}
		for _, option := range []string{"-c", "-ec", "-ce", "-xc", "-euo pipefail -c", "-euco pipefail", "-ceuo pipefail", "-c -e", "-lc", "-c --"} {
			for name, job := range map[string]string{
				"string":        shell + " " + option + " 'bash script/x.sh' name\n",
				"direct string": shell + " " + option + " script/x.sh\n",
				"written":       "cat >run.sh <<EOF\nbash script/x.sh\nEOF\n" + shell + " " + option + " 'bash run.sh'\n",
			} {
				if !selectsJob(t, job) {
					t.Errorf("%s: not selected:\n%s", name, job)
				}
			}
		}
	}
}

// AFP-V0-786: options in a variable, attached option names, files read before
// the script, and a script on the standard input.
func TestComputedShellOptions_AFPV0786(t *testing.T) {
	for name, job := range map[string]string{
		"unquoted options":      "flags='-eu -o pipefail'\nbash $flags script/x.sh\n",
		"options that need one": "flags='-euo'\nbash $flags pipefail script/x.sh\n",
		"unset options":         "bash $FLAGS script/x.sh\n",
		"all arguments":         "bash \"$@\" script/x.sh\n",
		"array options":         "opts=(-eu)\nopts+=(-o pipefail)\nbash \"${opts[@]}\" script/x.sh\n",
		"quoted option":         "o=-e\nbash \"$o\" script/x.sh\n",
		"default options":       "bash ${FLAGS:--e} script/x.sh\n",
		"alternative options":   "bash ${DEBUG:+-x} script/x.sh\n",
		"optioned string":       "flags=-ec\nbash $flags 'bash script/x.sh'\n",
		"shell with options":    "run='bash -eu'\n$run script/x.sh\n",
		"shell array":           "run=(bash -euo pipefail)\n\"${run[@]}\" script/x.sh\n",
		"shell array string":    "run=(bash -c)\n\"${run[@]}\" 'bash script/x.sh'\n",
		"zsh attached":          "zsh -opipefail script/x.sh\n",
		"ksh attached":          "ksh -eopipefail script/x.sh\n",
		"zsh emulate":           "zsh --emulate sh script/x.sh\n",
		"rc file":               "bash --rcfile script/x.sh -i\n",
		"init file":             "bash --init-file script/x.sh -i\n",
		"redirected input":      "bash <script/x.sh\n",
		"redirected with -s":    "bash -s one <script/x.sh\n",
		"here-string":           "bash <<<'bash script/x.sh'\n",
		"written here-string":   "cat >run.sh <<<'bash script/x.sh'\nbash run.sh\n",
	} {
		t.Run(name, func(t *testing.T) {
			if !selectsJob(t, job) {
				t.Errorf("not selected:\n%s", job)
			}
		})
	}
}

// AFP-V0-786: an option's argument is no script, and an operand after the
// script is data.
func TestShellOptionArgumentIsNoScript_AFPV0786(t *testing.T) {
	for _, run := range []string{"bash -euo pipefail other.sh script/x.sh", "bash -o script/none.sh other.sh script/x.sh", "bash -c 'echo a' script/x.sh"} {
		root := t.TempDir()
		write(t, root, "script/x.sh", "echo x\n")
		write(t, root, "other.sh", "echo y\n")
		write(t, root, "pipefail", "#!/bin/sh\necho no\n")
		write(t, root, "ci/job.sh", "#!/usr/bin/env bash\n"+run+"\n")
		unit := unitOf(t, units(t, root), "ci/job.sh")
		if slices.Contains(unit.Imports, "shell:script/x.sh") || slices.Contains(unit.Imports, "shell:pipefail") || unit.UnboundedReads != "" {
			t.Errorf("%s: %+v", run, unit)
		}
	}
}
