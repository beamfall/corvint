// SPDX-License-Identifier: Apache-2.0

package agenthook

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Beamfall/corvint/internal/selectionswitch"
	"github.com/Beamfall/corvint/internal/sessiontest"
)

// KillSwitch is the variable that turns every hook off (AGT-V1-021).
const KillSwitch = "CORVINT_HOOKS"

// The parts of a budget kept back. Work stops workMargin before the budget so a
// planner child can be stopped, and the reply is written replyMargin before it.
const (
	workMargin  = 400 * time.Millisecond
	replyMargin = 100 * time.Millisecond
)

// maxDrainBytes bounds how much of an oversized payload is read and dropped, so
// the host does not see a broken pipe.
const maxDrainBytes = 64 << 20

// maxPathQueries bounds the changed paths whose own tests are looked up.
const maxPathQueries = 200

// CodedError is a failure whose code may be printed after UNKNOWN.
type CodedError struct {
	Code string
	Err  error
}

func (e *CodedError) Error() string {
	if e.Err == nil {
		return e.Code
	}
	return e.Code + ": " + e.Err.Error()
}

func (e *CodedError) Unwrap() error { return e.Err }

// Changes is what differs between a session's start commit and the working tree.
type Changes struct {
	// Paths are the changed repository-relative paths, sorted.
	Paths []string
	// Outside are recorded edits that Git does not report: ignored files, also
	// when they are gone again, and tracked files Git was told not to look at.
	Outside []string
	// Digest names the state of the changed paths, for the loop guard.
	Digest string
	// Source is the identity a receipt for this tree has, or nil when the tree
	// has none.
	Source *sessiontest.SourceIdentity
	// uncounted is the reason code when no receipt can count for the tree.
	uncounted string
}

// bind drops Source when the session knows of an edit no receipt binds: one Git does not
// report, or one that may be missing from the state (AGT-V1-014). A report that calls such a
// tree tested would be wrong, and one that asks for a run again is only slow.
func (c *Changes) bind(state State) {
	switch {
	case state.Start == "":
		c.uncounted = ReasonNoStartCommit
	case state.Incomplete:
		c.uncounted = ReasonPathsIncomplete
	case len(c.Outside) != 0:
		c.uncounted = ReasonPathOutsideDiff
	case c.Source == nil:
		c.uncounted = ReasonReceiptsNotAccountable
	}
	if c.uncounted != "" {
		c.Source = nil
	}
}

// uncountedReason is the code of why no receipt can count for the tree, or empty when one can.
// err is what Repository.Receipts returned.
func (c *Changes) uncountedReason(ctx context.Context, err error) string {
	if c.uncounted != "" || err == nil {
		return c.uncounted
	}
	return reasonOf(ctx, err, ReasonReceiptsUnreadable)
}

// Test is one test a plan selects.
type Test struct {
	// Unit is the planner's unit ID, which receipts name.
	Unit string
	// Name is the identifier `corvint affected` reports.
	Name string
	// Path is the changed path that selected it.
	Path string
}

// Plan is one `corvint affected` answer.
type Plan struct {
	Base  string
	Tests []Test
	// Full is the reason the planner gives for running everything. It is empty
	// when the narrowed selection is trusted.
	Full string
	// Unknown are the reason codes of parts a trusted plan could not judge.
	Unknown []string
}

// Repository is what a hook asks of the working tree. Nothing in it writes.
type Repository interface {
	Root() string
	// Head is the commit at HEAD, or empty when there is none yet.
	Head(ctx context.Context) (string, error)
	// Index is the state of the index: "fresh", "stale", "absent" or "unavailable".
	Index(ctx context.Context) string
	// Changes compares the working tree with start, which may be empty.
	Changes(ctx context.Context, start string, recorded []string) (Changes, error)
	// Plan is `corvint affected --base base`.
	Plan(ctx context.Context, base string) (Plan, error)
	// PlanPaths is `corvint affected --worktree --path ...` for exact paths.
	PlanPaths(ctx context.Context, paths []string) (Plan, error)
	// PathUnits maps each path to the units it selects by itself.
	PathUnits(ctx context.Context, paths []string) (map[string][]string, error)
	// Receipts are the stored run receipts in write order, with every record that cannot
	// be read in its place (DecodeRecords). It fails when the tree holds a file no
	// receipt binds, because none then proves anything about it: a CodedError with
	// ReasonReceiptsNotAccountable, also when there is no receipt. An ignored file is
	// no such file: a report that counts a receipt says that those were not checked.
	// On an error no receipt counts.
	Receipts(ctx context.Context) ([]Record, error)
}

