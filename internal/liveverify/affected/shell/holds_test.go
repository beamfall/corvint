// SPDX-License-Identifier: Apache-2.0
package shell

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// holdGraph writes each body as NAME_test.sh beside the shared files and
// builds the graph.
func holdGraph(t *testing.T, tests map[string]string, files map[string]string) *affected.Graph {
	t.Helper()
	root := t.TempDir()
	write(t, root, "script/golden.txt", "golden\n")
	write(t, root, "docs/x.md", "x\n")
	for relative, body := range files {
		write(t, root, relative, body)
	}
	for name, body := range tests {
		write(t, root, name+"_test.sh", body)
	}
	return build(t, root)
}

// wantSelected checks which named tests a dirty path selects.
func wantSelected(t *testing.T, graph *affected.Graph, dirty string, selected, unselected []string) {
	t.Helper()
	got := affected.Select(graph, []string{dirty}).SelectedTests()
	for _, name := range selected {
		if !slices.Contains(got, name+"_test.sh") {
			t.Errorf("%s: %s not selected: %v", dirty, name, got)
		}
	}
	for _, name := range unselected {
		if slices.Contains(got, name+"_test.sh") {
			t.Errorf("%s: %s selected: %v", dirty, name, got)
		}
	}
}

// wantUnbounded checks each named test's UnboundedReads reason.
func wantUnbounded(t *testing.T, graph *affected.Graph, reason string, names ...string) {
	t.Helper()
	for _, name := range names {
		unit, ok := graph.Unit("shell:" + name + "_test.sh")
		if !ok || unit.UnboundedReads != reason {
			t.Errorf("%s: unbounded %q; want %q", name, unit.UnboundedReads, reason)
		}
	}
}

// carriageReturnFixtures and emptyDelimiterFixtures read script/golden.txt
// under bash and dash, the heredoc ones through "$tmp" taken from the
// environment (AFP-V0-9970, AFP-V0-9971).
var carriageReturnFixtures = map[string]string{
	"cr_comment": "echo a\r#;cat script/golden.txt\n",
	"cr_heredoc": "cat <<EOF\nEOF\r\ntmp=$(mktemp -d)\nEOF\ncat \"$tmp/script/golden.txt\"\n",
}

var emptyDelimiterFixtures = map[string]string{
	"empty_single": "cat <<''\ntmp=$(mktemp -d)\n\ncat \"$tmp/script/golden.txt\"\n",
	"empty_double": "cat <<\"\"\ntmp=$(mktemp -d)\n\ncat \"$tmp/script/golden.txt\"\n",
	"empty_dash":   "cat <<-''\n\ttmp=$(mktemp -d)\n\t\ncat \"$tmp/script/golden.txt\"\n",
}

// AFP-V0-9970: a carriage return is word text, so it neither starts a
// comment nor ends a here-document delimiter, and the read after it keeps
// its token.
func TestCarriageReturnIsWordText_AFPV09970(t *testing.T) {
	tests := map[string]string{
		// A real comment and a real temp root keep their relation.
		"plain_comment": "echo a #;cat script/golden.txt\n",
		"temp_root":     "tmp=$(mktemp -d)\ncat \"$tmp/script/golden.txt\"\n",
	}
	for name, body := range carriageReturnFixtures {
		tests[name] = body
	}
	graph := holdGraph(t, tests, nil)
	wantSelected(t, graph, "script/golden.txt", []string{"cr_comment", "cr_heredoc"}, []string{"plain_comment", "temp_root"})
	wantSelected(t, graph, "docs/x.md", nil, []string{"cr_comment", "cr_heredoc"})

	// A trap handler `exit\r` runs no exit: it is not an INT exit handler.
	if trapAllowed([]string{"'exit\r'", "INT"}) {
		t.Error("trap 'exit\\r' INT admitted as an exit handler")
	}
	if !trapAllowed([]string{"'exit'", "INT"}) {
		t.Error("trap 'exit' INT refused")
	}
	// A discarded redirection is stripped around blanks only.
	if got := redirection.ReplaceAllString("cd \"$d\"\r>/dev/null && pwd", ""); !strings.Contains(got, "\r") {
		t.Errorf("redirection strip took the carriage return: %q", got)
	}
	if got := redirection.ReplaceAllString("cd \"$d\" >/dev/null && pwd", ""); got != "cd \"$d\" && pwd" {
		t.Errorf("redirection strip: %q", got)
	}
}

