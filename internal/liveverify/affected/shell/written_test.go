// SPDX-License-Identifier: Apache-2.0

package shell

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// writtenJob is a test that writes run.sh from a here-document and runs it.
const writtenJob = "#!/usr/bin/env bash\ncat >run.sh <<EOF\nbash script/x.sh\nEOF\nbash run.sh\n"

// AFP-V0-780 (V1-5013): a here-document a file writes and later runs is
// scanned as commands, so a change behind what its body runs selects the job.
func TestWrittenScriptSelectsItsJob_AFPV0780(t *testing.T) {
	root := t.TempDir()
	write(t, root, "script/x.sh", "#!/usr/bin/env bash\ncat cfg/z.json\n")
	write(t, root, "cfg/z.json", "{}\n")
	write(t, root, "ci/job_test.sh", writtenJob)
	write(t, root, "ci/tool_test.sh", "#!/usr/bin/env bash\ncat >run.sh <<'EOF'\ngo test ./cmd\nEOF\nbash run.sh\n")
	write(t, root, "ci/other_test.sh", "#!/usr/bin/env bash\necho other\n")
	write(t, root, "cmd/x.go", "package main\n")
	graph := build(t, root)
	for dirty, want := range map[string][]string{
		"script/x.sh": {"ci/job_test.sh"},
		"cfg/z.json":  {"ci/job_test.sh"},
		"cmd/x.go":    {"ci/tool_test.sh"},
	} {
		selected := fmt.Sprint(affected.Select(graph, []string{dirty}).SelectedTests())
		for _, test := range want {
			if !strings.Contains(selected, test) {
				t.Errorf("%s: selected %s, want %s", dirty, selected, test)
			}
		}
		if strings.Contains(selected, "ci/other_test.sh") {
			t.Errorf("%s: selected the unrelated test: %s", dirty, selected)
		}
	}
}

// AFP-V0-780: each way to write a here-document and run the file adds the
// edge of the command in the body.
func TestWrittenScriptForms_AFPV0780(t *testing.T) {
	const body = "bash script/x.sh\nEOF\n"
	for name, text := range map[string]string{
		"unquoted":             "cat >run.sh <<EOF\n" + body + "bash run.sh\n",
		"quoted":               "cat >run.sh <<'EOF'\n" + body + "bash run.sh\n",
		"redirect after":       "cat <<EOF >run.sh\n" + body + "bash run.sh\n",
		"append":               "cat >>run.sh <<EOF\n" + body + "bash run.sh\n",
		"tee":                  "tee run.sh <<EOF\n" + body + "bash run.sh\n",
		"tee discarding":       "tee run.sh >/dev/null <<EOF\n" + body + "bash run.sh\n",
		"dd":                   "dd of=run.sh <<EOF\n" + body + "bash run.sh\n",
		"direct":               "cat >run.sh <<EOF\n" + body + "chmod +x run.sh\n./run.sh\n",
		"variable directory":   "d=$(mktemp -d)\ncat >\"$d/run.sh\" <<EOF\n" + body + "bash \"$d/run.sh\"\n",
		"variable file":        "f=$(mktemp)\ncat >\"$f\" <<EOF\n" + body + "bash \"$f\"\n",
		"computed on one side": "n=$1\ncat >\"$n.sh\" <<EOF\n" + body + "bash ./run.sh\n",
		"source":               "cat >run.sh <<EOF\n" + body + "source ./run.sh\n",
		"group":                "{\ncat <<EOF\n" + body + "} >run.sh\nbash run.sh\n",
		"function":             "put() {\ncat >run.sh <<EOF\n" + body + "}\nput\nbash run.sh\n",
		"moved":                "cat >part <<EOF\n" + body + "mv part run.sh\nbash run.sh\n",
		"standard input":       "bash <<EOF\n" + body,
		"input option":         "bash -s -- one <<EOF\n" + body,
		"piped":                "cat <<EOF | bash\n" + body,
		"command string":       "cat >run.sh <<EOF\n" + body + "bash -c 'bash run.sh'\n",
		"wrapped":              "cat >run.sh <<EOF\n" + body + "timeout 5 bash run.sh\n",
		"shell by path":        "cat >run.sh <<EOF\n" + body + "/bin/bash run.sh\n",
		"shell variable":       "cat >run.sh <<EOF\n" + body + "\"$BASH\" run.sh\n",
		"glob":                 "cat >run.sh <<EOF\n" + body + "for f in ./*.sh; do bash \"$f\"; done\n",
		"on PATH":              "cat >bin/tool <<EOF\n" + body + "PATH=bin tool\n",
		"nested":               "cat >run.sh <<'OUT'\ncat >in.sh <<'EOF'\n" + body + "bash in.sh\nOUT\nbash run.sh\n",
		"escaped name":         "cat >run.sh <<EOF\nx=script/x.sh\nbash \"\\$x\"\nEOF\nbash run.sh\n",
		"outer name":           "x=script/x.sh\ncat >run.sh <<EOF\nbash \"$x\"\nEOF\nbash run.sh\n",
		"exported name":        "export x=script/x.sh\ncat >run.sh <<'EOF'\nbash \"$x\"\nEOF\nbash run.sh\n",
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "script/x.sh", "#!/usr/bin/env bash\necho x\n")
			write(t, root, "ci/job.sh", "#!/usr/bin/env bash\n"+text)
			unit := unitOf(t, units(t, root), "ci/job.sh")
			if !slices.Contains(unit.Imports, "shell:script/x.sh") {
				t.Fatalf("no edge to script/x.sh: %+v", unit)
			}
		})
	}
}

