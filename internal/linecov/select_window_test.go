package linecov

import (
	"math"
	"os"
	"slices"
	"testing"
)

// A plan lists only the tokens near its hunks. For every line range the
// tokens that touch it must be those a scan of the whole file finds,
// including one that starts above the range and a file a line directive
// renumbers (LPCV-V0-952).
func TestWindowedTokensMatchTheWholeFile(t *testing.T) {
	real, err := os.ReadFile("lookup.go")
	if err != nil {
		t.Fatal(err)
	}
	sources := map[string]string{
		"real":      string(real),
		"raw":       "package p\n\nfunc f() string {\n\treturn `a\nb\nc` + g(\n\t\t1)\n}\n",
		"comment":   "package p\n\n/* a\nb */ func f() {\n\tg() /* c\n\td */; h()\n}\n",
		"directive": "package p\n\nfunc f() {\n//line p.go:40\n\tg()\n}\n//line p.go:2\nfunc h() { g() }\n",
		"block":     "package p\n\nfunc f() {\n\tg(); /*line p.go:30:1*/ h()\n}\n",
	}
	for name, src := range sources {
		allCode, allClosing := codeTokens([]byte(src), 0, math.MaxInt)
		if len(allCode) == 0 || len(allClosing) == 0 {
			t.Fatalf("%s: no tokens", name)
		}
		for from := 1; from <= 60; from++ {
			for _, to := range []int{from, from + 1, from + 7} {
				within := func(all []span) (out []span) {
					for _, s := range all {
						if int(s.endLine) >= from && int(s.line) <= to {
							out = append(out, s)
						}
					}
					return out
				}
				code, closing := codeTokens([]byte(src), from, to)
				if got, want := within(code), within(allCode); !slices.Equal(got, want) {
					t.Errorf("%s [%d,%d]: code %v, want %v", name, from, to, got, want)
				}
				if got, want := within(closing), within(allClosing); !slices.Equal(got, want) {
					t.Errorf("%s [%d,%d]: closing %v, want %v", name, from, to, got, want)
				}
			}
		}
	}
}

func TestHunkWindowHoldsEveryLineAHunkReads(t *testing.T) {
	// Lines 5-6 replaced, then an insertion between lines 9 and 10.
	if from, to := hunkWindow([]Hunk{{Start: 5, End: 6}, {Start: 10, End: 9}}); from != 5 || to != 11 {
		t.Errorf("window [%d,%d], want [5,11]", from, to)
	}
	if from, to := hunkWindow([]Hunk{{Start: 4, End: 3}}); from != 3 || to != 5 {
		t.Errorf("window [%d,%d], want [3,5]", from, to)
	}
}

func TestHasTestsAgreesWithTestsOfFile(t *testing.T) {
	ix := &Index{Tests: []Test{{Package: "p", Name: "TestA"}}, Files: []File{
		{Path: "p/run.go", Blocks: []Block{{Start: 1, End: 2}, {Start: 3, End: 4, Tests: []int32{0}}}},
		{Path: "p/idle.go", Blocks: []Block{{Start: 1, End: 2}}},
	}}
	ix.reindex()
	for path, want := range map[string]bool{"p/run.go": true, "p/idle.go": false, "p/absent.go": false} {
		if got := ix.HasTests(path); got != want || got != (len(ix.TestsOfFile(path)) != 0) {
			t.Errorf("HasTests(%s) = %v, want %v", path, got, want)
		}
	}
}