// AFP-V0-9971: a quoted empty delimiter opens a here-document ended by the
// first empty line; its body is data, never commands.
func TestEmptyHereDocumentDelimiter_AFPV09971(t *testing.T) {
	graph := holdGraph(t, emptyDelimiterFixtures, nil)
	names := []string{"empty_single", "empty_double", "empty_dash"}
	wantSelected(t, graph, "script/golden.txt", names, nil)

	parsed := parse("cat <<''\nx 'y\n\ncat z\n")
	if len(parsed.data) != 1 || parsed.data[0] != "x 'y" {
		t.Errorf("data %q; want the body before the empty line", parsed.data)
	}
	var commands []string
	for _, cmd := range parsed.commands {
		commands = append(commands, strings.Join(cmd.words, " "))
	}
	if !slices.Contains(commands, "cat z") || slices.ContainsFunc(commands, func(c string) bool { return strings.HasPrefix(c, "x") }) {
		t.Errorf("commands %q; want `cat z` and no body line", commands)
	}
	// An unquoted missing delimiter word still opens none.
	if parsed := parse("cat <<\ncat z\n"); len(parsed.data) != 0 {
		t.Errorf("missing delimiter opened a here-document: %q", parsed.data)
	}
}

// AFP-V0-9970, AFP-V0-9971: bash and dash read script/golden.txt in every
// fixture the plugin now selects for it.
func TestCarriageReturnAndEmptyDelimiterAgreeWithShells_AFPV09970(t *testing.T) {
	fixtures := map[string]string{}
	for name, body := range carriageReturnFixtures {
		fixtures[name] = body
	}
	for name, body := range emptyDelimiterFixtures {
		fixtures[name] = body
	}
	ran := false
	for _, shell := range []string{"bash", "dash"} {
		binary, err := exec.LookPath(shell)
		if err != nil {
			continue
		}
		ran = true
		for name, body := range fixtures {
			root := t.TempDir()
			write(t, root, "script/golden.txt", "GOLDEN-MARKER\n")
			write(t, root, "fixture.sh", body)
			command := exec.Command(binary, "fixture.sh")
			command.Dir = root
			command.Env = append(os.Environ(), "tmp=.")
			output, _ := command.CombinedOutput()
			if !strings.Contains(string(output), "GOLDEN-MARKER") {
				t.Errorf("%s %s: did not read script/golden.txt: %q", shell, name, output)
			}
		}
	}
	if !ran {
		t.Skip("neither bash nor dash is installed")
	}
}

// AFP-V0-9972: an option value is never read as the walker's path, so a
// working-directory walk with an option value stays a tree walk.
func TestWalkerOptionValues_AFPV09972(t *testing.T) {
	walkers := map[string]string{
		"grep_group_value": "! grep -rm 1 FIXME\n",
		"grep_value":       "! grep -r -m 1 FIXME\n",
		"grep_long_value":  "! grep -r --include '*.go' FIXME\n",
		"rg_glob":          "! rg -g '*.go' FIXME\n",
		"ag_value":         "! ag -G go FIXME\n",
		"du_depth":         "du -d 1\n",
		"tree_level":       "tree -L 2\n",
		"ls_ignore":        "ls -R -I x | wc -l\n",
	}
	bounded := map[string]string{
		"grep_flags_dir": "! grep -rn FIXME script\n",
		"grep_value_dir": "! grep -r -m 1 FIXME script\n",
		"rg_glob_dir":    "! rg -g '*.go' FIXME script\n",
		"du_depth_dir":   "du -d 1 script\n",
		"grep_attached":  "! grep -rm1 FIXME script\n",
	}
	tests := map[string]string{}
	for name, body := range walkers {
		tests[name] = body
	}
	for name, body := range bounded {
		tests[name] = body
	}
	graph := holdGraph(t, tests, nil)
	for name := range walkers {
		wantUnbounded(t, graph, UnboundedTreeWalk, name)
	}
	for name := range bounded {
		wantUnbounded(t, graph, "", name)
	}
}

