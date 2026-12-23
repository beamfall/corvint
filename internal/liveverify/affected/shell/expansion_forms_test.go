// SPDX-License-Identifier: Apache-2.0

package shell

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// expansionForms lists every bash parameter-expansion form that can name a
// file. PATH stands for the file each word names in bash 5.3, which upPath
// replaces for a form that only makes capitals. held marks a form the plugin
// reports unknown as a run target instead of reading it.
var expansionForms = []struct {
	name, set, word string
	held            bool
}{
	{"plain", "F=PATH", "$F", false},
	{"braced", "F=PATH", "${F}", false},
	{"error if unset", "F=PATH", "${F?msg}", false},
	{"error if empty", "F=PATH", "${F:?no file given}", false},
	{"alternative if set", "F=1", "${F+PATH}", false},
	{"alternative if not empty", "F=1", "${F:+PATH}", false},
	{"assign if unset", "", "${F=PATH}", false},
	{"assign if empty", "F=", "${F:=PATH}", false},
	{"default if unset", "", "${F-PATH}", false},
	{"default if empty", "F=", "${F:-PATH}", false},

	{"assigned before", ": \"${F:=PATH}\"", "$F", false},
	{"assigned before if unset", ": ${F=PATH}", "${F}", false},
	{"default printed", "", "${F:-$(echo PATH)}", false},
	{"default resolved", "D=DIR", "${F:-$(realpath \"$D/BASE\")}", false},
	{"value printed", "F=$(printf '%s' PATH)", "$F", false},

	{"substring", "F=xxPATH", "${F:2}", true},
	{"substring with length", "F=xxPATHyy", "${F:2:-2}", true},
	{"substring from the end", "F=PATH", "${F: -40}${F:0}", true},
	{"shortest prefix", "F=pre/PATH", "${F#pre/}", false},
	{"shortest prefix glob", "F=pre/PATH", "${F#*/}", false},
	{"longest prefix", "F=a:b:PATH", "${F##*:}", false},
	{"prefix class", "F=1PATH", "${F#[0-9]}", true},
	{"prefix in a variable", "R=$1; F=$R/PATH", "${F#$R/}", false},
	{"prefix in a fixed variable", "R=pre/; F=pre/PATH", "${F#$R}", false},
	{"prefix unknown", "F=pre/PATH", "${F#$1}", true},
	{"shortest suffix", "F=PATH.old", "${F%.old}", false},
	{"shortest suffix glob", "F=PATH.old", "${F%.*}", false},
	{"longest suffix", "F=PATH:b:c", "${F%%:*}", false},
	{"suffix joined to text", "F=PATH", "${F%.*}.${F##*.}", false},
	{"suffix of a computed value", "F=$1/PATH.old", "${F%.old}", false},
	{"replacement", "F=oldPATH", "${F/old/}", false},
	{"replacement of all", "F=oldPATHold", "${F//old}", false},
	{"replacement at the start", "F=oldPATH", "${F/#old/}", false},
	{"replacement at the end", "F=PATHold", "${F/%old/}", false},
	{"first lower", "F=XPATH", "${F,}", true},
	{"all lower", "F=XPATH", "${F,,}", true},
	{"lower by pattern", "F=XPATH", "${F,,[A-Z]}", true},
	{"first upper", "F=up/x.EXT", "${F^}", true},
	{"upper by pattern", "F=up/x.EXT", "${F^^u}", true},
	{"transformation", "F=PATH", "${F@P}", true},
	{"transform of a variable's value", "G=PATH.old; F=$G", "${F%.old}", false},
	{"transform kept in a variable", "G=PATH.old; F=${G%.old}", "$F", false},

	{"indirect", "G=PATH; F=G", "${!F}", false},
	{"indirect unknown", "G=PATH; F=$1", "${!F}", true},
	{"indirect positional", "G=PATH", "${!1}", true},
	{"indirect member", "arr=(PATH); F='arr[0]'", "${!F}", true},
	{"indirect error", "G=PATH; F=G", "${!F:?msg}", false},
	{"indirect suffix", "G=PATH.old; F=G", "${!F%.old}", false},

	{"member", "arr=(a PATH)", "${arr[1]}", false},
	{"member by variable", "arr=(a PATH)", "${arr[$i]}", false},
	{"all members", "arr=(PATH b)", "${arr[@]}", false},
	{"all members joined", "arr=(PATH)", "${arr[*]}", false},
	{"first member", "arr=(PATH b)", "$arr", false},
	{"member assigned alone", "arr[1]=PATH", "${arr[1]}", false},
	{"member appended", "arr=(a); arr+=(\"PATH\")", "${arr[1]}", false},
	{"member with a subscript", "arr=([3]='PATH')", "${arr[3]}", false},
	{"member after a comment", "arr=( # it's one\n  PATH\n)", "${arr[0]}", false},
	{"member error", "arr=(PATH)", "${arr[0]:?msg}", false},
	{"member suffix", "arr=(PATH.old)", "${arr[0]%.old}", false},
	{"members suffix", "arr=(PATH.old)", "${arr[@]%.old}", false},
	{"member slice", "arr=(a PATH)", "${arr[@]:1}", false},
	{"members kept", "arr=(PATH); arr=(\"${arr[@]}\" b)", "${arr[0]}", false},
	{"replacement of a pattern", "F=oldPATH", "${F/o?d/}", true},
	{"replacement by a variable", "F=oldPATH; O=old", "${F/$O/}", true},
	{"replacement by its match", "F=PATH", "${F/x/&}", true},
	{"changed directory", "D=oldDIR", "${D/old/}/BASE", false},
	{"changed stem", "F=oldSTEM", "${F/old/}.EXT", false},
	{"member key", "declare -A arr=([PATH]=1)", "${!arr[@]}", true},
	{"member replacement", "arr=(oldPATH)", "${arr[0]/old/}", false},
}