// Runner runs one hook event.
type Runner struct {
	Getenv   func(string) string
	Now      func() time.Time
	Version  string
	CacheDir func() (string, error)
	// Open finds the repository that holds directory, which is empty when the
	// payload names none. It returns nil when there is no repository.
	Open func(ctx context.Context, directory string) (Repository, error)
	// Budget overrides the event budgets in tests.
	Budget func(Kind) time.Duration
}

// Request is one `corvint agent hook` call.
type Request struct {
	Host  string
	Event string
	// Supported is the version range the package declares, when it passed one.
	Supported *Range
}

// reply is what one event prints. Only an end-of-turn reply on a decision host
// uses block.
type reply struct {
	text  string
	block bool
}

// event is the state one run shares with its watchdog.
type event struct {
	Runner
	host    hostSpec
	name    string
	kind    Kind
	request Request
	// deadline is the end of the event's budget.
	deadline time.Time
	// claim is set once this run may take the one block of the tree state, and base once
	// the start commit is known; the watchdog reads both.
	claim  atomic.Pointer[func() (bool, error)]
	base   atomic.Pointer[string]
	active atomic.Pointer[Kind]
}

// Run handles one event and writes the host's reply. It has no failure result: whatever
// goes wrong, the reply is "UNKNOWN, run all" or nothing (AGT-V1-015).
func (r Runner) Run(ctx context.Context, request Request, stdin io.Reader, stdout io.Writer) {
	if r.Getenv(KillSwitch) == "off" {
		return
	}
	host, known := hostByName(request.Host)
	if !known {
		return
	}
	kind, known := host.kindOf(request.Event)
	if !known {
		return
	}
	budget := Budget
	if r.Budget != nil {
		budget = r.Budget
	}
	e := &event{Runner: r, host: host, name: request.Event, kind: kind, request: request}
	e.active.Store(&kind)
	limit := budget(kind)
	started := time.Now()
	e.deadline = started.Add(limit)
	watch := time.NewTimer(limit - replyMargin)
	defer watch.Stop()
	work, cancel := context.WithTimeout(ctx, limit-workMargin)
	defer cancel()
	done, ended := make(chan reply, 1), make(chan struct{})
	go func() {
		defer close(ended)
		defer func() {
			if recover() != nil {
				done <- e.failure(ReasonInternalError)
			}
		}()
		done <- e.handle(work, stdin)
	}()
	var answer reply
	select {
	case answer = <-done:
	case <-watch.C:
		answer = e.failure(ReasonTimeout)
	case <-ctx.Done():
		answer = e.failure(ReasonTimeout)
	}
	e.write(stdout, answer)
	// The reply is out. The event's children still have to end: stopping them takes
	// less than workMargin, and the budget holds when it was the budget that ended.
	cancel()
	left := time.NewTimer(min(workMargin, limit-time.Since(started)))
	defer left.Stop()
	select {
	case <-ended:
	case <-left.C:
	}
}

// outOfRange reports whether the binary is outside the range the package declares.
func (e *event) outOfRange() bool {
	return e.request.Supported != nil && !e.request.Supported.Contains(e.Version)
}

// failure is the reply when an event could not finish.
func (e *event) failure(reason string) reply {
	kind := *e.active.Load()
	if e.outOfRange() || kind != KindEndOfTurn && kind != KindCompaction {
		return reply{}
	}
	text := unknownText(reason, "", e.start())
	if e.claim.Load() == nil {
		return reply{text: text}
	}
	// The claim writes to a file. The reply must not wait for a file system that hangs.
	held := make(chan reply, 1)
	go func() {
		defer func() {
			if recover() != nil {
				held <- reply{text: text}
			}
		}()
		held <- e.hold(text)
	}()
	left := time.NewTimer(time.Until(e.deadline) - replyMargin/2)
	defer left.Stop()
	select {
	case answer := <-held:
		return answer
	case <-left.C:
		return reply{text: text}
	}
}

