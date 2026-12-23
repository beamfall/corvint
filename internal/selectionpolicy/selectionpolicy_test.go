// SPDX-License-Identifier: Apache-2.0
package selectionpolicy

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/testrunner/killswitch"
)

const (
	baseID = "1111111111111111111111111111111111111111"
	headID = "2222222222222222222222222222222222222222"
)

func missJSON(id, runner string) string {
	return `{"id":"` + id + `","runner":"` + runner + `","test":"internal/a","base":"` + baseID + `","head":"` + headID + `","evidence":"run 1","reason":"left out"}`
}

func policyJSON(misses ...string) string {
	return `{"profile":"` + Profile + `","misses":[` + strings.Join(misses, ",") + `]}`
}

// repository is a fake git holding one policy text per known commit; "" is a
// commit without the file.
func repository(policies map[string]string) Git {
	return func(arguments ...string) ([]byte, error) {
		switch arguments[0] {
		case "ls-tree":
			if len(arguments) == 3 {
				text, known := policies[arguments[2]]
				entry, special := map[string]string{
					"":                     "",
					"linked directory":     "120000 blob x\t.corvint\x00",
					"submodule":            "160000 commit x\t.corvint\x00",
					"plain file":           "100644 blob x\t.corvint\x00",
					"other-case directory": "040000 tree x\t.Corvint\x00",
					"both directories":     "040000 tree x\t.CORVINT\x00040000 tree x\t.corvint\x00",
					"other-case file":      "100644 blob x\t.CORVINT\x00",
				}[text]
				switch {
				case !known:
					return nil, errors.New("unknown revision")
				case !special:
					entry = "040000 tree x\t.corvint\x00"
				}
				return []byte("100644 blob x\t.corvintrc\x00" + entry + "040000 tree x\tcmd\x00"), nil
			}
			if !slices.Equal(arguments[4:], []string{"--", ".corvint/"}) {
				return nil, errors.New("another listing")
			}
			text, known := policies[arguments[3]]
			switch {
			case !known:
				return nil, errors.New("unknown revision")
			case text == "link":
				return []byte("120000 blob x 4\t" + Path + "\x00"), nil
			case text == "other case":
				return []byte("100644 blob x 4\t.corvint/Selection-Policy.json\x00"), nil
			case text == "other-case directory", text == "both directories":
				// Git compares names with their case, so nothing is listed here.
				return nil, nil
			case text == "large":
				return []byte("100644 blob x 70000\t" + Path + "\x00"), nil
			}
			return []byte("100644 blob " + arguments[3] + "    12\t" + Path + "\x00100644 blob x 4\t.corvint/other.json\x00"), nil
		case "rev-parse":
			if _, known := policies[strings.TrimSuffix(arguments[4], "^{commit}")]; !known {
				return nil, errors.New("unknown revision")
			}
			return nil, nil
		}
		if text := policies[arguments[2]]; text != "lost" {
			return []byte(text), nil
		}
		return nil, errors.New("missing blob")
	}
}

