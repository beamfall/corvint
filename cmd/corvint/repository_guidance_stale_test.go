package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
)

// RGV-V0-013 (V1-5012), AFP-V0-9730: `corvint review` recomputes the plan with this binary's
// selector, so it judges freshness as `corvint affected --base` does. A self-binary-stale binary
// refuses with exit 2 and a fix: line without the opt-in review does not accept, and prints no
// body. A self-binary-unverified binary still answers, but never CLEAN: its plan input is
// NOT_OBSERVED with that code (RVE-V1-007). A fresh binary's body names neither.
func TestReviewJudgesSelfBinaryFreshness_V15012(t *testing.T) {
	root, built := selfBinaryRepository(t)
	useAffectedUserCacheDir(t, "", errors.New("no cache in this run"))
	commitSelfBinaryFiles(t, root, map[string]string{"self.go": "package self\n\nfunc Self() int { return 2 }\n"})
	head := strings.TrimSpace(affectedGit(t, root, "rev-parse", "HEAD"))
	module := "example.test/self"
	review := func(commit string) (int, string, string) {
		stubSelfBuildInfo(t, selfBinaryInfo(module, commit))
		var stdout, stderr bytes.Buffer
		code := runContext(context.Background(), []string{"--root", root, "review", "--base", built}, strings.NewReader(""), &stdout, &stderr)
		return code, stdout.String(), stderr.String()
	}

	code, stdout, stderr := review(built)
	if code != 2 || stdout != "" {
		t.Fatalf("a stale binary's review exited %d with stdout %q, want exit 2 and no body; stderr %s", code, stdout, stderr)
	}
	for _, want := range []string{`"code": "self-binary-stale"`, "this binary was built from commit " + shortRevision(built), "1 Go source paths differ at HEAD: self.go", "fix: rebuild the binary from this checkout (go install ./cmd/corvint)", "go run ./cmd/corvint review --base"} {
		if !strings.Contains(stderr, want) {
			t.Fatalf("the stale refusal lacks %q:\n%s", want, stderr)
		}
	}
	if strings.Contains(stderr, "--accept-stale-binary") {
		t.Fatalf("the review refusal offers an opt-in review does not accept:\n%s", stderr)
	}

	code, stdout, stderr = review(strings.Repeat("ab", 20))
	if code != 3 || !strings.Contains(stdout, `{"kind":"plan","reason":"`+selfBinaryUnverifiedCode+`","state":"NOT_OBSERVED"}`) || !strings.Contains(stderr, "built from commit "+shortRevision(strings.Repeat("ab", 20))) {
		t.Fatalf("an unverified binary's review: exit %d stdout %s stderr %s", code, stdout, stderr)
	}
	if code, stdout, stderr = review(head); code == 2 || strings.Contains(stdout+stderr, "self-binary") {
		t.Fatalf("a fresh binary's review: exit %d stdout %s stderr %s", code, stdout, stderr)
	}
}
