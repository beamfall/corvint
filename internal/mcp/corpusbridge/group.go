// SPDX-License-Identifier: Apache-2.0

package corpusbridge

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/Beamfall/corvint/internal/doccorpus"
	"github.com/Beamfall/corvint/internal/mcp/bridge"
	"github.com/Beamfall/corvint/internal/mcp/protocol"
	"github.com/Beamfall/corvint/internal/mcp/toolgroup"
	"github.com/Beamfall/corvint/internal/repoenvelope"
)

const (
	// CallDeadline bounds one corpus call so a slow request returns a typed
	// timeout while the server keeps serving others (DCP-V1-145).
	CallDeadline = 50 * time.Second
	// TimingMeta is the result _meta key carrying the call's cost (DCP-V1-145).
	TimingMeta = "corvint/timing"
	// SearchTool answers with the compact receipt by default (DCP-V1-653).
	SearchTool = "corvint.docs_search"
	// corpusRefused is the code every corpus call answers while the configured
	// artifact cannot be opened (MMR-V0-014).
	corpusRefused = "corpus-refused"
)

// Group answers the artifact-declared corvint.docs_* tools of one opened
// corpus artifact as a toolgroup.Group (MMR-V0-014). A zero Deadline means
// CallDeadline.
type Group struct {
	Registry *Registry
	Deadline time.Duration
}

func (group Group) Call(ctx context.Context, name string, arguments map[string]any) (map[string]any, *protocol.RPCError) {
	raw, err := json.Marshal(arguments)
	if err != nil {
		return nil, protocol.InvalidParams("Invalid params")
	}
	deadline := group.Deadline
	if deadline <= 0 {
		deadline = CallDeadline
	}
	callCtx, cancel := context.WithTimeout(ctx, deadline)
	defer cancel()
	structured, text, toolFailure, transportErr, timing := group.Registry.CallTimed(callCtx, name, raw)
	if transportErr != nil {
		if transportErr.Code == "invalid-arguments" || transportErr.Code == "unsupported-tool" {
			refusal := protocol.InvalidParams("Invalid params")
			if data, ok := getSelectorData[transportErr]; ok {
				refusal.Data = data
			}
			return nil, refusal
		}
		if ctx.Err() != nil {
			return Failure(name, toolgroup.CancelledCode, "the call was cancelled before it finished") // DMF-V1-010
		}
	}
	if (transportErr != nil || toolFailure != nil) && ctx.Err() == nil && callCtx.Err() != nil {
		return timedFailure(name, "deadline-exceeded", "call did not finish within "+deadline.String()+"; retry with fewer paths", timing)
	}
	if transportErr != nil {
		if transportErr.Code == toolgroup.CancelledCode {
			return Failure(name, toolgroup.CancelledCode, "the call was cancelled before it finished") // DMF-V1-010
		}
		return timedFailure(name, transportErr.Code, transportErr.Code, timing)
	}
	if toolFailure != nil {
		return timedFailure(name, toolFailure.Code, toolFailure.Message, timing)
	}
	// DCP-V1-653..655: docs_search answers with the compact receipt unless
	// the caller asks for the full one.
	if name == SearchTool && arguments["receipt"] != FullView {
		compact, err := CompactReceipt(structured, includes(arguments, "capabilities"))
		if err != nil {
			return nil, protocol.NewError(protocol.CodeInternalError, "Internal error")
		}
		encoded, err := json.Marshal(compact)
		if err != nil {
			return nil, protocol.NewError(protocol.CodeInternalError, "Internal error")
		}
		structured, text = compact, string(encoded)
	}
	// Model-facing evidence uses the shared untrusted-data envelope over the
	// same receipt as the structured content.
	framed, frameErr := repoenvelope.Frame(text)
	if frameErr != nil {
		return Failure(name, repoenvelope.CollisionCode, repoenvelope.CollisionCode)
	}
	return map[string]any{
		"content":           []any{map[string]any{"type": "text", "text": framed}},
		"isError":           false,
		"structuredContent": structured,
		"_meta":             map[string]any{TimingMeta: timing},
	}, nil
}

