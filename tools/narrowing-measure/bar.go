// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/Beamfall/corvint/internal/testid"
)

const (
	barProfile     = "narrowing-bar/0"
	statusProposed = "proposed"
	statusFrozen   = "frozen"
)

// blocking are the runners with a threshold (NMS-V1-001, G4); the other three
// are published only (NMS-V1-003).
var blocking = []string{testid.Go, testid.Vitest, testid.Jest, testid.Pytest}

// thresholds are the bar values. The owner sets them; the tool never supplies
// one that the file leaves out.
type thresholds struct {
	NarrowedPercent     int `json:"narrowedPercent"`
	CostRatioPercent    int `json:"costRatioPercent"`
	ExcludedPercent     int `json:"excludedPercent"`
	MinimumPullRequests int `json:"minimumPullRequests"`
}

// problem says why the values are no bar, or nothing.
func (t thresholds) problem() string {
	for _, percent := range []int{t.NarrowedPercent, t.CostRatioPercent, t.ExcludedPercent} {
		if percent < 1 || percent > 100 {
			return "a percentage is outside 1 to 100"
		}
	}
	// The spec fixes these floors; a bar may be stricter and never looser.
	if t.NarrowedPercent < 60 || t.CostRatioPercent > 50 || t.ExcludedPercent > 5 || t.MinimumPullRequests < minimumWindow {
		return "a threshold is looser than NMS-V1-001, 002, 005 or 006 allows"
	}
	return ""
}

// listPin names one frozen PR list, beside the bar file, by its SHA-256.
type listPin struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

type barRunner struct {
	Runner     string `json:"runner"`
	Repository string `json:"repository"`
	PinSHA     string `json:"pinSha"`
	// PullRequests is null in a proposed bar whose list is not built yet.
	PullRequests *listPin `json:"pullRequests"`
	// BaselineForm says where the runner's full-suite times come from
	// (NMS-V1-002). Report is set for formCommandReport only.
	BaselineForm string     `json:"baselineForm"`
	Report       *reportPin `json:"report,omitempty"`
}

// barFile is the file of NMS-V1-005, committed with its SHA-256 before the
// release candidate is measured.
type barFile struct {
	Profile    string      `json:"profile"`
	Status     string      `json:"status"`
	Thresholds thresholds  `json:"thresholds"`
	Runners    []barRunner `json:"runners"`
}

type loadedBar struct {
	barFile
	SHA256 string
	// FreezeCommit is the commit that last wrote the frozen bytes.
	FreezeCommit string
	dir          string
}

func (b loadedBar) runner(name string) (barRunner, bool) {
	for _, entry := range b.Runners {
		if entry.Runner == name {
			return entry, true
		}
	}
	return barRunner{}, false
}

// loadBar returns a bar only when it is the frozen one: its bytes match the
// hash file, its status is frozen, HEAD holds both files, and no earlier
// commit holds other frozen bytes (NMS-V1-005). Every other bar is refused
// before anything is measured.
func loadBar(ctx context.Context, name, hashName string) (loadedBar, error) {
	bar := loadedBar{dir: filepath.Dir(name)}
	data, err := readInput(name)
	if err != nil {
		return bar, refuse("bar-file-missing", "%v", err)
	}
	hash, err := readInput(hashName)
	if err != nil {
		return bar, refuse("bar-file-unhashed", "%v", err)
	}
	fields := strings.Fields(string(hash))
	if len(fields) == 0 || !hexSHA256.MatchString(fields[0]) {
		return bar, refuse("bar-file-unhashed", "%s holds no SHA-256", hashName)
	}
	bar.SHA256 = digest(data)
	if bar.SHA256 != fields[0] {
		return bar, refuse("bar-file-changed-after-freeze", "%s has SHA-256 %s, the frozen one is %s", name, bar.SHA256, fields[0])
	}
	if err := decodeStrict(data, &bar.barFile); err != nil {
		return bar, refuse("bar-file-invalid", "%v", err)
	}
	if err := bar.validate(); err != nil {
		return bar, err
	}
	if bar.Status != statusFrozen {
		return bar, refuse("bar-file-proposed", "%s has status %q; only a bar the owner froze is measured against", name, bar.Status)
	}
	if err := fullHistory(ctx, bar.dir); err != nil {
		return bar, err
	}
	for path, body := range map[string][]byte{name: data, hashName: hash} {
		if err := committed(ctx, path, body); err != nil {
			return bar, err
		}
	}
	return bar, bar.checkHistory(ctx, filepath.Base(name), data)
}

// validate checks the file's shape. A proposed bar may leave a list out; a
// frozen one may not leave out anything.
func (b barFile) validate() error {
	bad := func(format string, args ...any) error { return refuse("bar-file-invalid", format, args...) }
	if b.Profile != barProfile {
		return bad("profile is %q, want %q", b.Profile, barProfile)
	}
	if b.Status != statusProposed && b.Status != statusFrozen {
		return bad("status %q is neither %q nor %q", b.Status, statusProposed, statusFrozen)
	}
	if problem := b.Thresholds.problem(); problem != "" {
		return bad("%s", problem)
	}
	seen := []string{}
	for _, entry := range b.Runners {
		if !testid.KnownRunner(entry.Runner) || slices.Contains(seen, entry.Runner) {
			return bad("runner %q is unknown or listed twice", entry.Runner)
		}
		seen = append(seen, entry.Runner)
		if problem := entry.baselineProblem(); problem != "" {
			return bad("runner %s: %s", entry.Runner, problem)
		}
		if b.Status == statusProposed && entry.PullRequests == nil {
			continue
		}
		if entry.PullRequests == nil || entry.PullRequests.Path == "" || filepath.Base(entry.PullRequests.Path) != entry.PullRequests.Path ||
			!hexSHA256.MatchString(entry.PullRequests.SHA256) || entry.Repository == "" || !hexSHA1.MatchString(entry.PinSHA) {
			return bad("runner %s needs a repository, a pinned SHA and a hashed PR list beside the bar file", entry.Runner)
		}
	}
	if len(seen) != len(testid.Runners) {
		return bad("the bar names %d of the %d runners", len(seen), len(testid.Runners))
	}
	return nil
}

