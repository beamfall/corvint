// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Beamfall/corvint/internal/testid"
)

var fixtureDate = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

type fixtureBar struct{ root, bar, hash string }

// writeBar writes bar, its hash file and one PR list for every runner.
func writeBar(t *testing.T, root string, bar barFile, list replayList) fixtureBar {
	t.Helper()
	data, err := json.Marshal(list)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "pulls.json"), data)
	bar.Runners = nil
	for _, runner := range testid.Runners {
		entry := barRunner{Runner: runner, Repository: list.Repository, PinSHA: list.PinSHA, PullRequests: &listPin{Path: "pulls.json", SHA256: digest(data)}, BaselineForm: formTestDurations}
		if format, ok := reportFormats[runner]; ok {
			entry.BaselineForm, entry.Report = formCommandReport, &reportPin{Path: "out/report", Format: format}
		}
		bar.Runners = append(bar.Runners, entry)
	}
	if data, err = json.Marshal(bar); err != nil {
		t.Fatal(err)
	}
	return fixtureBar{root: root, bar: writeFile(t, filepath.Join(root, "bar.json"), data), hash: writeFile(t, filepath.Join(root, "bar.json.sha256"), []byte(digest(data)+"  bar.json\n"))}
}

func frozenBar() barFile {
	return barFile{Profile: barProfile, Status: statusFrozen, Thresholds: fixtureThresholds()}
}

func (b fixtureBar) check(t *testing.T, want string) {
	t.Helper()
	bar, err := loadBar(context.Background(), b.bar, b.hash)
	if err == nil {
		_, err = bar.list(context.Background(), testid.Go)
	}
	if got := refusalCode(err); got != want {
		t.Fatalf("refusal is %q (%v), want %q", got, err, want)
	}
}

func TestNMSV1005FrozenBarIsAccepted(t *testing.T) {
	b := writeBar(t, newRepository(t), frozenBar(), fixtureList(100))
	head := commitAll(t, b.root, "freeze", fixtureDate)
	b.check(t, "")
	code, stdout, stderr := tool("bar-check", "--bar", b.bar, "--hash", b.hash)
	if code != 0 || !strings.Contains(stdout, head) {
		t.Fatalf("bar-check exits %d: %s%s", code, stdout, stderr)
	}
}

func TestNMSV1005ProposedBarIsRefused(t *testing.T) {
	// The committed bar file of this repository is one.
	code, _, stderr := tool("bar-check", "--bar", "bar.json", "--hash", "bar.json.sha256")
	if code != 1 || !strings.Contains(stderr, "bar-file-proposed") {
		t.Fatalf("bar-check of the committed bar exits %d: %s", code, stderr)
	}
	proposed := frozenBar()
	proposed.Status = statusProposed
	b := writeBar(t, newRepository(t), proposed, fixtureList(100))
	commitAll(t, b.root, "propose", fixtureDate)
	b.check(t, "bar-file-proposed")
	out := filepath.Join(t.TempDir(), "report.json")
	code, _, stderr = tool("measure", "--bar", b.bar, "--hash", b.hash, "--runner", testid.Go, "--commit", measuredCommit, "--evidence", b.root, "--manifests", b.root, "--out", out)
	if code != 1 || !strings.Contains(stderr, "bar-file-proposed") {
		t.Fatalf("measure with a proposed bar exits %d: %s", code, stderr)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("a refused bar still wrote a report: %v", err)
	}
	// Freezing what was proposed is the expected next commit.
	b = writeBar(t, b.root, frozenBar(), fixtureList(100))
	commitAll(t, b.root, "freeze", fixtureDate.Add(time.Hour))
	b.check(t, "")
}

func TestNMSV1005EditedBarIsRefused(t *testing.T) {
	b := writeBar(t, newRepository(t), frozenBar(), fixtureList(100))
	commitAll(t, b.root, "freeze", fixtureDate)
	stricter := frozenBar()
	stricter.Thresholds.NarrowedPercent = 70
	hash, err := os.ReadFile(b.hash)
	if err != nil {
		t.Fatal(err)
	}
	writeBar(t, b.root, stricter, fixtureList(100))
	b.check(t, "file-not-committed")
	commitAll(t, b.root, "edit the bar and its hash", fixtureDate.Add(time.Hour))
	b.check(t, "bar-file-changed-after-freeze")
	writeFile(t, b.hash, hash)
	b.check(t, "bar-file-changed-after-freeze")
}

// NMS-V1-005: a new file name is not a new freeze; the same bytes under
// another name are not an edit.
func TestNMSV1005RenamedBarIsRefused(t *testing.T) {
	b := writeBar(t, newRepository(t), frozenBar(), fixtureList(100))
	commitAll(t, b.root, "freeze", fixtureDate)
	rename := func(name, message string, date time.Time) {
		t.Helper()
		data, err := os.ReadFile(b.bar)
		if err != nil {
			t.Fatal(err)
		}
		for _, old := range []string{b.bar, b.hash} {
			if err := os.Remove(old); err != nil {
				t.Fatal(err)
			}
		}
		b.bar = writeFile(t, filepath.Join(b.root, name), data)
		b.hash = writeFile(t, filepath.Join(b.root, name+".sha256"), []byte(digest(data)+"  "+name+"\n"))
		commitAll(t, b.root, message, date)
	}
	rename("same.json", "rename", fixtureDate.Add(time.Hour))
	b.check(t, "")
	for _, name := range []string{b.bar, b.hash} {
		if err := os.Remove(name); err != nil {
			t.Fatal(err)
		}
	}
	stricter := frozenBar()
	stricter.Thresholds.NarrowedPercent = 70
	b = writeBar(t, b.root, stricter, fixtureList(100))
	rename("later.json", "edit and rename", fixtureDate.Add(2*time.Hour))
	b.check(t, "bar-file-changed-after-freeze")
}

