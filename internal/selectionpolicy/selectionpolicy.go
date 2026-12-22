// SPDX-License-Identifier: Apache-2.0

// Package selectionpolicy reads the committed selection policy of a
// repository: the owner's sampling rate and the confirmed misses that turn a
// runner's narrowing off (RSP-V0-015, RSP-V0-037, RSP-V0-038).
//
// A confirmed miss is a test that a narrowed plan left out and that fails at
// the plan's head but not at its base, reproduced once. While the policy
// records one, Apply sends its runner to its full command through the
// CORVINT_SELECTION kill switch (killswitch.Switch.Force), so every surface
// that honours the switch honours the miss and no surface has a second switch.
//
// The policy is read from the compared base commit, from the head commit and
// from the working tree, and the misses are the union. A change can therefore
// add a miss and be widened by it at once, but it cannot remove a miss and
// narrow its own run: the removal takes effect for later changes, whose base
// no longer holds the record. A policy that exists and cannot be read turns
// every runner's narrowing off. A repository without the file is unaffected.
//
// The package writes nothing. It runs git only through the caller's Git.
package selectionpolicy

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/Beamfall/corvint/internal/testid"
	"github.com/Beamfall/corvint/internal/testrunner/killswitch"
)

const (
	// Path is the policy file, relative to the repository root.
	Path = ".corvint/selection-policy.json"
	// Profile is the only accepted profile of the file.
	Profile = "corvint-selection-policy/0"
	// MaxBytes and MaxMisses bound the file; a larger one is unreadable.
	MaxBytes  = 64 << 10
	MaxMisses = 64

	maxText = 512
)

// Git runs one read-only git command in the repository and returns its
// standard output.
type Git func(arguments ...string) ([]byte, error)

// Policy is one decoded policy file.
type Policy struct {
	Profile string `json:"profile"`
	// SamplingRate is the owner-set probability, a decimal from 0 to 1, that a
	// default-branch run is a sampled full run. It has no default: absent
	// means unset, and no consumer may supply a value for it.
	SamplingRate *string `json:"samplingRate,omitempty"`
	// Misses are the confirmed misses still open.
	Misses []Miss `json:"misses,omitempty"`
}

// Miss is one confirmed miss.
type Miss struct {
	// ID names the miss in every message about it.
	ID string `json:"id"`
	// Runner is the runner whose narrowing is off, one of testid.Runners.
	Runner string `json:"runner"`
	// Test is the package, file or test the plan left out.
	Test string `json:"test"`
	// Base and Head are the full commit ids of the plan that left it out.
	Base string `json:"base"`
	Head string `json:"head"`
	// Evidence says where the confirming runs are retained.
	Evidence string `json:"evidence"`
	// Reason is one line for the reader.
	Reason string `json:"reason"`
}

var (
	missID   = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
	objectID = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)
	rateText = regexp.MustCompile(`^(0(\.[0-9]{1,9})?|1(\.0{1,9})?)$`)
)

// Decode reads one policy file and refuses anything it does not fully know.
func Decode(raw []byte) (Policy, error) {
	var policy Policy
	if len(raw) > MaxBytes {
		return Policy{}, fmt.Errorf("it is larger than %d bytes", MaxBytes)
	}
	// Member names match exactly and once, and nothing may follow the object.
	if err := json.Unmarshal(raw, &policy, json.RejectUnknownMembers(true)); err != nil {
		return Policy{}, fmt.Errorf("it does not match %s: %s", Profile, printable(err.Error()))
	}
	switch {
	case policy.Profile != Profile:
		return Policy{}, fmt.Errorf("its profile is not %s", Profile)
	case policy.SamplingRate != nil && !rateText.MatchString(*policy.SamplingRate):
		return Policy{}, errors.New("samplingRate is not a decimal string from 0 to 1 with at most 9 places")
	case len(policy.Misses) > MaxMisses:
		return Policy{}, fmt.Errorf("it holds more than %d misses", MaxMisses)
	}
	seen := map[string]bool{}
	for index, miss := range policy.Misses {
		if err := miss.valid(); err != nil {
			return Policy{}, fmt.Errorf("misses[%d]: %w", index, err)
		}
		if seen[miss.ID] {
			return Policy{}, fmt.Errorf("misses[%d]: id %s is used twice", index, miss.ID)
		}
		seen[miss.ID] = true
	}
	return policy, nil
}

func (m Miss) valid() error {
	switch {
	case !missID.MatchString(m.ID):
		return errors.New("id is not 1 to 64 characters of a-z, 0-9, dot, underscore and hyphen, starting with a letter or digit")
	case !testid.KnownRunner(m.Runner):
		return errors.New("runner is not one of " + strings.Join(testid.Runners, ", "))
	case !objectID.MatchString(m.Base) || !objectID.MatchString(m.Head):
		return errors.New("base and head must be full commit ids")
	}
	for _, field := range []struct{ name, value string }{{"test", m.Test}, {"evidence", m.Evidence}, {"reason", m.Reason}} {
		if field.value == "" || len(field.value) > maxText || printable(field.value) != field.value {
			return fmt.Errorf("%s must be one line of 1 to %d printable bytes", field.name, maxText)
		}
	}
	return nil
}