// start is the session's start commit, or empty while it is not known.
func (e *event) start() string {
	if known := e.base.Load(); known != nil {
		return *known
	}
	return ""
}

// hold is the reply that holds the turn open. It takes the one block of the tree state first,
// and is empty when that is used up already (AGT-V1-013).
func (e *event) hold(text string) reply {
	won, err := (*e.claim.Load())()
	switch {
	case err != nil:
		// Without state there is no loop guard, so the turn ends here.
		return reply{text: unknownText(ReasonStateUnavailable, "", e.start())}
	case !won:
		return reply{}
	}
	return reply{text: text, block: true}
}

// write prints answer in the form the host reads. An end-of-turn reply on Claude Code
// and Codex is JSON: a block decision when the reply holds the turn, otherwise a
// systemMessage, which shows the text and ends the turn.
func (e *event) write(stdout io.Writer, answer reply) {
	if answer.text == "" {
		return
	}
	answer.text = screened(answer.text)
	if e.kind != KindEndOfTurn || !e.host.Decision {
		_, _ = io.WriteString(stdout, answer.text+"\n")
		return
	}
	message := map[string]string{"systemMessage": answer.text}
	if answer.block {
		message = map[string]string{"decision": "block", "reason": answer.text}
	}
	if encoded, err := json.Marshal(message); err == nil {
		_, _ = stdout.Write(append(encoded, '\n'))
	}
}

func (e *event) handle(ctx context.Context, stdin io.Reader) reply {
	raw, err := io.ReadAll(io.LimitReader(stdin, MaxPayloadBytes+1))
	if err != nil {
		return e.malformed(ctx, Payload{}, ReasonPayloadInvalid)
	}
	if len(raw) > MaxPayloadBytes {
		_, _ = io.CopyN(io.Discard, stdin, maxDrainBytes)
	}
	payload, code := parsePayload(e.host, e.name, e.kind, raw)
	kind := e.kind
	if e.host.Decision && kind == KindSessionStart && payload.Source == "compact" {
		kind = KindCompaction
	}
	e.active.Store(&kind)
	if code != "" {
		return e.malformed(ctx, payload, code)
	}
	if e.outOfRange() && kind != KindSessionStart {
		return reply{}
	}
	switch kind {
	case KindSessionStart:
		return e.sessionStart(ctx, payload)
	case KindAfterEdit:
		e.afterEdit(ctx, payload)
		return reply{}
	case KindEndOfTurn:
		return e.endOfTurn(ctx, payload)
	}
	return e.afterCompaction(ctx, payload)
}

// malformed is the reply to a payload that could not be read. A session start still says
// whether Corvint is ready. An edit whose paths are lost marks the session, so the end of the
// turn does not claim to know every path.
func (e *event) malformed(ctx context.Context, payload Payload, code string) reply {
	if *e.active.Load() == KindSessionStart {
		repository, _ := e.Open(ctx, payload.Directory)
		return reply{text: e.readiness(ctx, repository)}
	}
	if e.kind == KindAfterEdit && payload.Session != "" && !e.outOfRange() {
		if repository, err := e.Open(ctx, payload.Directory); err == nil && repository != nil {
			if store, err := e.store(repository); err == nil {
				_ = store.Record(payload.Session, nil, true)
			}
		}
	}
	return e.failure(code)
}

