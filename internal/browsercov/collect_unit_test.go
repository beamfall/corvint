// SPDX-License-Identifier: Apache-2.0

package browsercov

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Beamfall/corvint/internal/execfile"
)

func TestAloneOneTest(t *testing.T) {
	for _, tc := range []struct {
		ran  []result
		want string
	}{
		{[]result{{Name: "a", State: "passed"}}, ""},
		{[]result{{Name: "a", State: "passed"}, {Name: "b", State: "skipped"}}, ""},
		{[]result{{Name: "a", State: "passed"}, {Name: "a", State: "passed"}}, "running it alone ran 2 tests of that name"},
		{[]result{{Name: "a", State: "failed"}}, "failed when run alone"},
		{[]result{{Name: "a", State: "passed"}, {Name: "b", State: "passed"}}, `running it alone also ran ["b"]`},
		{nil, "did not run when run alone"},
	} {
		if got := alone(tc.ran, "a"); got != tc.want {
			t.Errorf("alone(%v) = %q, want %q", tc.ran, got, tc.want)
		}
	}
}

func TestDuplicateNames(t *testing.T) {
	got := duplicates([]result{{Name: "a"}, {Name: "b"}, {Name: "a", State: "skipped"}})
	if len(got) != 1 || !got["a"] {
		t.Fatalf("duplicates = %v, want only a", got)
	}
}

func TestAnyFailed(t *testing.T) {
	var pass, fail browserFile
	if err := json.Unmarshal([]byte(`{"tests":[{"title":["x"],"state":"passed"},{"title":["y"],"state":"pending"}]}`), &pass); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(`{"tests":[{"title":["x"],"state":"passed"},{"title":["y"],"state":"failed"}]}`), &fail); err != nil {
		t.Fatal(err)
	}
	if anyFailed([]browserFile{pass}) || !anyFailed([]browserFile{pass, fail}) {
		t.Fatal("anyFailed must be true only when a test failed")
	}
}

// TestServerStopKillsLeftovers: a child that ignores SIGTERM outlives its
// shell, and stop still kills it after the grace period.
func TestServerStopKillsLeftovers(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("process groups are unix-only")
	}
	old := serverGrace
	serverGrace = 300 * time.Millisecond
	defer func() { serverGrace = old }()
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "child.pid")
	c := &collector{Options: Options{Root: dir, Server: `(trap '' TERM; exec sleep 60) & echo $! >` + pidFile + `; wait`}}
	stop, err := c.startServer(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	var pid int
	for i := 0; i < 100 && pid == 0; i++ {
		if b, err := os.ReadFile(pidFile); err == nil {
			pid, _ = strconv.Atoi(strings.TrimSpace(string(b)))
		}
		time.Sleep(20 * time.Millisecond)
	}
	if pid == 0 {
		t.Fatal("child never started")
	}
	stop()
	for i := 0; i < 50 && alive(pid); i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if alive(pid) {
		_ = signalPid(pid, sigKill)
		t.Fatalf("child %d survived stop", pid)
	}
}

func TestPickSuffix(t *testing.T) {
	two := []string{"a/util.js", "b/util.js"}
	for _, c := range []struct {
		ps   []string
		src  string
		want string
	}{
		{[]string{"a/util.js"}, "webpack:///virtual/x.js", "a/util.js"},
		{two, "webpack:///b/util.js", "b/util.js"},
		{two, "webpack:///util.js", ""},
		{two, "webpack:///virtual/x.js", ""},
	} {
		if got := pickSuffix(c.ps, c.src); got != c.want {
			t.Errorf("pickSuffix(%v, %q) = %q, want %q", c.ps, c.src, got, c.want)
		}
	}
}

func TestUndumped(t *testing.T) {
	roles := map[int]string{10: "runner", 20: "process", 30: "process"}
	if got := undumped(roles, map[int]bool{20: true, 30: true}); got != "" {
		t.Errorf("all dumped: %q", got)
	}
	if got := undumped(roles, map[int]bool{20: true}); !strings.Contains(got, "process 30 ") {
		t.Errorf("killed child: %q", got)
	}
}