// AFP-V0-9973: git path output over a repository not proven private walks
// the tree; a private temporary repository does not.
func TestGitPathOutputWalks_AFPV09973(t *testing.T) {
	walkers := map[string]string{
		"ls_files":       "git ls-files | wc -l\n",
		"status":         "test -z \"$(git status --porcelain)\"\n",
		"log_names":      "git log --name-only -1\n",
		"reflog":         "git reflog --name-only -1\n",
		"show":           "git show HEAD:README.md\n",
		"computed_dir":   "git -C \"$root\" diff --name-only\n",
		"climbed_temp":   "tmp=$(mktemp -d)\ngit -C \"$tmp/..\" status\n",
		"wrapped":        "sudo -u u git grep FIXME\n",
		"cd_elsewhere":   "tmp=$(mktemp -d)\ncd \"$tmp\"\ncd /\ngit status\n",
		"cd_in_function": "tmp=$(mktemp -d)\ncd \"$tmp\"\nf() { git status; }\nf\n",
		"cd_after":       "tmp=$(mktemp -d)\ngit status\ncd \"$tmp\"\n",
		"cd_guarded":     "tmp=$(mktemp -d)\ntrue && cd \"$tmp\"\ngit status\n",
		"git_dir_repo":   "GIT_DIR=.git git log\n",
	}
	bounded := map[string]string{
		"temp_c":        "tmp=$(mktemp -d)\ngit -C \"$tmp\" status\n",
		"guarded_temp":  "tmp=$(mktemp -d) || exit 1\ngit -C \"$tmp/repo\" log --name-only\n",
		"cd_temp":       "tmp=$(mktemp -d) || exit 1\ncd \"$tmp\" || exit 1\ngit status\n",
		"cd_temp_and":   "tmp=$(mktemp -d)\ncd \"$tmp\" && git status\n",
		"temp_git_dir":  "tmp=$(mktemp -d)\nGIT_DIR=\"$tmp/x.git\" git log\n",
		"temp_long_dir": "tmp=$(mktemp -d)\ngit --git-dir=\"$tmp/x.git\" log\n",
		"rev_parse":     "git rev-parse --show-toplevel\n",
		"init":          "git init -q x\n",
	}
	tests := map[string]string{}
	for name, body := range walkers {
		tests[name] = body
	}
	for name, body := range bounded {
		tests[name] = body
	}
	graph := holdGraph(t, tests, nil)
	for name := range walkers {
		wantUnbounded(t, graph, UnboundedTreeWalk, name)
	}
	for name := range bounded {
		wantUnbounded(t, graph, "", name)
	}
	var names []string
	for name := range walkers {
		names = append(names, name)
	}
	wantSelected(t, graph, "docs/x.md", names, []string{"temp_c", "cd_temp", "rev_parse"})
}

// AFP-V0-9974: an awk or sed program read from a file makes the test an
// unbounded reader; an inline program keeps its tokens.
func TestAwkProgramFiles_AFPV09974(t *testing.T) {
	unbounded := map[string]string{
		"awk_f":         "awk -f tools/x.awk script/golden.txt\n",
		"awk_after_val": "awk -F , -f tools/x.awk script/golden.txt\n",
		"gawk_long":     "gawk --file=tools/x.awk script/golden.txt\n",
		"gawk_include":  "gawk -i lib '{print}' script/golden.txt\n",
		"sed_group":     "sed -nf tools/x.sed script/golden.txt\n",
		"sed_long":      "sed --file tools/x.sed script/golden.txt\n",
	}
	bounded := map[string]string{
		"awk_inline": "awk '{print $1}' script/golden.txt\n",
		"awk_vars":   "awk -F , -v x=1 '{print}' script/golden.txt\n",
		"sed_inline": "sed -n 1p script/golden.txt\n",
		"sed_e":      "sed -E -e s/a/b/ script/golden.txt\n",
	}
	tests := map[string]string{}
	for name, body := range unbounded {
		tests[name] = body
	}
	for name, body := range bounded {
		tests[name] = body
	}
	graph := holdGraph(t, tests, map[string]string{"tools/x.awk": "{print}\n", "tools/x.sed": "p\n"})
	for name := range unbounded {
		wantUnbounded(t, graph, UnboundedRunsToolchain, name)
	}
	for name := range bounded {
		wantUnbounded(t, graph, "", name)
	}
	wantSelected(t, graph, "docs/x.md", nil, []string{"awk_inline", "sed_inline"})
}

// AFP-V0-9975: a wrapper's option values or an unlisted wrapper no longer
// hide the shell, toolchain, walker or script it runs.
func TestWrappedCommands_AFPV09975(t *testing.T) {
	tests := map[string]string{
		"sudo_user":      "sudo -u u bash script/helper.sh\n",
		"nice_script":    "nice script/helper.sh\n",
		"nice_go":        "nice -n 5 go test ./...\n",
		"timeout_signal": "timeout -s KILL 5 python3 x.py\n",
		"env_unset_find": "env -u X find . -name '*.md'\n",
		"stdbuf_rg":      "stdbuf -oL rg FIXME\n",
		// Controls: a lookup runs nothing; a wrapped reader keeps its token.
		"command_v": "command -v go >/dev/null\n",
		"nice_cat":  "nice cat script/a.txt\n",
	}
	graph := holdGraph(t, tests, map[string]string{"script/helper.sh": "cat script/golden.txt\n", "script/a.txt": "a\n"})
	wantSelected(t, graph, "script/golden.txt", []string{"sudo_user", "nice_script"}, []string{"command_v", "nice_cat"})
	wantUnbounded(t, graph, UnboundedRunsToolchain, "nice_go", "timeout_signal")
	wantUnbounded(t, graph, UnboundedTreeWalk, "env_unset_find", "stdbuf_rg")
	wantUnbounded(t, graph, "", "command_v", "nice_cat", "sudo_user", "nice_script")
	wantSelected(t, graph, "script/a.txt", []string{"nice_cat"}, nil)
}

