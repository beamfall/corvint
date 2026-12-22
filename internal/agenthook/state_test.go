// SPDX-License-Identifier: Apache-2.0

package agenthook

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// stateFiles returns every file under the bench's cache directory.
func (b *bench) stateFiles() map[string]string {
	b.t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(b.cache, func(name string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := os.ReadFile(name)
		files[name] = string(data)
		return err
	})
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		b.t.Fatal(err)
	}
	return files
}

// TestAGTV1022StateHoldsNoContent plants a secret in every payload field that could carry
// one, and in an edited path.
func TestAGTV1022StateHoldsNoContent(t *testing.T) {
	const content = "PLANTED-CONTENT"
	secret := "ghp_" + strings.Repeat("a1B2", 9)
	b := newBench(t)
	b.run(HostClaudeCode, "SessionStart", claudeStart)
	edit := func(path string) string {
		return `{"session_id":"s","hook_event_name":"PostToolUse","tool_name":"Write","tool_input":{"file_path":"` + path + `","content":"` + content + secret +
			`"},"tool_response":{"stdout":"` + content + secret + `"}}`
	}
	b.run(HostClaudeCode, "PostToolUse", edit("a/a.go"))
	b.run(HostClaudeCode, "PostToolUse", edit("a/"+secret+".go"))
	b.run(HostClaudeCode, "Stop", `{"session_id":"s","hook_event_name":"Stop","last_assistant_message":"`+content+secret+`"}`)
	files := b.stateFiles()
	if len(files) != 1 {
		t.Fatalf("files %v", files)
	}
	for name, data := range files {
		if strings.Contains(data, content) || strings.Contains(data, secret) {
			t.Errorf("state holds content: %s", data)
		}
		if runtime.GOOS != "windows" {
			info, _ := os.Stat(name)
			directory, _ := os.Stat(filepath.Dir(name))
			if info.Mode().Perm() != 0o600 || directory.Mode().Perm() != 0o700 {
				t.Errorf("modes %v %v", info.Mode(), directory.Mode())
			}
		}
	}
	if state := b.state("s"); !state.Incomplete || !slices.Equal(state.Paths, []string{"a/a.go"}) {
		t.Errorf("state %+v", state)
	}
}

func TestAGTV1022ResumeAndFork(t *testing.T) {
	b := newBench(t)
	begin := func(session, source string) {
		b.run(HostClaudeCode, "SessionStart", `{"session_id":"`+session+`","hook_event_name":"SessionStart","source":"`+source+`"}`)
	}
	begin("parent", "startup")
	b.store().Record("parent", []string{"a/a.go"}, false)
	b.repository.head = nextCommit
	begin("parent", "resume")
	if state := b.state("parent"); state.Start != startCommit || len(state.Paths) != 1 {
		t.Errorf("resume lost the state: %+v", state)
	}
	parent := b.stateFiles()[b.store().file("parent")]
	begin("child", "fork")
	if state := b.state("child"); state.Start != nextCommit || len(state.Paths) != 0 {
		t.Errorf("a fork starts at the current HEAD with no paths: %+v", state)
	}
	b.store().Record("child", []string{"b/b.go"}, false)
	b.repository.head = startCommit
	begin("child", "fork")
	if state := b.state("child"); state.Start != startCommit || len(state.Paths) != 0 {
		t.Errorf("a fork took over state that was there: %+v", state)
	}
	if b.stateFiles()[b.store().file("parent")] != parent {
		t.Error("the fork changed its parent's state")
	}
}

func TestAGTV1022TwoWorktreesAreSeparate(t *testing.T) {
	first, second := newBench(t), newBench(t)
	second.cache = first.cache
	first.store().Begin("s", startCommit, false)
	first.store().Record("s", []string{"a/a.go"}, false)
	if state := second.state("s"); state.Exists {
		t.Errorf("the other worktree sees %+v", state)
	}
}

func TestAGTV1022HostileSessionID(t *testing.T) {
	b := newBench(t)
	// The IDs are data in a file: as literals here they would read as paths this package opens.
	encoded, err := os.ReadFile(filepath.Join("testdata", "sessions", "hostile-ids.json"))
	var sessions []string
	if err = errors.Join(err, json.Unmarshal(encoded, &sessions)); err != nil || len(sessions) != 7 {
		t.Fatalf("%d session IDs: %v", len(sessions), err)
	}
	for _, session := range append(sessions, strings.Repeat("x", 4000)) {
		store := b.store()
		if err := store.Begin(session, startCommit, false); err != nil {
			t.Fatalf("%q: %v", session, err)
		}
		if name := store.file(session); filepath.Dir(name) != filepath.Join(b.cache, "corvint", "agent-sessions") {
			t.Errorf("%q is stored at %s", session, name)
		}
	}
	for name := range b.stateFiles() {
		if filepath.Dir(name) != filepath.Join(b.cache, "corvint", "agent-sessions") {
			t.Errorf("state at %s", name)
		}
	}
	if entries, _ := os.ReadDir(filepath.Dir(b.cache)); len(entries) != 2 {
		t.Errorf("entries beside the cache: %v", entries)
	}
}

