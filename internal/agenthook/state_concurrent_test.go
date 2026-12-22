// SPDX-License-Identifier: Apache-2.0

package agenthook

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// together runs count hooks of one session at the same moment, each with an open repository of
// its own as in processes of their own, and returns what they printed. The clock stands still,
// so nothing but the state file tells two hooks apart.
func (b *bench) together(count int, call func(index int) (event, payload string)) []string {
	b.t.Helper()
	outputs := make([]string, count)
	start := make(chan struct{})
	var group sync.WaitGroup
	for index := range outputs {
		event, payload := call(index)
		repository := *b.repository
		runner := b.runner()
		runner.Open = func(context.Context, string) (Repository, error) { return &repository, nil }
		group.Go(func() {
			<-start
			var output strings.Builder
			runner.Run(b.t.Context(), Request{Host: HostClaudeCode, Event: event}, strings.NewReader(payload), &output)
			outputs[index] = output.String()
		})
	}
	close(start)
	group.Wait()
	return outputs
}

// expire gives the state of session an age past its lifetime.
func (b *bench) expire(session string) {
	b.t.Helper()
	b.now = func() time.Time { return time.Now().Add(-2 * StateLifetime) }
	if err := b.store().Begin(session, nextCommit, false); err != nil {
		b.t.Fatal(err)
	}
	if err := b.store().Record(session, []string{"old.go"}, false); err != nil {
		b.t.Fatal(err)
	}
	past := b.now()
	if err := os.Chtimes(b.store().file(session), past, past); err != nil {
		b.t.Fatal(err)
	}
}

func stillClock() func() time.Time {
	now := time.Now()
	return func() time.Time { return now }
}

// TestAGTV1022ConcurrentFirstStops runs end-of-turn hooks at once in a session with no state,
// or with expired state. One of them reports.
func TestAGTV1022ConcurrentFirstStops(t *testing.T) {
	for _, before := range []string{"none", "expired"} {
		t.Run(before, func(t *testing.T) {
			b := newBench(t)
			if before == "expired" {
				b.expire("s")
			}
			b.now = stillClock()
			// Every hook has read the state before one of them writes to it.
			const count = 8
			var reading sync.WaitGroup
			reading.Add(count)
			b.repository.beforeChanges = func() { reading.Done(); reading.Wait() }
			blocks := 0
			for _, output := range b.together(count, func(int) (string, string) { return "Stop", claudeStop }) {
				if output == "" {
					continue
				}
				if block, text := decision(t, output); !block || strings.Contains(text, ReasonStateUnavailable) {
					t.Errorf("output %q", output)
				}
				blocks++
			}
			if blocks != 1 {
				t.Errorf("%d reports, want 1", blocks)
			}
		})
	}
}

// TestAGTV1022ConcurrentFirstEdits runs after-edit hooks at once, with a session start and an
// end of turn among them, before the session has state. Every path is kept.
func TestAGTV1022ConcurrentFirstEdits(t *testing.T) {
	for _, before := range []string{"none", "expired"} {
		t.Run(before, func(t *testing.T) {
			b := newBench(t)
			if before == "expired" {
				b.expire("s")
			}
			b.now = stillClock()
			const count = 12
			b.together(count, func(index int) (string, string) {
				switch index {
				case 0:
					return "SessionStart", claudeStart
				case 1:
					return "Stop", claudeStop
				}
				return "PostToolUse", fmt.Sprintf(`{"session_id":"s","hook_event_name":"PostToolUse","tool_name":"Write","tool_input":{"file_path":"a/%02d.go"}}`, index)
			})
			state := b.state("s")
			if len(state.Paths) != count-2 || state.Incomplete {
				t.Errorf("state %+v", state)
			}
			if state.Start == nextCommit {
				t.Error("the expired start commit is still in use")
			}
		})
	}
}
