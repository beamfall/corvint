// SPDX-License-Identifier: Apache-2.0

// Package agenthook is the logic behind `corvint agent hook`, `corvint agent
// manifest` and `corvint agent doctor` (AGT-V1): which host events map to which
// moment, what a host payload says, what a session remembers, and what a hook
// replies. It starts no process and reads no repository itself; the command
// passes those in as a Repository.
//
// The payload shapes follow the official pages listed in
// docs/build-log/2026-12-22-agent-upstream-check.md. A payload that does not have
// its documented shape is unrecognised, never guessed at.
package agenthook

import (
	"slices"
	"time"
)

// The four hosts (AGT-V1-003).
const (
	HostClaudeCode = "claude-code"
	HostCodex      = "codex"
	HostOpenCode   = "opencode"
	HostPi         = "pi"
)

// Kind is the moment a host event stands for.
type Kind string

// The four moments. A session start whose source is a compaction becomes
// KindCompaction once the payload is read (AGT-V1-018).
const (
	KindSessionStart Kind = "session-start"
	KindCompaction   Kind = "after-compaction"
	KindAfterEdit    Kind = "after-edit"
	KindEndOfTurn    Kind = "end-of-turn"
)

// kinds is the manifest order.
var kinds = []Kind{KindSessionStart, KindAfterEdit, KindEndOfTurn, KindCompaction}

// Budget is the time one event may take before the hook gives up (AGT-V1-015).
func Budget(kind Kind) time.Duration {
	if kind == KindAfterEdit {
		return time.Second
	}
	return 3 * time.Second
}

// eventSpec is one native event name of a host.
type eventSpec struct {
	Name string
	Kind Kind
	// API names the host interface that documents the event, when a host has
	// more than one.
	API string
}

// hostSpec is one host: its events, and whether its end-of-turn report is a
// block decision or printed text (AGT-V1-013).
type hostSpec struct {
	Name   string
	Events []eventSpec
	// Decision hosts take JSON on stdout at the end of a turn.
	Decision bool
	// Wrapped hosts have no process hook: the shim sends
	// {"session_id","cwd","event":{...}} with the native fields under event.
	Wrapped bool
}

var hosts = []hostSpec{
	{Name: HostClaudeCode, Decision: true, Events: []eventSpec{
		{Name: "SessionStart", Kind: KindSessionStart},
		{Name: "PostToolUse", Kind: KindAfterEdit},
		{Name: "Stop", Kind: KindEndOfTurn},
	}},
	{Name: HostCodex, Decision: true, Events: []eventSpec{
		{Name: "SessionStart", Kind: KindSessionStart},
		{Name: "PostToolUse", Kind: KindAfterEdit},
		{Name: "Stop", Kind: KindEndOfTurn},
	}},
	{Name: HostOpenCode, Wrapped: true, Events: []eventSpec{
		{Name: "session.created", Kind: KindSessionStart, API: "v1,v2"},
		{Name: "file.edited", Kind: KindAfterEdit, API: "v1"},
		{Name: "tool.execute.after", Kind: KindAfterEdit, API: "v1"},
		{Name: "execute.after", Kind: KindAfterEdit, API: "v2"},
		{Name: "session.idle", Kind: KindEndOfTurn, API: "v1,v2"},
		{Name: "session.compacted", Kind: KindCompaction, API: "v1"},
		{Name: "session.compaction.ended", Kind: KindCompaction, API: "v2"},
	}},
	{Name: HostPi, Wrapped: true, Events: []eventSpec{
		{Name: "session_start", Kind: KindSessionStart},
		{Name: "tool_result", Kind: KindAfterEdit},
		{Name: "agent_settled", Kind: KindEndOfTurn},
		{Name: "session_compact", Kind: KindCompaction},
	}},
}

// Hosts lists the host names in manifest order.
func Hosts() []string {
	names := make([]string, 0, len(hosts))
	for _, host := range hosts {
		names = append(names, host.Name)
	}
	return names
}

func hostByName(name string) (hostSpec, bool) {
	index := slices.IndexFunc(hosts, func(host hostSpec) bool { return host.Name == name })
	if index < 0 {
		return hostSpec{}, false
	}
	return hosts[index], true
}

func (h hostSpec) kindOf(event string) (Kind, bool) {
	for _, spec := range h.Events {
		if spec.Name == event {
			return spec.Kind, true
		}
	}
	return "", false
}
