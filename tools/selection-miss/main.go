// SPDX-License-Identifier: Apache-2.0

// selection-miss is the CI side of the committed selection policy
// (.corvint/selection-policy.json, internal/selectionpolicy).
//
//	selection-miss sampled --root DIR --base SHA --head SHA
//	selection-miss record --root DIR --check FILE
//	selection-miss stated --root DIR --manifest FILE
//
// sampled decides whether one run is a sampled full run (RSP-V0-037). The rate
// is the owner's, read from the policy at --base, so a change cannot set the
// rate that judges it. There is no default: an unset rate exits 2 with the
// code sampling-rate-unset, and a policy that cannot be read exits 2 too. The
// decision is a function of the two commits and the rate alone, so a rerun
// decides the same.
//
// record turns the confirmed results of one corvint-main-miss-check/0 document
// (.github/forward-rows/mainmiss-confirm.sh) into miss records (RSP-V0-057)
// and prints the policy with them added. A flake or an unconfirmed suspicion
// never becomes a record. It writes no file: committing the printed policy is
// a reviewed change.
//
// stated is heavy.sh's reader of the policy: script/heavy.sh asks it whether a
// Go selection manifest may still be used, so the script holds no second copy
// of the rules. It reads the policy in the working tree, at HEAD and at the
// manifest's base. It prints the one line "stated" and exits 0 when every
// block of Go is stated by the manifest's killSwitch or the manifest has scope
// FULL. Otherwise it prints the first block and exits 1.
package main

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"slices"

	"github.com/Beamfall/corvint/internal/selectionpolicy"
	"github.com/Beamfall/corvint/internal/testid"
)

const (
	checkProfile = "corvint-main-miss-check/0"
	maxInput     = 4 << 20
)

const usage = `Usage:
  selection-miss sampled --root DIR --base SHA --head SHA
  selection-miss record --root DIR --check FILE
  selection-miss stated --root DIR --manifest FILE
`

var commit = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

