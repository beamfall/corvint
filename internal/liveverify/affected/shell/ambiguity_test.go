// SPDX-License-Identifier: Apache-2.0
package shell

import (
	"maps"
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

	// The operand of a redirection is a plain word, so `[` in it opens nothing.
	"redirect_output":           "{ :; } >err[\n. \"$X\"\necho done ]\n",
	"redirect_append":           "{ :; } >>err[\n. \"$X\"\necho done ]\n",
	"redirect_descriptor":       "{ :; } 2>err[\n. \"$X\"\necho done ]\n",
	"redirect_here_string":      "{ :; } <<<err[\n. \"$X\"\necho done ]\n",
	"redirect_both":             "{ :; } &>err[\n. \"$X\"\necho done ]\n",
	"redirect_clobber":          "{ :; } >|err[\n. \"$X\"\necho done ]\n",
	"redirect_read_write":       "{ :; } <>err[\n. \"$X\"\necho done ]\n",
	"redirect_duplicate":        "{ :; } >&err[\n. \"$X\"\necho done ]\n",
	"redirect_after_subshell":   "( : ) >err[\n. \"$X\"\necho done ]\n",
	"redirect_after_assignment": "x=1 >err[\n. \"$X\"\necho done ]\n",
	"redirect_after_arithmetic": "((1)) >err[\n. \"$X\"\necho done ]\n",
	"redirect_after_case":       "case a in a) ;; esac >err[\n. \"$X\"\necho done ]\n",
	"redirect_after_function":   "f() { :; } >err[\n. \"$X\"\necho done ]\n",
	"redirect_after_test":       "[[ a ]] >err[\n. \"$X\"\necho done ]\n",
	"redirect_after_line_start": ">err[\n. \"$X\"\necho done ]\n",
	"redirect_second":           "x=1 >a 2>err[\n. \"$X\"\necho done ]\n",

	// Text that may open a subscript, read by a shell that opens none.
	"subscript_argument": "echo a[\n. \"$X\"\n]\n",
	"subscript_case":     "a[case a in a) \"\";; esac]= . \"$X\"\n",
	"subscript_operator": "<() . \"$X\"\na[1<<2]=3\n",

	// An unquoted operand that word splitting turns into a source command.
	"operand_escaped":       "${x:-\\. $X}\n",
	"operand_quoted":        "${x:-'.' $X}\n",
	"operand_prefixed":      "${x:-command . $X}\n",
	"operand_replacement":   "${PATH//*/. $X}\n",
	"operand_after_command": "command ${x:-. $X}\n",
	"operand_name":          "${x:-source} \"$X\"\n",
	"operand_nested":        "${x:-${y:-. $X}}\n",

	// No quote character quotes in here-document text.
	"body_operand_text": "cat <<E\n${PATH:1:'$(. \"$X\")'}\nE\n",
	"body_ansi":         "cat <<E\n$'it\n$(. \"$X\")\nE\n",
	"body_dollar_quote": "cat <<E\necho '$'\n$(. \"$X\")\nE\n",
	"body_operand":      "cat <<E\n${x:-'$(. \"$X\")'}\nE\n",

	// Text that another reading of the same bytes hides.
	"subshells_here_document": "((cat <<E); (\ncase x in\nE\n. \"$X\"\n))\n",
	"array_process":           "x=(<(. $X))\n",
	"ansi_command_nul":        "bash -c $'. ./sourced.sh\\0 zz'\n",
	"ansi_command_braced_hex": "bash -c $'. ./sou\\x{72}ced.sh'\n",

	// A single quote is text in an arithmetic expression, a subscript, an
	// offset and a here-document body, so a substitution after one runs.
	"arithmetic_single_quote": "echo $(( '$(. \"$X\")' ))\n",
	"arithmetic_ansi":         "echo $(( $'$(. \"$X\")' ))\n",
	"arithmetic_ansi_hex":     "echo $(( $'\\x24(. \"$X\")' ))\n",
	"arithmetic_quoted":       "echo \"$(( '$(. \"$X\")' ))\"\n",
	"arithmetic_operand":      "echo $(( ${x:-'$(. \"$X\")'} ))\n",
	"arithmetic_parenthesis":  "echo $(( ')) + (( 1' ))\n. \"$X\"\n",
	"subscript_declared":      "declare a['$(. \"$X\")']=1\n",
	"subscript_declared_name": "x='a[$(. \"$X\")]'; declare b['$x']=1\n",
	"subscript_element":       "a=(['$(. \"$X\")']=1)\n",
	"offset_single_quote":     "echo ${PATH:'$(. \"$X\")':1}\n",
	"offset_length":           "echo ${PATH:1:'$(. \"$X\")'}\n",
	"offset_quoted":           "echo \"${PATH:'$(. \"$X\")':1}\"\n",
	"arithmetic_backquote":    "echo $(( '`. ./sourced.sh`' ))\n",
	"arithmetic_ansi_octal":   "echo $(( $'\\44\\50. ./sourced.sh\\51' ))\n",
	"body_arithmetic":         "cat <<E\n$(( '$(. \"$X\")' ))\nE\n",
	"body_arithmetic_ansi":    "cat <<E\n$(( $'$(. \"$X\")' ))\nE\n",
	"body_arithmetic_file":    "cat <<E\n$(( '$(. ./sourced.sh)' ))\nE\n",

	// A default whose operand the double quotes around it still quote.
	"default_continued":       "echo \"${x:\\\n-'$(. \"$X\")'}\"\n",
	"default_continued_name":  "echo \"${x\\\n:-'$(. \"$X\")'}\"\n",
	"default_continued_twice": "echo \"${x\\\n:\\\n-'$(. \"$X\")'}\"\n",
	"default_nested_index":    "echo \"${a[b[1]]:-'$(. \"$X\")'}\"\n",
	"default_positional":      "echo \"${@:-'$(. \"$X\")'}\"\n",
	"default_divided_index":   "echo \"${a[b[1]/2]:-'$(. \"$X\")'}\"\n",
	"default_long_name":       "echo \"${" + strings.Repeat("v", 300) + ":-'$(. \"$X\")'}\"\n",

	// A process substitution in a test, and an assignment before the source
	// command whose subscript nests another.
	"test_process":             "[[ -s <(. \"$X\") ]]\n",
	"test_process_output":      "[[ -s >(. \"$X\") ]]\n",
	"test_process_continued":   "[[ -s <\\\n(. \"$X\") ]]\n",
	"empty_process":            "<() . \"$X\"\n",
	"empty_process_joined":     ">f <()source \"$X\" ]\n",
	"assignment_nested":        "a[b[1]]=2 . \"$X\"\n",
	"assignment_nested_append": "a[b[1]]+=2 . \"$X\"\n",
	"assignment_nested_length": "a[${#a[@]}]=b . \"$X\"\n",
	"assignment_nested_deep":   "a[b[c[d[1]]]]=2 . \"$X\"\n",

	// An operand whose decoded value is not certain.
	"operand_braced_hex": "${x:-$'\\x{2e}' $X}\n",
}

