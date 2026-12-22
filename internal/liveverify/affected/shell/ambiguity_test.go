// SPDX-License-Identifier: Apache-2.0
package shell

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// sourcedByBash are scripts whose `. "$X"` bash runs. Each one once hid that
// command behind a token the lexer read differently from bash, so the file
// must hold as a dynamic source (AFP-V0-9971).
var sourcedByBash = map[string]string{
	// An ANSI-C quoted command string: an escaped quote does not end it.
	"ansi_command_escaped_quote": "bash -c $'echo \\'a\\'; . \"$X\"'\n",
	"ansi_command_newline":       "bash -c $'echo a # b\\n. \"$X\"'\n",
	"ansi_command_hex":           "bash -c $'echo \\x27a\\x27; . \"$X\"'\n",
	"ansi_command_octal":         "bash -c $'echo \\47a\\47; . \"$X\"'\n",
	"ansi_command_unicode":       "bash -c $'echo \\u0027a\\u0027; . \"$X\"'\n",
	"ansi_command_joined":        "bash -c 'echo a; '$'. \"$X\"'\n",
	"ansi_command_variable":      "s=$'echo \\'a\\'\\n. \"$X\"'\nbash -c \"$s\"\n",
	"command_quoted_body":        "bash -c 'cat <<\"EOF\"\nfoo\\\nEOF\n. \"$X\"\nEOF'\n",

	// A shift in a subscript or in `$[` is no here-document.
	"subscript_assignment": "a[1<<2]=5\n. \"$X\"\n2]=5\n",
	"subscript_append":     "a[x<<2]+=5\n. \"$X\"\n2]+=5\n",
	"subscript_spaces":     "a[1 << 2]=5\n. \"$X\"\n2\n",
	"subscript_second":     "b=1 a[1<<2]=5\n. \"$X\"\n2]=5\n",
	"old_arithmetic":       "v=$[x<<2]\n. \"$X\"\n2]\n",
	"old_arithmetic_quote": "echo \"$[x << 2]\"\n. \"$X\"\n2]\n",

	// bash removes a backslash-newline before it recognises a token.
	"continued_arithmetic":       "(\\\n(x<<2))\n. \"$X\"\n2\n",
	"continued_expansion":        "v=$\\\n(\\\n(x<<2))\n. \"$X\"\n2\n",
	"continued_operator":         "cat <\\\n<EOF\nit's\nEOF\n. \"$X\"\n",
	"continued_dash":             "cat <<\\\n-EOF\nit's\n\tEOF\n. \"$X\"\n",
	"continued_here_string":      "cat <<\\\n<EOF\n. \"$X\"\n",
	"continued_before_delimiter": "cat << \\\n EOF\nbody\nEOF\n. \"$X\"\n\necho\n",
	"continued_delimiter_line":   "cat <<EOF\nE\\\nOF\n. \"$X\"\nEOF\n",
	"continued_body_line":        "cat <<EOF\nfoo \\\nEOF\nit's\nEOF\n. \"$X\"\n",
	"escaped_backslash_body":     "cat <<EOF\nfoo \\\\\nEOF\n. \"$X\"\nEOF\n",
	"continued_quoted_delimiter": "cat <<'EOF'\nfoo \\\nEOF\n. \"$X\"\nEOF\n",
	"continued_ansi":             "echo $\\\n'it\\'s'\n. \"$X\"\necho \"'\"\n",

	// An unquoted expansion in a delimiter keeps its blanks.
	"delimiter_command":   "cat <<$(a b)\nit's\n$(a b)\n. \"$X\"\n",
	"delimiter_parameter": "cat <<${a b}\nit's\n${a b}\n. \"$X\"\n",
	"delimiter_backquote": "cat <<`a b`\nit's\n`a b`\n. \"$X\"\n",

	// Text the lexer skipped without reading the quotes, comments and
	// commands inside it.
	"arithmetic_command":     "v=$(( $(. \"$X\") + 1 ))\n",
	"arithmetic_unclosed":    "x=$(()cat ${x:-)\n. \"$X\"\nE}\n",
	"brace_default":          "${x:-. \"$X\"}\n",
	"arithmetic_subshell":    "v=$((. \"$X\") )\n",
	"array_command":          "a=($(. \"$X\"))\n",
	"array_comment":          "a=(a # it's\n)\n. \"$X\"\n",
	"array_operator":         "x=((\n. \"$X\"\n",
	"brace_command":          "echo ${x:-$(. \"$X\")}\n",
	"brace_quoted":           "echo \"${x:-\"}\"}\"\n. \"$X\"\n",
	"brace_quoted_unopened":  "echo ${x:-\"}\"}\n. \"$X\"\n",
	"brace_single_quote":     "echo \"${x:-'\"'}\"\n. \"$X\"\necho '\"'\n",
	"dollar_in_double_quote": "echo \"$'a\"\n. \"$X\"\necho \"'\"\n",
	"process_id":             "echo $${x:-&&\n. \"$X\"\n",
	"test_then_operator":     "[[ a ]]&&. \"$X\"\n",
	"test_in_substitution":   "echo $([[ a ]]) && . \"$X\"\n",
	"test_here_document":     "[[ a ]]<<E\nit's\nE\n. \"$X\"\n",

	// A command string held in a variable whose value the shell reads again.
	"value_backquote":    "v='. \"$X\"\n`\n'\nbash -c \"$v\"\n",
	"value_substitution": "v='echo $(. \"$X\")'\nbash -c \"$v\"\n",
	"value_chained":      "w='echo $(. \"$X\")'\nv=$w\nbash -c \"$v\"\n",
	"value_brace":        "v='echo ${x:-\"}\"} && . \"$X\"'\nbash -c \"$v\"\n",
	"value_lone_dollar":  "v='[[ a =~ ^(a|b)$ ]] && . \"$X\"'\nbash -c \"$v\"\n",
	"value_ansi":         "v=$'echo \\'a\\nb\\'\\n. \"$X\"'\nbash -c \"$v\"\n",
}