// TestAGTV1022SymlinksAreRefused plants a symlink as the state directory and as the state
// file. Neither target is read or written.
func TestAGTV1022SymlinksAreRefused(t *testing.T) {
	for _, link := range []string{"directory", "parent", "file"} {
		t.Run(link, func(t *testing.T) {
			b := newBench(t)
			target := filepath.Join(t.TempDir(), "target")
			directory := filepath.Join(b.cache, "corvint", "agent-sessions")
			at := map[string]string{"directory": directory, "parent": filepath.Dir(directory), "file": b.store().file("s")}[link]
			if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
				t.Fatal(err)
			}
			var err error
			if link == "file" {
				err = os.WriteFile(target, nil, 0o600)
			} else {
				err = os.Mkdir(target, 0o700)
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, at); err != nil {
				t.Skip(err)
			}
			if err := b.store().Begin("s", startCommit, false); err == nil {
				t.Error("the state was written through a symlink")
			}
			if _, err := b.store().Load("s"); err == nil {
				t.Error("the state was read through a symlink")
			}
			_, text := decision(t, b.run(HostClaudeCode, "Stop", claudeStop))
			if !strings.Contains(text, ReasonStateUnavailable) {
				t.Errorf("text %q", text)
			}
			if data, err := os.ReadFile(target); err == nil && len(data) != 0 {
				t.Error("the target was written")
			}
			if entries, err := os.ReadDir(target); err == nil && len(entries) != 0 {
				t.Error("the target was written")
			}
		})
	}
}

func TestAGTV1022SharedDirectoryIsRefused(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no permission bits")
	}
	b := newBench(t)
	directory := filepath.Join(b.cache, "corvint", "agent-sessions")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := b.store().Begin("s", startCommit, false); err == nil {
		t.Error("state was written to a directory others can read")
	}
}

func TestAGTV1022Expiry(t *testing.T) {
	b := newBench(t)
	b.store().Begin("old", startCommit, false)
	b.store().Begin("new", startCommit, false)
	past := time.Now().Add(-StateLifetime - time.Minute)
	if err := os.Chtimes(b.store().file("old"), past, past); err != nil {
		t.Fatal(err)
	}
	if b.state("old").Exists || !b.state("new").Exists {
		t.Error("state lives for 24 hours")
	}
	b.run(HostClaudeCode, "SessionStart", claudeStart)
	if _, err := os.Stat(b.store().file("old")); !errors.Is(err, os.ErrNotExist) {
		t.Error("expired state is not removed at the next session start")
	}
	if !b.state("new").Exists {
		t.Error("live state was removed")
	}
}