// sourcedByOneShell are scripts whose `. "$X"` only some shells run: bash 4 or
// later, bash 5.3 for `${ command; }` and for a quote in a subscript or a `((`
// command, and dash for a quote in `$[` or `$((` or a `;` or `|` in a
// subscript. They must hold as well, but no oracle checks them.
var sourcedByOneShell = map[string]string{
	"redirect_append_both":        "{ :; } &>>err[\n. \"$X\"\necho done ]\n",
	"array_element_comment":       "a=([1 # ]=2)\n. \"$X\"\n: )\n",
	"time_option":                 "declare -A a; time -p a[1 # ]=1; . \"$X\"\n",
	"coprocess":                   "declare -A a; coproc a[1 # ]=1; . \"$X\"\n",
	"old_arithmetic_single_quote": "echo \"$[ ' ]\"\n. \"$X\"\necho \"' ]\"\n",
	"command_braces":              "echo ${ . $X; }\n",
	"command_braces_quoted":       "echo \"${ . $X; }\"\n",
	"subscript_separator":         "a[ ; . \"$X\" ; echo ]\n",
	"old_arithmetic_separator":    "echo $[ ; . \"$X\" ; echo ]\n",
	"arithmetic_parenthesis":      "( echo $(( ')) )\n. ./sourced.sh\necho ' ))\n",
	"arithmetic_command_quote":    "(( '$(. \"$X\")' ))\n",
	"arithmetic_command_ansi":     "(( $'$(. \"$X\")' ))\n",
	"arithmetic_command_operand":  "(( ${x:-'$(. \"$X\")'} ))\n",
	"arithmetic_loop_quote":       "for ((i='$(. \"$X\")';i<0;i++)); do :; done\n",
	"subscript_quote":             "a['$(. \"$X\")']=1\n",
	"subscript_ansi":              "a[$'$(. \"$X\")']=1\n",
	"subscript_expanded":          "echo ${a['$(. \"$X\")']}\n",
	"subscript_expanded_quoted":   "echo \"${a['$(. \"$X\")']}\"\n",
	"assignment_quoted_bracket":   "declare -A a; a[\"]\"]=2 . \"$X\"\n",
	"default_quoted_index":        "declare -A a; echo \"${a[\"]#\"]:-'$(. \"$X\")'}\"\n",
	"subscript_pipe":              "a[ | . \"$X\" | echo ]\n",
	"command_braces_continued":    "echo \"${\\\n . $X; }\"\n",
}