func printable(text string) string {
	return strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return '?'
		}
		return r
	}, text)
}

// Rate is the sampling rate and whether the owner set one. An unset rate is
// never a number: a caller that needs one refuses.
func (p Policy) Rate() (float64, bool) {
	if p.SamplingRate == nil {
		return 0, false
	}
	rate, err := strconv.ParseFloat(*p.SamplingRate, 64)
	return rate, err == nil
}

// Blocks is what the policies of one comparison turn off.
type Blocks struct {
	// Misses are the union of the open misses, ordered by id and runner.
	Misses []Miss
	// Unreadable says why a policy that exists could not be read; empty when
	// every policy found was read.
	Unreadable string
}

// Read collects the blocks at each commit in revisions and, when worktree is
// set, in root's working tree. A revision that names no commit is skipped:
// the planner refuses it with its own message. Empty and repeated revisions
// are ignored.
func Read(git Git, root string, worktree bool, revisions ...string) Blocks {
	var blocks Blocks
	seen := map[string]bool{"": true}
	for _, revision := range revisions {
		if !seen[revision] {
			seen[revision] = true
			blocks.add(At(git, revision))
		}
	}
	if worktree {
		blocks.add(readWorktree(root))
	}
	slices.SortFunc(blocks.Misses, func(a, b Miss) int { return strings.Compare(a.ID+"\x00"+a.Runner, b.ID+"\x00"+b.Runner) })
	blocks.Misses = slices.CompactFunc(blocks.Misses, func(a, b Miss) bool { return a.ID == b.ID && a.Runner == b.Runner })
	return blocks
}

func (b *Blocks) add(policy Policy, err error) {
	if err != nil && b.Unreadable == "" {
		b.Unreadable = err.Error()
	}
	b.Misses = append(b.Misses, policy.Misses...)
}

// At is the policy a commit holds, the zero Policy when it holds none. The
// error is one line saying why a policy that exists cannot be read.
func At(git Git, revision string) (Policy, error) {
	listed, err := git("ls-tree", "-l", "-z", revision, "--", Path)
	if err != nil {
		if _, unknown := git("rev-parse", "--verify", "--quiet", "--end-of-options", revision+"^{commit}"); unknown != nil {
			return Policy{}, nil
		}
		return Policy{}, errors.New("git cannot list it in a compared commit")
	}
	if len(listed) == 0 {
		return Policy{}, nil
	}
	entry, _, _ := strings.Cut(string(listed), "\t")
	fields := strings.Fields(entry)
	if len(fields) != 4 || fields[0] != "100644" && fields[0] != "100755" {
		return Policy{}, errors.New("a compared commit does not hold it as a regular file")
	}
	if size, err := strconv.Atoi(fields[3]); err != nil || size > MaxBytes {
		return Policy{}, fmt.Errorf("it is larger than %d bytes in a compared commit or its size is unknown", MaxBytes)
	}
	raw, err := git("cat-file", "blob", fields[2])
	if err != nil {
		return Policy{}, errors.New("git cannot read it in a compared commit")
	}
	return Decode(raw)
}

func readWorktree(root string) (Policy, error) {
	name := filepath.Join(root, filepath.FromSlash(Path))
	info, err := os.Lstat(name)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return Policy{}, nil
	case err != nil:
		return Policy{}, errors.New("the working tree's file cannot be inspected")
	case !info.Mode().IsRegular():
		return Policy{}, errors.New("the working tree does not hold it as a regular file")
	}
	file, err := os.Open(name)
	if err != nil {
		return Policy{}, errors.New("the working tree's file cannot be opened")
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, MaxBytes+1))
	if err != nil {
		return Policy{}, errors.New("the working tree's file cannot be read")
	}
	return Decode(raw)
}

// Apply is selectionSwitch with each blocked runner also sent to its full
// command, every runner when a policy could not be read. The text names no
// commit, so a plan and a shard that find the same record in different
// commits describe the switch in the same words.
func (b Blocks) Apply(selectionSwitch killswitch.Switch) killswitch.Switch {
	if b.Unreadable != "" {
		selectionSwitch = selectionSwitch.Force(Path + " cannot be read (" + b.Unreadable + "), which makes every runner run its full command")
	}
	for _, miss := range b.Misses {
		selectionSwitch = selectionSwitch.Force("confirmed miss "+miss.ID+" in "+Path+" makes "+miss.Runner+" run the full command on every instance", miss.Runner)
	}
	return selectionSwitch
}
