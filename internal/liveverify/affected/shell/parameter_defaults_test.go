// SPDX-License-Identifier: Apache-2.0

package shell

import (
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// AFP-V0-783 (V1-5655): every default a shell may take is a path token, at
// any depth and for every parameter.
func TestEveryDefaultIsAToken_AFPV0783(t *testing.T) {
	deep := func(depth int) string {
		return strings.Repeat("${A:-", depth) + "d/x.txt" + strings.Repeat("}", depth)
	}
	for _, tc := range []struct {
		name, word string
		want       []string
	}{
		{"depth 8", deep(maxValueWordDepth), []string{"d/x.txt"}},
		{"depth 9", deep(maxValueWordDepth + 1), []string{"d/x.txt"}},
		{"depth 40", deep(40), []string{"d/x.txt"}},
		{"joined below the bound", "${A:-${A:-${A:-${A:-${A:-${A:-${A:-${A:-${A:-${R:-d}/x.txt}}}}}}}}}", []string{"d/x.txt"}},
		{"indirect", "${!X:-d/x.txt}", []string{"d/x.txt"}},
		{"indirect positional", "${!1-d/x.txt}", []string{"d/x.txt"}},
		{"subscripted", "${arr[0]:-d/x.txt}", []string{"d/x.txt"}},
		{"all elements", "${arr[@]:-d/x.txt}", []string{"d/x.txt"}},
		{"computed subscript", "${arr[$i]:=d/x.txt}", []string{"d/x.txt"}},
		{"nested subscript", "${arr[${idx[0]}]:-d/x.txt}", []string{"d/x.txt"}},
		{"subscript alternative", "${arr[0]:+d/x.txt}", []string{"d/x.txt"}},
		{"argument count", "${#:-d/x.txt}", []string{"d/x.txt"}},
		{"joined to the text around it", "${!R:-d}/x.txt", []string{"d/x.txt"}},
		{"plain inside indirect", "${!X:-${B:-d/x.txt}}", []string{"d/x.txt"}},
		{"unclosed", "${1:-d/x.txt", []string{"d/x.txt"}},
		{"unclosed before closed", "${1:- ${2:-d/x.txt}", []string{"d/x.txt"}},
		{"unclosed indirect", "${!X:-d/x.txt", []string{"d/x.txt"}},
		{"quoted brace", "${1:-\"}\"d/x.txt}", []string{"d/x.txt"}},
		{"brace in a substitution", "${1:-$(echo \"}\" d/x.txt)}", []string{"d/x.txt"}},
		{"default in a substitution", "${1:-$(echo ${2:-d/x.txt})}", []string{"d/x.txt"}},
		{"two defaults", "${!X:-d/x.txt} ${arr[0]:-e/y.txt}", []string{"d/x.txt", "e/y.txt"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tokens := map[string]bool{}
			add := func(token string) { tokens[token] = true }
			lexValueWords(tc.word, maxValueWordDepth, add)
			unjoinedValueWords(tc.word, add)
			for _, want := range tc.want {
				if !tokens[want] {
					t.Errorf("%q lost %s: %v", tc.word, want, tokens)
				}
			}
		})
	}
}

// AFP-V0-783: a file whose only name of a data file is such a default is
// selected for it, and the message of a `?` form stays no token.
func TestEveryDefaultSelectsItsReader_AFPV0783(t *testing.T) {
	for name, word := range map[string]string{
		"deep":        strings.Repeat("${A:-", 11) + "data/x.txt" + strings.Repeat("}", 11),
		"indirect":    "${!X:-data/x.txt}",
		"subscripted": "${arr[0]:-data/x.txt}",
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "data/x.txt", "x\n")
			write(t, root, "ci/read_test.sh", "#!/usr/bin/env bash\ncat \""+word+"\"\n")
			write(t, root, "ci/other_test.sh", "#!/usr/bin/env bash\necho \"${1:?data/x.txt}\" \"${!X}\"\n")
			selected := affected.Select(build(t, root), []string{"data/x.txt"}).SelectedTests()
			if !slices.Contains(selected, "ci/read_test.sh") || slices.Contains(selected, "ci/other_test.sh") {
				t.Errorf("selected %v, want ci/read_test.sh alone", selected)
			}
		})
	}
}

// AFP-V0-784 (V1-5655): a run target that is the default of a parameter the
// file does not fix links the script.
func TestUnfixedParameterDefaultIsARunTarget_AFPV0784(t *testing.T) {
	for name, text := range map[string]string{
		"positional":          "bash \"${1:-script/x.sh}\"\n",
		"positional assign":   "f=${1-script/x.sh}\nbash \"$f\"\n",
		"arguments":           "bash \"${@:-script/x.sh}\"\n",
		"indirect":            "bash \"${!X:-script/x.sh}\"\n",
		"subscripted":         "bash \"${arr[0]:-script/x.sh}\"\n",
		"subscripted default": "bash \"${arr[$i]:=script/x.sh}\"\n",
		"alternative":         "bash \"${1:+script/x.sh}\"\n",
		"inside a default":    "bash \"${F:-${1:-script/x.sh}}\"\n",
		"directory":           "bash \"${1:-script}/x.sh\"\n",
		"command word":        "\"${1:-script/x.sh}\" a\n",
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "script/x.sh", "echo x\n")
			write(t, root, "ci/run_test.sh", "#!/usr/bin/env bash\n"+text)
			unit := unitOf(t, units(t, root), "ci/run_test.sh")
			if !slices.Contains(unit.Imports, "shell:script/x.sh") {
				t.Errorf("imports %v, want script/x.sh", unit.Imports)
			}
		})
	}
}

// AFP-V0-784: a computed source keeps its hold, which selects the file for any
// change, so it needs no edge to the default.
func TestSourcedParameterDefaultStaysDynamic_AFPV0784(t *testing.T) {
	for _, word := range []string{"${1:-script/x.sh}", "${!X:-script/x.sh}", "${arr[0]:-script/x.sh}"} {
		root := t.TempDir()
		write(t, root, "script/x.sh", "echo x\n")
		write(t, root, "ci/run_test.sh", "#!/usr/bin/env bash\n. \""+word+"\"\n")
		if got := unitOf(t, units(t, root), "ci/run_test.sh").UnboundedReads; got != UnboundedDynamicSource {
			t.Errorf("%s: unbounded reads %q, want %q", word, got, UnboundedDynamicSource)
		}
	}
}

// AFP-V0-784: the parameter may name any other script, so linking its
// default never lets walk facts count the command as resolved.
func TestUnfixedParameterDefaultKeepsTheCommandComputed_AFPV0784(t *testing.T) {
	for name, tc := range map[string]struct {
		text   string
		opaque bool
	}{
		"subscripted":   {"\"${arr[0]:-script/x.sh}\"\n", true},
		"indirect":      {"\"${!X:-script/x.sh}\"\n", true},
		"positional":    {"\"${1:-script/x.sh}\"\n", true},
		"by a variable": {"t=${arr[0]:-script/x.sh}\nu=$t\n\"$u\"\n", true},
		"fixed value":   {"t=script/x.sh\n\"$t\"\n", false},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "script/x.sh", "echo x\n")
			write(t, root, "tools/run.sh", tc.text)
			unit := unitOf(t, units(t, root), "tools/run.sh")
			if !slices.Contains(unit.Imports, "shell:script/x.sh") {
				t.Errorf("imports %v, want script/x.sh", unit.Imports)
			}
			if got := unit.WalkOpaque != ""; got != tc.opaque {
				t.Errorf("opaque %q, want opaque %v", unit.WalkOpaque, tc.opaque)
			}
		})
	}
}
