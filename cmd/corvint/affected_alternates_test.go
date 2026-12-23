// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/cemcode"
	"github.com/Beamfall/corvint/internal/liveverify/affected"
	"github.com/Beamfall/corvint/internal/liveverify/affected/golang"
)

// V1-5856: in a clone with object alternates (git clone --shared), Go
// symbol-level narrowing falls back to BASE_UNREADABLE without weakening
// denyAlternates, and the plan names the reason and fix once in JSON and text
// whenever at least one Go package was a candidate, leaving selection unchanged.
func TestAffectedSharedCloneAlternatesNotice_V1_5856(t *testing.T) {
	parent := t.TempDir()
	origin := filepath.Join(parent, "origin")
	shared := filepath.Join(parent, "shared")
	ordinary := filepath.Join(parent, "ordinary")
	if err := os.MkdirAll(origin, 0o700); err != nil {
		t.Fatal(err)
	}
	shopGit(t, origin, "init", "-q")
	shopWrite(t, origin, map[string]string{
		"go.mod":          "module example.test/m\n\ngo 1.27.0\n",
		"a/a.go":          "package a\n\nfunc OldA() int { return 1 }\n",
		"a/a_test.go":     "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) { _ = OldA() }\n",
		"b/b.go":          "package b\n\nfunc OldB() int { return 1 }\n",
		"b/b_test.go":     "package b\n\nimport \"testing\"\n\nfunc TestB(t *testing.T) { _ = OldB() }\n",
		"use/use.go":      "package use\n\nimport (\n\t\"example.test/m/a\"\n\t\"example.test/m/b\"\n)\n\nfunc Use() int { return a.OldA() + b.OldB() }\n",
		"use/use_test.go": "package use\n\nimport \"testing\"\n\nfunc TestUse(t *testing.T) { _ = Use() }\n",
		"notes.txt":       "hello\n",
	})
	base := shopCommit(t, origin, "base")

	shopGit(t, parent, "clone", "--shared", "-q", origin, shared)
	shopGit(t, parent, "clone", "-q", origin, ordinary)
	if _, err := os.Stat(filepath.Join(shared, ".git", "objects", "info", "alternates")); err != nil {
		t.Fatalf("shared clone missing objects/info/alternates: %v", err)
	}
	if _, err := os.Stat(filepath.Join(ordinary, ".git", "objects", "info", "alternates")); !os.IsNotExist(err) {
		t.Fatalf("ordinary clone should not have objects/info/alternates: %v", err)
	}

	type receiptDoc struct {
		Degradations       []string            `json:"degradations"`
		DegradationDetails map[string]string   `json:"degradationDetails"`
		Plan               affectedCompactPlan `json:"plan"`
	}
	runJSON := func(root string, args ...string) receiptDoc {
		t.Helper()
		argv := append([]string{"--root", root, "affected", "--no-cache"}, args...)
		code, stdout, stderr := runCLI(t, argv...)
		if code != 0 {
			t.Fatalf("affected %v exit %d: %s", args, code, stderr)
		}
		var doc receiptDoc
		if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
			t.Fatalf("decode JSON: %v\n%s", err, stdout)
		}
		return doc
	}
	runText := func(root string, args ...string) string {
		t.Helper()
		argv := append([]string{"--root", root, "affected", "--no-cache", "--format", "text"}, args...)
		code, stdout, stderr := runCLI(t, argv...)
		if code != 0 {
			t.Fatalf("affected --format text %v exit %d: %s", args, code, stderr)
		}
		return stdout
	}
	encodeSelected := func(selected []affectedCompactSelection) []byte {
		t.Helper()
		raw, err := json.Marshal(selected)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	checkNoticeOnce := func(label string, doc receiptDoc, text string) {
		t.Helper()
		if !slices.Equal(doc.Degradations, []string{cemcode.UnsupportedObjectAlternates}) {
			t.Fatalf("%s: degradations = %v, want [%s]", label, doc.Degradations, cemcode.UnsupportedObjectAlternates)
		}
		detail := doc.DegradationDetails[cemcode.UnsupportedObjectAlternates]
		if len(doc.DegradationDetails) != 1 || !strings.Contains(detail, "objects/info/alternates") || !strings.Contains(detail, "fix: run git repack -a -d") {
			t.Fatalf("%s: degradationDetails = %v", label, doc.DegradationDetails)
		}
		if got := strings.Count(text, "\ndegraded "+cemcode.UnsupportedObjectAlternates+"\n"); got != 1 {
			t.Fatalf("%s: degraded line count = %d, want 1\n%s", label, got, text)
		}
		if got := strings.Count(text, "\ndegraded-detail "+cemcode.UnsupportedObjectAlternates+" "); got != 1 {
			t.Fatalf("%s: degraded-detail line count = %d, want 1\n%s", label, got, text)
		}
		if got := strings.Count(text, "fix: run git repack -a -d"); got != 1 {
			t.Fatalf("%s: fix text count = %d, want 1\n%s", label, got, text)
		}
	}

	// No Go package candidate: print no notice in JSON or text.
	shopWrite(t, shared, map[string]string{"notes.txt": "hello again\n"})
	noCandJSON := runJSON(shared, "--base", base)
	noCandText := runText(shared, "--base", base)
	if len(noCandJSON.Degradations) != 0 || len(noCandJSON.DegradationDetails) != 0 {
		t.Fatalf("no Go candidate should report no degradation: %v %v", noCandJSON.Degradations, noCandJSON.DegradationDetails)
	}
	if strings.Contains(noCandText, cemcode.UnsupportedObjectAlternates) || strings.Contains(noCandText, "degraded") {
		t.Fatalf("no Go candidate text should print no alternates notice:\n%s", noCandText)
	}
	shopWrite(t, shared, map[string]string{"notes.txt": "hello\n"})

	// One changed Go file with a new function.
	editA := "package a\n\nfunc OldA() int { return 1 }\n\nfunc FreshA() int { return 2 }\n"
	shopWrite(t, shared, map[string]string{"a/a.go": editA})
	shopCommit(t, shared, "add FreshA")
	oneJSON := runJSON(shared, "--base", base)
	oneText := runText(shared, "--base", base)
	checkNoticeOnce("one package", oneJSON, oneText)
	if len(oneJSON.Plan.GoAdditive) != 1 || oneJSON.Plan.GoAdditive[0].State != affected.GoAdditiveFallback || oneJSON.Plan.GoAdditive[0].Reason != golang.AdditiveBaseUnreadable {
		t.Fatalf("one package goAdditive = %+v, want one FALLBACK %s", oneJSON.Plan.GoAdditive, golang.AdditiveBaseUnreadable)
	}
	onePath := runJSON(shared, "--path", "a/a.go")
	if !bytes.Equal(encodeSelected(oneJSON.Plan.Selected), encodeSelected(onePath.Plan.Selected)) {
		t.Fatalf("one package selection changed:\nbase=%s\npath=%s", encodeSelected(oneJSON.Plan.Selected), encodeSelected(onePath.Plan.Selected))
	}

	// Two changed Go packages: notice still appears exactly once and selection is unchanged.
	editB := "package b\n\nfunc OldB() int { return 1 }\n\nfunc FreshB() int { return 2 }\n"
	shopWrite(t, shared, map[string]string{"b/b.go": editB})
	shopCommit(t, shared, "add FreshB")
	twoJSON := runJSON(shared, "--base", base)
	twoText := runText(shared, "--base", base)
	checkNoticeOnce("two packages", twoJSON, twoText)
	if len(twoJSON.Plan.GoAdditive) != 2 {
		t.Fatalf("two packages goAdditive = %+v, want 2 records", twoJSON.Plan.GoAdditive)
	}
	for _, record := range twoJSON.Plan.GoAdditive {
		if record.State != affected.GoAdditiveFallback || record.Reason != golang.AdditiveBaseUnreadable {
			t.Fatalf("two packages record = %+v, want FALLBACK %s", record, golang.AdditiveBaseUnreadable)
		}
	}
	twoPath := runJSON(shared, "--path", "a/a.go", "--path", "b/b.go")
	if !bytes.Equal(encodeSelected(twoJSON.Plan.Selected), encodeSelected(twoPath.Plan.Selected)) {
		t.Fatalf("two packages selection changed:\nbase=%s\npath=%s", encodeSelected(twoJSON.Plan.Selected), encodeSelected(twoPath.Plan.Selected))
	}

	// Ordinary clone with the same two changes: no notice and narrowing works.
	shopWrite(t, ordinary, map[string]string{"a/a.go": editA, "b/b.go": editB})
	shopCommit(t, ordinary, "add FreshA and FreshB")
	ordJSON := runJSON(ordinary, "--base", base)
	ordText := runText(ordinary, "--base", base)
	if len(ordJSON.Degradations) != 0 || len(ordJSON.DegradationDetails) != 0 {
		t.Fatalf("ordinary clone reported degradations: %v %v", ordJSON.Degradations, ordJSON.DegradationDetails)
	}
	if strings.Contains(ordText, cemcode.UnsupportedObjectAlternates) || strings.Contains(ordText, "degraded") {
		t.Fatalf("ordinary clone printed alternates notice:\n%s", ordText)
	}
	if len(ordJSON.Plan.GoAdditive) != 2 {
		t.Fatalf("ordinary clone goAdditive = %+v, want 2 narrowed records", ordJSON.Plan.GoAdditive)
	}
	for _, record := range ordJSON.Plan.GoAdditive {
		if record.State != affected.GoAdditiveNarrowed {
			t.Fatalf("ordinary clone record = %+v, want NARROWED", record)
		}
	}
	if slices.ContainsFunc(ordJSON.Plan.Selected, func(s affectedCompactSelection) bool { return s.UnitID == "go:example.test/m/use" }) {
		t.Fatalf("ordinary clone should narrow out use: %+v", ordJSON.Plan.Selected)
	}
}
