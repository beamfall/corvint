package pythongrammar

import (
	"strings"
	"testing"
	"time"
)

type chainFacts struct{ values []string }

func (recorded *chainFacts) Add(kind, _, _, value string, _, _ int) Failure {
	recorded.values = append(recorded.values, kind+" "+value)
	return ""
}

// A dotted callee or module name is joined once. Appending each segment to a string copied the
// growing name every time, so a chain of n attributes cost O(n^2) in a source the repository controls.
func TestDottedNamesJoinInLinearTime(t *testing.T) {
	const segments = 200_000
	chain := strings.Repeat("a.", segments) + "a"
	for _, test := range []struct{ name, source, want string }{
		{"callee", chain + "(1)\n", "python.call.static " + chain},
		{"import", "import " + chain + "\n", "python.import.static " + chain},
		{"from-import", "from " + chain + " import b\n", "python.import.static " + chain},
	} {
		recorded := &chainFacts{}
		started := time.Now()
		failure := ParsePython312Subset("a.py", []byte(test.source), recorded)
		if elapsed := time.Since(started); elapsed > 5*time.Second {
			t.Errorf("%s: a %d-segment name took %v: the join is not linear", test.name, segments, elapsed)
		}
		if failure != "" {
			t.Errorf("%s: failure %q", test.name, failure)
			continue
		}
		found := false
		for _, value := range recorded.values {
			found = found || value == test.want
		}
		if !found {
			t.Errorf("%s: the full dotted name was not reported", test.name)
		}
	}
	for _, source := range []string{"a.b.c(1)\n", "from ..a.b import c\n", "import a.b.c\n", "from . import c\n"} {
		recorded := &chainFacts{}
		if failure := ParsePython312Subset("a.py", []byte(source), recorded); failure != "" {
			t.Errorf("%q: failure %q", source, failure)
		}
	}
}