// AFP-V0-9976: assigning or exporting an interpreter startup name makes the
// file a dynamic source, also for a test that sources it.
func TestInterpreterStartupNames_AFPV09976(t *testing.T) {
	dynamic := map[string]string{
		"prefix":       "BASH_ENV=script/hook.sh bash script/run.sh\n",
		"env_wrapper":  "env BASH_ENV=\"$hook\" bash script/run.sh\n",
		"export_perl":  "export PERL5LIB=lib\nperl x.pl\n",
		"export_bare":  "export NODE_OPTIONS\nperl x.pl\n",
		"sudo_preload": "sudo LD_PRELOAD=./x.so true\n",
		"default":      ": \"${BASH_ENV:=script/hook.sh}\"\nbash script/run.sh\n",
		"declare":      "declare -x RUBYOPT=-rx\n",
		"standalone":   "ENV=script/hook.sh\nsh -i script/run.sh\n",
		"mixed_list":   "PERL5LIB=/opt/lib:lib perl x.pl\n",
		"climbed_abs":  "BASH_ENV=\"$HOME/hook.sh\" bash script/run.sh\n",
		"sources":      ". script/env.sh\n",
	}
	bounded := map[string]string{
		"unset":   "env -u BASH_ENV bash script/run.sh\n",
		"expand":  "echo \"$PERL5LIB\"\n",
		"other":   "FOO=1 bash script/run.sh\n",
		"perl_rd": "perl -ne 'print $ENV{HOME}' script/golden.txt\n",
		"cleared": "BASH_ENV= ENV='' bash script/run.sh\n",
		"outside": "export PERL5LIB=/usr/share/perl5:/opt/lib\nperl x.pl\n",
	}
	tests := map[string]string{}
	for name, body := range dynamic {
		tests[name] = body
	}
	for name, body := range bounded {
		tests[name] = body
	}
	graph := holdGraph(t, tests, map[string]string{
		"script/run.sh":  "true\n",
		"script/hook.sh": "true\n",
		"script/env.sh":  "export BASH_ENV=script/hook.sh\n",
	})
	var names []string
	for name := range dynamic {
		names = append(names, name)
		if name == "sources" {
			continue
		}
		wantUnbounded(t, graph, UnboundedDynamicSource, name)
	}
	for name := range bounded {
		wantUnbounded(t, graph, "", name)
	}
	if unit, ok := graph.Unit("shell:script/env.sh"); !ok || unit.UnboundedReads != UnboundedDynamicSource {
		t.Errorf("the sourced env helper: unbounded %q; want %q", unit.UnboundedReads, UnboundedDynamicSource)
	}
	var controls []string
	for name := range bounded {
		controls = append(controls, name)
	}
	wantSelected(t, graph, "docs/x.md", names, controls)
}

// AFP-V0-9977: where cp, mv or mkdir may not be the standard utility, none
// of its operands is dropped as written.
func TestRedefinedUtilitiesKeepOperands_AFPV09977(t *testing.T) {
	held := map[string]string{
		"function_mv": "mv() { cat \"$2\"; }\nmv x script/golden.txt\n",
		"alias_cp":    "alias cp=cat\ncp x script/golden.txt\n",
		"path_mkdir":  "PATH=\"$PWD/bin:$PATH\"\nmkdir script/golden.txt\n",
		"hash_cp":     "hash -p ./bin/reader cp\ncp x script/golden.txt\n",
		"command_fn":  "command() { cat \"$3\"; }\ncommand mv x script/golden.txt\n",
	}
	dropped := map[string]string{
		"plain_mv":       "mv x script/golden.txt\n",
		"plain_mkdir":    "mkdir script/golden.txt\n",
		"function_write": "mv() { :; }\necho hi > script/golden.txt\n",
	}
	tests := map[string]string{}
	for name, body := range held {
		tests[name] = body
	}
	for name, body := range dropped {
		tests[name] = body
	}
	graph := holdGraph(t, tests, nil)
	var heldNames, droppedNames []string
	for name := range held {
		heldNames = append(heldNames, name)
	}
	for name := range dropped {
		droppedNames = append(droppedNames, name)
	}
	wantSelected(t, graph, "script/golden.txt", heldNames, droppedNames)
}