// readiness is the one session-start line (AGT-V1-017).
func (e *event) readiness(ctx context.Context, repository Repository) string {
	if e.outOfRange() {
		return fmt.Sprintf("corvint: version %s found, this package supports %s; hooks are inactive", item(firstWord(e.Version)), sentence(e.request.Supported.String()))
	}
	index := "unavailable"
	if repository != nil {
		// The probe reads the whole snapshot and does not watch ctx everywhere.
		probed := make(chan string, 1)
		go func() {
			defer func() {
				if recover() != nil {
					probed <- "unavailable"
				}
			}()
			probed <- repository.Index(ctx)
		}()
		select {
		case index = <-probed:
		case <-ctx.Done():
		}
	}
	if index == "stale" || index == "absent" {
		index += " (run: corvint index --if-stale)"
	}
	selection := selectionswitch.Parse(e.Getenv(selectionswitch.Variable))
	state := "off"
	switch {
	case selection.Unknown:
		state = "unknown value, " + unknownSelection(selection.Value)
	case selection.On():
		state = "on, " + selection.Value
	}
	return fmt.Sprintf("corvint %s; index %s; selection kill switch %s; hooks on", item(firstWord(e.Version)), index, state)
}

func firstWord(text string) string {
	word, _, _ := strings.Cut(text, " ")
	return word
}

func (e *event) store(repository Repository) (Store, error) {
	cache, err := e.CacheDir()
	if err != nil {
		return Store{}, err
	}
	return OpenStore(cache, repository.Root(), e.Now)
}

func (e *event) sessionStart(ctx context.Context, payload Payload) reply {
	repository, err := e.Open(ctx, payload.Directory)
	if err != nil || repository == nil {
		return reply{text: e.readiness(ctx, nil)}
	}
	if !e.outOfRange() {
		// State is a convenience here: without it the end of the turn says
		// UNKNOWN, so a failure does not hide the readiness line.
		if head, err := repository.Head(ctx); err == nil {
			if store, err := e.store(repository); err == nil {
				store.Purge(ctx, payload.Session)
				_ = store.Begin(payload.Session, head, payload.Source == "fork")
			}
		}
	}
	return reply{text: e.readiness(ctx, repository)}
}

// afterEdit records the edited paths and prints nothing (AGT-V1-012).
func (e *event) afterEdit(ctx context.Context, payload Payload) {
	if len(payload.Edits) == 0 {
		return
	}
	repository, err := e.Open(ctx, payload.Directory)
	if err != nil || repository == nil {
		return
	}
	store, err := e.store(repository)
	if err != nil {
		return
	}
	directory := payload.Directory
	if !filepath.IsAbs(directory) {
		directory = repository.Root()
	}
	var paths []string
	for _, edit := range payload.Edits {
		if path, inside := repositoryPath(repository.Root(), directory, edit); inside {
			paths = append(paths, path)
		}
	}
	if len(paths) != 0 {
		_ = store.Record(payload.Session, paths, false)
	}
}

// repositoryPath is edit relative to root in slash form. inside is false for a path
// outside the working tree or in its .git directory.
func repositoryPath(root, directory, edit string) (path string, inside bool) {
	if !filepath.IsAbs(edit) {
		edit = filepath.Join(directory, edit)
	}
	// The final element stays as named: an edited symlink is itself the path.
	edit = filepath.Join(resolveExisting(filepath.Dir(edit)), filepath.Base(edit))
	root = resolveExisting(root)
	if !within(root, edit) {
		return "", false
	}
	relative, err := filepath.Rel(root, edit)
	if err != nil || relative == "." || strings.ContainsRune(relative, 0) {
		return "", false
	}
	relative = filepath.ToSlash(relative)
	return relative, relative != ".git" && !strings.HasPrefix(relative, ".git/")
}

