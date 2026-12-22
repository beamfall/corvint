// SPDX-License-Identifier: Apache-2.0
package linecov

import (
	"reflect"
	"sort"
	"strings"
	"testing"
)

// GLS-V0-012, LPCV-V0-953: old and new bodies must both be proved. Missing
// head evidence, signatures, helper declarations and boundary changes abstain.
func TestAnalyzeRequiresBothSides(t *testing.T) {
	src := []byte("package p\nvar State int\nfunc unused() {\n\n}\n")
	ix := &Index{Files: []File{{Path: "p/p.go", OID: "old"}}}
	ix.reindex()
	read := func(string) ([]byte, error) { return src, nil }
	for _, tc := range []struct {
		name   string
		head   []byte
		hunks  []Hunk
		mapped bool
	}{
		{"missing", nil, nil, false},
		{"body", []byte("package p\nvar State int\nfunc unused() {\nState = 1\n}\n"), []Hunk{{4, 4}}, true},
		{"init insertion", []byte("package p\nvar State int\nfunc unused() {\n}\nfunc init() { State=1\n}\n"), []Hunk{{4, 5}}, false},
		{"signature", []byte("package p\nvar State int\nfunc unused(x int) {\n\n}\n"), []Hunk{{3, 3}}, false},
		{"invalid head", []byte("package"), []Hunk{{4, 4}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := FileDiff{Path: "p/p.go", OldOID: "old", NewOID: "new", Hunks: []Hunk{{4, 4}}, NewHunks: tc.hunks, NewSource: tc.head}
			results, _ := ix.AnalyzePaths([]FileDiff{d}, read)
			if results[0].Mapped() != tc.mapped {
				t.Fatalf("mapped=%v want %v: %+v", results[0].Mapped(), tc.mapped, results[0])
			}
		})
	}
}

// LPCV-V0-952: new code placed outside every coverage block runs whenever its
// function does, so it selects every test that entered the function. The
// profile is what go1.27.5 records for src when TestSkip leaves the branch
// and TestTake runs it: neither the line after a closing brace nor a comment
// or blank line belongs to a block.
func TestNewCodeOutsideBlocksKeepsFunction(t *testing.T) {
	const src = `package p

func F(n int) int {
	if n < 0 {
		n = 1
	}
	// one
	// two

	n += 2
	for i := 0; i < 2; i++ {
		if n < 0 {
			n = 3
		}
	}
	return n
}
`
	profile := func(took string) []byte {
		return []byte("mode: atomic\n" +
			"example.com/m/p/p.go:4.2,4.11 1 1\n" +
			"example.com/m/p/p.go:5.3,6.1 1 " + took + "\n" +
			"example.com/m/p/p.go:10.2,11.25 2 1\n" +
			"example.com/m/p/p.go:12.3,12.12 1 1\n" +
			"example.com/m/p/p.go:13.4,14.1 1 0\n" +
			"example.com/m/p/p.go:16.2,16.10 1 1\n")
	}
	ix, err := Build("example.com/m", "c0", "go test", map[string]string{"p/p.go": "old"}, []Record{
		{Package: "p", Name: "TestSkip", Profile: profile("0")},
		{Package: "p", Name: "TestTake", Profile: profile("1")},
	})
	if err != nil {
		t.Fatal(err)
	}
	both := []string{"TestSkip", "TestTake"}
	for _, tc := range []struct {
		name         string
		start, count int // base lines replaced; count 0 inserts after start
		text         string
		want         []string
	}{
		{"after a closing brace", 6, 0, "\tn = 9\n", both},
		{"between comments", 7, 0, "\tn = 9\n", both},
		{"in place of a comment", 8, 1, "\tn = 9\n", both},
		{"at the end of a loop body", 14, 0, "\t\tn = 9\n", both},
		{"a brace and new code on its line", 6, 1, "\t}; n = 9\n", both},
		{"before the next block", 9, 0, "\tn = 9\n", both},
		// Precision: a block that holds the edit still decides alone, and
		// text that is no code selects nothing.
		{"inside a branch", 5, 1, "\t\tn = 2\n", []string{"TestTake"}},
		{"appended to a branch", 5, 0, "\t\tn = 2\n", []string{"TestTake"}},
		{"a comment for a comment", 8, 1, "\t// 2\n", nil},
		{"a comment between comments", 7, 0, "\t// 2\n", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lines := strings.SplitAfter(src, "\n")
			at := tc.start - 1
			if tc.count == 0 {
				at = tc.start
			}
			head := strings.Join(lines[:at], "") + tc.text + strings.Join(lines[at+tc.count:], "")
			old := Hunk{tc.start, tc.start + tc.count - 1}
			diff := FileDiff{Path: "p/p.go", OldOID: "old", NewOID: "new", Hunks: []Hunk{old}, NewHunks: []Hunk{{at + 1, at + 1}}, NewSource: []byte(head)}
			e := ix.Analyze([]FileDiff{diff}, func(string) ([]byte, error) { return []byte(src), nil })
			if e.Fallback != "" {
				t.Fatalf("fallback %q", e.Fallback)
			}
			var got []string
			for id := range e.Tests {
				got = append(got, ix.Tests[id].Name)
			}
			sort.Strings(got)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("selected %v, want %v", got, tc.want)
			}
		})
	}
}