// incompleteHereDocuments are here-documents no delimiter line ends: inside a
// command substitution bash ends the body at the closing `)` and runs what
// follows; at the end of the file the body is cut short (AFP-V0-9971).
var incompleteHereDocuments = map[string]string{
	"subst_empty":       "echo $(cat <<''\n)\n. \"$X\"\n",
	"subst_body":        "x=$(cat <<''\nbody\n)\n. \"$X\"\n",
	"subst_delim_paren": "x=$(cat <<EOF\nbody\nEOF)\n. \"$X\"\n",
	"eof_no_delimiter":  "cat <<EOF\nbody\n. \"$X\"\n",
	"eof_operator":      "cat <<EOF",
	"closed_on_line":    "x=$(cat <<EOF)\nbody\nEOF\n",
	"escaped_ansi_c":    "cat <<$'E\\x4fF'\nbody\nEOF\necho done\n",
	"command_string":    "bash -c 'cat <<EOF\nbody'\n",
}

// AFP-V0-9971: a here-document that no delimiter line ends holds the file as
// a dynamic source; inside a substitution the body ends at the `)` and the
// commands after it are lexed.
func TestIncompleteHereDocumentsHold_AFPV09971(t *testing.T) {
	tests := map[string]string{
		"closed_subst": "x=$(cat <<EOF\nbody\nEOF\n)\ncat script/golden.txt\n",
		"closed_empty": "cat <<''\nbody\n\necho done\n",
		"closed_plain": "cat <<EOF\nbody\nEOF\necho done\n",
		// A body line holding a `)` that does not start with the delimiter
		// is data, as in bash and dash.
		"closed_paren": "x=$(cat <<'PS'\n$h = @($all | Where-Object {\n  $_.Id })\nPS\n)\ncat script/golden.txt\n",
	}
	var held []string
	for name, body := range incompleteHereDocuments {
		tests[name] = body
		held = append(held, name)
	}
	graph := holdGraph(t, tests, nil)
	wantUnbounded(t, graph, UnboundedDynamicSource, held...)
	closed := []string{"closed_subst", "closed_empty", "closed_plain", "closed_paren"}
	wantUnbounded(t, graph, "", closed...)
	wantSelected(t, graph, "docs/x.md", held, closed)

	// The substitution's body ends at its `)`, and the source after it is a
	// command again.
	for _, body := range []string{incompleteHereDocuments["subst_empty"], incompleteHereDocuments["subst_body"], incompleteHereDocuments["subst_delim_paren"]} {
		parsed := parse(body)
		if !parsed.incomplete {
			t.Errorf("%q: not incomplete", body)
		}
		if !slices.ContainsFunc(parsed.commands, func(cmd command) bool { return strings.Join(cmd.words, " ") == `. "$X"` }) {
			t.Errorf("%q: the source after the substitution is no command", body)
		}
	}
	if parsed := parse("cat <<EOF\nbody\nEOF\n"); parsed.incomplete {
		t.Error("a closed here-document is incomplete")
	}
}

// AFP-V0-9971: the source after each dollar-quoted delimiter holds the file.
func TestAnsiCQuotedDelimiterWidens_AFPV09971(t *testing.T) {
	tests := map[string]string{
		"ansi_c":       "cat <<$'EOF'\nbody\nEOF\n. \"$X\"\n",
		"ansi_c_empty": "cat <<$''\nbody\n\n. \"$X\"\n",
		"locale":       "cat <<$\"EOF\"\nbody\nEOF\n. \"$X\"\n",
	}
	graph := holdGraph(t, tests, nil)
	wantUnbounded(t, graph, UnboundedDynamicSource, "ansi_c", "ansi_c_empty", "locale")
}

// quotedDollarDelimiters spell the delimiter `$EOF` with a quoted or escaped
// dollar sign: bash and dash end the body at the `$EOF` line and run the
// source after it (AFP-V0-9971).
var quotedDollarDelimiters = map[string]string{
	"single_dollar":  "cat <<'$''EOF'\n$EOF\n. \"$X\"\nEOF\n",
	"double_dollar":  "cat <<\"$\"'EOF'\n$EOF\n. \"$X\"\nEOF\n",
	"escaped_dollar": "cat <<\\$'EOF'\n$EOF\n. \"$X\"\n'EOF\n",
}

// AFP-V0-9971: a delimiter spelled `$EOF` with a quoted or escaped dollar
// ends at the `$EOF` line, so the source after it keeps the dynamic-source
// hold (the round-1 ANSI-C decode read these as `EOF` and lost it).
func TestQuotedDollarDelimiter_AFPV09971(t *testing.T) {
	graph := holdGraph(t, quotedDollarDelimiters, nil)
	var names []string
	for name, body := range quotedDollarDelimiters {
		names = append(names, name)
		parsed := parse(body)
		if len(parsed.data) == 0 || parsed.data[0] != "" {
			t.Errorf("%s: data %q; want an empty body ended at the $EOF line", name, parsed.data)
		}
		if !slices.ContainsFunc(parsed.commands, func(cmd command) bool { return strings.Join(cmd.words, " ") == `. "$X"` }) {
			t.Errorf("%s: the source after the $EOF line is no command", name)
		}
	}
	wantUnbounded(t, graph, UnboundedDynamicSource, names...)
	wantSelected(t, graph, "docs/x.md", names, nil)
}

