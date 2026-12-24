// SPDX-License-Identifier: Apache-2.0
package shell

import (
	"slices"
	"strings"
	"testing"
)

// AFP-V0-9971: a file is read at a cost its size bounds, however its brackets
// nest, and a text that is not read whole holds. The counter in script.work
// is deterministic, so no clock decides this test. Each text once cost time
// quadratic or exponential in its length.
func TestReadingCostIsBounded_AFPV09971(t *testing.T) {
	for _, tc := range []struct {
		name, open, close string
		counts            []int
		// perByte bounds the work, both readings counted. The texts with none
		// copy the text of every level, so they end at the limit of a reading.
		perByte int
		// resolves marks a text that is complete.
		resolves bool
	}{
		{"parameter", "${", "", []int{32, 2000, 4000}, 8, false},
		{"parameter default", "${a:-", "", []int{32, 2000, 4000}, 8, false},
		{"quoted parameter default", "\"${a:-", "", []int{26, 2000, 4000}, 8, false},
		{"quoted parameter default backquote", "\"${a:-`", "", []int{26, 2000}, 8, false},
		{"old arithmetic", "$[", "", []int{32, 2000}, 8, false},
		{"array", "a=(${", "", []int{32, 2000}, 8, false},
		{"here-document operand", "cat <<E\n${", "", []int{32, 2000}, 8, false},
		{"parameter default arithmetic", "${a:-$((", "", []int{16, 32, 2000, 4000}, 0, false},
		{"arithmetic", "$((", "", []int{32, 2000}, 0, false},
		{"arithmetic subshell", "$(((", "", []int{32, 2000}, 0, false},
		{"command", "$(", "", []int{32, 2000}, 0, false},
		{"quoted command", "\"$(", "", []int{32, 2000}, 0, false},
		{"process", "<(", "", []int{32, 2000}, 0, false},
		{"subscript", "a[$(", "", []int{32, 2000}, 0, false},
		{"closed parameter past the bound", "${a:-", "}", []int{800, 2000}, 0, false},
		{"continued dollar", "$\\\n", "", []int{50000, 150000}, 8, true},
		{"continued operator", "<\\\n", "", []int{50000}, 8, true},
		{"continued operand", "${a\\\n}", "", []int{50000}, 8, true},
		{"continued word", "a\\\n", "", []int{50000}, 8, true},
		{"here-documents", "\ncat <<E\na\nE", "", []int{5000}, 8, true},
		{"continued here-document", "\ncat <<E\na\\\nE\nE", "", []int{5000}, 8, true},
		{"subshells", "\n( ", " :)", []int{5000}, 8, true},
		{"functions", "\nf() { ", "\n:;}", []int{5000}, 8, true},
		{"closed parameter", "${a:-", "}", []int{32}, 0, true},
		{"closed command", "$(echo ", ")", []int{32}, 0, true},
	} {
		for _, count := range tc.counts {
			text := "echo " + strings.Repeat(tc.open, count) + strings.Repeat(tc.close, count) + "\n. \"$X\"\n"
			got := parse(text)
			limit := tc.perByte*len(text) + 256
			if tc.perByte == 0 {
				limit = 2 * ((workPerByte+2)*len(text) + workFloor)
			}
			if got.work > limit {
				t.Errorf("%s %d: work %d for %d bytes, limit %d", tc.name, count, got.work, len(text), limit)
			}
			if tc.resolves && got.incomplete {
				t.Errorf("%s %d: a complete text holds", tc.name, count)
			}
			found := slices.ContainsFunc(got.commands, func(cmd command) bool { return cmd.words[0] == "." })
			if !got.incomplete && !found {
				t.Errorf("%s %d: the source was dropped and the file does not hold", tc.name, count)
			}
		}
	}
}