func (e *event) endOfTurn(ctx context.Context, payload Payload) reply {
	if payload.StopActive {
		return reply{}
	}
	repository, err := e.Open(ctx, payload.Directory)
	if err != nil {
		return e.failure(reasonOf(ctx, err, ReasonRepository))
	}
	if repository == nil {
		return reply{}
	}
	store, storeErr := e.store(repository)
	var state State
	if storeErr == nil {
		state, storeErr = store.Load(payload.Session)
	}
	if state.Start != "" {
		e.base.Store(&state.Start)
	}
	changes, err := repository.Changes(ctx, state.Start, state.Paths)
	if err != nil {
		return e.failure(reasonOf(ctx, err, ReasonRepository))
	}
	changes.bind(state)
	if len(changes.Paths)+len(changes.Outside) == 0 && !state.Incomplete {
		return reply{}
	}
	if slices.Contains(state.Nudged, changes.Digest) {
		return reply{}
	}
	if storeErr == nil && !state.Exists {
		storeErr = store.Begin(payload.Session, "", false)
	}
	if storeErr != nil {
		// Without state there is no loop guard, so the turn ends here.
		return e.failure(ReasonStateUnavailable)
	}
	// The block is taken only once the verdict needs it. A report that does not hold the turn
	// leaves it for a later run of the tests that fails on the same tree.
	claim := sync.OnceValues(func() (bool, error) { return store.Reserve(payload.Session, changes.Digest) })
	e.claim.Store(&claim)
	plan, reason, detail := e.plan(ctx, repository, state, changes)
	if reason != "" {
		return e.hold(e.unknownReport(ctx, repository, changes, reason, detail, state.Start))
	}
	receipts, err := repository.Receipts(ctx)
	uncounted := changes.uncountedReason(ctx, err)
	if uncounted != "" {
		receipts = nil
	}
	found := pendingUnits(units(plan), plan.Base, receipts, changes.Source)
	flagged := e.flagged(ctx, repository, plan, changes, found.pending)
	text := reportText(plan, len(changes.Paths)+len(changes.Outside), found, flagged, uncounted)
	// A part the plan could not judge may hide a test, so it holds the turn too.
	if !allPassed(found.pending) || len(plan.Unknown) != 0 {
		return e.hold(text)
	}
	passed := changes.Digest + passedSuffix
	if slices.Contains(state.Nudged, passed) {
		return reply{}
	}
	if won, err := store.Reserve(payload.Session, passed); err == nil && !won {
		return reply{}
	}
	return reply{text: text}
}

// passedSuffix marks the record that the report of a tree state with only passed tests was
// printed. It is a record of its own, so it does not use up the block of the tree state.
const passedSuffix = "/passed"

// unknownReport is the UNKNOWN reply with the changed paths no full run covers yet.
func (e *event) unknownReport(ctx context.Context, repository Repository, changes Changes, reason, detail, base string) string {
	text := unknownText(reason, detail, base)
	receipts, err := repository.Receipts(ctx)
	uncounted := changes.uncountedReason(ctx, err)
	damaged, foreign := false, false
	if uncounted == "" {
		var passed bool
		if passed, damaged, foreign = passedFull(receipts, *changes.Source); passed {
			return text + "\n" + fullRunText
		}
	}
	text += strings.TrimSuffix("\n"+causes(damaged, foreign), "\n")
	paths := slices.Concat(changes.Paths, changes.Outside)
	if len(paths) == 0 {
		return text
	}
	var flagged strings.Builder
	if uncounted == "" {
		flagged.WriteString("\nno receipt of a full run for this tree:\n")
	} else {
		fmt.Fprintf(&flagged, "\n%s:\n", uncountedText(uncounted))
	}
	list(&flagged, paths, item)
	flagged.WriteString(rerunText(uncounted))
	return text + strings.TrimSuffix(flagged.String(), "\n")
}

// plan is the selection for the session's changes, or the reason there is none to trust.
func (e *event) plan(ctx context.Context, repository Repository, state State, changes Changes) (plan Plan, reason, detail string) {
	if value := selectionswitch.Parse(e.Getenv(selectionswitch.Variable)); value.Unknown {
		return Plan{}, ReasonSelectionUnknown, unknownSelection(value.Value)
	}
	if state.Start == "" {
		if head, err := repository.Head(ctx); err == nil && head == "" {
			return Plan{}, ReasonUnbornHead, ""
		}
		return Plan{}, ReasonNoStartCommit, ""
	}
	if state.Incomplete {
		return Plan{}, ReasonPathsIncomplete, ""
	}
	plan, err := repository.Plan(ctx, state.Start)
	if err != nil {
		return Plan{}, reasonOf(ctx, err, ReasonPlanFailed), ""
	}
	if plan.Full != "" {
		return Plan{}, plan.Full, ""
	}
	if len(changes.Outside) != 0 {
		// The diff cannot show these edits. They may only confirm the plan.
		outside, err := repository.PlanPaths(ctx, changes.Outside)
		selected := units(plan)
		if err != nil || outside.Full != "" || slices.ContainsFunc(units(outside), func(unit string) bool { return !slices.Contains(selected, unit) }) {
			if ctx.Err() != nil {
				return Plan{}, ReasonTimeout, ""
			}
			return Plan{}, ReasonPathOutsideDiff, ""
		}
		plan.Unknown = slices.Compact(slices.Sorted(slices.Values(slices.Concat(plan.Unknown, outside.Unknown))))
	}
	return plan, "", ""
}