// expansionText spells one form for the file name.
func expansionText(text, name string) string {
	text = strings.ReplaceAll(text, "XPATH", strings.ToUpper(name[:1])+name[1:])
	text = strings.ReplaceAll(text, "PATH", name)
	stem, extension, _ := strings.Cut(name, ".")
	directory, base, _ := strings.Cut(name, "/")
	return strings.NewReplacer("EXT", extension, "STEM", stem, "DIR", directory, "BASE", base).Replace(text)
}

// expansionScript is a test script that sets what a form needs and uses it.
func expansionScript(set, command, word string) string {
	if strings.Contains(command, "$(") {
		word += ")"
	}
	return "#!/usr/bin/env bash\n" + set + "\n" + command + word + "\n"
}

// AFP-V0-783, AFP-V0-784 (V1-5655): no expansion form names a script or a
// file without a finding. A run target links the script or holds the file; a
// source holds it; a file operand selects the reader.
func TestEveryExpansionFormIsReadOrHeld_AFPV0784(t *testing.T) {
	for _, tc := range expansionForms {
		for _, quote := range []string{"\"", ""} {
			t.Run(tc.name+" "+quote, func(t *testing.T) {
				root := t.TempDir()
				write(t, root, "script/x.sh", "echo x\n")
				write(t, root, "Up/x.sh", "echo x\n")
				write(t, root, "data/x.txt", "x\n")
				write(t, root, "Up/x.txt", "x\n")
				script, data := "script/x.sh", "data/x.txt"
				if strings.Contains(tc.set, "up/x") {
					script, data = "Up/x.sh", "Up/x.txt"
				}
				word := quote + tc.word + quote
				for file, command := range map[string]string{"program": "bash ", "direct": "", "nested": "echo $(bash ", "source": "source ", "dot": ". "} {
					write(t, root, "ci/"+file+"_test.sh", expansionText(expansionScript(tc.set, command, word), script))
				}
				for file, command := range map[string]string{"operand": "cat ", "input": "cat <", "substituted": "echo $(cat "} {
					write(t, root, "ci/"+file+"_test.sh", expansionText(expansionScript(tc.set, command, word), data))
				}
				all, graph := units(t, root), build(t, root)
				selected := affected.Select(graph, []string{script}).SelectedTests()
				for _, file := range []string{"program", "direct", "nested"} {
					relative := "ci/" + file + "_test.sh"
					text, err := os.ReadFile(filepath.Join(root, relative))
					if err != nil {
						t.Fatal(err)
					}
					// A name below a computed directory is a constructed one.
					_, names, _ := observe(relative, string(text), map[string]bool{script: true})
					unit := unitOf(t, all, relative)
					linked, held := slices.Contains(unit.Imports, "shell:"+script), unit.UnboundedReads == UnboundedDynamicSource
					if held != tc.held || !held && !linked && !names.names(filepath.Base(script)) {
						t.Errorf("%s: linked %v names %q held %v, want held %v", file, linked, names, held, tc.held)
					}
					if !slices.Contains(selected, relative) {
						t.Errorf("%s: not selected for %s", file, script)
					}
				}
				for _, file := range []string{"source", "dot"} {
					if got := unitOf(t, all, "ci/"+file+"_test.sh").UnboundedReads; got != UnboundedDynamicSource {
						t.Errorf("%s: unbounded reads %q, want %q", file, got, UnboundedDynamicSource)
					}
				}
				selected = affected.Select(graph, []string{data}).SelectedTests()
				for _, file := range []string{"operand", "input", "substituted"} {
					if !slices.Contains(selected, "ci/"+file+"_test.sh") {
						t.Errorf("%s: not selected for %s", file, data)
					}
					if unitOf(t, all, "ci/"+file+"_test.sh").UnboundedReads != "" && !tc.held {
						t.Errorf("%s: held, want its value read", file)
					}
				}
			})
		}
	}
}