// AFP-V0-780: a here-document that no command of the file can run stays data.
func TestUnrunHereDocumentStaysData_AFPV0780(t *testing.T) {
	for name, text := range map[string]string{
		"printed":           "cat <<EOF\ngo test ./cmd\nEOF\n",
		"written only":      "cat >run.sh <<EOF\ngo test ./cmd\nEOF\n",
		"another file runs": "cat >notes.txt <<EOF\ngo test ./cmd\nEOF\nbash script/x.sh\n",
		"shell with a file": "bash script/x.sh <<EOF\ngo test ./cmd\nEOF\n",
		"perl program":      "perl - <<EOF\ngo test ./cmd\nEOF\nbash \"$1\"\n",
		"foreign script":    "cat >run.sh <<EOF\n#!/usr/bin/env python3\ngo test ./cmd\nEOF\n./run.sh\n",
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "script/x.sh", "#!/usr/bin/env bash\necho x\n")
			write(t, root, "ci/job_test.sh", "#!/usr/bin/env bash\n"+text)
			if got := unitOf(t, units(t, root), "ci/job_test.sh").UnboundedReads; got == UnboundedRunsToolchain {
				t.Fatalf("the here-document was read as commands: %s", got)
			}
		})
	}
}

// AFP-V0-781: `$0` in a written script names that script, not the file that
// writes it, so a source through it is not resolved beside the file.
func TestWrittenScriptHasItsOwnDirectory_AFPV0781(t *testing.T) {
	root := t.TempDir()
	write(t, root, "ci/lib.sh", "echo lib\n")
	write(t, root, "ci/job.sh", "#!/usr/bin/env bash\ncat >/tmp/run.sh <<'EOF'\n. \"$(dirname \"$0\")/lib.sh\"\nEOF\nbash /tmp/run.sh\n")
	unit := unitOf(t, units(t, root), "ci/job.sh")
	if unit.UnboundedReads != UnboundedDynamicSource {
		t.Fatalf("a source beside the written script is not held: %+v", unit)
	}
	if slices.Contains(unit.Imports, "shell:ci/lib.sh") {
		t.Fatalf("a source beside the written script resolved beside its writer: %v", unit.Imports)
	}
}

// AFP-V0-782: a written script that is incomplete, or here-documents nested
// past the bound, hold the file, and the scan ends.
func TestWrittenScriptBoundsHold_AFPV0782(t *testing.T) {
	var nested strings.Builder
	const depth = 40
	for level := range depth {
		fmt.Fprintf(&nested, "cat >run.sh <<'E%d'\n", level)
	}
	nested.WriteString(strings.Repeat("echo filler\n", 100))
	for level := depth - 1; level >= 0; level-- {
		fmt.Fprintf(&nested, "E%d\nbash run.sh\n", level)
	}
	for name, text := range map[string]string{
		"incomplete": "cat >run.sh <<'EOF'\ncat <<IN\nbody\nEOF\nbash run.sh\n",
		"nested":     nested.String(),
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "ci/job.sh", "#!/usr/bin/env bash\n"+text)
			if got := unitOf(t, units(t, root), "ci/job.sh").UnboundedReads; got != UnboundedDynamicSource {
				t.Fatalf("not held: %q", got)
			}
		})
	}
}

