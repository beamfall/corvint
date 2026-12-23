// SPDX-License-Identifier: Apache-2.0

package agenthook

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Beamfall/corvint/internal/sessiontest"
)

const (
	startCommit = "1111111111111111111111111111111111111111"
	nextCommit  = "2222222222222222222222222222222222222222"
	// runningTool is the tool of the running binary.
	runningTool = "corvint test"
)

// fakeRepository answers a hook with fixed values. wait and explode run before a plan.
type fakeRepository struct {
	root       string
	head       string
	headErr    error
	index      string
	changes    Changes
	changesErr error
	plan       Plan
	planErr    error
	pathPlan   Plan
	pathUnits  map[string][]string
	pathErr    error
	receipts   []sessiontest.Receipt
	// records are newer than receipts.
	records    []Record
	receiptErr error
	// beforeChanges runs after the hook has read its session state.
	beforeChanges func()
	beforePlan    func(context.Context)
	beforeHead    func(context.Context)
	recorded      []string
	planned       int
}

func (f *fakeRepository) Root() string { return f.root }
func (f *fakeRepository) Head(ctx context.Context) (string, error) {
	if f.beforeHead != nil {
		f.beforeHead(ctx)
	}
	return f.head, f.headErr
}
func (f *fakeRepository) Index(context.Context) string { return f.index }
func (f *fakeRepository) Changes(_ context.Context, _ string, recorded []string) (Changes, error) {
	f.recorded = recorded
	if f.beforeChanges != nil {
		f.beforeChanges()
	}
	return f.changes, f.changesErr
}
func (f *fakeRepository) Plan(ctx context.Context, base string) (Plan, error) {
	f.planned++
	if f.beforePlan != nil {
		f.beforePlan(ctx)
	}
	plan := f.plan
	plan.Base = base
	return plan, f.planErr
}
func (f *fakeRepository) PlanPaths(context.Context, []string) (Plan, error) {
	return f.pathPlan, f.pathErr
}
func (f *fakeRepository) PathUnits(context.Context, []string) (map[string][]string, error) {
	return f.pathUnits, f.pathErr
}
func (f *fakeRepository) Receipts(context.Context) ([]Record, error) {
	return append(intact(f.receipts...), f.records...), f.receiptErr
}

// bench is one machine: a repository, a cache directory and an environment, all temporary.
type bench struct {
	t           *testing.T
	repository  *fakeRepository
	noRepo      bool
	openErr     error
	cache       string
	environment map[string]string
	version     string
	supported   *Range
	now         func() time.Time
	budget      func(Kind) time.Duration
}

func newBench(t *testing.T) *bench {
	t.Helper()
	base := t.TempDir()
	root := filepath.Join(base, "work")
	if err := os.MkdirAll(filepath.Join(root, "a"), 0o755); err != nil {
		t.Fatal(err)
	}
	return &bench{
		t: t, cache: filepath.Join(base, "cache"), environment: map[string]string{}, version: "1.0.0 (test)", now: time.Now,
		repository: &fakeRepository{
			root: root, head: startCommit, index: "fresh",
			changes: Changes{Paths: []string{"a/a.go"}, Digest: "d1", Source: &sessiontest.SourceIdentity{Tree: "t1"}},
			plan:    Plan{Tests: []Test{{Unit: "go:m/a", Name: "m/a", Path: "a/a.go"}}},
		},
	}
}

func (b *bench) runner() Runner {
	return Runner{
		Getenv: func(name string) string { return b.environment[name] }, Now: b.now, Version: b.version, Budget: b.budget,
		CacheDir: func() (string, error) { return b.cache, nil },
		Open: func(context.Context, string) (Repository, error) {
			if b.noRepo || b.openErr != nil {
				return nil, b.openErr
			}
			return b.repository, nil
		},
	}
}

func (b *bench) stream(host, event string, stdin io.Reader) string {
	b.t.Helper()
	var output bytes.Buffer
	b.runner().Run(b.t.Context(), Request{Host: host, Event: event, Supported: b.supported}, stdin, &output)
	return output.String()
}

func (b *bench) run(host, event, payload string) string {
	b.t.Helper()
	return b.stream(host, event, strings.NewReader(payload))
}

// fixture runs the named testdata file.
func (b *bench) fixture(host, event, name string) string {
	b.t.Helper()
	return b.run(host, event, fixture(b.t, name, b.repository.root))
}

func (b *bench) store() Store {
	b.t.Helper()
	store, err := OpenStore(b.cache, b.repository.root, b.now)
	if err != nil {
		b.t.Fatal(err)
	}
	return store
}

func (b *bench) state(session string) State {
	b.t.Helper()
	state, err := b.store().Load(session)
	if err != nil {
		b.t.Fatal(err)
	}
	return state
}

func fixture(t *testing.T, name, root string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(data), "@ROOT@", filepath.ToSlash(root))
}

// decision decodes an end-of-turn reply of Claude Code or Codex.
func decision(t *testing.T, output string) (block bool, text string) {
	t.Helper()
	var reply struct {
		Decision string `json:"decision"`
		Reason   string `json:"reason"`
		Message  string `json:"systemMessage"`
	}
	decoder := json.NewDecoder(strings.NewReader(output))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&reply); err != nil {
		t.Fatalf("not a reply: %v: %q", err, output)
	}
	if reply.Decision != "" && (reply.Decision != "block" || reply.Message != "") || reply.Decision == "" && reply.Reason != "" {
		t.Fatalf("mixed reply: %q", output)
	}
	return reply.Decision == "block", reply.Reason + reply.Message
}

const (
	claudeStart = `{"session_id":"s","hook_event_name":"SessionStart","source":"startup"}`
	claudeStop  = `{"session_id":"s","hook_event_name":"Stop","stop_hook_active":false}`
)

// intact is the records of receipts that can be read.
func intact(receipts ...sessiontest.Receipt) []Record {
	records := make([]Record, len(receipts))
	for index := range receipts {
		records[index] = Record{Receipt: receipts[index], SameTool: receipts[index].Tool == runningTool}
	}
	return records
}
