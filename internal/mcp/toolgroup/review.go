// SPDX-License-Identifier: Apache-2.0

package toolgroup

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Beamfall/corvint/internal/mcp/bridge"
	"github.com/Beamfall/corvint/internal/mcp/protocol"
	"github.com/Beamfall/corvint/internal/mcp/rootbind"
	"github.com/Beamfall/corvint/internal/repoenvelope"
	"github.com/Beamfall/corvint/internal/reviewcheck"
)

// ReviewTool answers whether recorded evidence covers a change: the
// corvint-review-check/0 body `corvint review` prints (RVE-V1-010, MTT-V1-005).
const ReviewTool = "corvint.review"

// ReviewErrorProfile is the group's own tool-error object.
const ReviewErrorProfile = "corvint-review-mcp-tool-error/0"

const (
	// reviewInputInvalidCode refuses a receipt, ticket or docs check that is not what its argument
	// names; the command uses the same code.
	reviewInputInvalidCode = "review-input-invalid"
	// reviewFailedCode answers every failure without a code of its own in the tool's table row.
	reviewFailedCode = "internal-error"
)

// reviewCommandCodes are the refusals of `corvint review` the tool answers under their own code.
// Any other refusal is internal-error with the command's code leading the message, so the error
// list of the table row stays closed.
var reviewCommandCodes = []string{"invalid-arguments", reviewInputInvalidCode, AffectedStaleCode}

// ReviewErrors is the closed list of tool-error codes corvint.review answers itself, sorted; the
// server adds server-busy to every tool (MTT-V1-001).
func ReviewErrors() []string {
	codes := append([]string{CancelledCode, repoenvelope.CollisionCode, reviewFailedCode, "invalid-root"}, reviewCommandCodes...)
	slices.Sort(codes)
	return codes
}

// Bounds of the arguments, checked before the command runs.
const (
	reviewBaseLimit     = 64
	reviewTicketLimit   = 128
	reviewPathLimit     = 4096
	reviewReceiptsLimit = 256
)

// ReviewRequest is one call's arguments, each as the client gave it. A relative Receipts or
// DocsCheck name is a path below the repository root.
type ReviewRequest struct {
	Base      string
	Ticket    string
	Receipts  []string
	DocsCheck string
	// Files maps each of those names to the checked absolute path the review must open for it.
	Files map[string]string
}

// ReviewRunner runs `corvint review` for root in-process, writing the command's stdout and stderr
// and returning its exit code. next is the step that settles a refusal repeating the call cannot
// change; it is empty when the same call may succeed later. Only the corvint binary holds the planner
// the review recomputes its plan with, so only `corvint mcp` supplies one; corvint-mcp refuses the
// group.
type ReviewRunner func(ctx context.Context, root string, request ReviewRequest, stdout, stderr io.Writer) (exit int, next string)

// Review is the opt-in `review` group for one repository root. It is read-only, and its answer is
// the command's own body: nothing here reads evidence or changes a verdict. Build it with
// NewReview: the gate it holds admits one review at a time for the root, as for Affected.
type Review struct {
	Root    string
	Binding *rootbind.Binding
	Run     ReviewRunner
	gate    chan struct{}
}

// NewReview is the group for root with its own one-run gate.
func NewReview(root string, binding *rootbind.Binding, run ReviewRunner) Review {
	return Review{Root: root, Binding: binding, Run: run, gate: make(chan struct{}, 1)}
}

