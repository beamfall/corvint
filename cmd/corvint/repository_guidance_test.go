package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func guidanceWrite(t *testing.T, root, name, body string) {
	t.Helper()
	p := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
}

func guidanceFixture(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"config", "user.email", "test@example.test"}, {"config", "user.name", "Test"}} {
		guidanceGit(t, root, args...)
	}
	for name, body := range map[string]string{
		"go.mod":                   "module example.test/demo\n\ngo 1.27.0\n",
		"cmd/demo/main.go":         "package main\n// Feature: greeting\nfunc main() {}\n",
		"cmd/demo/main_test.go":    "package main\nimport \"testing\"\nfunc TestGreeting(t *testing.T) {}\n",
		"web/e2e/greeting.spec.ts": "// Scenario: greeting\n",
		"package.json":             "{\"name\":\"demo\",\"bin\":{\"demo\":\"cmd/demo/main.go\"},\"scripts\":{\"test\":\"touch MUST_NOT_EXECUTE\"}}\n",
		".gitignore":               ".corvint/\n",
	} {
		guidanceWrite(t, root, name, body)
	}
	guidanceGit(t, root, "add", ".")
	guidanceGit(t, root, "commit", "-qm", "base")
	base := guidanceGit(t, root, "rev-parse", "HEAD")
	guidanceWrite(t, root, ".corvint/self-observations.jsonl", "sentinel\n")
	guidanceWrite(t, root, ".corvint/index/sentinel", "unchanged\n")
	return root, base
}

func TestRepositoryGuidanceRefusalsDoNotObserve(t *testing.T) {
	t.Parallel()
	t.Run("RGV-V0-002 clean read-only refusal", func(t *testing.T) {
		root, base := guidanceFixture(t)
		guidanceWrite(t, root, "go.mod", "module example.test/dirty\n")
		before := treeDigest(t, root)
		for _, args := range [][]string{{"features"}, {"overview", "--unexpected"}, {"review", "--base", base}, {"review", "--base", "HEAD"}, {"review", "--base", base, "--max-refs", "32"}} {
			var stdout, stderr bytes.Buffer
			code := run(append([]string{"--root", root}, args...), strings.NewReader(""), &stdout, &stderr)
			if code != 2 {
				t.Fatalf("accepted %v: %d %s", args, code, stdout.String())
			}
			if treeDigest(t, root) != before {
				t.Fatalf("refusal mutated state: %v", args)
			}
		}
	})
}

func TestRepositoryGuidanceAncestryTrustAndDeadline(t *testing.T) {
	t.Parallel()
	root, base := guidanceFixture(t)
	guidanceWrite(t, root, ".git/info/grafts", base+"\n")
	if _, _, err := checkReview(context.Background(), reviewInvocation{Root: root, Base: base}, nil); err == nil {
		t.Fatal("grafts accepted")
	}
	if err := os.Remove(filepath.Join(root, ".git/info/grafts")); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := checkReview(ctx, reviewInvocation{Root: root, Base: base}, nil); err == nil {
		t.Fatal("cancelled request accepted")
	}
}

func guidanceGit(t *testing.T, root string, args ...string) string {
	t.Helper()
	return strings.TrimSpace(affectedGit(t, root, args...))
}

// TestRepositoryGuidanceRemovedVerbsRefuse is RGV-V0-001 after decision 0597: features and
// overview get the usage refusal, and review keeps its help.
func TestRepositoryGuidanceRemovedVerbsRefuse(t *testing.T) {
	t.Parallel()
	root, _ := guidanceFixture(t)
	before := treeDigest(t, root)
	for _, args := range [][]string{{"features"}, {"overview"}} {
		var stdout, stderr bytes.Buffer
		if code := run(append([]string{"--root", root}, args...), strings.NewReader(""), &stdout, &stderr); code != 2 || stdout.Len() != 0 {
			t.Fatalf("CLI %v: exit %d stdout %q", args, code, stdout.String())
		}
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--root", root, "help", "review"}, strings.NewReader(""), &stdout, &stderr); code != 0 {
		t.Fatalf("help review: %d %s", code, stderr.String())
	}
	if treeDigest(t, root) != before {
		t.Fatal("CLI mutated state")
	}
}

// TestGuidanceReviewRefusesUntrackedDirt is RGV-V0-002: review refuses untracked and tracked
// dirt and names the path (the untracked-tolerating overview and features are cut, decision 0597).
func TestGuidanceReviewRefusesUntrackedDirt(t *testing.T) {
	t.Parallel()
	root, base := guidanceFixture(t)
	guidanceWrite(t, root, ".claude/settings.local.json", "{}\n")
	if _, _, err := checkReview(context.Background(), reviewInvocation{Root: root, Base: base}, nil); err == nil || !strings.Contains(err.Error(), ".claude/settings.local.json") {
		t.Fatalf("review accepted untracked dirt: %v", err)
	}
	if err := os.Remove(filepath.Join(root, ".claude/settings.local.json")); err != nil {
		t.Fatal(err)
	}
	guidanceWrite(t, root, "go.mod", "module example.test/dirty\n")
	if _, _, err := checkReview(context.Background(), reviewInvocation{Root: root, Base: base}, nil); err == nil || !strings.Contains(err.Error(), `M "go.mod"`) {
		t.Fatalf("tracked change accepted: %v", err)
	}
}

// guidanceOverCapFixture commits more than 4,100 tracked files, so a graph walk that ignores its
// cancelled context is told apart from one that stops.
func guidanceOverCapFixture(t *testing.T) (string, string) {
	t.Helper()
	root, _ := guidanceFixture(t)
	for i := 0; i < 4100; i++ {
		guidanceWrite(t, root, fmt.Sprintf("Filler/%04d.txt", i), "x\n")
	}
	guidanceWrite(t, root, "Makefile", "gate:\n\tgo test ./...\n")
	guidanceGit(t, root, "add", ".")
	guidanceGit(t, root, "commit", "-qm", "over-cap base")
	base := guidanceGit(t, root, "rev-parse", "HEAD")
	guidanceWrite(t, root, "cmd/demo/main.go", "package main\n// Feature: greeting\nfunc main() {println(3)}\n")
	guidanceGit(t, root, "commit", "-qam", "over-cap target")
	return root, base
}