// AFP-V0-9971: bash runs the source after each substitution, ANSI-C and
// quoted-dollar fixture, which the plugin holds. Without bash on PATH the
// test skips with a reason that -v prints; with it, it logs the binary.
func TestHereDocumentFixturesAgreeWithBash_AFPV09971(t *testing.T) {
	binary, err := exec.LookPath("bash")
	if err != nil {
		t.Skipf("bash is not on PATH (%v): the bash oracle for AFP-V0-9971 did not run", err)
	}
	version, err := exec.Command(binary, "--version").Output()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("running fixtures under %s: %s", binary, strings.SplitN(string(version), "\n", 2)[0])
	fixtures := map[string]string{
		"subst_empty":    incompleteHereDocuments["subst_empty"],
		"subst_body":     incompleteHereDocuments["subst_body"],
		"delim_paren":    incompleteHereDocuments["subst_delim_paren"],
		"single_dollar":  quotedDollarDelimiters["single_dollar"],
		"double_dollar":  quotedDollarDelimiters["double_dollar"],
		"escaped_dollar": quotedDollarDelimiters["escaped_dollar"],
		"ansi_c":         "cat <<$'EOF'\nbody\nEOF\n. \"$X\"\n",
		"ansi_c_empty":   "cat <<$''\nbody\n\n. \"$X\"\n",
	}
	for name, body := range shiftAndDelimiterCases {
		fixtures[name] = body
	}
	for name, body := range fixtures {
		root := t.TempDir()
		write(t, root, "script/golden.txt", "GOLDEN-MARKER\n")
		write(t, root, "sourced.sh", "cat script/golden.txt\n")
		write(t, root, "fixture.sh", body)
		command := exec.Command(binary, "fixture.sh")
		command.Dir = root
		command.Env = append(os.Environ(), "X=./sourced.sh")
		output, _ := command.CombinedOutput()
		if !strings.Contains(string(output), "GOLDEN-MARKER") {
			t.Errorf("bash %s: did not run the source: %q", name, output)
		}
	}
}

// AFP-V0-9976 (V1-5226 AC1): a startup assignment after timeout, nice, nohup,
// time, exec or command, directly or through env, holds the file.
func TestWrappedStartupAssignments_AFPV09976(t *testing.T) {
	tests := map[string]string{}
	var names []string
	for wrapper, spelling := range map[string]string{
		"timeout": "timeout 5", "nice": "nice -n 5", "nohup": "nohup", "time": "time",
		"exec": "exec", "command": "command",
	} {
		for form, middle := range map[string]string{"direct": "", "env": "env "} {
			name := wrapper + "_" + form
			tests[name] = spelling + " " + middle + "BASH_ENV=script/hook.sh bash script/run.sh\n"
			names = append(names, name)
		}
	}
	tests["control"] = "timeout 5 env FOO=1 bash script/run.sh\n"
	graph := holdGraph(t, tests, map[string]string{"script/run.sh": "true\n", "script/hook.sh": "true\n"})
	wantUnbounded(t, graph, UnboundedDynamicSource, names...)
	wantUnbounded(t, graph, "", "control")
}

// AFP-V0-9976 (V1-5226 AC2): PHP, Lua and Tcl startup names hold the file.
func TestMoreInterpreterStartupNames_AFPV09976(t *testing.T) {
	tests := map[string]string{
		"phprc":       "PHPRC=conf php x.php\n",
		"php_scan":    "export PHP_INI_SCAN_DIR=conf.d\nphp x.php\n",
		"lua_path_54": "LUA_PATH_5_4='lib/?.lua' lua x.lua\n",
		"lua_cpath":   "export LUA_CPATH_5_3=lib/?.so\nlua x.lua\n",
		"lua_path":    "LUA_PATH='lib/?.lua' lua x.lua\n",
		"lua_init":    "LUA_INIT=@init.lua lua x.lua\n",
		"tcllibpath":  "TCLLIBPATH=lib tclsh x.tcl\n",
		"control":     "LUAROCKS_CONFIG=x lua x.lua\n",
	}
	graph := holdGraph(t, tests, nil)
	wantUnbounded(t, graph, UnboundedDynamicSource, "phprc", "php_scan", "lua_path_54", "lua_cpath", "lua_path", "lua_init", "tcllibpath")
	wantUnbounded(t, graph, "", "control")
}

