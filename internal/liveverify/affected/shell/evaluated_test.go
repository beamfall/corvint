// SPDX-License-Identifier: Apache-2.0

package shell

import (
	"fmt"
	"maps"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// evaluatedByBash are scripts whose `. "$X"`, or `. ./sourced.sh`, bash runs
// although no command word of the file shows it (V1-5839). Each must hold.
var evaluatedByBash = map[string]string{
	"computed_variable":     "D=.; $D \"$X\"\n",
	"computed_default":      "${S:-source} \"$X\"\n",
	"computed_substitution": "$(echo .) \"$X\"\n",
	"computed_backquote":    "`echo .` \"$X\"\n",
	"computed_array":        "a=(. \"$X\"); \"${a[@]}\"\n",
	"computed_words":        "D='command .'; $D \"$X\"\n",

	"eval_quoted":     "eval '. \"$X\"'\n",
	"eval_words":      "eval . \"$X\"\n",
	"eval_variable":   "c='. \"$X\"'; eval \"$c\"\n",
	"eval_builtin":    "builtin eval -- '. \"$X\"'\n",
	"eval_nested":     "eval 'c=\". ./sourced.sh\"; eval \"$c\"'\n",
	"eval_output":     "eval \"$(echo '. ./sourced.sh')\"\n",
	"eval_apostrophe": "c=\". $X\"; eval \"echo 'it'; $c; echo 'is'\"\n",

	// These hold on the base too.
	"option_errexit":       "bash -ec '. \"$X\"'\n",
	"option_login":         "bash -lc '. \"$X\"'\n",
	"option_apart":         "bash -e -c '. \"$X\"'\n",
	"command_substitution": "bash -c \"$(printf %s '. \"$X\"')\"\n",
	"input_here_string":    "bash <<< '. \"$X\"'\n",
	"input_here_document":  "bash <<'E'\n. \"$X\"\nE\n",
	"process_joined":       ". ./sourced.sh<()\n",

	"trap_exit": "trap '. \"$X\"' EXIT\n",
	"trap_dash": "trap -- '. \"$X\"' EXIT\n",

	"input_echo":     "echo '. \"$X\"' | bash\n",
	"input_printf":   "printf '%s\\n' '. \"$X\"' | sh -s\n",
	"input_unknown":  "sed -n 1p sourced.txt | bash\n",
	"input_cat":      "cat sourced.txt | bash\n",
	"input_variable": "c='. \"$X\"'; echo \"$c\" | bash\n",

	"coprocess_command": "coproc . \"$X\"\nwait\n",
	"coprocess_named":   "coproc N { . \"$X\"; }\nwait\n",

	"empty_expansion":    "${x/} . \"$X\"\n",
	"empty_variable":     "e=; $e . \"$X\"\n",
	"empty_unset":        "$e . \"$X\"\n",
	"empty_substitution": "$(true) $e . \"$X\"\n",

	"string_array":      "c=(. \"$X\"); bash -c \"${c[*]}\"\n",
	"string_printf":     "printf -v c '%s' '. ./sourced.sh'; bash -c \"$c\"\n",
	"string_printf_set": "c=; printf -v c '%s' '. ./sourced.sh'; bash -c \"$c\"\n",
	"string_read":       "c=:; read -r c <<<'. ./sourced.sh'; bash -c \"$c\"\n",
	"string_positional": "set -- '. ./sourced.sh'; bash -c \"$1\"\n",
	"string_after":      "set -- '. ./sourced.sh'; bash -c \"cd . && $1\"\n",

	// A function's argument that no literal call fixes.
	"argument_unknown":  "f() { eval \"$1\"; }\nf \"$(echo '. ./sourced.sh')\"\n",
	"argument_source":   "f() { eval \"$2\"; }\nf a '. \"$X\"'\n",
	"argument_shifted":  "f() { shift; eval \"$1\"; }\nf : '. ./sourced.sh'\n",
	"argument_split":    "a='x y'; f() { eval \"$2\"; }\nf $a : >/dev/null; f $(echo a) \"$(echo '. ./sourced.sh')\"\n",
	"argument_passed":   "f() { eval \"$1\"; }\ng() { \"$@\"; }\nf :\ng f '. ./sourced.sh'\n",
	"argument_renamed":  "f() { eval \"$1\"; }\nf :\nn=f; $n '. ./sourced.sh'\n",
	"argument_document": "f() { eval \"$1\"; }\nf :\neval \"$(cat <<'E'\nf '. ./sourced.sh'\nE\n)\"\n",

	// Findings of the review of V1-5839.
	"stream_number":         "n=3; . \"/dev/fd/$n\" 3<sourced.txt\n",
	"stream_own":            ". /proc/$$/fd/0 <sourced.txt\n",
	"stream_other_input":    "source <(cat sourced.txt) </dev/null\n",
	"stream_other_text":     "bash <(cat sourced.txt) <<< hi\n",
	"stream_other_document": "source <(cat sourced.txt) <<E\nhi\nE\n",
	"stream_opened":         "exec 3<sourced.txt; . /dev/fd/3 </dev/null\n",
	"stream_text_file":      ". /dev/stdin <sourced.txt\n",
	"input_format":          "printf '. %s\\n' ./sourced.sh | sh\n",
	"input_process":         "bash -s < <(cat sourced.txt)\n",
	"input_both":            "sed -n 1p sourced.txt |& bash\n",
	"input_text_unknown":    "bash <<< \"$(sed -n 1p sourced.txt)\"\n",
	"input_text_read":       "read c <sourced.txt; bash <<< \"$c\"\n",
	"input_document":        "bash <<E\n$(sed -n 1p sourced.txt)\nE\n",
	"emptied_later":         "RUN=echo; [ -z \"$DRY\" ] && RUN=; $RUN . \"$X\"\n",
	"emptied_read":          "x=a; read x </dev/null; $x . \"$X\"\n",
	"emptied_array":         "x=(); [ -n \"$DRY\" ] && x=(sudo); \"${x[@]}\" . \"$X\"\n",
	"emptied_branch":        "if [ -n \"$DRY\" ]; then x=echo; fi; $x . \"$X\"\n",
	"emptied_arguments":     "\"$@\" . \"$X\"\n",
	"computed_trap":         "D=trap; $D '. \"$X\"' EXIT\n",
	"computed_printf":       "printf -v D .; $D \"$X\"\n",
	"computed_named":        "n=D; printf -v \"$n\" .; $D \"$X\"\n",
	"computed_declared":     "n=D; declare \"$n=.\"; $D \"$X\"\n",
	"computed_read":         "read D <<< .; $D \"$X\"\n",
	"empty_eval":            "$e eval '. \"$X\"'\n",
	"empty_trap":            "$e trap '. \"$X\"' EXIT\n",
	"default_read":          "read -r C <sourced.txt; c=${C:-true}; bash -c \"$c\"\n",
	"default_printf":        "printf -v C '. ./sourced.sh'; c=${C:-true}; eval \"$c\"\n",
	"string_printf_joined":  "c=:; printf -vc '. ./sourced.sh'; bash -c \"$c\"\n",
	"string_printf_named":   "c=:; n=c; printf -v \"$n\" '. ./sourced.sh'; bash -c \"$c\"\n",
	"string_declared":       "c=:; declare \"c=. ./sourced.sh\"; bash -c \"$c\"\n",
	"string_evaluated":      "c=:; eval \"c='. ./sourced.sh'\"; bash -c \"$c\"\n",
	"subscript_nested":      "let 'a[b[0]+$(. \"$X\")]=1'\n",
	"subscript_argument":    "f() { echo $(($1)); }; f 'a[$(. \"$X\")]'\n",
	"string_adjacent":       "set -- '. ' \"$X\"; eval \"$1$2\"\n",
	"string_inside":         "set -- '. \"$X\"'; eval \"a=\\$($1)\"\n",
	"string_inside_quoted":  "f() { eval \"echo \\\"\\$($1)\\\"\"; }; f \"$(echo '. \"$X\"')\"\n",
	"empty_quote_inside":    "$(command -v \"nosuch\") . \"$X\"\n",
	"empty_quoted_operand":  "${e:+\"a\"} . \"$X\"\n",
	"empty_slice":           "\"${@:2}\" . \"$X\"\n",
	"empty_array_slice":     "\"${e[@]:1}\" . \"$X\"\n",
	"empty_array_guarded":   "\"${e[@]+\"${e[@]}\"}\" . \"$X\"\n",
	"empty_in_list":         "for e in echo \"\"; do $e . \"$X\"; done\n",
	"empty_local":           "e=echo; f() { local e; $e . \"$X\"; }; f\n",
	"empty_prefix":          "e=echo true; $e . \"$X\"\n",
	"empty_piped":           "e=echo | true; $e . \"$X\"\n",
	"empty_background":      "e=echo & wait; $e . \"$X\"\n",
	"empty_added":           "e=; e=\"$e\"; $e . \"$X\"\n",
	"computed_added":        "D=\"$D eval\"; $D '. \"$X\"'\n",
	"input_printf_joined":   "printf '%s' 'sou' 'rce \"$X\"' | bash\n",
	"input_printf_spaced":   "printf '%s %s\\n' . '\"$X\"' | sh\n",
	"input_descriptor":      "exec 3<sourced.txt; bash <&3\n",
	"input_other_number":    "sed -n 1p sourced.txt | bash 3</dev/null\n",
	"eval_input":            "eval bash <<< '. \"$X\"'\n",
	"computed_in_string":    "bash -c 'D=eval; $D \". $X\"'\n",
	"computed_in_strings":   "bash -c 'eval D=eval; $D \". $X\"'\n",
	"empty_wrapper":         "$e xargs sh -c '. \"$X\"' <<< a\n",
	"negated_group":         "! { . \"$X\"; }\n",
	"negated_wrapper":       "! xargs sh -c '. \"$X\"' <<< a\n",
	"timed_group":           "time { . \"$X\"; }\n",
	"coprocess_compound":    "coproc N if . \"$X\"; then :; fi\nwait\n",
	"stream_process":        "source <(cat ./sourced.sh)\n",
	"stream_run":            "bash <(cat ./sourced.sh)\n",
	"stream_device_pipe":    "cat ./sourced.sh | . /dev/stdin\n",
	"stream_descriptor":     ". /dev/fd/3 3<./sourced.sh 4<./sourced.sh\n",
	"subscript_let":         "let 'a[$(. \"$X\")]=1'\n",
	"subscript_declare":     "declare 'a[$(. \"$X\")]=1'\n",
	"subscript_test":        "test -v 'a[$(. \"$X\")]'\n",
	"subscript_value":       "v='a[$(. \"$X\")]'; echo $((v))\n",
	"subscript_command":     "v='a[$(. \"$X\")]'; ((v))\n",
	"subscript_compared":    "v='a[$(. \"$X\")]'; [[ $v -eq 1 ]]\n",
	"subscript_index":       "v='a[$(. \"$X\")]'; echo ${b[v]}\n",
}

// evaluatedByOneShell are scripts whose source command only some shells run:
// bash 3.2 for a backslash that ends the text, dash for the others. No oracle
// checks them here, except that dash checks its own.
var evaluatedByOneShell = map[string]string{
	"backslash_at_end": ". ./sourced.sh\\",
}

var evaluatedByDash = map[string]string{
	"alias_source":      "alias z=.\nz \"$X\"\n",
	"alias_words":       "alias z='. \"$X\"'\nz\n",
	"ansi_quote":        "echo $'..\\'\n. \"$X\"\necho '..'\n",
	"ansi_quote_line":   "echo $'a\\'; . \"$X\" #'\n",
	"test_background":   "[[ a & . \"$X\" ]]\n",
	"alias_eval":        "alias z=eval\nz '. \"$X\"'\n",
	"alias_trap":        "alias z=trap\nz '. \"$X\"' EXIT\n",
	"alias_string":      "alias z='bash -c'\nz '. \"$X\"'\n",
	"alias_shell":       "alias z=bash\nz ./sourced.sh\n",
	"input_echo_escape": "echo 'true\\n. \"$X\"' | sh\n",
	"test_eval":         "[[ a || eval '. \"$X\"' ]]\n",
	"test_command":      "[[ a || command . \"$X\" ]]\n",
	"test_quoted":       "[[ a || \".\" \"$X\" ]]\n",
	"test_shell":        "[[ a || bash ./sourced.sh ]]\n",
	"test_or":           "[[ a || . \"$X\" ]]\n",
	"test_pipe_command": "[[ a | . \"$X\" ]]\n",
}

func TestEvaluatedSourceHolds_NSAV0820(t *testing.T) {
	scripts := maps.Clone(evaluatedByBash)
	maps.Copy(scripts, evaluatedByOneShell)
	maps.Copy(scripts, evaluatedByDash)
	graph := holdGraph(t, scripts, nil)
	for name := range scripts {
		t.Run(name, func(t *testing.T) { wantUnbounded(t, graph, UnboundedDynamicSource, name) })
	}
}

// Keep the full static table in TestEvaluatedSourceHolds. Only the live Bash
// witnesses below depend on macOS's lack of procfs or Apple's older Bash.
func macBashWitnessLimit(name string, bash32 bool) string {
	if name == "stream_own" {
		return "requires /proc/$$/fd/0"
	}
	if bash32 {
		switch name {
		case "coprocess_command", "coprocess_named", "coprocess_compound", "input_both", "subscript_test", "empty_expansion":
			return "Bash 3.2 does not support this syntax"
		case "stream_process", "stream_other_input", "stream_other_document", "stream_device_pipe":
			return "Bash 3.2 on macOS does not source this pipe"
		}
	}
	return ""
}

func TestEvaluatedSourceAgreesWithShells_NSAV0820(t *testing.T) {
	for shell, scripts := range map[string]map[string]string{"bash": evaluatedByBash, "dash": evaluatedByDash} {
		binary, err := exec.LookPath(shell)
		if err != nil {
			t.Logf("%s is not on PATH (%v): its oracle for NSA-V0-820 did not run", shell, err)
			continue
		}
		macBash := shell == "bash" && runtime.GOOS == "darwin"
		bash32 := false
		if macBash {
			version, err := exec.Command(binary, "-c", `printf '%s' "$BASH_VERSION"`).Output()
			if err != nil || len(version) == 0 {
				t.Fatalf("cannot identify %s: %q, %v", binary, version, err)
			}
			bash32 = strings.HasPrefix(string(version), "3.2.")
		}
		for name, body := range scripts {
			t.Run(shell+"/"+name, func(t *testing.T) {
				if macBash {
					if reason := macBashWitnessLimit(name, bash32); reason != "" {
						t.Skip(reason)
					}
				}
				root := t.TempDir()
				write(t, root, "sourced.sh", "echo SOURCED-MARKER >&2\n")
				write(t, root, "sourced.txt", ". ./sourced.sh\n")
				write(t, root, "fixture.sh", body)
				command := exec.Command(binary, "fixture.sh")
				command.Dir = root
				command.Env = append(os.Environ(), "X=./sourced.sh")
				if output, _ := command.CombinedOutput(); !strings.Contains(string(output), "SOURCED-MARKER") {
					t.Errorf("%s did not run the source: %q", binary, output)
				}
			})
		}
	}
}

// A form that names its script resolves to it and holds nothing (NSA-V0-820 to
// NSA-V0-826).
func TestEvaluatedScriptIsAnEdge_NSAV0820(t *testing.T) {
	for name, body := range map[string]string{
		"eval":                 "eval '. ./area/lib.sh'\n",
		"eval_run":             "eval \"bash area/lib.sh\"\n",
		"trap":                 "trap '. ./area/lib.sh; rm -f \"$tmp\"' EXIT\n",
		"alias":                "alias z='. ./area/lib.sh'\n",
		"coprocess":            "coproc . ./area/lib.sh\n",
		"coprocess_group":      "coproc { . ./area/lib.sh; }\n",
		"empty_run":            "$e bash ./area/lib.sh\n",
		"empty_source":         "e=; $e . ./area/lib.sh\n",
		"joined":               "bash area/lib.sh$x\n",
		"joined_braces":        "bash ./area/lib.sh${x}\n",
		"joined_substitution":  "bash \"./area/lib.sh$(true)\"\n",
		"joined_command":       "./area/lib.sh$x\n",
		"input_echo":           "echo 'bash area/lib.sh' | sh\n",
		"input_printf_lines":   "printf 'set -e\\n. ./area/lib.sh\\n' | sh\n",
		"input_echo_lines":     "echo -e \"set -e\\n. ./area/lib.sh\" | bash\n",
		"input_to_error":       "echo '. ./area/lib.sh' | sh >&2\n",
		"input_appended":       "echo '. ./area/lib.sh' | sh >>log 2>&1\n",
		"empty_here_document":  "e=\n$e bash <<'E'\n. ./area/lib.sh\nE\n",
		"empty_device":         "e=\n$e . /dev/stdin <<'E'\n. ./area/lib.sh\nE\n",
		"negated_group":        "! { . ./area/lib.sh; }\n",
		"condition_group":      "if { bash ./area/lib.sh; }; then :; fi\n",
		"input_printf_joined":  "printf '%s' '. ./area/' 'lib.sh' | sh\n",
		"input_printf_each":    "printf '%s\\n' 'set -e' '. ./area/lib.sh' | sh\n",
		"input_both":           "echo '. ./area/lib.sh' |& bash\n",
		"input_cat":            "cat area/lib.sh | bash\n",
		"input_device":         "bash /dev/stdin <./area/lib.sh\n",
		"input_source":         ". /dev/stdin <./area/lib.sh\n",
		"input_here_document":  ". /dev/stdin <<'E'\n. ./area/lib.sh\nE\n",
		"subscript":            "let 'a[$(. ./area/lib.sh)]=1'\n",
		"subscript_value":      "v='a[$(. ./area/lib.sh)]'; echo $((v))\n",
		"subscript_backquote":  "declare 'a[`. ./area/lib.sh`]=1'\n",
		"argument":             "f() { while eval \"$1\"; do break; done; }\nf ': a' b\nf '. ./area/lib.sh' \"c d\"\n",
		"string_with_variable": "bash -c '. ./area/lib.sh; echo \"$1\"' _ \"$x\"\n",
	} {
		root := t.TempDir()
		write(t, root, "area/lib.sh", "true\n")
		write(t, root, "area/run.sh", body)
		unit, ok := build(t, root).Unit("shell:area/run.sh")
		if !ok || !slices.Contains(unit.Imports, "shell:area/lib.sh") || unit.UnboundedReads != "" {
			t.Errorf("%s: imports %v, unbounded %q, want shell:area/lib.sh alone", name, unit.Imports, unit.UnboundedReads)
		}
	}
}

// Ordinary forms near the ones above hold nothing.
func TestOrdinaryEvaluatedTextDoesNotHold_NSAV0820(t *testing.T) {
	scripts := map[string]string{
		"trap_cleanup":        "tmp=$(mktemp -d)\ntrap 'rm -rf \"$tmp\"' EXIT\n",
		"trap_function":       "stop() { :; }\ntrap stop EXIT\ntrap - INT\ntrap '' HUP\ntrap -p\ntrap\n",
		"argument_literal":    "f() { while eval \"$1\"; do :; done; }\nf '[ ! -f \"$x\" ]' \"no $x\"\n",
		"argument_built":      "on() { bash -c \"$1\"; }\non \"cd \\\"\\$HOME/$rel\\\" && ls\"\nv=$(on \"ls\")\n",
		"environment_default": "cmd=${CMD:-true vet}\nbash -c \"$cmd\"\neval \"$cmd ./...\"\n",
		"eval_operand":        "a=$(cat f)\na=${a% > *}\neval \"git archive HEAD $a\" | tar -t\n",
		"trap_built":          "tmp=$(mktemp -d)\ntrap \"rm -rf '$tmp'\" EXIT\n",
		"eval_assignment":     "eval \"$name=1\"\neval \"value=\\$$name\"\n",
		"operand_dot":         "a=(-C sub); git \"${a[@]}\" fetch\nfind=find; $find . -name x\n${CC:-cc} . \n",
		"any_command":         "\"$@\"\nrun \"$1\"\n",
		"test_operators":      "[[ $a == b && $c != d || ( -n $e && $f =~ ^(x|y)$ ) ]]\n",
		"string_operand":      "bash -c \"echo $x\"\n",
		"string_positional":   "bash -c 'echo \"$1\"' _ \"$x\"\n",
		"ansi_quote":          "x=$'it\\'s'\n",
		"substitution_text":   "echo 'a [$(x)]'\nawk '{ print a[$1] }' f\n",
		"command_read":        "read -r -a run <<< \"${RUN:-make -s}\"\n\"${run[@]}\" \"$name\"\nread -r tool <versions; \"$tool\" vet\n",
		"operands_added":      "CC=${CC:-cc}\nfor a in \"$@\"; do O=\"$O $a\"; done\n$CC $O x.c\n$SUDO $CC $O\nCFLAGS=\"$CFLAGS -O2\"; $CC $CFLAGS x.c\n",
		"directory_operand":   "LINT=$(command -v eslint)\n$LINT .\n$BLACK . ; ls\n\"${TOOLS[@]}\" .\n",
		"syntax_check":        "echo a.sh | xargs -n1 bash -n\nprintf '%s\\n' \"$x\" | sh -n\n",
		"string_inside":       "eval \"x=\\$(ls $1)\"\neval \"y=$($1)\"\n",
		"command_named":       "export \"$key=$value\"\nprintf -v \"$key\" '%s' \"$fallback\"\nenv \"$arg\" vet\n\"$arg\" vet\n",
		"declare_plain":       "declare -A a\ndeclare 'b[x y]=1'\nlet 'c=1<2'\n",
		"backslash_newline":   "echo a \\\n  b\n",
		"process_not_script":  "diff <(sort a) <(sort b)\nwhile read -r x; do :; done < <(sort a)\n",
	}
	graph := holdGraph(t, scripts, nil)
	for name := range scripts {
		t.Run(name, func(t *testing.T) { wantUnbounded(t, graph, "", name) })
	}
}

// A computed command that is held keeps the edge its value names, as on the base.
func TestHeldCommandKeepsItsEdge_NSAV0823(t *testing.T) {
	for _, body := range []string{
		"c='. ./area/lib.sh'; $c\n", "c='builtin source ./area/lib.sh'; $c\n", "c=(. ./area/lib.sh); bash -c \"${c[*]}\"\n",
		"c='. ./area/lib.sh'; bash <<E\n$c\nE\n",
		"run=(bash -e)\nread -r run <<< eval\n\"${run[@]}\" area/lib.sh\n",
	} {
		root := t.TempDir()
		write(t, root, "area/lib.sh", "true\n")
		write(t, root, "area/run.sh", body)
		if unit, _ := build(t, root).Unit("shell:area/run.sh"); !slices.Contains(unit.Imports, "shell:area/lib.sh") {
			t.Errorf("%q: imports %v, want shell:area/lib.sh", body, unit.Imports)
		}
	}
}

// Reading a file whose strings evaluate strings takes time in line with its size.
func TestEvaluatedTextIsBounded_NSAV0820(t *testing.T) {
	var functions, evals strings.Builder
	for index := range 1600 {
		fmt.Fprintf(&functions, "f%d() { eval \"$1\"; }\nf%d \"ls\"\n", index, index)
		evals.WriteString("eval \"$1\"; ")
	}
	for name, body := range map[string]string{
		"functions":        functions.String(),
		"one function":     "f() { " + evals.String() + "}\nf 'ls -l'\nf 'ls -a'\n",
		"added values":     strings.Repeat("O=\"$O -a\"; P=\"${P} $O\"; ", 40) + strings.Repeat("$O $P \"${P}\"\n", 40),
		"one value":        "c='" + strings.Repeat("ls; ", 1600) + "'\n" + strings.Repeat("eval \"$c\"\n", 1600),
		"eval of eval":     strings.Repeat("eval ", 1600) + "ls\n",
		"eval of itself":   "c='eval \"$c\"'; eval \"$c\"\n",
		"trap of itself":   "c='trap \"$c\" EXIT'; trap \"$c\" EXIT\n",
		"pipe into itself": "c='echo \"$c\" | bash'; echo \"$c\" | bash\n",
	} {
		start := time.Now()
		observe("area/run.sh", body, map[string]bool{})
		if spent := time.Since(start); spent > 10*time.Second {
			t.Errorf("%s: %v for %d bytes", name, spent, len(body))
		}
	}
}

// An expansion that never closes is held and stops nothing (V1-5839).
func TestUnclosedExpansionIsRead_NSAV0820(t *testing.T) {
	graph := holdGraph(t, map[string]string{"unclosed": "while :; do F=${F; done\ncat \"$F\"\n"}, nil)
	wantUnbounded(t, graph, UnboundedDynamicSource, "unclosed")
}