// AFP-V0-784: a form whose parameter only the environment sets, and a changed
// value that is no path, hold nothing.
func TestExpansionFormsHoldNoMore_AFPV0784(t *testing.T) {
	for name, text := range map[string]string{
		"unset name":           "bash \"${F%.old}\"\ncat \"${F/a/b}\"\n",
		"positional":           "bash \"${1#pre/}\"\ncat \"${1,,}\"\n",
		"computed value":       "F=$(cmd)\nbash \"${F:2}\"\ncat \"${F:2}\"\n",
		"value that is a word": "F=Release\ncat \"${F,,}\"\n",
		"literal file name":    "F=ab\n\"${F/a/b}/tool\"\n",
		"below a temp root":    "d=$(mktemp -d)\nF=data/x.txt\ncat \"$d/${F/x/y}\"\n",
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "ci/run_test.sh", "#!/usr/bin/env bash\n"+text)
			if got := unitOf(t, units(t, root), "ci/run_test.sh").UnboundedReads; got != "" {
				t.Errorf("unbounded reads %q, want none", got)
			}
		})
	}
}

// AFP-V0-784: a command held in an array, and an unquoted value that splits
// into words, link the script they hold.
func TestSplitValuesLinkTheirScript_AFPV0784(t *testing.T) {
	for name, text := range map[string]string{
		"array command":   "cmd=(bash script/x.sh)\n\"${cmd[@]}\"\n",
		"array options":   "opts=(-e script/x.sh)\nbash \"${opts[@]}\"\n",
		"string command":  "cmd='bash script/x.sh'\n$cmd\n",
		"string operands": "args='-x script/x.sh'\nbash $args\n",
		"split default":   "bash ${ARGS:--x script/x.sh}\n",
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "script/x.sh", ". script/lib.sh\n")
			write(t, root, "script/lib.sh", "x=1\n")
			write(t, root, "ci/run_test.sh", "#!/usr/bin/env bash\n"+text)
			if got := affected.Select(build(t, root), []string{"script/lib.sh"}).SelectedTests(); !slices.Contains(got, "ci/run_test.sh") {
				t.Errorf("selected %q, want ci/run_test.sh", got)
			}
		})
	}
}