// run exits 0 with one JSON document on stdout, or 2 with one line on stderr;
// stated prints a line instead of the document and can exit 1.
func run(arguments []string, stdout, stderr io.Writer) int {
	refuse := func(code string, err error) int {
		fmt.Fprintf(stderr, "selection-miss: %s: %v\n", code, err)
		return 2
	}
	if len(arguments) == 0 || !slices.Contains([]string{"sampled", "record", "stated"}, arguments[0]) {
		fmt.Fprint(stderr, usage)
		return 2
	}
	flags := flag.NewFlagSet(arguments[0], flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { fmt.Fprint(stderr, usage) }
	root := flags.String("root", ".", "repository root")
	var base, head, check, manifest string
	switch arguments[0] {
	case "sampled":
		flags.StringVar(&base, "base", "", "full commit id whose policy sets the rate")
		flags.StringVar(&head, "head", "", "full commit id of the run")
	case "record":
		flags.StringVar(&check, "check", "", "corvint-main-miss-check/0 document")
	case "stated":
		flags.StringVar(&manifest, "manifest", "", "corvint-test-manifest/0 document")
	}
	if err := flags.Parse(arguments[1:]); err != nil {
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	if arguments[0] == "stated" {
		block, err := unstated(*root, manifest)
		switch {
		case err != nil:
			return refuse("manifest-unreadable", err)
		case block != "":
			fmt.Fprintln(stdout, block)
			return 1
		}
		fmt.Fprintln(stdout, "stated")
		return 0
	}
	var document any
	var code string
	var err error
	if arguments[0] == "sampled" {
		document, code, err = sampled(*root, base, head)
	} else {
		document, code, err = record(*root, check)
	}
	if err != nil {
		return refuse(code, err)
	}
	encoder := json.NewEncoder(stdout)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(document); err != nil {
		return refuse("write-failed", err)
	}
	return 0
}

type decision struct {
	Sampled bool   `json:"sampled"`
	Rate    string `json:"rate"`
	Base    string `json:"base"`
	Head    string `json:"head"`
}

func sampled(root, base, head string) (any, string, error) {
	if !commit.MatchString(base) || !commit.MatchString(head) {
		return nil, "commit-invalid", errors.New("--base and --head must be full commit ids")
	}
	git := gitIn(root)
	// An unknown commit is the caller's mistake, not an unreadable policy.
	if _, err := git("rev-parse", "--verify", "--quiet", "--end-of-options", base+"^{commit}"); err != nil {
		return nil, "commit-invalid", fmt.Errorf("%s is not a commit here", base)
	}
	policy, err := selectionpolicy.At(git, base)
	if err != nil {
		return nil, "policy-unreadable", fmt.Errorf("%s: %w", selectionpolicy.Path, err)
	}
	rate, set := policy.Rate()
	if !set {
		return nil, "sampling-rate-unset", fmt.Errorf("the owner has set no samplingRate in %s at %s", selectionpolicy.Path, base)
	}
	return decision{Sampled: draw(base, head) < rate, Rate: *policy.SamplingRate, Base: base, Head: head}, "", nil
}

func gitIn(root string) selectionpolicy.Git {
	return func(arguments ...string) ([]byte, error) {
		return exec.Command("git", append([]string{"--no-optional-locks", "-C", root}, arguments...)...).Output() //nolint:gosec // G204: a fixed tool and arguments this program builds, no shell
	}
}

// unstated is the first block of Go that the manifest does not state, or
// nothing.
func unstated(root, name string) (string, error) {
	raw, err := readBounded(name)
	if err != nil {
		return "", err
	}
	// A map, so that member names match exactly, as in heavy.sh.
	var manifest map[string]any
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return "", err
	}
	text := func(member string) string { value, _ := manifest[member].(string); return value }
	if text("scope") == "FULL" {
		return "", nil
	}
	type place struct {
		where string
		read  func() (selectionpolicy.Policy, error)
	}
	git, base := gitIn(root), text("base")
	places := []place{
		{"in the working tree", func() (selectionpolicy.Policy, error) { return selectionpolicy.Worktree(root) }},
		{"at HEAD", func() (selectionpolicy.Policy, error) { return selectionpolicy.At(git, "HEAD") }},
	}
	if _, given := manifest["base"]; given {
		places = append(places, place{"at base " + base[:min(12, len(base))], func() (selectionpolicy.Policy, error) {
			if !commit.MatchString(base) {
				return selectionpolicy.Policy{}, errors.New("base is not a full commit id")
			}
			return selectionpolicy.At(git, base)
		}})
	}
	causes := text("killSwitch")
	for _, p := range places {
		policy, err := p.read()
		if err != nil && !selectionpolicy.StatesUnreadable(causes) {
			return fmt.Sprintf("%s %s cannot be read here (%v), and %s does not state it", selectionpolicy.Path, p.where, err, name), nil
		}
		for _, miss := range policy.Misses {
			if miss.Runner == testid.Go && !selectionpolicy.StatesMiss(causes, miss) {
				return fmt.Sprintf("%s %s records confirmed miss %s, which runs every Go package, and %s does not state it", selectionpolicy.Path, p.where, miss.ID, name), nil
			}
		}
	}
	return "", nil
}

// draw maps the compared commits to one number in [0, 1).
func draw(base, head string) float64 {
	sum := sha256.Sum256([]byte(base + "\x00" + head))
	return float64(binary.BigEndian.Uint64(sum[:8])>>11) / (1 << 53)
}

type checkDocument struct {
	Profile string        `json:"profile"`
	RunID   int64         `json:"runId"`
	SHA     string        `json:"sha"`
	Results []checkResult `json:"results"`
}

type checkResult struct {
	PR       int64   `json:"pr"`
	Merge    *string `json:"merge"`
	Base     *string `json:"base"`
	Verdict  string  `json:"verdict"`
	Packages []struct {
		Package string `json:"package"`
		Verdict string `json:"verdict"`
	} `json:"packages"`
}

func record(root, name string) (any, string, error) {
	raw, err := readBounded(name)
	if err != nil {
		return nil, "check-unreadable", err
	}
	var check checkDocument
	if err := json.Unmarshal(raw, &check); err != nil {
		return nil, "check-unreadable", err
	}
	if check.Profile != checkProfile || check.RunID <= 0 || !commit.MatchString(check.SHA) {
		return nil, "check-unreadable", fmt.Errorf("not a complete %s document", checkProfile)
	}
	policy, err := selectionpolicy.Worktree(root)
	if err != nil {
		return nil, "policy-unreadable", fmt.Errorf("%s: %w", selectionpolicy.Path, err)
	}
	policy.Profile = selectionpolicy.Profile
	held := map[string]bool{}
	for _, miss := range policy.Misses {
		held[miss.ID] = true
	}
	for _, result := range check.Results {
		if result.Verdict != "CONFIRMED" {
			continue
		}
		if result.Base == nil || result.Merge == nil {
			return nil, "check-unreadable", fmt.Errorf("the confirmed result of #%d names no base or merge commit", result.PR)
		}
		confirmed := 0
		for index, pkg := range result.Packages {
			if pkg.Verdict != "confirmed" {
				continue
			}
			confirmed++
			miss := selectionpolicy.Miss{
				ID:       fmt.Sprintf("run%d-pr%d-%d", check.RunID, result.PR, index),
				Runner:   testid.Go,
				Test:     pkg.Package,
				Base:     *result.Base,
				Head:     *result.Merge,
				Evidence: fmt.Sprintf("ci-control-plane check document of ci run %d at %s", check.RunID, check.SHA),
				Reason:   fmt.Sprintf("#%d skipped this package, which passes at the base and fails at the merge in both reruns", result.PR),
			}
			// Recording the same document twice adds nothing.
			if !held[miss.ID] {
				held[miss.ID] = true
				policy.Misses = append(policy.Misses, miss)
			}
		}
		if confirmed == 0 {
			return nil, "check-unreadable", fmt.Errorf("the confirmed result of #%d names no confirmed package", result.PR)
		}
	}
	// What is printed must be a policy every reader accepts.
	encoded, err := json.Marshal(policy)
	if err == nil {
		_, err = selectionpolicy.Decode(encoded)
	}
	if err != nil {
		return nil, "record-invalid", err
	}
	return policy, "", nil
}

func readBounded(name string) ([]byte, error) {
	file, err := os.Open(name) //nolint:gosec // G304: the caller's own input path, read up to a fixed bound
	if err != nil {
		return nil, err
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, maxInput+1))
	if err == nil && len(raw) > maxInput {
		err = fmt.Errorf("larger than %d bytes", maxInput)
	}
	return raw, err
}