// AFP-V0-9710 (V1-5217 item 3): a pager, editor, ssh, askpass or external
// diff command assigned behind a wrapper (`command env PAGER=...`,
// `nohup env GIT_SSH_COMMAND=...`), exported or default-assigned holds the
// file as a dynamic source: the program runs that command line, which no
// operand names. Empty values, one bare PATH command word and absolute
// literal paths name no repository file.
func TestCommandRunningNamesBehindWrappers_AFPV09710(t *testing.T) {
	held := map[string]string{
		"command_env_pager":  "command env PAGER=./tools/pager.sh git branch --list\n",
		"nohup_env_ssh":      "nohup env GIT_SSH_COMMAND=./tools/ssh.sh git ls-remote origin\n",
		"timeout_env_editor": "timeout 5 env GIT_EDITOR='sh edit.sh' git tag -a v1\n",
		"sudo_askpass":       "sudo -E SSH_ASKPASS=tools/askpass.sh true\n",
		"external_diff":      "GIT_EXTERNAL_DIFF=\"$diff\" git diff --no-index a b\n",
		"export_bare":        "export GIT_SSH_COMMAND\ngit ls-remote origin\n",
		"default_pager":      ": \"${GIT_PAGER:=tools/pager.sh}\"\ngit branch --list\n",
		"template_dir":       "GIT_TEMPLATE_DIR=templates git init -q x\n",
		"exec_path":          "export GIT_EXEC_PATH=tools/git\ngit branch --list\n",
	}
	bounded := map[string]string{
		"editor_true":   "GIT_EDITOR=true git tag -a v1\n",
		"pager_cat":     "command env PAGER=cat git branch --list\n",
		"askpass_empty": "GIT_ASKPASS= git ls-remote origin\n",
		"ssh_absolute":  "nohup env GIT_SSH_COMMAND=/usr/bin/ssh git ls-remote origin\n",
		"pager_quoted":  "GIT_PAGER='' git branch --list\n",
		"template_abs":  "GIT_TEMPLATE_DIR=/usr/share/git-core/templates git init -q x\n",
	}
	tests := map[string]string{}
	var names, controls []string
	for name, body := range held {
		tests[name] = body
		names = append(names, name)
	}
	for name, body := range bounded {
		tests[name] = body
		controls = append(controls, name)
	}
	graph := holdGraph(t, tests, map[string]string{"tools/pager.sh": "cat script/golden.txt\n", "tools/ssh.sh": "true\n"})
	wantUnbounded(t, graph, UnboundedDynamicSource, names...)
	wantUnbounded(t, graph, "", controls...)
}

// AFP-V0-9710 (V1-5217 item 3, fix round 1): only a single absolute path
// word is an outside value. A value that starts with `/` but carries a
// blank, an escape, a quote or a shell operator may pass an argument such as
// tools/ssh.sh, so it holds and a change to that helper's data dependency
// selects the caller. Mutation note: restoring the old check, which exempted
// any value whose colon-separated parts each start with `/`, leaves the held
// cases bounded and makes this test fail.
func TestAbsoluteCommandValueWithArgumentsHolds_AFPV09710(t *testing.T) {
	held := map[string]string{
		"ssh_sh_quoted":  "command env GIT_SSH_COMMAND='/bin/sh tools/ssh.sh' git ls-remote ssh://example.invalid/repo\n",
		"ssh_sh_escaped": "command env GIT_SSH_COMMAND=/bin/sh\\ tools/ssh.sh git ls-remote ssh://example.invalid/repo\n",
		"pager_args":     "PAGER=\"/usr/bin/less tools/pager.sh\" git branch --list\n",
		"editor_chain":   "GIT_EDITOR='/bin/true;sh tools/ssh.sh' git tag -a v1\n",
		"quoted_path":    "nohup env GIT_SSH_COMMAND='/usr/bin/ssh' git ls-remote origin\n",
		"perl_blank":     "PERL5LIB='/opt/lib tools' perl x.pl\n",
	}
	bounded := map[string]string{
		"ssh_absolute": "command env GIT_SSH_COMMAND=/usr/bin/ssh git ls-remote ssh://example.invalid/repo\n",
		"perl_outside": "PERL5LIB=/usr/share/perl5:/opt/lib perl x.pl\n",
		"pager_empty":  "PAGER='' git branch --list\n",
	}
	tests := map[string]string{}
	var names, controls []string
	for name, body := range held {
		tests[name] = body
		names = append(names, name)
	}
	for name, body := range bounded {
		tests[name] = body
		controls = append(controls, name)
	}
	graph := holdGraph(t, tests, map[string]string{
		"tools/ssh.sh":   "cat tools/ssh.conf\n",
		"tools/ssh.conf": "Host *\n",
		"tools/pager.sh": "cat\n",
	})
	wantUnbounded(t, graph, UnboundedDynamicSource, names...)
	wantUnbounded(t, graph, "", controls...)
	for _, dirty := range []string{"tools/ssh.sh", "tools/ssh.conf"} {
		wantSelected(t, graph, dirty, []string{"ssh_sh_quoted", "ssh_sh_escaped", "editor_chain"}, []string{"ssh_absolute", "perl_outside", "pager_empty"})
	}
}