// AFP-V0-783: a changed path is held where a word may open it, through every
// name that carries it, and not where it is only text.
func TestChangedPathIsHeldWhereItIsOpened_AFPV0783(t *testing.T) {
	const set = "F=oldata/x.txt\n"
	for text, held := range map[string]string{
		"cat \"${F/o?d/d}\"":                                                    UnboundedDynamicSource,
		"G=${F/o?d/d}\ncat \"$G\"":                                              UnboundedDynamicSource,
		"G=${F/o?d/d}\nH=$G\ncat <\"$H\"":                                       UnboundedDynamicSource,
		"local G=${F/o?d/d}\ncat \"$G\"":                                        UnboundedDynamicSource,
		"for f in \"${F/o?d/d}\"; do cat \"$f\"; done":                          UnboundedDynamicSource,
		"export G=${F/o?d/d}\nrun-tool":                                         UnboundedDynamicSource,
		"export G\nG=${F/o?d/d}\nrun-tool":                                      UnboundedDynamicSource,
		"set -a\nG=${F/o?d/d}\nrun-tool":                                        UnboundedDynamicSource,
		"G=${F/o?d/d} run-tool":                                                 UnboundedDynamicSource,
		"[ -f \"${F/o?d/d}\" ]":                                                 UnboundedDynamicSource,
		"[[ \"${F/o?d/d}\" -nt a ]]":                                            UnboundedDynamicSource,
		"echo \"${F/o?d/d}\" | xargs cat":                                       UnboundedDynamicSource,
		"cat \"$(echo \"${F/o?d/d}\")\"":                                        UnboundedDynamicSource,
		"printf -v G %s \"${F/o?d/d}\"\ncat \"$G\"":                             UnboundedDynamicSource,
		"set -- \"${F/o?d/d}\"\ncat \"$1\"":                                     UnboundedDynamicSource,
		"echo a <\"${F/o?d/d}\"":                                                UnboundedDynamicSource,
		"D=${F%/*}\nD=${D%/}/a.txt\ncat \"$D\"":                                 "",
		"while :; do F=${F%.old}; done\ncat \"$F\"":                             "",
		"while :; do F=${F/o?d/d}; done\ncat \"$F\"":                            UnboundedDynamicSource,
		"while :; do F=${F#?}; done\ncat \"$F\"":                                UnboundedDynamicSource,
		"G=$F\nwhile :; do F=${G/o?d/d}; G=$F; done\ncat \"$F\"":                UnboundedDynamicSource,
		"a=($F)\nfor f in \"${a[@]}\"; do a+=(\"$f\"); done\ncat \"$f\"":        "",
		"a=($F)\nfor f in \"${a[@]}\"; do a+=(\"$f\"); done\ncat \"${f/[o]/}\"": UnboundedDynamicSource,
		"F=$1/$F\ncat \"${F##*=}\"":                                             "",
		"F=$1/$F\ncat \"${F/o?d/d}\"":                                           UnboundedDynamicSource,
		"G=${F/o?d/d}\necho \"$G\"":                                             "",
		"echo \"${F/o?d/d}\" >l.txt\nxargs cat <l.txt":                          UnboundedDynamicSource,
		"say() { echo \"$1\"; }\nsay \"${F/o?d/d}\"":                            "",
		"say() { cat \"$1\"; }\nsay \"${F/o?d/d}\"":                             UnboundedDynamicSource,
		"say() { local a=$1; cat \"$a\"; }\nsay \"${F/o?d/d}\"":                 UnboundedDynamicSource,
		"say() { for a; do cat \"$a\"; done; }\nsay \"${F/o?d/d}\"":             UnboundedDynamicSource,
		"say() { echo \"$1\"; }\ncat \"$(say \"${F/o?d/d}\")\"":                 UnboundedDynamicSource,
		"say() { echo \"$1\"; }\nput() { cat \"$1\"; }\nsay \"${F/o?d/d}\"":     "",
		"say() { echo \"$1\"; }\nall() { say \"${F/o?d/d}\"; }\ncat $(all)":     UnboundedDynamicSource,
		"say() { echo \"${F/o?d/d}\"; }\nsay | xargs cat":                       UnboundedDynamicSource,
		"{ echo \"${F/o?d/d}\"; } | xargs cat":                                  UnboundedDynamicSource,
		"{ echo \"${F/o?d/d}\"; } >l.txt\nxargs cat <l.txt":                     UnboundedDynamicSource,
		"(echo \"${F/o?d/d}\") | xargs cat":                                     UnboundedDynamicSource,
		"for i in 1; do echo \"${F/o?d/d}\"; done | xargs cat":                  UnboundedDynamicSource,
		"if x; then echo \"${F/o?d/d}\"; fi >l.txt\nxargs cat <l.txt":           UnboundedDynamicSource,
		"case x in x) echo \"${F/o?d/d}\";; esac | xargs cat":                   UnboundedDynamicSource,
		"exec >l.txt\necho \"${F/o?d/d}\"\nxargs cat <l.txt":                    UnboundedDynamicSource,
		"L=\"$L ${F#oldata/}\"\ncat ${L# }":                                     "",
		"L=\"$L ${F/o?d/d}\"\ncat ${L# }":                                       UnboundedDynamicSource,
		"G=$1/$F\ncat \"${G#*=}\"":                                              "",
		"G=$1/$F\ncat \"${G%%$'\\t'*}\"":                                        "",
		"mkdir -p \"${F/o?d/d}\"":                                               "",
		"echo \"${F/o?d/d}\" >&2":                                               "",
		"echo \"${F/o?d/d}\"":                                                   "",
		"if [ \"${F/o?d/d}\" = x ]; then exit 1; fi":                            "",
		"for f in \"${F/o?d/d}\"; do printf '%s\\n' $f; done":                   "",
	} {
		t.Run(text, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "ci/run_test.sh", "#!/usr/bin/env bash\n"+set+text+"\n")
			if got := unitOf(t, units(t, root), "ci/run_test.sh").UnboundedReads; got != held {
				t.Errorf("unbounded reads %q, want %q", got, held)
			}
		})
	}
}