// getSelectorData names, in the closed MCPV0-952 data, the rule a docs_get selection broke: the
// input schema cannot state it, so the schema diagnosis would only say the arguments are invalid
// (DCP-V1-856).
var getSelectorData = map[*Error]protocol.InvalidParamsData{
	errGetBoth: {Reason: "invalid-argument", Field: "arguments", Rule: "exactly one of id or path",
		Message: "Invalid params: corvint.docs_get takes exactly one of id or path; both were given", Next: "remove arguments.id or arguments.path"},
	errGetNeither: {Reason: "missing-argument", Field: "arguments.id", Rule: "exactly one of id or path",
		Message: "Invalid params: corvint.docs_get takes exactly one of id or path; neither was given", Next: "add arguments.id or arguments.path"},
	errGetRepository: {Reason: "invalid-argument", Field: "arguments", Rule: "repository only with path",
		Message: "Invalid params: corvint.docs_get takes repository only with path; an id already names its record", Next: "remove arguments.repository or give arguments.path in place of arguments.id"},
	errGetPathBound: {Reason: "invalid-argument", Field: "arguments.path", Rule: "at most 1024 bytes",
		Message: "Invalid params: corvint.docs_get takes a path of at most 1024 bytes of UTF-8; arguments.path is longer", Next: "give a shorter arguments.path, or arguments.id in its place"},
}

// includes reports whether a validated include argument names value.
func includes(arguments map[string]any, value string) bool {
	list, _ := arguments["include"].([]any)
	for _, x := range list {
		if x == value {
			return true
		}
	}
	return false
}

// timedFailure reports the call's cost in result _meta, outside the evidence
// receipt, so receipts stay byte-identical to the CLI (DCP-V1-145).
func timedFailure(name, code, message string, timing Timing) (map[string]any, *protocol.RPCError) {
	result, rpcErr := Failure(name, code, message)
	if result != nil {
		result["_meta"] = map[string]any{TimingMeta: timing}
	}
	return result, rpcErr
}

// Failure is the corpus tool-error result: the closed error object plus
// an all-unknown trust envelope. It always sets isError: true; a business or
// transport refusal from the native docs compiler is never reported as success.
func Failure(name, code, message string) (map[string]any, *protocol.RPCError) {
	return toolgroup.FailureResult(map[string]any{
		"trust_envelope": map[string]any{"content_status": "unknown", "source_revision": "unknown", "corpus_revision": "unknown", "freshness": "unknown", "retirement": "unknown", "verified_at": nil, "citations": []any{}, "limitations": []string{"operation failed; no evidence answer", doccorpus.RefusalUnverifiedLimitation}},
		"abstention":     map[string]any{"active": true, "reason": "OPERATION_FAILED"},
		"code":           code, "error": message, "mutates": false, "profile": toolgroup.CorpusErrorProfile, "tool": name,
	})
}

// Artifact is the corpus group of the unified server (MMR-V0-014). The
// artifact opened at startup lists exactly its declared tools, as the dedicated
// server does. One that could not be opened lists every corpus tool and is
// opened again at each call: until it opens, and for a tool the opened artifact
// does not declare, the call is the corpus-refused tool error, never a startup
// failure, so the other groups keep serving. A stale artifact is refused by
// the registry itself, as corpus-refused. The root's identity is pinned at
// startup: a later open, or a call through an opened registry, under a root
// replaced since is corpus-refused, and so is a call whose artifact has been
// removed after it opened (MMR-V0-017).
type Artifact struct {
	root, path string
	rootID     os.FileInfo
	atStartup  bool
	mu         sync.Mutex
	registry   *Registry
}