// baselineProblem says why the entry's baseline form cannot be used, or nothing.
func (e barRunner) baselineProblem() string {
	switch e.BaselineForm {
	case formTestDurations:
		if e.Report != nil {
			return "baselineForm " + formTestDurations + " takes no report"
		}
	case formCommandReport:
		format, known := reportFormats[e.Runner]
		switch {
		case !known:
			return "no report format is read for this runner, so its baselineForm cannot be " + formCommandReport
		case e.Report == nil:
			return "baselineForm " + formCommandReport + " needs a report path and format"
		case e.Report.Format != format:
			return fmt.Sprintf("report format is %q, want %q", e.Report.Format, format)
		case !testid.CleanFile(e.Report.Path) || e.Report.Path == "." || strings.ContainsFunc(e.Report.Path, unicode.IsControl):
			return fmt.Sprintf("report path %q is not a clean path inside the repository", e.Report.Path)
		}
	default:
		return fmt.Sprintf("baselineForm is %q, want %q or %q", e.BaselineForm, formTestDurations, formCommandReport)
	}
	return ""
}

// checkHistory refuses a bar that was frozen with other bytes before: editing
// a frozen bar and its hash file together is still an edit after the freeze.
// So is a new frozen bar under another name beside it: every JSON file the
// directory ever held is examined.
func (b *loadedBar) checkHistory(ctx context.Context, base string, data []byte) error {
	if err := b.checkFileHistory(ctx, base, data); err != nil {
		return err
	}
	output, err := git(ctx, b.dir, maxLogBytes, "log", "--full-history", "--format=", "--name-only", "--no-renames", "--relative", "-z", "--", ".")
	if err != nil {
		return err
	}
	names := strings.FieldsFunc(string(output), func(r rune) bool { return r == 0 || r == '\n' })
	slices.Sort(names)
	for _, name := range slices.Compact(names) {
		if name == base || strings.Contains(name, "/") || filepath.Ext(name) != ".json" {
			continue
		}
		if err := b.checkOtherFile(ctx, name, data); err != nil {
			return err
		}
	}
	return nil
}

// checkOtherFile refuses when name, another file of the bar's directory, ever
// held a frozen bar with other bytes than data.
func (b *loadedBar) checkOtherFile(ctx context.Context, name string, data []byte) error {
	output, err := git(ctx, b.dir, maxLogBytes, "log", "--full-history", "--format=%H", "--", name)
	if err != nil {
		return err
	}
	for _, commit := range strings.Fields(string(output)) {
		earlier, err := git(ctx, b.dir, maxInputBytes, "show", commit+":./"+name)
		if err != nil {
			// The commit removed the file, or it holds more than loadBar reads,
			// so no run was ever judged by it.
			continue
		}
		var bar barFile
		if decodeStrict(earlier, &bar) == nil && bar.Profile == barProfile && bar.Status == statusFrozen && string(earlier) != string(data) {
			return refuse("bar-file-changed-after-freeze", "commit %s froze other bytes as %s", commit, name)
		}
	}
	return nil
}

func (b *loadedBar) checkFileHistory(ctx context.Context, base string, data []byte) error {
	output, err := git(ctx, b.dir, maxLogBytes, "log", "--full-history", "--format=%H", "--", base)
	if err != nil {
		return err
	}
	for _, commit := range strings.Fields(string(output)) {
		earlier, err := git(ctx, b.dir, maxInputBytes, "show", commit+":./"+base)
		if errors.Is(err, errGitOutputTooLarge) {
			return refuse("bar-file-changed-after-freeze", "commit %s holds other bytes, too many to examine", commit)
		}
		if err != nil {
			continue // The commit removed the file, so it froze nothing.
		}
		if string(earlier) == string(data) {
			b.FreezeCommit = commit
			continue
		}
		var bar barFile
		if decodeStrict(earlier, &bar) == nil && bar.Status == statusProposed {
			continue
		}
		return refuse("bar-file-changed-after-freeze", "commit %s holds other bytes that are not marked %s", commit, statusProposed)
	}
	return nil
}

// list reads one runner's frozen PR list and checks it against its pin.
func (b loadedBar) list(ctx context.Context, name string) (replayList, error) {
	var list replayList
	entry, ok := b.runner(name)
	if !ok {
		return list, refuse("runner-not-in-bar", "%q", name)
	}
	path := filepath.Join(b.dir, entry.PullRequests.Path)
	data, err := readInput(path)
	if err != nil {
		return list, refuse("replay-list-missing", "%v", err)
	}
	if got := digest(data); got != entry.PullRequests.SHA256 {
		return list, refuse("bar-file-changed-after-freeze", "%s has SHA-256 %s, the bar froze %s", path, got, entry.PullRequests.SHA256)
	}
	if err := committed(ctx, path, data); err != nil {
		return list, err
	}
	if list, err = decodeList(data); err != nil {
		return list, err
	}
	if list.Mode != modeWindow || list.Repository != entry.Repository || list.PinSHA != entry.PinSHA {
		return list, refuse("replay-list-invalid", "%s is not the %s list of %s at %s", path, modeWindow, entry.Repository, entry.PinSHA)
	}
	return list, nil
}