// AFP-V0-783: a message is held by its own function, where the output of that
// function or of a caller of it may become a name, and not by another
// function of the file.
func TestMessageIsHeldByItsFunction_AFPV0783(t *testing.T) {
	const word = "\"${F/o?d/d}\""
	for text, held := range map[string]string{
		"b() { echo x; }\nq() { \"$(b)\" a; }\necho " + word:                                    "",
		"fail() { echo \"$*\" >&2; }\nb() { echo x; }\nq() { \"$(b)\" a; }\nfail " + word:       "",
		"fail() { echo \"$*\" >&2; }\nb() { x || fail no; }\n\"$(b)\"\nfail " + word:            "",
		"b() { echo x; }\nsay() { echo " + word + "; }\nsay\nb | xargs cat":                     "",
		"b() { echo " + word + " >&2; echo x; }\nb | xargs cat":                                 "",
		"b() { echo x; }\nsay() { echo " + word + "; }\nsay \"$A/x/$B\"":                        "",
		"trap b EXIT\nb() { echo x; }\nsay() { echo " + word + "; }\nsay":                       "",
		"b() { echo " + word + "; }\nb | xargs cat":                                             UnboundedDynamicSource,
		"b() { echo " + word + "; }\nc() { b; }\nd() { c; }\ncat \"$(d)\"":                      UnboundedDynamicSource,
		"b() { echo " + word + "; }\nrun() { \"$@\"; }\ncat \"$(run b)\"":                       UnboundedDynamicSource,
		"b() { echo " + word + "; }\nrun() { cat \"$(\"$1\")\"; }\nrun b":                       UnboundedDynamicSource,
		"b() { echo " + word + "; }\nfn=b\ncat \"$($fn)\"":                                      UnboundedDynamicSource,
		"b() { echo " + word + "; }\nfns=(a b)\ncat \"$(\"${fns[1]}\")\"":                       UnboundedDynamicSource,
		"b() { echo " + word + "; }\nfor fn in a b; do cat \"$($fn)\"; done":                    UnboundedDynamicSource,
		"b_x() { echo " + word + "; }\ncat \"$(b_$1)\"":                                         UnboundedDynamicSource,
		"b_x() { echo " + word + "; }\ncat \"$(\"${1}_x\")\"":                                   UnboundedDynamicSource,
		"b_x_y() { echo " + word + "; }\ncat \"$(\"${1}_x_$2\")\"":                              UnboundedDynamicSource,
		"b() { echo x; }\nb() { echo " + word + "; }\ncat \"$(b)\"":                             UnboundedDynamicSource,
		"b() { echo " + word + "; }\nb >>l.txt\nxargs cat <l.txt":                               UnboundedDynamicSource,
		"echo " + word + " >>l.txt\nxargs cat <l.txt":                                           UnboundedDynamicSource,
		"b() { echo " + word + " >&2; }\nb 2>&1 | xargs cat":                                    UnboundedDynamicSource,
		"b() { echo " + word + " >&2; }\nb |& xargs cat":                                        UnboundedDynamicSource,
		"b() { echo " + word + " >&2; }\nb >l.txt 2>&1\nxargs cat <l.txt":                       UnboundedDynamicSource,
		"b() { echo " + word + " >&2; }\nb 2>l.txt\nxargs cat <l.txt":                           UnboundedDynamicSource,
		"b() { echo " + word + " >&2; }\nb &>l.txt\nxargs cat <l.txt":                           UnboundedDynamicSource,
		"b() { echo " + word + " >&2; }\n{ b; } 2>&1 | xargs cat":                               UnboundedDynamicSource,
		"exec 2>l.txt\nb() { echo " + word + " >&2; }\nb\nxargs cat <l.txt":                     UnboundedDynamicSource,
		"function b { echo " + word + "; }\ncat \"$(b)\"":                                       UnboundedDynamicSource,
		"b() { c() { echo " + word + "; }; c; }\ncat \"$(b)\"":                                  UnboundedDynamicSource,
		"b() { echo x; }\nc() { echo " + word + "; }\nq() { b; }\nq | xargs cat; c | xargs cat": UnboundedDynamicSource,
	} {
		t.Run(text, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "ci/run_test.sh", "#!/usr/bin/env bash\nF=oldata/x.txt\n"+text+"\n")
			if got := unitOf(t, units(t, root), "ci/run_test.sh").UnboundedReads; got != held {
				t.Errorf("unbounded reads %q, want %q", got, held)
			}
		})
	}
}

