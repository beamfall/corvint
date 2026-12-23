// SPDX-License-Identifier: Apache-2.0

package shell

import (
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
	{"replacement", "F=oldPATH", "${F/old/}", true},
	{"replacement of all", "F=oldPATHold", "${F//old}", true},
	{"replacement at the start", "F=oldPATH", "${F/#old/}", true},
	{"replacement at the end", "F=PATHold", "${F/%old/}", true},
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
	{"changed directory", "D=oldDIR", "${D/old/}/BASE", false},
	{"changed stem", "F=oldSTEM", "${F/old/}.EXT", true},
	{"member key", "declare -A arr=([PATH]=1)", "${!arr[@]}", true},
	{"member replacement", "arr=(oldPATH)", "${arr[0]/old/}", true},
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