func worktree(t *testing.T, text string) string {
	t.Helper()
	root := t.TempDir()
	if text != "" {
		if err := os.MkdirAll(filepath.Join(root, ".corvint"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(Path)), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// RSP-V0-037: the rate is the owner's. Absent stays unset, never a number.
func TestRSPV0037SamplingRateHasNoDefault(t *testing.T) {
	for text, want := range map[string]struct {
		rate float64
		set  bool
	}{
		`{"profile":"` + Profile + `"}`:                            {},
		`{"profile":"` + Profile + `","samplingRate":"0"}`:         {0, true},
		`{"profile":"` + Profile + `","samplingRate":"0.1"}`:       {0.1, true},
		`{"profile":"` + Profile + `","samplingRate":"1.0"}`:       {1, true},
		`{"profile":"` + Profile + `","samplingRate":"0.0000001"}`: {0.0000001, true},
	} {
		policy, err := Decode([]byte(text))
		if err != nil {
			t.Fatalf("%s: %v", text, err)
		}
		if rate, set := policy.Rate(); rate != want.rate || set != want.set {
			t.Errorf("%s: rate %v %v, want %v", text, rate, set, want)
		}
	}
}

// RSP-V0-015: a policy that is not fully known is refused, so it can only
// widen.
func TestRSPV0015PolicyIsDecodedStrictly(t *testing.T) {
	good := missJSON("m1", "go")
	if policy, err := Decode([]byte(policyJSON(good, missJSON("m2", "jest")))); err != nil || len(policy.Misses) != 2 {
		t.Fatalf("valid policy: %+v %v", policy, err)
	}
	many := make([]string, MaxMisses+1)
	for index := range many {
		many[index] = missJSON("m"+strings.Repeat("a", index%60)+"-"+string(rune('a'+index/60)), "go")
	}
	for name, text := range map[string]string{
		"empty":             ``,
		"not an object":     `[]`,
		"no profile":        `{"misses":[]}`,
		"other profile":     `{"profile":"corvint-selection-policy/1"}`,
		"unknown member":    `{"profile":"` + Profile + `","enabled":true}`,
		"other case":        `{"profile":"` + Profile + `","Misses":[]}`,
		"repeated member":   `{"profile":"` + Profile + `","misses":[` + good + `],"misses":[]}`,
		"trailing data":     policyJSON(good) + `{}`,
		"numeric rate":      `{"profile":"` + Profile + `","samplingRate":0.1}`,
		"rate above one":    `{"profile":"` + Profile + `","samplingRate":"1.1"}`,
		"rate exponent":     `{"profile":"` + Profile + `","samplingRate":"1e-3"}`,
		"unknown runner":    policyJSON(missJSON("m1", "cypress")),
		"bad id":            policyJSON(missJSON("M 1", "go")),
		"repeated id":       policyJSON(good, good),
		"short base":        policyJSON(strings.Replace(good, baseID, "1111111", 1)),
		"control character": policyJSON(strings.Replace(good, "left out", `left\nout`, 1)),
		"empty evidence":    policyJSON(strings.Replace(good, "run 1", "", 1)),
		"too many":          policyJSON(many...),
		"too large":         policyJSON() + strings.Repeat(" ", MaxBytes),
	} {
		if _, err := Decode([]byte(text)); err == nil || strings.ContainsAny(err.Error(), "\n\r") {
			t.Errorf("%s: error %v, want one line", name, err)
		}
	}
}

// RSP-V0-037, RSP-V0-042: a confirmed miss turns its own runner off, found at
// the compared base, at the head or in the working tree. A change that deletes
// the record is still blocked by its base.
func TestRSPV0037ConfirmedMissForcesItsRunner(t *testing.T) {
	record := policyJSON(missJSON("m1", "go"))
	for name, test := range map[string]struct {
		base, head, tree string
	}{
		"base only: the candidate deleted it": {base: record},
		"head":                                {head: record},
		"working tree":                        {tree: record},
		"everywhere":                          {record, record, record},
	} {
		git := repository(map[string]string{baseID: test.base, "HEAD": test.head})
		got := Read(git, worktree(t, test.tree), true, baseID, "HEAD").Apply(killswitch.Switch{})
		if !got.Full("go") || got.Full("jest") || got.All ||
			got.Describe() != "kill-switch: confirmed miss m1 in "+Path+" makes go run the full command on every instance" {
			t.Errorf("%s: %+v %q", name, got, got.Describe())
		}
	}
	both := Read(repository(map[string]string{baseID: policyJSON(missJSON("m2", "jest")), "HEAD": record}), worktree(t, ""), true, baseID, "HEAD")
	if got := both.Apply(killswitch.Switch{}); !slices.Equal(got.Runners, []string{"go", "jest"}) {
		t.Errorf("union: %+v", got)
	}
}

// RSP-V0-015: a policy that exists and cannot be read turns every runner off;
// one that does not exist changes nothing. A commit this repository lacks may
// hold a policy, so it counts as unreadable; a repository without any commit
// has none.
func TestRSPV0015UnreadablePolicyForcesEveryRunner(t *testing.T) {
	for name, commit := range map[string]string{"malformed": "{", "symlink": "link", "oversize": "large", "lost blob": "lost",
		"linked directory": "linked directory", "submodule": "submodule", "other case": "other case",
		"other-case directory": "other-case directory", "both directories": "both directories"} {
		got := Read(repository(map[string]string{baseID: commit, "HEAD": ""}), worktree(t, ""), true, baseID, "HEAD").Apply(killswitch.Switch{})
		if !got.All || !strings.Contains(got.Describe(), Path+" cannot be read (") || strings.Contains(got.Describe(), "\n") {
			t.Errorf("%s: %+v %q", name, got, got.Describe())
		}
	}
	root := worktree(t, "")
	if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(Path)), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := Read(repository(nil), root, true).Apply(killswitch.Switch{}); !got.All {
		t.Errorf("directory in place of the policy: %+v", got)
	}
	if got := Read(repository(map[string]string{baseID: ""}), worktree(t, "{"), false, baseID, "").Apply(killswitch.Switch{}); got.Active() {
		t.Errorf("no policy at the compared commits: %+v", got)
	}
	for _, plain := range []string{"plain file", "other-case file"} {
		if got := Read(repository(map[string]string{baseID: plain}), worktree(t, ""), true, baseID, "HEAD").Apply(killswitch.Switch{}); got.Active() {
			t.Errorf("%s in .corvint's place and no commit: %+v", plain, got)
		}
	}
	for _, absent := range []string{headID, "unknown"} {
		if got := Read(repository(map[string]string{baseID: "", "HEAD": ""}), worktree(t, ""), true, baseID, absent).Apply(killswitch.Switch{}); !got.All {
			t.Errorf("absent commit %s: %+v", absent, got)
		}
	}
	renamed := worktree(t, policyJSON(missJSON("m1", "go")))
	if err := os.Rename(filepath.Join(renamed, ".corvint"), filepath.Join(renamed, ".Corvint")); err != nil {
		t.Fatal(err)
	}
	if got := Read(repository(nil), renamed, true).Apply(killswitch.Switch{}); !got.All || !strings.Contains(got.Describe(), "spells .corvint in another case") {
		t.Errorf("a .Corvint directory: %+v", got)
	}
	linked, spelled := t.TempDir(), t.TempDir()
	if err := os.Symlink(filepath.Join(worktree(t, policyJSON()), ".corvint"), filepath.Join(linked, ".corvint")); err != nil {
		t.Skip("no symbolic links here")
	}
	if err := os.Mkdir(filepath.Join(spelled, ".corvint"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(spelled, ".corvint", "Selection-Policy.json"), []byte(policyJSON()), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, root := range []string{linked, spelled} {
		if got := Read(repository(nil), root, true).Apply(killswitch.Switch{}); !got.All {
			t.Errorf("%s: %+v", root, got)
		}
	}
}

// RSP-V0-015, RSP-V0-037: testdata/policies.tsv says what one policy text does
// to a Go selection. script/lane-scripts_test.sh runs the same rows through
// script/heavy.sh.
func TestRSPV0015SharedPolicyTable(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "policies.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	many := make([]string, MaxMisses+1)
	for index := range many {
		many[index] = missJSON("m"+strconv.Itoa(index), "jest")
	}
	expand := strings.NewReplacer("@EMPTY@", "", "@MISSES@", strings.Join(many, ","), "@SPACES@", strings.Repeat(" ", MaxBytes))
	for _, row := range strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n") {
		columns := strings.Split(row, "\t")
		if len(columns) != 3 {
			t.Fatalf("row %q", row)
		}
		policy, err := Decode([]byte(expand.Replace(columns[2])))
		got := "allows"
		if err != nil {
			got = "unreadable"
		} else if slices.ContainsFunc(policy.Misses, func(m Miss) bool { return m.Runner == "go" }) {
			got = "blocks"
		}
		if got != columns[1] {
			t.Errorf("%s: %s (%v), want %s", columns[0], got, err, columns[1])
		}
	}
}