// AFP-V0-783: a file whose text does not show where a function's output goes
// may open the name the function prints, so the test is selected.
func TestCapturedOutputNamesItsFile_AFPV0783(t *testing.T) {
	const (
		value    = "F=oldata/x.sh\n"
		emit     = value + "emit() { echo \"${F/o?d/d}\"; }\n"
		captured = emit + "now() { date; }\nY=$(now)\n"
		errors   = value + "g() { echo \"${F/o?d/d}\"; }\nf() { g >&2; }\n"
		tool     = "bash ci/tool.sh"
	)
	for name, files := range map[string][2]string{
		"errors of a callee, substituted":      {errors + "X=$(f 2>&1)\ncat \"$X\""},
		"errors of a callee, to a file":        {errors + "f 2>l.txt\ncat \"$(cat l.txt)\""},
		"errors of a callee, piped":            {errors + "f 2>&1 | xargs cat"},
		"errors of a function named in part":   {value + "do_f() { echo \"${F/o?d/d}\" >&2; }\ncat \"$(do_$1 2>&1)\""},
		"errors of a computed command":         {value + "f() { echo \"${F/o?d/d}\" >&2; }\ncat \"$(\"${1:-f}\" 2>&1)\""},
		"subshell body":                        {value + "emit() ( echo \"${F/o?d/d}\" )\ncat \"$(emit)\""},
		"conditional body":                     {value + "emit() if true; then echo \"${F/o?d/d}\"; fi\ncat \"$(emit)\""},
		"callee with a subshell body":          {value + "emit() ( echo \"${F/o?d/d}\" )\ng() { emit; }\ncat \"$(g)\""},
		"callee with a conditional body":       {value + "emit() if true; then echo \"${F/o?d/d}\"; fi\ng() { emit; }\ncat \"$(g)\""},
		"sourced library":                      {". ci/lib.sh\ncat \"$(emit)\"", captured},
		"sourced library, no capture":          {". ci/lib.sh\ncat \"$(emit)\"", emit},
		"sourced library that runs a command":  {". ci/lib.sh\ncat \"$(emit)\"", captured + "date\n"},
		"library a command string sources":     {"bash -c '. ci/lib.sh; cat \"$(emit)\"'", captured + "date\n"},
		"function a sourced library calls":     {captured + ". ci/lib.sh", "cat \"$(emit)\"\n"},
		"eval":                                 {captured + "eval 'x=$(emit)'\ncat \"$x\""},
		"eval, escaped":                        {captured + "eval \"x=\\$(emit)\"\ncat \"$x\""},
		"eval, no capture":                     {emit + "eval 'x=$(emit)'\ncat \"$x\""},
		"trap":                                 {captured + "trap 'cat \"$(emit)\"' EXIT"},
		"listed functions":                     {captured + "for f in $(compgen -A function em); do cat \"$($f)\"; done"},
		"default":                              {captured + "X=$(\"${1:-emit}\")\ncat \"$X\""},
		"default, no capture":                  {emit + "X=$(\"${1:-emit}\")\ncat \"$X\""},
		"braces":                               {captured + "cat \"$(e{mit,})\""},
		"substituted name":                     {captured + "cat \"$($(echo emit))\""},
		"tool that runs its arguments":         {"cat \"$(" + tool + " emit)\"", captured + "\"$@\"\n"},
		"tool that runs its arguments, no use": {"cat \"$(" + tool + " emit)\"", emit + "\"$@\"\n"},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "data/x.sh", "x\n")
			write(t, root, "ci/run_test.sh", "#!/usr/bin/env bash\n"+files[0]+"\n")
			write(t, root, "ci/other_test.sh", "#!/usr/bin/env bash\ndate\n")
			if files[1] != "" {
				library := "ci/lib.sh"
				if strings.Contains(files[0], tool) {
					library = "ci/tool.sh"
				}
				write(t, root, library, files[1])
			}
			got := affected.Select(build(t, root), []string{"data/x.sh"}).SelectedTests()
			if want := []string{"ci/run_test.sh"}; !slices.Equal(got, want) {
				t.Errorf("selected %q, want %q", got, want)
			}
		})
	}
}

// AFP-V0-783: a command whose text names a program in part, and a library that
// only the file itself runs, leave the exception for a message as it is.
func TestSpelledCommandsKeepMessages_AFPV0783(t *testing.T) {
	const message = "F=oldata/x.txt\nfail() { echo \"${F/o?d/d}\" >&2; }\nnow() { date; }\nY=$(now)\nfail\n"
	for _, text := range []string{"", "\"$ROOT/bin/tool\" a\n", "command date\n", "if [ -n \"$1\" ]; then date; fi\n"} {
		root := t.TempDir()
		write(t, root, "ci/run_test.sh", "#!/usr/bin/env bash\n"+message+text)
		if got := unitOf(t, units(t, root), "ci/run_test.sh").UnboundedReads; got != "" {
			t.Errorf("%q: unbounded reads %q, want none", text, got)
		}
	}
}

// AFP-V0-783: where a bound cuts the values of a word, each changing expansion
// is read alone. One that may give a new file name holds the file; one that
// only takes a name out of a value that spells it reads as the value does.
func TestCutValuesHoldTheirChangedPaths_AFPV0783(t *testing.T) {
	var set strings.Builder
	for index := range maxNameValues {
		fmt.Fprintf(&set, "F=word%d\n", index)
	}
	set.WriteString("F=oldata/x.txt\na=($F)\n")
	for text, held := range map[string]string{
		"cat \"$F\"":                             "",
		"cat \"${F/o?d/d}\"":                     UnboundedDynamicSource,
		"cat \"${F/old/d}\"":                     UnboundedDynamicSource,
		"cat \"${F#old}\"":                       UnboundedDynamicSource,
		"cat \"${F%t}\"":                         UnboundedDynamicSource,
		"cat \"${F##*/}\"":                       "",
		"cat \"${F^^}\"":                         UnboundedDynamicSource,
		"cat \"${F:2}\"":                         UnboundedDynamicSource,
		"cat \"${a[0]:2}\"":                      UnboundedDynamicSource,
		"cat \"${F//a/b}\"":                      UnboundedDynamicSource,
		"cat \"${F/ /x}\"":                       UnboundedDynamicSource,
		"p=F\ncat \"${!p#old}\"":                 UnboundedDynamicSource,
		"G=${F/o?d/d}\ncat \"$F$G\"":             UnboundedDynamicSource,
		"n=oldx\ncat \"$F/${n/o?d/a}\"":          UnboundedDynamicSource,
		"cat \"${F%/}\"":                         "",
		"cat \"${F%/*}/x.txt\"":                  "",
		"cat \"${F%% *}\"":                       "",
		"cat \"${F#*=}\"":                        "",
		"cat \"${F#KEY=}\"":                      "",
		"cat \"${F%%$'\\t'*}\"":                  "",
		"cat \"${F/#\\~/$HOME}\"":                "",
		"cat \"${F//@DIR@/$1}\"":                 "",
		"cat \"${a[@]:1}\"":                      "",
		"cat \"${a[@]+\"${a[@]}\"}\"":            "",
		"f() { local F=$1; cat \"${F/o?d/}\"; }": UnboundedDynamicSource,
	} {
		t.Run(text, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "ci/run_test.sh", "#!/usr/bin/env bash\n"+set.String()+text+"\n")
			if got := unitOf(t, units(t, root), "ci/run_test.sh").UnboundedReads; got != held {
				t.Errorf("unbounded reads %q, want %q", got, held)
			}
		})
	}
}