// OpenArtifact binds the artifact path, already checked by
// toolgroup.RootRelativePath and the local input path rule, pins the root's identity,
// and reports the open failure code when the artifact cannot be opened now.
func OpenArtifact(root, path string) (*Artifact, string) {
	artifact := &Artifact{root: root, path: path}
	if absolute, err := filepath.Abs(root); err == nil {
		artifact.root = absolute
		if identity, err := os.Lstat(absolute); err == nil && identity.IsDir() {
			artifact.rootID = identity
		}
	}
	registry, code := artifact.open()
	if registry == nil {
		return artifact, code
	}
	artifact.atStartup = true
	return artifact, ""
}

func (artifact *Artifact) Tools() []bridge.ToolDescriptor {
	if artifact.atStartup {
		return artifact.registry.Tools()
	}
	return AllTools()
}

func (artifact *Artifact) Call(ctx context.Context, name string, arguments map[string]any) (map[string]any, *protocol.RPCError) {
	if !artifact.atStartup && !listed(AllTools(), name) {
		return nil, protocol.InvalidParams("Invalid params")
	}
	registry, code := artifact.open()
	if registry == nil {
		return refusedFor(name, code)
	}
	if !artifact.atStartup && !listed(registry.Tools(), name) {
		return Failure(name, corpusRefused, "the configured corpus artifact does not declare this tool's capability")
	}
	result, rpcErr := Group{Registry: registry}.Call(ctx, name, arguments)
	// The registry reports a replaced root or a removed artifact as an
	// unavailable input; the unified server refuses both (MMR-V0-017).
	if resultFailureCode(result) == "corpus-input-unavailable" {
		if code := artifact.unavailable(); code != "" {
			refused, refusedErr := refusedFor(name, code)
			if refused != nil && result["_meta"] != nil {
				refused["_meta"] = result["_meta"]
			}
			return refused, refusedErr
		}
	}
	return result, rpcErr
}

func refusedFor(name, code string) (map[string]any, *protocol.RPCError) {
	return Failure(name, corpusRefused, "the configured corpus artifact is unavailable ("+code+"); build it and call again")
}

// unavailable names why the pinned root or its artifact cannot serve now, or
// returns "".
func (artifact *Artifact) unavailable() string {
	if code := artifact.unavailableRoot(); code != "" {
		return code
	}
	if _, err := doccorpus.StatCorpusFile(artifact.root, artifact.path); err != nil {
		return "corpus-unavailable"
	}
	return ""
}

// open returns the opened registry, opening it under the pinned root when
// it has not opened yet. The root is checked before and after the open, so a
// registry is never bound to a root that replaced the one pinned at startup.
func (artifact *Artifact) open() (*Registry, string) {
	artifact.mu.Lock()
	defer artifact.mu.Unlock()
	if artifact.registry == nil {
		if code := artifact.unavailableRoot(); code != "" {
			return nil, code
		}
		registry, err := New(artifact.root, artifact.path)
		if err != nil {
			return nil, err.Code
		}
		if code := artifact.unavailableRoot(); code != "" {
			return nil, code
		}
		artifact.registry = registry
	}
	return artifact.registry, ""
}

// unavailableRoot is "root-changed" unless the root is still the directory
// pinned at startup.
func (artifact *Artifact) unavailableRoot() string {
	identity, err := os.Lstat(artifact.root)
	if artifact.rootID == nil || err != nil || !os.SameFile(identity, artifact.rootID) {
		return "root-changed"
	}
	return ""
}

// resultFailureCode reads a tool-error result's code, or "".
func resultFailureCode(result map[string]any) string {
	if result == nil || result["isError"] != true {
		return ""
	}
	structured, _ := result["structuredContent"].(map[string]any)
	code, _ := structured["code"].(string)
	return code
}

func listed(tools []bridge.ToolDescriptor, name string) bool {
	for _, tool := range tools {
		if tool.Name == name {
			return true
		}
	}
	return false
}