// NMS-V1-005: Git reads a leading ":" as pathspec magic and brackets as a
// pattern. A bar with such a name still has its own history examined.
func TestNMSV1005BarNameIsNotAPattern(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows file names cannot hold a colon")
	}
	stricter := frozenBar()
	stricter.Thresholds.NarrowedPercent = 70
	move := func(b fixtureBar, name string) fixtureBar {
		t.Helper()
		data, err := os.ReadFile(b.bar)
		if err != nil {
			t.Fatal(err)
		}
		for _, old := range []string{b.bar, b.hash} {
			if err := os.Remove(old); err != nil {
				t.Fatal(err)
			}
		}
		b.bar = writeFile(t, filepath.Join(b.root, name), data)
		b.hash = writeFile(t, filepath.Join(b.root, name+".sha256"), []byte(digest(data)+"  "+name+"\n"))
		return b
	}
	for _, name := range []string{":bar.json", ":(exclude)bar.json", "bar[1].json"} {
		root := newRepository(t)
		b := move(writeBar(t, root, frozenBar(), fixtureList(100)), name)
		commitAll(t, root, "freeze", fixtureDate)
		b.check(t, "")
		b = move(writeBar(t, root, stricter, fixtureList(100)), name)
		commitAll(t, root, "edit", fixtureDate.Add(time.Hour))
		b.check(t, "bar-file-changed-after-freeze")

		root = newRepository(t)
		b = move(writeBar(t, root, frozenBar(), fixtureList(100)), name)
		commitAll(t, root, "freeze", fixtureDate)
		for _, old := range []string{b.bar, b.hash} {
			if err := os.Remove(old); err != nil {
				t.Fatal(err)
			}
		}
		b = move(writeBar(t, root, stricter, fixtureList(100)), "later.json")
		commitAll(t, root, "edit and rename", fixtureDate.Add(time.Hour))
		b.check(t, "bar-file-changed-after-freeze")
	}
}

// NMS-V1-005: Git output is read up to a bound. An earlier version of the bar
// over the bound cannot be examined, so it counts as an edit.
func TestNMSV1005GitOutputIsBounded(t *testing.T) {
	root := newRepository(t)
	b := writeBar(t, root, frozenBar(), fixtureList(100))
	data, err := os.ReadFile(b.bar)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, b.bar, append(bytes.Repeat([]byte(" "), maxInputBytes), data...))
	commitAll(t, root, "freeze an oversized bar", fixtureDate)
	ctx := context.Background()
	if output, err := git(ctx, root, maxInputBytes, "show", "HEAD:./bar.json"); !errors.Is(err, errGitOutputTooLarge) || output != nil {
		t.Fatalf("%d bytes, %v", len(output), err)
	}
	if output, err := git(ctx, root, maxInputBytes+len(data), "show", "HEAD:./bar.json"); err != nil || len(output) != maxInputBytes+len(data) {
		t.Fatalf("at the bound: %d bytes, %v", len(output), err)
	}
	writeFile(t, b.bar, data)
	commitAll(t, root, "edit", fixtureDate.Add(time.Hour))
	b.check(t, "bar-file-changed-after-freeze")

	// Another file of that size was never read as a bar, so it froze nothing.
	root = newRepository(t)
	b = writeBar(t, root, frozenBar(), fixtureList(100))
	writeFile(t, filepath.Join(root, "samples.json"), append(bytes.Repeat([]byte(" "), maxInputBytes), data...))
	commitAll(t, root, "freeze beside a large file", fixtureDate)
	b.check(t, "")
}

func TestNMSV1005EditedListIsRefused(t *testing.T) {
	b := writeBar(t, newRepository(t), frozenBar(), fixtureList(100))
	commitAll(t, b.root, "freeze", fixtureDate)
	writeJSON(t, filepath.Join(b.root, "pulls.json"), fixtureList(101))
	b.check(t, "bar-file-changed-after-freeze")
}

func TestNMSV1005UnusableBarsAreRefused(t *testing.T) {
	for name, test := range map[string]struct {
		change func(*barFile)
		want   string
	}{
		"looser rate":     {func(b *barFile) { b.Thresholds.NarrowedPercent = 59 }, "bar-file-invalid"},
		"looser cost":     {func(b *barFile) { b.Thresholds.CostRatioPercent = 51 }, "bar-file-invalid"},
		"looser excluded": {func(b *barFile) { b.Thresholds.ExcludedPercent = 6 }, "bar-file-invalid"},
		"fewer PRs":       {func(b *barFile) { b.Thresholds.MinimumPullRequests = 99 }, "bar-file-invalid"},
		"no thresholds":   {func(b *barFile) { b.Thresholds = thresholds{} }, "bar-file-invalid"},
		"unknown status":  {func(b *barFile) { b.Status = "Frozen" }, "bar-file-invalid"},
		"no status":       {func(b *barFile) { b.Status = "" }, "bar-file-invalid"},
	} {
		t.Run(name, func(t *testing.T) {
			bar := frozenBar()
			test.change(&bar)
			b := writeBar(t, newRepository(t), bar, fixtureList(100))
			commitAll(t, b.root, "freeze", fixtureDate)
			b.check(t, test.want)
		})
	}
	b := writeBar(t, newRepository(t), frozenBar(), fixtureList(100))
	commitAll(t, b.root, "freeze", fixtureDate)
	writeFile(t, b.hash, []byte("\n"))
	b.check(t, "bar-file-unhashed")
	b.hash = filepath.Join(b.root, "absent")
	b.check(t, "bar-file-unhashed")
	b.bar = filepath.Join(b.root, "absent")
	b.check(t, "bar-file-missing")
}