func units(plan Plan) []string {
	var all []string
	for _, test := range plan.Tests {
		all = append(all, test.Unit)
	}
	return slices.Compact(slices.Sorted(slices.Values(all)))
}

// flagged returns the changed paths that select a pending unit (AGT-V1-014). When
// that cannot be told per path, every changed path is flagged.
func (e *event) flagged(ctx context.Context, repository Repository, plan Plan, changes Changes, pending map[string]bool) []string {
	open := map[string]bool{}
	for _, test := range plan.Tests {
		if pending[test.Unit] {
			open[test.Path] = true
		}
	}
	paths := slices.Concat(changes.Paths, changes.Outside)
	if len(open) == 0 {
		return nil
	}
	if len(paths) == 1 || len(paths) > maxPathQueries {
		return paths
	}
	selected, err := repository.PathUnits(ctx, paths)
	if err != nil {
		return paths
	}
	flagged := slices.DeleteFunc(slices.Clone(paths), func(path string) bool {
		own, answered := selected[path]
		return answered && !open[path] && !slices.ContainsFunc(own, func(unit string) bool { return pending[unit] })
	})
	if len(flagged) == 0 {
		return paths
	}
	return flagged
}

// afterCompaction restates the pending tests and what is unknown, or prints nothing (AGT-V1-018).
func (e *event) afterCompaction(ctx context.Context, payload Payload) reply {
	repository, err := e.Open(ctx, payload.Directory)
	if err != nil {
		return e.failure(reasonOf(ctx, err, ReasonRepository))
	}
	if repository == nil {
		return reply{}
	}
	var state State
	store, err := e.store(repository)
	if err == nil {
		state, err = store.Load(payload.Session)
	}
	if err != nil {
		return e.failure(ReasonStateUnavailable)
	}
	if state.Start != "" {
		e.base.Store(&state.Start)
	}
	changes, err := repository.Changes(ctx, state.Start, state.Paths)
	if err != nil {
		return e.failure(reasonOf(ctx, err, ReasonRepository))
	}
	changes.bind(state)
	if len(changes.Paths)+len(changes.Outside) == 0 && !state.Incomplete {
		return reply{}
	}
	plan, reason, detail := e.plan(ctx, repository, state, changes)
	receipts, err := repository.Receipts(ctx)
	uncounted := changes.uncountedReason(ctx, err)
	if uncounted != "" {
		receipts = nil
	}
	if reason != "" {
		text := unknownText(reason, detail, state.Start)
		if uncounted != "" {
			text += strings.TrimSuffix("\n"+uncountedText(uncounted)+"\n"+rerunText(uncounted), "\n")
		} else if passed, damaged, foreign := passedFull(receipts, *changes.Source); passed {
			text += "\n" + fullRunText
		} else {
			text += strings.TrimSuffix("\n"+causes(damaged, foreign), "\n")
		}
		return reply{text: text}
	}
	return reply{text: pendingText(plan, pendingUnits(units(plan), plan.Base, receipts, changes.Source), uncounted)}
}

// reasonOf is the code of err: its own when it carries one, timeout when the budget
// ran out, else fallback.
func reasonOf(ctx context.Context, err error, fallback string) string {
	if ctx.Err() != nil {
		return ReasonTimeout
	}
	var coded *CodedError
	if errors.As(err, &coded) {
		return coded.Code
	}
	return fallback
}