// AFP-V0-783: the file a cut value names is still selected where the value's
// text spells it below a marker.
func TestCutValueNamesItsFile_AFPV0783(t *testing.T) {
	var set strings.Builder
	for index := range maxNameValues + 1 {
		fmt.Fprintf(&set, "F=word%d\n", index)
	}
	for _, text := range []string{
		"F=@DIR@/data/x.txt\ncat \"${F//@DIR@/$1}\"",
		"F=$1/data/x.txt\ncat \"$1/data/${F##*/}\"",
		"F=$1/data/x.txt\ncat \"${F%/*}/x.txt\"",
	} {
		root := t.TempDir()
		write(t, root, "data/x.txt", "x\n")
		write(t, root, "ci/run_test.sh", "#!/usr/bin/env bash\n"+set.String()+text+"\n")
		if got := affected.Select(build(t, root), []string{"data/x.txt"}).SelectedTests(); !slices.Contains(got, "ci/run_test.sh") {
			t.Errorf("%q: selected %q, want ci/run_test.sh", text, got)
		}
	}
}

// AFP-V0-783: a pointer reads as the variable it names, and an array key only
// counts where an expansion changes one.
func TestPointersAndKeys_AFPV0783(t *testing.T) {
	var set strings.Builder
	for index := range maxNameValues + 1 {
		fmt.Fprintf(&set, "F=word%d\n", index)
	}
	for text, held := range map[string]string{
		"p=F\ncat \"${!p}\"":                                    "",
		"F=${G/o?d/d}\np=F\ncat \"${!p}\"":                      UnboundedDynamicSource,
		"p=${F%x}\ncat \"${!p}\"":                               UnboundedDynamicSource,
		"H=${G/o?d/d}\np=$F\ncat \"${!p}\"":                     UnboundedDynamicSource,
		"declare -A m\nm[$F]=1\ncat \"${!m[@]}$F\"":             "",
		"declare -A m\nm[\"${G/o?d/d}\"]=1\ncat \"${!m[@]}$F\"": UnboundedDynamicSource,
		"declare -A m\nk=${G/o?d/d}\nm[$k]=1\nfor f in \"${!m[@]}\"; do cat \"$f$F\"; done": UnboundedDynamicSource,
	} {
		root := t.TempDir()
		write(t, root, "ci/run_test.sh", "#!/usr/bin/env bash\nG=oldata/x.txt\n"+set.String()+text+"\n")
		if got := unitOf(t, units(t, root), "ci/run_test.sh").UnboundedReads; got != held {
			t.Errorf("%q: unbounded reads %q, want %q", text, got, held)
		}
	}
}

// AFP-V0-784: an array run as a command reads the names of its own function.
func TestArrayCommandReadsItsFunction_AFPV0784(t *testing.T) {
	var set strings.Builder
	for index := range maxNameValues + 1 {
		fmt.Fprintf(&set, "arg=word%d\n", index)
	}
	for text, held := range map[string]string{
		"f() { local arg a=(); for arg in \"$@\"; do a+=(\"$arg\"); done; env ${a[@]+\"${a[@]}\"} true; }\nf": UnboundedDynamicSource,
		"g() { local arg=x; echo \"$arg\"; }\nf() { local a=(); a+=(A=1); env ${a[@]+\"${a[@]}\"} true; }\nf": "",
	} {
		root := t.TempDir()
		write(t, root, "ci/run_test.sh", "#!/usr/bin/env bash\n"+set.String()+text+"\n")
		if got := unitOf(t, units(t, root), "ci/run_test.sh").UnboundedReads; got != held {
			t.Errorf("%q: unbounded reads %q, want %q", text, got, held)
		}
	}
}

