// SPDX-License-Identifier: Apache-2.0

package agenthook

import (
	"bytes"
	"encoding/json"
	"strings"
)

// MaxPayloadBytes bounds what a hook reads from stdin. A host payload carries the
// edited text, so it is far larger than the few fields read from it.
const MaxPayloadBytes = 4 << 20

// maxSessionBytes bounds the host's session ID. Only its digest is used.
const maxSessionBytes = 1024

// Payload is what a hook reads from a host payload; everything else in it is
// ignored and never kept.
type Payload struct {
	Session    string
	Directory  string
	Source     string
	StopActive bool
	// Edits are the edited paths as the host wrote them, relative to Directory
	// or absolute. Empty when the event is not a completed edit.
	Edits []string
}

type nativePayload struct {
	Session   string          `json:"session_id"`
	Directory string          `json:"cwd"`
	Event     string          `json:"hook_event_name"`
	Source    string          `json:"source"`
	Stop      bool            `json:"stop_hook_active"`
	Tool      string          `json:"tool_name"`
	Input     json.RawMessage `json:"tool_input"`
}

type wrappedPayload struct {
	Session   string          `json:"session_id"`
	Directory string          `json:"cwd"`
	Event     json.RawMessage `json:"event"`
}

type toolInput struct {
	FilePath      string `json:"file_path"`
	Path          string `json:"path"`
	FilePathCamel string `json:"filePath"`
	Command       string `json:"command"`
	Patch         string `json:"patchText"`
}

// parsePayload reads raw as the payload of event on host. The returned code is
// empty on success. A code still comes with the fields that could be read, so a
// session start can print its readiness line for the right directory.
func parsePayload(host hostSpec, event string, kind Kind, raw []byte) (Payload, string) {
	if len(raw) > MaxPayloadBytes {
		return leadingFields(raw), ReasonPayloadTooLarge
	}
	if trimmed := bytes.TrimSpace(raw); len(trimmed) == 0 || trimmed[0] != '{' || !json.Valid(trimmed) {
		return Payload{}, ReasonPayloadInvalid
	}
	if host.Wrapped {
		return parseWrapped(host, kind, raw)
	}
	return parseNative(host, event, kind, raw)
}

// leadingFields reads the session and the directory from the start of a payload that was cut
// off. They are missing when the host wrote them after the part that did not fit.
func leadingFields(raw []byte) Payload {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return Payload{}
	}
	var payload Payload
	for {
		name, err := decoder.Token()
		if err != nil {
			break
		}
		var value json.RawMessage
		if decoder.Decode(&value) != nil {
			break
		}
		switch name {
		case "session_id":
			_ = json.Unmarshal(value, &payload.Session)
		case "cwd":
			_ = json.Unmarshal(value, &payload.Directory)
		}
	}
	payload, _ = checkSession(payload)
	return payload
}

func checkSession(payload Payload) (Payload, string) {
	if payload.Session == "" {
		return payload, ReasonPayloadNoSession
	}
	if len(payload.Session) > maxSessionBytes {
		payload.Session = ""
		return payload, ReasonPayloadUnrecognized
	}
	return payload, ""
}

// parseNative reads the shape Claude Code and Codex share (CC-hooks, CX-hooks).
func parseNative(host hostSpec, event string, kind Kind, raw []byte) (Payload, string) {
	var native nativePayload
	if json.Unmarshal(raw, &native) != nil {
		return Payload{}, ReasonPayloadUnrecognized
	}
	payload := Payload{Session: native.Session, Directory: native.Directory, Source: native.Source, StopActive: native.Stop}
	if native.Event != "" && native.Event != event {
		return payload, ReasonPayloadUnrecognized
	}
	if kind == KindAfterEdit {
		var input toolInput
		if len(native.Input) != 0 && json.Unmarshal(native.Input, &input) != nil {
			return payload, ReasonPayloadUnrecognized
		}
		switch {
		case host.Name == HostCodex && native.Tool == "apply_patch":
			payload.Edits = patchPaths(input.Command)
		case host.Name == HostClaudeCode && (native.Tool == "Write" || native.Tool == "Edit"):
			payload.Edits = nonEmpty(input.FilePath)
		}
	}
	return checkSession(payload)
}

// parseWrapped reads the envelope the OpenCode and Pi shims send. The fields
// under event are the host's own (OC-server, OC-tools, PI-ext).
func parseWrapped(host hostSpec, kind Kind, raw []byte) (Payload, string) {
	var wrapped wrappedPayload
	if json.Unmarshal(raw, &wrapped) != nil {
		return Payload{}, ReasonPayloadUnrecognized
	}
	payload := Payload{Session: wrapped.Session, Directory: wrapped.Directory}
	var event struct {
		Reason   string          `json:"reason"`
		Tool     string          `json:"tool"`
		ToolName string          `json:"toolName"`
		Status   string          `json:"status"`
		Failed   bool            `json:"isError"`
		Input    json.RawMessage `json:"input"`
	}
	if len(wrapped.Event) != 0 && json.Unmarshal(wrapped.Event, &event) != nil {
		return payload, ReasonPayloadUnrecognized
	}
	if kind == KindSessionStart {
		payload.Source = event.Reason
	}
	if kind == KindAfterEdit && !event.Failed && (event.Status == "" || event.Status == "completed") {
		var input toolInput
		if len(event.Input) != 0 && json.Unmarshal(event.Input, &input) != nil {
			return payload, ReasonPayloadUnrecognized
		}
		switch host.Name {
		case HostOpenCode:
			switch event.Tool {
			case "edit", "write":
				payload.Edits = nonEmpty(input.Path, input.FilePathCamel)
			case "patch", "apply_patch":
				payload.Edits = patchPaths(input.Patch)
			}
		case HostPi:
			if event.ToolName == "edit" || event.ToolName == "write" {
				payload.Edits = nonEmpty(input.Path)
			}
		}
	}
	return checkSession(payload)
}

func nonEmpty(values ...string) []string {
	for _, value := range values {
		if value != "" {
			return []string{value}
		}
	}
	return nil
}

// patchHeaders are the lines of an apply_patch text that name a file (CX-patch).
var patchHeaders = []string{"*** Add File: ", "*** Update File: ", "*** Delete File: ", "*** Move to: "}

// patchPaths returns the files an apply_patch text names, in order. Patch body
// lines start with '+', '-', ' ' or '@', so a header is only ever at column one.
func patchPaths(patch string) []string {
	var paths []string
	for line := range strings.Lines(patch) {
		for _, header := range patchHeaders {
			if name, found := strings.CutPrefix(line, header); found {
				if name = strings.TrimRight(name, " \r\n"); name != "" {
					paths = append(paths, name)
				}
			}
		}
	}
	return paths
}