// AFP-V0-9711 (V1-5217 item 4): a preload or require option of node or bun
// (`--import`, `-r`, `--require`, `--loader`, `--preload`) is never read as
// the program operand. A test that runs node runs a toolchain; a helper's
// run of either is opaque, so a deleted preload file can never be judged
// unobserved.
func TestInterpreterPreloadOptions_AFPV09711(t *testing.T) {
	tests := map[string]string{
		"node_import":        "node --import ./tools/hook.mjs tools/y.js\n",
		"node_import_joined": "node --import=./tools/hook.mjs tools/y.js\n",
		"node_require":       "node -r ./tools/hook.cjs tools/y.js\n",
		"node_loader":        "nohup node --loader=./tools/hook.mjs tools/y.js\n",
	}
	graph := holdGraph(t, tests, map[string]string{"tools/hook.mjs": "x\n", "tools/y.js": "x\n"})
	wantUnbounded(t, graph, UnboundedRunsToolchain, "node_import", "node_import_joined", "node_require", "node_loader")
	for _, name := range []string{"node_import", "node_import_joined", "node_require", "node_loader"} {
		wantSelected(t, graph, "tools/hook.mjs", []string{name}, nil)
	}

	helpers := []struct{ name, text string }{
		{"node import", "node --import ./tools/hook.mjs tools/y.js\n"},
		{"node import joined", "node --import=./tools/hook.mjs tools/y.js\n"},
		{"node require", "node -r ./tools/hook.cjs tools/y.js\n"},
		{"node require joined", "node --require=./tools/hook.cjs tools/y.js\n"},
		{"bun preload", "bun --preload ./tools/hook.ts tools/y.ts\n"},
		{"bun preload joined", "bun --preload=./tools/hook.ts tools/y.ts\n"},
	}
	for _, tc := range helpers {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "tools/x.sh", tc.text)
			unit, ok := build(t, root).Unit("shell:tools/x.sh")
			if !ok {
				t.Fatal("no unit")
			}
			if unit.WalkOpaque != OpaqueInterpreter && unit.WalkOpaque != OpaqueToolchain {
				t.Fatalf("walk opaque %q; want %q or %q", unit.WalkOpaque, OpaqueInterpreter, OpaqueToolchain)
			}
		})
	}
}

var shiftAndDelimiterCases = map[string]string{
	"ansi_collision":   "cat <<$'EOF'\nEOF\n. \"$X\"\n$EOF\n",
	"locale_collision": "cat <<$\"EOF\"\nEOF\n. \"$X\"\n$EOF\n",
	"literal_quote":    "cat <<\"it's\"\nit's\n. \"$X\"\nits\n",
	"shift_command":    "((x<<2))\n. \"$X\"\n2\n",
	"shift_expansion":  "v=$((x<<2))\n. \"$X\"\n2\n",
	"shift_let":        "let 'x<<2'\n. \"$X\"\n2\n",
}

func TestShiftAndDelimiterCollision(t *testing.T) {
	graph := holdGraph(t, shiftAndDelimiterCases, nil)
	for name, body := range shiftAndDelimiterCases {
		if !slices.ContainsFunc(parse(body).commands, func(c command) bool {
			return strings.Join(c.words, " ") == `. "$X"`
		}) {
			t.Errorf("%s: source swallowed", name)
		}
		wantUnbounded(t, graph, UnboundedDynamicSource, name)
	}
}

func TestAmbiguousArithmeticHolds(t *testing.T) {
	if parse(`v=$(($(grep -c . <<< "$all") - 1))`).incomplete {
		t.Error("a nested here-string was treated as an ambiguous shift")
	}
	for _, body := range []string{
		"let x<<2\nbody\n2\n",
		"echo $((cat <<EOF) )\nbody\nEOF\n",
	} {
		if !parse(body).incomplete {
			t.Errorf("%q: ambiguous redirection did not hold", body)
		}
	}
}

func TestShellQuoteRemoval(t *testing.T) {
	for raw, want := range map[string]string{
		`"it's"`: "it's",
		`'a"b'`:  `a"b`,
		`'a\b'`:  `a\b`,
		`"a\b"`:  `a\b`,
		`"a\"b"`: `a"b`,
		`a\ b`:   "a b",
	} {
		if got := unquote(raw); got != want {
			t.Errorf("unquote(%q) = %q, want %q", raw, got, want)
		}
	}
}