func TestSourceBashRunsHolds_AFPV09971(t *testing.T) {
	graph := holdGraph(t, sourcedByBash, nil)
	for name := range sourcedByBash {
		t.Run(name, func(t *testing.T) { wantUnbounded(t, graph, UnboundedDynamicSource, name) })
	}
}

// The table is only evidence while bash really runs each source.
func TestSourcedByBashAgreesWithBash_AFPV09971(t *testing.T) {
	binary, err := exec.LookPath("bash")
	if err != nil {
		t.Skipf("bash is not on PATH (%v): the bash oracle for AFP-V0-9971 did not run", err)
	}
	for name, body := range sourcedByBash {
		root := t.TempDir()
		// A substitution captures standard output, so the marker goes to
		// standard error.
		write(t, root, "sourced.sh", "echo SOURCED-MARKER >&2\n")
		write(t, root, "fixture.sh", body)
		command := exec.Command(binary, "fixture.sh")
		command.Dir = root
		command.Env = append(os.Environ(), "X=./sourced.sh")
		if output, _ := command.CombinedOutput(); !strings.Contains(string(output), "SOURCED-MARKER") {
			t.Errorf("%s: bash did not run the source: %q", name, output)
		}
	}
}

// AFP-V0-9971: an ANSI-C quoted command string is decoded, so a literal
// source in it is an import edge.
func TestAnsiCommandStringLinks_AFPV09971(t *testing.T) {
	root := t.TempDir()
	write(t, root, "script/lib.sh", "true\n")
	write(t, root, "script/run.sh", "bash -c $'printf \\'%s\\' hi; . script/lib.sh'\n")
	unit, ok := build(t, root).Unit("shell:script/run.sh")
	if !ok || !slices.Contains(unit.Imports, "shell:script/lib.sh") {
		t.Fatalf("imports %v, want shell:script/lib.sh", unit.Imports)
	}
}

// AFP-V0-9971: a shift that can only be arithmetic holds nothing.
func TestArithmeticShiftDoesNotHold_AFPV09971(t *testing.T) {
	for _, body := range []string{
		"v=$((1 << (n - 1)))\n",
		"v=$(( (a << 8) | b ))\n",
		"v=$((1 << $i))\n",
		"v=$((x <<= 2))\n",
		"v=$((1024 << 10 << 2))\n",
		"v=$((1 << ${#a}))\n",
		"v=$(($(nproc) << 2))\n",
		"echo \"$((1 << $1))\"\n",
	} {
		if parse(body).incomplete {
			t.Errorf("%q: held", body)
		}
	}
}
