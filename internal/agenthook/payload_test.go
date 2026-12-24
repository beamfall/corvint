// SPDX-License-Identifier: Apache-2.0

package agenthook

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestAGTV1003FixtureOfEveryHostEvent reads each documented payload and checks what the hook
// takes from it.
func TestAGTV1003FixtureOfEveryHostEvent(t *testing.T) {
	patch := []string{"b/new.go", "a/a.go", "a/moved.go", "c/c.go"}
	tests := []struct {
		file, host, event string
		session           string
		source            string
		stop              bool
		edits             []string
	}{
		{"claude-code-SessionStart-startup", HostClaudeCode, "SessionStart", "abc123", "startup", false, nil},
		{"claude-code-SessionStart-resume", HostClaudeCode, "SessionStart", "abc123", "resume", false, nil},
		{"claude-code-SessionStart-compact", HostClaudeCode, "SessionStart", "abc123", "compact", false, nil},
		{"claude-code-SessionStart-fork", HostClaudeCode, "SessionStart", "def456", "fork", false, nil},
		{"claude-code-PostToolUse-Write", HostClaudeCode, "PostToolUse", "abc123", "", false, []string{"/r/a/a.go"}},
		{"claude-code-PostToolUse-Edit", HostClaudeCode, "PostToolUse", "abc123", "", false, []string{"/r/a/a.go"}},
		{"claude-code-Stop", HostClaudeCode, "Stop", "abc123", "", false, nil},
		{"claude-code-Stop-active", HostClaudeCode, "Stop", "abc123", "", true, nil},
		{"codex-SessionStart-startup", HostCodex, "SessionStart", "0199a213", "startup", false, nil},
		{"codex-SessionStart-compact", HostCodex, "SessionStart", "0199a213", "compact", false, nil},
		{"codex-PostToolUse-apply_patch", HostCodex, "PostToolUse", "0199a213", "", false, patch},
		{"codex-PostToolUse-Bash", HostCodex, "PostToolUse", "0199a213", "", false, nil},
		{"codex-Stop", HostCodex, "Stop", "0199a213", "", false, nil},
		{"codex-Stop-active", HostCodex, "Stop", "0199a213", "", true, nil},
		{"opencode-session.created", HostOpenCode, "session.created", "ses_01", "", false, nil},
		{"opencode-file.edited", HostOpenCode, "file.edited", "ses_01", "", false, nil},
		{"opencode-tool.execute.after", HostOpenCode, "tool.execute.after", "ses_01", "", false, nil},
		{"opencode-execute.after-edit", HostOpenCode, "execute.after", "ses_01", "", false, []string{"a/a.go"}},
		{"opencode-execute.after-patch", HostOpenCode, "execute.after", "ses_01", "", false, patch},
		{"opencode-execute.after-error", HostOpenCode, "execute.after", "ses_01", "", false, nil},
		{"opencode-session.idle", HostOpenCode, "session.idle", "ses_01", "", false, nil},
		{"opencode-session.compacted", HostOpenCode, "session.compacted", "ses_01", "", false, nil},
		{"opencode-session.compaction.ended", HostOpenCode, "session.compaction.ended", "ses_01", "", false, nil},
		{"pi-session_start-startup", HostPi, "session_start", "ses_01", "startup", false, nil},
		{"pi-session_start-fork", HostPi, "session_start", "ses_01", "fork", false, nil},
		{"pi-tool_result-edit", HostPi, "tool_result", "ses_01", "", false, []string{"a/a.go"}},
		{"pi-tool_result-error", HostPi, "tool_result", "ses_01", "", false, nil},
		{"pi-agent_settled", HostPi, "agent_settled", "ses_01", "", false, nil},
		{"pi-session_compact", HostPi, "session_compact", "ses_01", "", false, nil},
	}
	sources, err := os.ReadFile(filepath.Join("testdata", "SOURCES.md"))
	if err != nil {
		t.Fatal(err)
	}
	covered := map[string]bool{}
	for _, test := range tests {
		t.Run(test.file, func(t *testing.T) {
			host, _ := hostByName(test.host)
			kind, known := host.kindOf(test.event)
			if !known {
				t.Fatalf("%s has no event %s", test.host, test.event)
			}
			payload, code := parsePayload(host, test.event, kind, []byte(fixture(t, test.file, "/r")))
			if code != "" {
				t.Fatalf("code %q", code)
			}
			if payload.Session != test.session || payload.Directory != "/r" || payload.Source != test.source || payload.StopActive != test.stop || !slices.Equal(payload.Edits, test.edits) {
				t.Fatalf("payload %+v", payload)
			}
			if !strings.Contains(string(sources), "| "+test.file+".json | ") {
				t.Fatal("SOURCES.md does not name the page of this fixture")
			}
		})
		covered[test.host+" "+test.event] = true
		covered[test.file+".json"] = true
	}
	for _, host := range hosts {
		for _, event := range host.Events {
			if !covered[host.Name+" "+event.Name] {
				t.Errorf("no fixture for %s %s", host.Name, event.Name)
			}
		}
	}
	files, err := filepath.Glob(filepath.Join("testdata", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if !covered[filepath.Base(file)] {
			t.Errorf("%s has no test", file)
		}
	}
}

func TestAGTV1003PayloadRefusals(t *testing.T) {
	tests := []struct{ name, host, event, payload, want string }{
		{"empty", HostClaudeCode, "Stop", "", ReasonPayloadInvalid},
		{"not JSON", HostClaudeCode, "Stop", "{", ReasonPayloadInvalid},
		{"array", HostClaudeCode, "Stop", "[]", ReasonPayloadInvalid},
		{"two values", HostClaudeCode, "Stop", `{"session_id":"s"}{}`, ReasonPayloadInvalid},
		{"null", HostClaudeCode, "Stop", "null", ReasonPayloadInvalid},
		{"no session", HostClaudeCode, "Stop", "{}", ReasonPayloadNoSession},
		{"session of another type", HostClaudeCode, "Stop", `{"session_id":7}`, ReasonPayloadUnrecognized},
		{"another event", HostClaudeCode, "Stop", `{"session_id":"s","hook_event_name":"PreToolUse"}`, ReasonPayloadUnrecognized},
		{"huge session", HostCodex, "Stop", `{"session_id":"` + strings.Repeat("s", maxSessionBytes+1) + `"}`, ReasonPayloadUnrecognized},
		{"input of another type", HostClaudeCode, "PostToolUse", `{"session_id":"s","tool_name":"Edit","tool_input":[]}`, ReasonPayloadUnrecognized},
		{"event of another type", HostPi, "agent_settled", `{"session_id":"s","event":"x"}`, ReasonPayloadUnrecognized},
		{"oversized", HostCodex, "Stop", `{"session_id":"s","x":"` + strings.Repeat("x", MaxPayloadBytes) + `"}`, ReasonPayloadTooLarge},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			host, _ := hostByName(test.host)
			kind, _ := host.kindOf(test.event)
			if _, code := parsePayload(host, test.event, kind, []byte(test.payload)); code != test.want {
				t.Fatalf("code %q, want %q", code, test.want)
			}
		})
	}
}

// TestAGTV1015OversizedPayloadIsDrained reads past the bound, so a host that is still writing
// does not get a broken pipe.
func TestAGTV1015OversizedPayloadIsDrained(t *testing.T) {
	b := newBench(t)
	stdin := strings.NewReader(`{"session_id":"s"}` + strings.Repeat(" ", MaxPayloadBytes+1<<20))
	b.stream(HostClaudeCode, "Stop", stdin)
	if stdin.Len() != 0 {
		t.Errorf("%d bytes were left unread", stdin.Len())
	}
}