// AFP-V0-783: a value counts however many the file gives the name.
func TestManyValuesHideNoChangedPath_AFPV0783(t *testing.T) {
	for _, count := range []int{maxNameValues + 4, maxNameTexts + 4} {
		for text, held := range map[string]string{
			"cat \"$F\"":                               "",
			"F=oldata/x.txt\ncat \"${F/o?d/d}\"":       UnboundedDynamicSource,
			"G=oldata/x.txt\nF=${G/o?d/d}\ncat \"$F\"": UnboundedDynamicSource,
			"F=oldata/x.txt\nG=F\ncat \"${!G#old}\"":   UnboundedDynamicSource,
			"cat \"${F/o?d/d}\"":                       "",
		} {
			var set strings.Builder
			for index := range count {
				fmt.Fprintf(&set, "F=word%d\n", index)
			}
			root := t.TempDir()
			write(t, root, "ci/run_test.sh", "#!/usr/bin/env bash\n"+set.String()+text+"\n")
			if got := unitOf(t, units(t, root), "ci/run_test.sh").UnboundedReads; got != held {
				t.Errorf("%d values, %q: unbounded reads %q, want %q", count, text, got, held)
			}
		}
	}
}

// AFP-V0-783: a name a function declares local takes no value of another
// function's variable of that name, unless the name may be the file's.
func TestLocalNamesAreTheirFunctions_AFPV0783(t *testing.T) {
	for text, held := range map[string]string{
		"f() { local G=${F/o?d/d}; echo \"$G\"; }\ng() { local G=a.txt; cat \"$G\"; }\nf\ng": "",
		"f() { local G=${F/o?d/d}; cat \"$G\"; }\nf":                                         UnboundedDynamicSource,
		"f() { local G; G=${F/o?d/d}; cat \"$G\"; }\nf":                                      UnboundedDynamicSource,
		"f() { local G=${F/o?d/d}; h; }\nh() { cat \"$G\"; }\nf":                             UnboundedDynamicSource,
		"f() { local G=a; }\nG=${F/o?d/d}\ncat \"$G\"":                                       UnboundedDynamicSource,
		"f() { G=${F/o?d/d}; local G=a; }\nf\ncat \"$G\"":                                    UnboundedDynamicSource,
		"f() { local G=${F/o?d/d}; trap 'cat \"$G\"' EXIT; }\nf":                             UnboundedDynamicSource,
		"f() { local G=${F/o?d/d} p=G; cat \"${!p}\"; }\nf":                                  UnboundedDynamicSource,
		"f() { local G=${F/o?d/d}; g; }\ng() { local G=$G; cat \"$G\"; }\nf":                 UnboundedDynamicSource,
		"f() { local G=${F/o?d/d}; echo; }\nf() { cat \"$G\"; }\nf":                          UnboundedDynamicSource,
		"f() { if x; then local G=a; fi; cat \"$G\"; }\nG=${F/o?d/d}\nf":                     UnboundedDynamicSource,
	} {
		t.Run(text, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "ci/run_test.sh", "#!/usr/bin/env bash\nF=oldata/x.txt\n"+text+"\n")
			if got := unitOf(t, units(t, root), "ci/run_test.sh").UnboundedReads; got != held {
				t.Errorf("unbounded reads %q, want %q", got, held)
			}
		})
	}
}

// AFP-V0-783: a chain of changed values is read up to a bound of the file, and
// a file past it is held. The work stays bounded in both.
func TestLongChainOfChangesIsHeld_AFPV0783(t *testing.T) {
	for count, held := range map[int]string{20: "", 3000: UnboundedDynamicSource} {
		var text strings.Builder
		text.WriteString("#!/usr/bin/env bash\nV0=data/a.txt/\n")
		for index := range count {
			fmt.Fprintf(&text, "V%d=${V%d%%/}\ncat \"$V%d\"\n", index+1, index, index+1)
		}
		root := t.TempDir()
		write(t, root, "ci/run_test.sh", text.String())
		unit := unitOf(t, units(t, root), "ci/run_test.sh")
		if unit.UnboundedReads != held || !slices.Contains(unit.PathTokens, "data/a.txt") {
			t.Errorf("%d values: unbounded reads %q, want %q; tokens %q", count, unit.UnboundedReads, held, unit.PathTokens)
		}
	}
}

// AFP-V0-784: the names of a cycle of copies share the values given from
// outside it, and a name that only copies the cycle is none of it.
func TestCopyCycles_AFPV0784(t *testing.T) {
	values := map[string][]string{
		"A": {"x", "$B"}, "B": {"$C", "y"}, "C": {"$A"}, "D": {"$A", "z"},
		"E": {"$E", "e"}, "F": {"$F", "$D"}, "G": {"$H"}, "H": {"$G"},
	}
	copiedNames(values)
	want := map[string][]string{
		"A": {"x", "y"}, "B": {"x", "y"}, "C": {"x", "y"}, "D": {"$A", "z"},
		"E": {"$E", "e"}, "F": {"$D"}, "G": {wildcard}, "H": {wildcard},
	}
	for name, list := range want {
		if !slices.Equal(values[name], list) {
			t.Errorf("%s has the values %q, want %q", name, values[name], list)
		}
	}
}