func TestSourceBashRunsHolds_AFPV09971(t *testing.T) {
	scripts := maps.Clone(sourcedByBash)
	maps.Copy(scripts, sourcedByOneShell)
	graph := holdGraph(t, scripts, nil)
	for name := range scripts {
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

// AFP-V0-9971: an escape that names no Unicode character has no certain decoding,
// so its command string holds.
func TestAnsiCommandInvalidCharacterHolds_AFPV09971(t *testing.T) {
	scripts := map[string]string{
		"too_large": "bash -c $'. ./x\\U00110000.sh'\n",
		"negative":  "bash -c $'. ./x\\UFFFFFFFF.sh'\n",
		"surrogate": "bash -c $'. ./x\\uD800.sh'\n",
	}
	graph := holdGraph(t, scripts, nil)
	for name := range scripts {
		t.Run(name, func(t *testing.T) { wantUnbounded(t, graph, UnboundedDynamicSource, name) })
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

// AFP-V0-9971: `[` in a redirection's operand, or in an argument, opens no
// subscript, so the literal source on the next line stays an import edge and
// the file does not hold.
func TestBracketOutsideAssignmentResolves_AFPV09971(t *testing.T) {
	for _, before := range []string{
		"{ :; } >err[", "{ :; } >>err[", "{ :; } 2>err[", "{ :; } <<<err[", "{ :; } &>err[",
		"{ :; } >|err[", "{ :; } <>err[", "{ :; } >&err[", "x=1 >err[", ">err[", "echo a[",
	} {
		root := t.TempDir()
		write(t, root, "script/lib.sh", "true\n")
		write(t, root, "script/run.sh", before+"\n. ./script/lib.sh\necho done ]\n")
		unit, ok := build(t, root).Unit("shell:script/run.sh")
		if !ok || !slices.Contains(unit.Imports, "shell:script/lib.sh") || unit.UnboundedReads != "" {
			t.Errorf("%q: imports %v, unbounded %q, want shell:script/lib.sh alone", before, unit.Imports, unit.UnboundedReads)
		}
	}
}

// AFP-V0-9971: ordinary subscripts and parameter expansions hold nothing.
func TestOrdinaryExpansionsDoNotHold_AFPV09971(t *testing.T) {
	for _, body := range []string{
		"x=${1:-.}\n",
		"cd ${1:-.}\n",
		"find ${dir:-.} -name x\n",
		"echo ${x%.} ${x##*.} ${x//./_}\n",
		"${CC:-cc} -o a a.c\n",
		"${x:+command} a\n",
		"x=${y//$'\\n'/ }\n",
		"a[1]=2\na[$i]=\"b\"\na[i + 1]+=c\n",
		"a=(b \"c\" $(d) [2]=e)\n",
		"cat <<E\nit's ${x:-a} and $(date)\nE\n",
		"a['x y']=1\nb[$'k']=2\necho ${a['x y']} \"${a['x y']}\"\n",
		"echo \"${x:-'a'}\" \"${x#'$'}\" \"${x%%'}'*}\" \"${a[$i]//'\"'/}\" \"${@#'\"'}\"\n",
		"echo \"${x\\\n#'\"'}\"\n",
		"echo ${x:-'$y'} ${x-'\"'} ${x:+'(a)'} ${x/'}'/b}\n",
		"echo $(( 'a' + 1 ))\n(( x == '1' ))\n",
		"[[ -s <(date) && $x =~ ^('$'|a)$ ]]\n",
	} {
		if parse(body).incomplete {
			t.Errorf("%q: held", body)
		}
	}
}

// AFP-V0-9971: a literal source in a process substitution inside a test, and
// one after an assignment whose subscript nests another, are import edges.
func TestNestedLiteralSourceLinks_AFPV09971(t *testing.T) {
	for _, body := range []string{
		"[[ -s <(. ./script/lib.sh) ]]\n",
		"[[ -s >(. ./script/lib.sh) ]]\n",
		"a[${#a[@]}]=b . ./script/lib.sh\n",
		"a[b[c[1]]]=2 . ./script/lib.sh\n",
	} {
		root := t.TempDir()
		write(t, root, "script/lib.sh", "true\n")
		write(t, root, "script/run.sh", body)
		unit, ok := build(t, root).Unit("shell:script/run.sh")
		if !ok || !slices.Contains(unit.Imports, "shell:script/lib.sh") || unit.UnboundedReads != "" {
			t.Errorf("%q: imports %v, unbounded %q, want shell:script/lib.sh alone", body, unit.Imports, unit.UnboundedReads)
		}
	}
}