func TestRootRel(t *testing.T) {
	root := t.TempDir()
	got, err := rootRel(root, filepath.Join(root, "cypress", "e2e", "app.cy.js"))
	if err != nil || got != "cypress/e2e/app.cy.js" {
		t.Errorf("rootRel = %q, %v", got, err)
	}
	if real, err := filepath.EvalSymlinks(root); err == nil && real != root {
		if got, err := rootRel(root, filepath.Join(real, "a.cy.js")); err != nil || got != "a.cy.js" {
			t.Errorf("rootRel(resolved) = %q, %v", got, err)
		}
	}
	if _, err := rootRel(root, filepath.Join(filepath.Dir(root), "x.cy.js")); err == nil {
		t.Error("a spec outside the root was accepted")
	}
	if _, err := rootRel(root, "cypress/e2e/app.cy.js"); err == nil {
		t.Error("a relative spec was accepted")
	}
}

func TestCheckServerURL(t *testing.T) {
	for raw, ok := range map[string]bool{
		"":                          true,
		"http://localhost:3000":     true,
		"http://LOCALHOST:3000/x":   true,
		"https://127.0.0.1:8443":    true,
		"http://127.1.2.3":          true,
		"http://[::1]:3123":         true,
		"http://example.com":        false,
		"http://169.254.169.254/":   false,
		"http://10.0.0.5:3000":      false,
		"http://localhost.evil.com": false,
		"file:///etc/passwd":        false,
		"ftp://localhost":           false,
		"localhost:3000":            false,
	} {
		if err := checkServerURL(raw); (err == nil) != ok {
			t.Errorf("checkServerURL(%q) = %v, want ok=%v", raw, err, ok)
		}
	}
}

func TestProbeClientDoesNotFollowRedirects(t *testing.T) {
	hit := false
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hit = true }))
	defer target.Close()
	redir := httptest.NewServer(http.RedirectHandler(target.URL, http.StatusFound))
	defer redir.Close()
	resp, err := probeClient().Get(redir.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusFound || hit {
		t.Fatalf("status %d, redirect followed=%v; want 302 and not followed", resp.StatusCode, hit)
	}
}

// Playwright exits non-zero with a report that names no error and no failed
// test when a policy such as a failing global teardown or a crashed reporter
// ends the run; those tests must not become passing records.
func TestPlaywrightUnexplainedExitFailsTheRun(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in runner is a shell script")
	}
	for _, tc := range []struct {
		name, status, exit string
		list               bool
		want               string // the state reported, "" for a refused run
	}{
		{"passed exit 0", "expected", "exit 0", false, "passed"},
		{"passed exit 1", "expected", "exit 1", false, ""},
		{"passed killed", "expected", "kill -9 $$", false, ""},
		{"failed exit 1", "unexpected", "exit 1", false, "failed"},
		{"list exit 0", "skipped", "exit 0", true, "listed"},
		{"list exit 1", "skipped", "exit 1", true, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			report := `{"config":{"rootDir":"` + root + `"},"errors":[],"suites":[{"title":"a.spec.ts","file":"a.spec.ts","specs":[{"title":"t","file":"a.spec.ts","line":1,"tests":[{"projectName":"p","status":"` + tc.status + `"}]}]}]}`
			script := "#!/bin/sh\ncat > \"$PLAYWRIGHT_JSON_OUTPUT_FILE\" <<'END'\n" + report + "\nEND\n" + tc.exit + "\n"
			if err := execfile.WriteFile(filepath.Join(root, "playwright"), []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			c := &collector{Options: Options{Root: root, Bin: root, Work: t.TempDir()}}
			p := &playwright{}
			got := ""
			var err error
			if tc.list {
				var specs []string
				if specs, err = p.specs(context.Background(), c); len(specs) == 1 {
					got = "listed"
				}
			} else {
				var ran []result
				if ran, err = p.run(context.Background(), c, t.TempDir(), "a.spec.ts", nil); len(ran) == 1 {
					got = ran[0].State
				}
			}
			if got != tc.want || (err == nil) != (tc.want != "") {
				t.Fatalf("got %q, error %v; want %q", got, err, tc.want)
			}
		})
	}
}