// A here-document that `read` puts in a variable is a program of another
// language when the file uses the variable for nothing else (AFP-V0-785).
func TestProgramVariableStaysData_AFPV0785(t *testing.T) {
	const run = "f=$1\ncat >\"$f\" <<EOF\necho\nEOF\nbash \"$f\"\n"
	const read = "# prog holds the program: perl -e \"$prog\"\nIFS= read -r -d '' prog <<'PERL' || :\nbash script/x.sh\nPERL\n"
	for name, item := range map[string]struct {
		uses    string
		scanned bool
	}{
		"perl":             {"perl -e \"$prog\" one\n", false},
		"braces":           {"perl -we \"${prog}\"\n", false},
		"python":           {"/usr/bin/python3 -I -c \"$prog\"\n", false},
		"two uses":         {"x=1 perl -e \"$prog\" | cat\nif ! ruby -e \"$prog\"; then :; fi\n", false},
		"substitution":     {"cat < <(perl -e \"$prog\")\n", false},
		"exec":             {"exec perl -e \"$prog\" \"$@\"\n", false},
		"named in comment": {"# prog runs once.\nperl -e \"$prog\"\n", false},
		"unused":           {":\n", true},
		"shell":            {"bash -c \"$prog\"\n", true},
		"eval too":         {"perl -e \"$prog\"\neval \"$prog\"\n", true},
		"written too":      {"perl -e \"$prog\"\nprintf '%s' \"$prog\" >\"$1\"\n", true},
		"unquoted":         {"perl -e $prog\n", true},
		"longer operand":   {"perl -e \"$prog; x\"\n", true},
		"exported":         {"perl -e \"$prog\"\nexport prog\n", true},
		"operand of echo":  {"echo perl -e \"$prog\"\n", true},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "script/x.sh", "#!/usr/bin/env bash\necho x\n")
			write(t, root, "ci/tool.sh", "#!/usr/bin/env bash\n"+read+item.uses+run)
			unit := unitOf(t, units(t, root), "ci/tool.sh")
			if scanned := slices.Contains(unit.Imports, "shell:script/x.sh"); scanned != item.scanned {
				t.Errorf("here-document scanned = %v, want %v; imports %v", scanned, item.scanned, unit.Imports)
			}
		})
	}
}

// TestProgramVariablesInOnePass_AFPV0785: a file with many program variables
// is read in time linear in its size, and each keeps its own answer.
func TestProgramVariablesInOnePass_AFPV0785(t *testing.T) {
	var text strings.Builder
	const count = 20000
	for index := range count {
		fmt.Fprintf(&text, "read -r -d '' p%d <<'EOF'\nx\nEOF\nperl -e \"$p%d\"\n", index, index)
	}
	text.WriteString("eval \"$p7\"\n")
	programs := programVariables(text.String())
	if len(programs) != count-1 || programs["p7"] || !programs["p8"] {
		t.Fatalf("%d program variables, p7 %v, p8 %v", len(programs), programs["p7"], programs["p8"])
	}
}

// TestWrittenGoModuleRunsNoToolchain_AFPV0780: the `go` line of a go.mod the
// file writes is no command.
func TestWrittenGoModuleRunsNoToolchain_AFPV0780(t *testing.T) {
	for line, held := range map[string]string{"go 1.27": "", "go test ./...": UnboundedRunsToolchain} {
		root := t.TempDir()
		write(t, root, "ci/run_test.sh", "#!/usr/bin/env bash\ncat >\"$1\" <<'EOF'\n"+line+"\nEOF\nbash \"$1\"\n")
		if got := unitOf(t, units(t, root), "ci/run_test.sh").UnboundedReads; got != held {
			t.Errorf("%s: unbounded reads %q, want %q", line, got, held)
		}
	}
}
