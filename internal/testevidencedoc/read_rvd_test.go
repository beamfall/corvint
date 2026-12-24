// SPDX-License-Identifier: Apache-2.0

//go:build darwin || linux

package testevidencedoc

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/runevidence"
)

// rvdReceipt is a corvint-test-run/0 receipt with one Go package outcome, in the shape
// sessiontest.Encode writes.
func rvdReceipt(commit, outcome string) []byte {
	return []byte(fmt.Sprintf(`{"base":%q,"checks":[],"graphDigest":"","incomplete":[],"invocations":[{"adapter":"go","adapterManifest":"m","argv":["go","test"],"elapsedMilliseconds":40,"env":[],"envDigest":"","exit":0,"outcomes":[{"durationGranularity":"file","durationMs":12,"durationSource":"go-test2json","outcome":%q,"slice":"whole","unit":"go:m/a"}],"runner":"/usr/bin/go","version":"go1.27.3"}],"manifestDigest":"","partitionDigest":"","placement":"universe","planDigest":"","profile":"corvint-test-run/0","reason":"","result":"PASS","revision":%q,"runnerProfile":"local","scope":"NARROWED","shardCount":1,"shardIndex":0,"source":{"head":%q,"paths":[],"tree":%q},"sourceDigest":"","summary":"","tool":"corvint test"}`+"\n",
		commit, outcome, commit, commit, strings.Repeat("1", 40)))
}

// goRepository is a repository whose one commit holds files, and that commit.
func goRepository(t *testing.T, files map[string]string) (root, commit string) {
	t.Helper()
	root = repository(t)
	for name, content := range files {
		name = filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git := func(args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("add", "-A")
	git("-c", "user.name=Fixture", "-c", "user.email=fixture@example.test", "commit", "-qm", "files")
	return root, git("rev-parse", "HEAD")
}

// rvdFiles is the root module m whose package a is the unit go:m/a of rvdReceipt.
var rvdFiles = map[string]string{"go.mod": "module m\n", "a/a.go": "package a\n"}

// RVD-V1-012: `corvint test-evidence` reads the store through storedRuns and writes nothing: the
// repository, its Git directory and every store file keep their bytes and modes, for an intact
// store and for a damaged one (a corrupt record and a torn log tail, which only a writer repairs).
func TestRVDV1012TestEvidenceReadsStoreWithoutWriting(t *testing.T) {
	root, commit := goRepository(t, rvdFiles)
	gitDir := filepath.Join(root, ".git")
	store := runevidence.Store{Dir: runevidence.Locate(gitDir)}
	if _, err := store.Append(rvdReceipt(commit, "PASS")); err != nil {
		t.Fatal(err)
	}
	broken, err := store.Append(rvdReceipt(commit, "FAIL"))
	if err != nil {
		t.Fatal(err)
	}
	query := Query{Test: "go:m/a", Revision: "HEAD"}
	for _, damaged := range []bool{false, true} {
		if damaged {
			record := filepath.Join(store.Dir, "records", broken+".json")
			if err := os.WriteFile(record, []byte("{}"), 0o600); err != nil {
				t.Fatal(err)
			}
			log := filepath.Join(store.Dir, "log.jsonl")
			raw, err := os.ReadFile(log)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(log, append(raw, `{"id":"`...), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		before := snapshot(t, root)
		d := Read(context.Background(), root, query)
		if d.Runs == nil || len(d.Runs.Results) != 1 || d.Runs.Results[0].Test != "go:m/a" {
			t.Fatalf("damaged=%v runs %+v", damaged, d.Runs)
		}
		if damaged && (d.Runs.Results[0].Outcome != "passed" || len(d.Runs.CorruptRecords) != 1 || d.Runs.CorruptRecords[0] != broken) {
			t.Fatalf("damaged store runs %+v", d.Runs)
		}
		if !damaged && d.Runs.Results[0].Outcome != "failed" {
			t.Fatalf("intact store runs %+v", d.Runs)
		}
		if runs := storedRuns(context.Background(), root, d, ""); runs == nil {
			t.Fatal("storedRuns found no runs")
		}
		if after := snapshot(t, root); after != before {
			t.Fatalf("damaged=%v: test-evidence changed the repository or the store", damaged)
		}
	}
}

// RVD-V1-007: one receipt may hold several outcomes for a test, one per runner instance or slice.
// The failing one is the record's result, and a newer record still replaces it.
func TestRVDV1007FailingRowOfOneRecordWins(t *testing.T) {
	root, commit := goRepository(t, rvdFiles)
	store := runevidence.Store{Dir: runevidence.Locate(filepath.Join(root, ".git"))}
	const outcome = `{"durationGranularity":"file","durationMs":12,"durationSource":"go-test2json","outcome":"FAIL","slice":"whole","unit":"go:m/a"}`
	both := strings.Replace(string(rvdReceipt(commit, "FAIL")), outcome,
		strings.Replace(outcome, "whole", "1/2", 1)+","+strings.NewReplacer("whole", "2/2", "FAIL", "PASS").Replace(outcome), 1)
	if !strings.Contains(both, `"2/2"`) {
		t.Fatal("the receipt holds one outcome")
	}
	for _, step := range []struct{ receipt, want string }{{both, "failed"}, {string(rvdReceipt(commit, "PASS")), "passed"}} {
		if _, err := store.Append([]byte(step.receipt)); err != nil {
			t.Fatal(err)
		}
		d := Read(context.Background(), root, Query{Test: "go:m/a", Revision: "HEAD"})
		if d.Runs == nil || len(d.Runs.Results) != 1 || d.Runs.Results[0].Outcome != step.want {
			t.Fatalf("runs %+v, want %s", d.Runs, step.want)
		}
	}
}