func (group Review) Tools() []bridge.ToolDescriptor {
	text := func(limit int, description string) map[string]any {
		return map[string]any{"type": "string", "minLength": 1, "maxLength": limit, "description": description}
	}
	return []bridge.ToolDescriptor{{
		Name: ReviewTool,
		Description: "Preview: does recorded evidence cover a change? The same corvint-review-check/0 body as corvint review --base FULL_SHA, for base..HEAD of a clean worktree. " +
			"verdict is CLEAN, FINDINGS or INCOMPLETE: FINDINGS names selected tests without a counted pass and uncovered flow variations, and INCOMPLETE means an input was not observed, which is never a pass. " +
			"A FINDINGS or INCOMPLETE body is a successful tool result: read verdict, not isError. " +
			"Advisory and read-only: it runs no test, writes no file and approves nothing. Served by corvint mcp only; one review runs at a time per root. " +
			"receipt and docs_check name files inside the repository, without a symbolic link on the way. " +
			"A corvint binary older than the repository's Go source is the tool error self-binary-stale: rebuild corvint and restart corvint mcp.",
		Annotations: bridge.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true},
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"base":   text(reviewBaseLimit, "Full commit id the review measures from."),
				"ticket": text(reviewTicketLimit, "Ticket whose criteria to check."),
				"receipt": map[string]any{
					"type": "array", "minItems": 1, "maxItems": reviewReceiptsLimit,
					"items":       text(reviewPathLimit, "Receipt file inside the repository."),
					"description": "Receipt files to read in place of the default ones.",
				},
				"docs_check": text(reviewPathLimit, "Saved docs check file inside the repository."),
			},
			"required":             []string{"base"},
			"additionalProperties": false,
		},
	}}
}

func (group Review) Call(ctx context.Context, name string, arguments map[string]any) (map[string]any, *protocol.RPCError) {
	request, ok := reviewRequest(arguments)
	if name != ReviewTool || !ok {
		return nil, protocol.InvalidParams("Invalid params")
	}
	if group.Run == nil {
		return FailureSettled(ReviewErrorProfile, name, reviewFailedCode, "corvint.review is served only by corvint mcp",
			"call it on corvint mcp --tool-profile review")
	}
	if group.Binding == nil || !group.Binding.Same(group.Root) {
		return Failure(ReviewErrorProfile, name, "invalid-root", "repository unavailable")
	}
	if ctx.Err() != nil {
		return Cancelled(ReviewErrorProfile, name) // DMF-V1-010
	}
	if group.gate != nil {
		select {
		case group.gate <- struct{}{}:
			defer func() { <-group.gate }()
		case <-ctx.Done():
			return Cancelled(ReviewErrorProfile, name)
		}
	}
	// Checked after the wait, so nothing the queue took long for goes stale.
	if refused := request.confine(group.Root); refused != "" {
		return Failure(ReviewErrorProfile, name, reviewInputInvalidCode, affectedBound(refused))
	}
	var stdout, stderr bytes.Buffer
	exit, next := group.Run(ctx, group.Root, request, &stdout, &stderr)
	if ctx.Err() != nil {
		return Cancelled(ReviewErrorProfile, name)
	}
	structured, reported := reviewBody(exit, stdout.Bytes())
	if !reported {
		code, message := reviewFailure(stderr.Bytes())
		if code == reviewFailedCode && next != "" {
			return FailureSettled(ReviewErrorProfile, name, code, message, next)
		}
		return Failure(ReviewErrorProfile, name, code, message)
	}
	// Subjects and reasons are repository-derived text, so the text block alone is framed
	// (AHI-004); structuredContent is the same parsed body.
	result, failure := Answer(ctx, ReviewErrorProfile, name, structured, stdout.String(), nil, nil)
	if failure != nil {
		return nil, failure
	}
	if size, over := affectedOversized(result); over {
		// The body is refused whole: a shortened list of findings would hide some.
		return FailureSettled(ReviewErrorProfile, name, reviewFailedCode, fmt.Sprintf(
			"the corvint-review-check/0 body encodes to a %d-byte tool result, over the %d-byte MCP message bound; run corvint review in the repository to read it",
			size, protocol.MaxMessageBytes-affectedFrameHeadroom), "run corvint review in the repository")
	}
	return result, nil
}