// TestAGTV1022ExpiryReachesEveryFile plants more expired entries than one directory read
// returns. The session's own file stays: another hook of it may be adding to it right now.
func TestAGTV1022ExpiryReachesEveryFile(t *testing.T) {
	b := newBench(t)
	b.store().Begin("own", startCommit, false)
	directory := filepath.Dir(b.store().file("own"))
	past := time.Now().Add(-StateLifetime - time.Minute)
	for index := range purgeBatch + 100 {
		name := filepath.Join(directory, fmt.Sprintf("%04d%s", index, stateSuffix))
		if err := os.WriteFile(name, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(name, past, past); err != nil {
			t.Fatal(err)
		}
	}
	own := b.store().file("own")
	if err := os.Chtimes(own, past, past); err != nil {
		t.Fatal(err)
	}
	b.store().Purge(t.Context(), "own")
	if entries, _ := os.ReadDir(directory); len(entries) != 1 || entries[0].Name() != filepath.Base(own) {
		t.Errorf("%d entries are left, want the session's own", len(entries))
	}
}

func TestAGTV1022SharedFileIsRefused(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no permission bits")
	}
	b := newBench(t)
	b.store().Begin("s", startCommit, false)
	if err := os.Chmod(b.store().file("s"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := b.store().Load("s"); err == nil {
		t.Error("state others can read was used")
	}
}

// TestAGTV1022LostEditMarksTheSession sends after-edit payloads whose paths cannot be read.
func TestAGTV1022LostEditMarksTheSession(t *testing.T) {
	large := strings.Repeat("x", MaxPayloadBytes)
	tests := []struct {
		name, payload string
		incomplete    bool
	}{
		{"unknown shape", `{"session_id":"s","hook_event_name":"PostToolUse","tool_name":"Write","tool_input":7}`, true},
		{"too large", `{"session_id":"s","hook_event_name":"PostToolUse","tool_name":"Write","tool_input":{"content":"` + large + `"}}`, true},
		{"too large, session last", `{"tool_input":{"content":"` + large + `"},"session_id":"s"}`, false},
		{"another tool", `{"session_id":"s","hook_event_name":"PostToolUse","tool_name":"Read","tool_input":{"file_path":"a/a.go"}}`, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			b := newBench(t)
			b.store().Begin("s", startCommit, false)
			if output := b.run(HostClaudeCode, "PostToolUse", test.payload); output != "" {
				t.Errorf("printed %q", output)
			}
			if state := b.state("s"); state.Incomplete != test.incomplete || len(state.Paths) != 0 {
				t.Errorf("state %+v", state)
			}
		})
	}
}

func TestAGTV1022Bounds(t *testing.T) {
	b := newBench(t)
	store := b.store()
	store.Begin("s", startCommit, false)
	paths := make([]string, maxStatePaths+10)
	for index := range paths {
		paths[index] = fmt.Sprintf("p/%05d/%s.go", index, strings.Repeat("n", 400))
	}
	if err := store.Record("s", paths, false); err != nil {
		t.Fatal(err)
	}
	if err := store.Record("s", []string{strings.Repeat("n", maxStatePathBytes+1)}, false); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(store.file("s"))
	if err != nil {
		t.Fatal(err)
	}
	state := b.state("s")
	if !state.Incomplete || len(state.Paths) > maxStatePaths || info.Size() > maxStateBytes+stateReserveBytes {
		t.Errorf("incomplete %v, %d paths, %d bytes", state.Incomplete, len(state.Paths), info.Size())
	}
	if won, err := store.Reserve("s", "d"); !won || err != nil {
		t.Errorf("a full state has no loop guard: %v %v", won, err)
	}
	if _, text := decision(t, b.run(HostClaudeCode, "Stop", claudeStop)); !strings.Contains(text, ReasonPathsIncomplete) {
		t.Errorf("text %q", text)
	}
}

func TestAGTV1022TornLineIsSkipped(t *testing.T) {
	b := newBench(t)
	b.store().Begin("s", startCommit, false)
	file, err := os.OpenFile(b.store().file("s"), os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = file.WriteString(`{"kind":"path","pa`)
	_ = file.Close()
	b.store().Record("s", []string{"a/a.go"}, false)
	if state := b.state("s"); state.Start != startCommit || !slices.Equal(state.Paths, []string{"a/a.go"}) {
		t.Errorf("state %+v", state)
	}
}

// TestAGTV1022FullExpiredStateHeals starts a session over whose expired file has no room for a
// start record. The new state is marked incomplete, as another hook may have started it first.
func TestAGTV1022FullExpiredStateHeals(t *testing.T) {
	b := newBench(t)
	store := b.store()
	store.Begin("s", startCommit, false)
	name := store.file("s")
	if err := os.Truncate(name, maxStateBytes); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-StateLifetime - time.Minute)
	if err := os.Chtimes(name, past, past); err != nil {
		t.Fatal(err)
	}
	if err := store.Begin("s", startCommit, false); err != nil {
		t.Fatal(err)
	}
	if state := b.state("s"); state.Start != startCommit || !state.Incomplete {
		t.Errorf("state %+v", state)
	}
	if won, err := store.Reserve("s", "d"); !won || err != nil {
		t.Errorf("the new state has no loop guard: %v %v", won, err)
	}
}

// TestAGTV1022EditSurvivesAReplacedFile lets a fork replace the state between the open and the
// write of an after-edit hook.
func TestAGTV1022EditSurvivesAReplacedFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("an open file cannot be replaced")
	}
	defer func() { stateOpened = nil }()
	for _, always := range []bool{false, true} {
		b := newBench(t)
		store := b.store()
		store.Begin("s", startCommit, false)
		replaced := 0
		stateOpened = func() {
			if replaced == 0 || always && replaced < stateAppendTries {
				if err := store.Begin("s", startCommit, true); err != nil {
					t.Fatal(err)
				}
				replaced++
			}
		}
		if err := store.Record("s", []string{"a/a.go"}, false); err != nil {
			t.Fatal(err)
		}
		state := b.state("s")
		if kept := slices.Equal(state.Paths, []string{"a/a.go"}); kept == always || state.Incomplete != always {
			t.Errorf("replaced %d times: state %+v", replaced, state)
		}
	}
}