// reviewRequest decodes the closed arguments; false is a call outside the input schema.
func reviewRequest(arguments map[string]any) (ReviewRequest, bool) {
	var request ReviewRequest
	bounded := func(value any, limit int) (string, bool) {
		text, isString := value.(string)
		return text, isString && text != "" && len(text) <= limit
	}
	for key, value := range arguments {
		ok := false
		switch key {
		case "base":
			request.Base, ok = bounded(value, reviewBaseLimit)
		case "ticket":
			request.Ticket, ok = bounded(value, reviewTicketLimit)
		case "docs_check":
			request.DocsCheck, ok = bounded(value, reviewPathLimit)
		case "receipt":
			files, isList := value.([]any)
			ok = isList && len(files) != 0 && len(files) <= reviewReceiptsLimit
			for _, file := range files {
				text, valid := bounded(file, reviewPathLimit)
				ok = ok && valid
				request.Receipts = append(request.Receipts, text)
			}
		}
		if !ok {
			return ReviewRequest{}, false
		}
	}
	return request, request.Base != ""
}

// confine fills Files with the path of each named file, or returns the refusal of the first name
// that does not stay inside root.
func (request *ReviewRequest) confine(root string) string {
	request.Files = map[string]string{}
	for _, file := range request.Receipts {
		location, reason := confined(root, file)
		if reason != "" {
			return "receipt " + file + ": " + reason
		}
		request.Files[file] = location
	}
	if request.DocsCheck != "" {
		location, reason := confined(root, request.DocsCheck)
		if reason != "" {
			return "docs_check " + request.DocsCheck + ": " + reason
		}
		request.Files[request.DocsCheck] = location
	}
	return ""
}

// confined is the path to open for the client's file name, below the resolved root, or the reason
// the name is refused. It is stricter than the command, which reads any file its caller names: the
// name must be a path below root, and no part of it below root may be a symbolic link or another
// kind of redirection. A missing file is the command's own refusal.
func confined(root, file string) (location, reason string) {
	const outside = "the path is not inside the repository"
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", "the repository cannot be read"
	}
	relative := file
	if filepath.IsAbs(file) {
		inside := false
		for _, spelling := range []string{root, resolved} { // macOS: /var and /private/var
			if relative, inside = containedPath(spelling, file); inside {
				break
			}
		}
		if !inside {
			return "", outside
		}
	}
	if relative = filepath.FromSlash(relative); !filepath.IsLocal(relative) || slices.Contains(strings.FieldsFunc(file, isPathSeparator), "..") {
		return "", outside
	}
	location = resolved
	parts := strings.Split(filepath.Clean(relative), string(filepath.Separator))
	for index, part := range parts {
		location = filepath.Join(location, part)
		info, err := os.Lstat(location)
		if errors.Is(err, fs.ErrNotExist) {
			return filepath.Join(append([]string{location}, parts[index+1:]...)...), ""
		}
		if err != nil {
			return "", "the path cannot be read"
		}
		last := index == len(parts)-1
		if last && !info.Mode().IsRegular() || !last && !info.IsDir() {
			return "", "the path is not a regular file reached without a symbolic link"
		}
	}
	return location, ""
}

func isPathSeparator(r rune) bool { return r == '/' || r == filepath.Separator }

// reviewBody parses the body a review printed. It is a report only when the one reader of the body
// accepts it and the exit code is the one its verdict has; anything else is a failure and never a
// verdict.
func reviewBody(exit int, stdout []byte) (map[string]any, bool) {
	reading, err := reviewcheck.Consume(stdout, reviewcheck.Use{})
	if err != nil || reading.Body.Exit() != exit {
		return nil, false
	}
	var structured map[string]any
	if json.Unmarshal(stdout, &structured) != nil {
		return nil, false
	}
	return structured, true
}

// reviewFailure is the tool error of a review that printed no body: the command's own code when
// the table row lists it, else internal-error with that code leading the message.
func reviewFailure(stderr []byte) (code, message string) {
	code, message = affectedFailure(stderr)
	switch {
	case slices.Contains(reviewCommandCodes, code):
		return code, message
	case code == AffectedFailedCode:
		if len(bytes.TrimSpace(stderr)) == 0 {
			message = "corvint review failed"
		}
		return reviewFailedCode, message
	}
	return reviewFailedCode, affectedBound(code + ": " + message)
}
