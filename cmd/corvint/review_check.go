// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Beamfall/corvint/internal/flowdocs"
	"github.com/Beamfall/corvint/internal/genesis"
	"github.com/Beamfall/corvint/internal/gokernel"
	"github.com/Beamfall/corvint/internal/liveverify/affected"
	"github.com/Beamfall/corvint/internal/reviewcheck"
	"github.com/Beamfall/corvint/internal/sessiontest"
	"github.com/Beamfall/corvint/internal/testrunner/killswitch"
)

const (
	// reviewInputInvalid refuses a --receipt, --docs-check or --ticket input that is not what its
	// flag names; no body is printed.
	reviewInputInvalid = "review-input-invalid"
	// reviewUnsupported is the code of every refusal that has none of its own.
	reviewUnsupported = "unsupported-repository-guidance"
	// reviewCheckDeadline bounds one check.
	reviewCheckDeadline = 5 * time.Minute
	// maxReviewReceipts bounds the --receipt files, and the default receipts, one check reads.
	maxReviewReceipts = 256
	// maxReviewTicketBytes bounds one ticket record.
	maxReviewTicketBytes = 4 << 20
)

// reviewTicketID is the ID a ticket file is named by; it holds no path separator.
var reviewTicketID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

// reviewInvocation is one `corvint review` command line.
type reviewInvocation struct {
	Root      string
	Base      string
	Ticket    string
	DocsCheck string
	Receipts  []string
	// Files maps a receipt or docs check name to the file to open for it, for a caller whose names
	// are not relative to this process's directory; a name it does not hold is opened as given.
	Files map[string]string
}

// file is the file to open for a name of this invocation.
func (in reviewInvocation) file(name string) string {
	if location, mapped := in.Files[name]; mapped {
		return location
	}
	return name
}

// parseReviewInvocation reads [--root PATH] review --base FULL_COMMIT_ID [--ticket ID]
// [--receipt FILE ...] [--docs-check FILE].
func parseReviewInvocation(args []string) (reviewInvocation, bool, error) {
	out := reviewInvocation{Root: "."}
	if _, help, _ := parseHelpInvocation(args); help {
		return out, false, nil
	}
	i := 0
	for i < len(args) && (args[i] == "--root" || strings.HasPrefix(args[i], "--root=")) {
		if args[i] == "--root" {
			if !rootPreambleValue(args, i+1) {
				return out, false, nil
			}
			out.Root = args[i+1]
			i += 2
		} else {
			out.Root = strings.TrimPrefix(args[i], "--root=")
			i++
		}
	}
	if i >= len(args) || args[i] != "review" {
		return out, false, nil
	}
	// review reads one repository: a workspace refuses it (WSD-V0-146).
	tail, file, named, disabled, err := stripWorkspaceFlags(args[i+1:])
	if err != nil {
		return out, true, err
	}
	seen := map[string]bool{}
	for i = 0; i < len(tail); i++ {
		key, value, equals := strings.Cut(tail[i], "=")
		if !slices.Contains([]string{"--base", "--ticket", "--receipt", "--docs-check"}, key) || (seen[key] && key != "--receipt") {
			return out, true, argumentError("unrecognized review argument")
		}
		seen[key] = true
		if !equals {
			i++
			if i >= len(tail) {
				return out, true, argumentError("review option requires a value")
			}
			value = tail[i]
		}
		if value == "" {
			return out, true, argumentError("review option requires a value")
		}
		switch key {
		case "--base":
			out.Base = value
		case "--ticket":
			out.Ticket = value
		case "--docs-check":
			out.DocsCheck = value
		case "--receipt":
			out.Receipts = append(out.Receipts, value)
		}
	}
	if !validGitObjectID(out.Base) {
		return out, true, argumentError("review --base requires a full commit id")
	}
	if out.Ticket != "" && !reviewTicketID.MatchString(out.Ticket) {
		return out, true, argumentError("review --ticket requires a ticket id")
	}
	if len(out.Receipts) > maxReviewReceipts {
		return out, true, argumentError(fmt.Sprintf("review reads at most %d --receipt files", maxReviewReceipts))
	}
	resolved, err := resolveExplicitRoot(out.Root)
	out.Root = resolved
	if err == nil {
		err = checkWorkspace("review", resolved, file, named, disabled, true)
	}
	return out, true, err
}

// reviewStaleRefusal refuses a binary built from other Go source than this checkout's HEAD: its
// plan may be narrower than the checkout's own build gives, and a narrower plan hides a test that
// did not run (AFP-V0-9730, V1-5012). review takes no --accept-stale-binary, so the fix: line names
// only the rebuild and the uninstalled build.
func reviewStaleRefusal(freshness binaryFreshness) error {
	return &gokernel.Error{Code: selfBinaryStaleCode, Message: freshness.Detail +
		"; the check would use this binary's plan, which may be narrower than this checkout's own build gives, so the review is refused" +
		"; fix: rebuild the binary from this checkout (go install ./cmd/corvint) or run that build without installing it (go run ./cmd/corvint review --base FULL_SHA)"}
}

// reviewCodes are the refusal codes a review keeps; any other error is an unsupported repository.
var reviewCodes = []string{selfBinaryStaleCode, killswitch.CodeUnknown, reviewInputInvalid, "test-commands-invalid", "invalid-arguments"}

func runReview(ctx context.Context, in reviewInvocation, stdout, stderr io.Writer) int {
	exit, _ := answerReview(ctx, in, stdout, stderr)
	return exit
}

// answerReview is runReview that also returns the refusal it wrote to stderr, nil with a body.
func answerReview(ctx context.Context, in reviewInvocation, stdout, stderr io.Writer) (int, error) {
	body, notice, err := checkReview(ctx, in, nil)
	if err != nil {
		var typed *gokernel.Error
		if errors.As(err, &typed) && slices.Contains(reviewCodes, typed.Code) {
			err = typed
		} else if refusal := repositoryOwnershipRefusal(ctx, in.Root); refusal != nil {
			err = refusal
		} else {
			err = &gokernel.Error{Code: reviewUnsupported, Message: err.Error()}
		}
		emitError(stderr, err)
		return 2, err
	}
	raw, err := reviewcheck.Encode(body)
	if err != nil {
		emitError(stderr, err)
		return 2, err
	}
	if notice != "" {
		_, _ = fmt.Fprintf(stderr, "corvint review: %s\n", notice)
	}
	if _, err = stdout.Write(raw); err != nil {
		err = &gokernel.Error{Code: "output-failed", Message: "cannot write the review check"}
		emitError(stderr, err)
		return 2, err
	}
	return body.Exit(), nil
}

// reviewState is one check in progress.
type reviewState struct {
	ctx      context.Context
	in       reviewInvocation
	git      string
	source   sessiontest.SourceIdentity
	manifest sessiontest.Manifest
	evidence *reviewEvidence
	inputs   []reviewcheck.Input
	findings []reviewcheck.Finding
}

func (s *reviewState) input(kind, state, reason string) {
	s.inputs = append(s.inputs, reviewcheck.Input{Kind: kind, State: state, Reason: singleLine(reason)})
}

func (s *reviewState) finding(kind, subject, reason, evidence string) {
	s.findings = append(s.findings, reviewcheck.Finding{Kind: kind, Subject: subject, Reason: reason, Evidence: evidence})
}

// checkReview recomputes the plan of the range and compares the recorded evidence with it
// (RVE-V1-001 to RVE-V1-007). It writes nothing and starts nothing but Git and the go command the
// planner reads with (RVE-V1-009). beforeCheck is a test seam for drift during the check, never an
// option.
func checkReview(ctx context.Context, in reviewInvocation, beforeCheck func()) (reviewcheck.Body, string, error) {
	ctx, cancel := context.WithTimeout(ctx, reviewCheckDeadline)
	defer cancel()
	var none reviewcheck.Body
	selectionSwitch, err := killswitch.FromEnv(os.Getenv)
	if err != nil {
		return none, "", &gokernel.Error{Code: killswitch.CodeUnknown, Message: err.Error()}
	}
	snapshot, err := genesis.OpenGuidance(ctx, in.Root)
	if err != nil {
		return none, "", err
	}
	// NMS-V1-008, RSP-V0-037: the plan carries the confirmed misses as the plan of `corvint test` does.
	selectionSwitch = withConfirmedMisses(ctx, in.Root, selectionSwitch, true, in.Base, "HEAD")
	merge, err := snapshot.MergeBase(ctx, in.Base, snapshot.Revision)
	if err != nil {
		return none, "", err
	}
	if merge != in.Base {
		return none, "", errors.New("base must be an ancestor of target")
	}
	gitExecutable, err := exec.LookPath("git")
	if err != nil {
		return none, "", affectedGitExecutableRefusal()
	}
	freshness := selfBinaryStaleAt(ctx, in.Root, &headRead{revision: snapshot.Revision})
	if freshness.Code == selfBinaryStaleCode {
		return none, "", reviewStaleRefusal(freshness)
	}
	notice := ""
	if freshness.Code != "" {
		notice = selfBinaryNotice(freshness)
	}
	source, observed, err := testObserveSourceAt(ctx, gitExecutable, in.Root, snapshot.Revision)
	if err != nil {
		return none, "", err
	}
	if len(source.Paths) != 0 || source.Head != snapshot.Revision || source.Tree != snapshot.Tree {
		return none, "", errors.New("the worktree changed during the review")
	}
	// The planner of `corvint test`, without its graph cache: the selection is recomputed here and
	// never read from a receipt (RVE-V1-001).
	options := testOptions{base: in.Base, placement: sessiontest.PlacementUniverse, profile: sessiontest.ProfileLocal, shardCount: 1, noCache: true}
	planInput, details := testRunInput(ctx, in.Root, options, source, observed)
	if planInput.Declared.Invalid {
		return none, "", &gokernel.Error{Code: "test-commands-invalid", Message: planInput.Declared.Unreadable}
	}
	testInventoryScope(ctx, in.Root, &planInput, selectionSwitch)
	if err := testE2EConfigRefusal(in.Root, details.e2e, planInput); err != nil {
		return none, "", err
	}
	manifest, err := sessiontest.Build(planInput)
	if err != nil {
		return none, "", argumentError(err.Error())
	}
	state := &reviewState{ctx: ctx, in: in, git: gitExecutable, source: source, manifest: manifest}
	if err := state.readReceipts(); err != nil {
		return none, "", err
	}
	passed := state.checkUnits()
	if err := state.checkPlan(planInput.PlanError, freshness, passed, untested(manifest.NoSuite, details.uncovered, planInput.Declared)); err != nil {
		return none, "", err
	}
	if len(manifest.Checks) != 0 {
		// A receipt names these checks and records no result for them.
		state.input(reviewcheck.InputChecks, reviewcheck.StateNotObserved, "checks-not-run: "+firstReason(manifest.Checks))
	} else {
		state.input(reviewcheck.InputChecks, reviewcheck.StateObserved, "")
	}
	if err := state.checkFlows(details.e2e, passed); err != nil {
		return none, "", err
	}
	if err := state.checkDocs(); err != nil {
		return none, "", err
	}
	if err := state.checkTicket(); err != nil {
		return none, "", err
	}
	if beforeCheck != nil {
		beforeCheck()
	}
	// The answer is about one revision: a commit or an edit during the check refuses it.
	after, err := genesis.OpenGuidance(ctx, in.Root)
	if err != nil {
		return none, "", err
	}
	if after.Revision != source.Head || after.Tree != source.Tree {
		return none, "", errors.New("HEAD drift")
	}
	if err := ctx.Err(); err != nil {
		return none, "", err
	}
	return reviewcheck.New(in.Base, source.Head, state.inputs, state.findings, len(manifest.Units), passed), notice, nil
}

// firstReason is the first of several reasons and how many follow it.
func firstReason(reasons []string) string {
	text := reasons[0]
	if len(text) > 400 {
		text = strings.ToValidUTF8(text[:400], "") + "..."
	}
	if len(reasons) > 1 {
		text += " and " + strconv.Itoa(len(reasons)-1) + " more"
	}
	return text
}

// checkUnits lists every unit of the recomputed plan without a counted pass and returns how many
// have one (RVE-V1-002).
func (s *reviewState) checkUnits() int {
	passed := 0
	for _, unit := range s.manifest.Units {
		reason, evidence := s.evidence.coverage(unit)
		if reason == "" {
			passed++
			continue
		}
		subject := unit.Unit
		if unit.Slice != sessiontest.SliceWhole {
			subject = unit.Key()
		}
		s.finding(reviewcheck.FindingSelectedNotRun, subject, reason, evidence)
	}
	return passed
}

// untested names what of the change the plan runs no test for: each language the repository declares
// to have no suite, and each other changed unit without a test. That is what the plan says and does
// not block the verdict; the body states it, so that CLEAN is not silent about it (RVE-V1-007).
func untested(noSuite []string, uncovered []affected.Unknown, declared sessiontest.Declared) string {
	languages, units := []string{}, []string{}
	for _, entry := range noSuite {
		language, _, _ := strings.Cut(entry, ":")
		languages = append(languages, language)
	}
	for _, gap := range uncovered {
		language, _, _ := strings.Cut(gap.Detail, ":")
		if entry, ok := declared.Command(language); ok && entry.None != "" {
			languages = append(languages, language)
		} else {
			units = append(units, gap.Detail)
		}
	}
	text := ""
	if len(languages) != 0 {
		slices.Sort(languages)
		text = "; no-suite: " + strings.Join(slices.Compact(languages), ", ")
	}
	if len(units) != 0 {
		text += "; no-test: " + firstReason(units)
	}
	return text
}

// checkPlan states whether the recomputed plan bounds the answer (RVE-V1-007). A plan of the full
// set does so only when every unit of that set passed. untested is said with either answer.
func (s *reviewState) checkPlan(planError string, freshness binaryFreshness, passed int, untested string) error {
	hidden, err := reviewHiddenPaths(s.ctx, s.git, s.in.Root)
	if err != nil {
		return err
	}
	missing := func(reason string) {
		s.input(reviewcheck.InputPlan, reviewcheck.StateNotObserved, reason+untested)
	}
	switch m := s.manifest; {
	case planError != "":
		missing("plan-error: " + planError)
	case freshness.Code != "":
		missing(freshness.Code)
	case hidden:
		missing("hidden-worktree-state: a path is marked assume-unchanged or skip-worktree")
	case len(m.Incomplete) != 0:
		missing("plan-incomplete: " + firstReason(m.Incomplete))
	case len(m.Excluded) != 0:
		missing("units-excluded: " + firstReason(m.Excluded))
	case (m.Scope == sessiontest.ScopeFull || m.KillSwitch != "") && passed != len(m.Units):
		missing("full-set-not-covered: " + cmp.Or(m.Reason, m.KillSwitch))
	case m.Scope != sessiontest.ScopeFull && m.Scope != sessiontest.ScopeNarrowed && m.Scope != sessiontest.ScopeNothing:
		missing("plan-scope-unknown")
	default:
		s.input(reviewcheck.InputPlan, reviewcheck.StateObserved, m.Scope+untested)
	}
	return nil
}

// reviewHiddenPaths reports whether the index hides a worktree path from Git's status.
func reviewHiddenPaths(ctx context.Context, git, root string) (bool, error) {
	raw, err := hermeticGitCommand(ctx, git, root, "ls-files", "-v", "-z").Output()
	if err != nil {
		return false, err
	}
	for line := range bytes.SplitSeq(raw, []byte{0}) {
		if len(line) != 0 && (line[0] == 'S' || 'a' <= line[0] && line[0] <= 'z') {
			return true, nil
		}
	}
	return false, nil
}

// reviewInputError refuses one named input.
func reviewInputError(flag, name, message string) error {
	return &gokernel.Error{Code: reviewInputInvalid, Message: flag + " " + name + ": " + message}
}

// checkDocs lists the stale documents of a saved docs check of this revision (RVE-V1-005). It runs
// no docs check.
func (s *reviewState) checkDocs() error {
	if s.in.DocsCheck == "" {
		s.input(reviewcheck.InputDocs, reviewcheck.StateNotObserved, "not-requested")
		return nil
	}
	name := s.in.DocsCheck
	raw, err := flowdocs.ReadFile(s.in.file(name))
	if errors.Is(err, fs.ErrNotExist) {
		return reviewInputError("--docs-check", name, "does not exist")
	}
	if err != nil {
		return reviewInputError("--docs-check", name, err.Error())
	}
	var check flowdocs.Check
	if err := jsonv2.Unmarshal(raw, &check, jsonv2.RejectUnknownMembers(true)); err != nil {
		return reviewInputError("--docs-check", name, "not a docs check: "+err.Error())
	}
	encoded, err := flowdocs.Encode(check)
	if err != nil || !bytes.Equal(append(encoded, '\n'), raw) || check.Target.Revision == "" {
		return reviewInputError("--docs-check", name, "not a docs check as corvint docs check prints it")
	}
	input := reviewcheck.Input{Kind: reviewcheck.InputDocs, Path: name, State: reviewcheck.StateObserved}
	if check.Target.Revision != s.source.Head {
		input.State, input.Reason = reviewcheck.StateNotObserved, "revision-mismatch"
		s.inputs = append(s.inputs, input)
		return nil
	}
	if check.Output != flowdocs.OutputChecked {
		input.Reason = "output-not-checked"
	}
	s.inputs = append(s.inputs, input)
	for _, page := range check.OutputDifferences {
		s.finding(reviewcheck.FindingStaleDocs, page, "output-differs", name)
	}
	for _, binding := range check.Bindings {
		if binding.State != "fresh" {
			s.finding(reviewcheck.FindingStaleDocs, binding.ID, strings.TrimSpace(binding.State+" "+singleLine(binding.Reason)), name)
		}
	}
	return nil
}

// checkTicket lists the ticket's criteria without evidence (RVE-V1-006). A corvint-tasks ticket
// records evidence for the ticket and not for one criterion, so only a statement that names a
// criterion's number is taken for that criterion, and the input is never OBSERVED: whether the
// statement is true is not read. Either way the verdict cannot be CLEAN.
func (s *reviewState) checkTicket() error {
	if s.in.Ticket == "" {
		return nil
	}
	relative := filepath.ToSlash(filepath.Join(".taskman", "tickets", s.in.Ticket+".json"))
	missing := func(reason string) {
		s.inputs = append(s.inputs, reviewcheck.Input{Kind: reviewcheck.InputCriteria, Path: relative, State: reviewcheck.StateNotObserved, Reason: reason})
	}
	raw, err := readBoundedFile(filepath.Join(s.in.Root, filepath.FromSlash(relative)), maxReviewTicketBytes)
	if errors.Is(err, fs.ErrNotExist) {
		// The store is untracked, so a linked worktree has it in the main checkout only.
		if main := s.mainCheckout(); main != "" {
			raw, err = readBoundedFile(filepath.Join(main, filepath.FromSlash(relative)), maxReviewTicketBytes)
		}
	}
	if errors.Is(err, fs.ErrNotExist) {
		missing("ticket-not-found")
		return nil
	}
	if err != nil {
		return reviewInputError("--ticket", s.in.Ticket, "its record cannot be read")
	}
	var ticket struct {
		TicketID           string   `json:"ticketId"`
		AcceptanceRevision string   `json:"acceptanceRevision"`
		AcceptanceCriteria []string `json:"acceptanceCriteria"`
		AttachedEvidence   []struct {
			AcceptanceRevision string   `json:"acceptanceRevision"`
			Evidence           []string `json:"evidence"`
		} `json:"attachedEvidence"`
	}
	if err := json.Unmarshal(raw, &ticket); err != nil || ticket.AcceptanceRevision == "" || !strings.HasSuffix(":"+ticket.TicketID, ":"+s.in.Ticket) {
		return reviewInputError("--ticket", s.in.Ticket, "its record is not a ticket")
	}
	if len(ticket.AcceptanceCriteria) == 0 {
		missing("no-criteria")
		return nil
	}
	statements := []string{}
	for _, row := range ticket.AttachedEvidence {
		if row.AcceptanceRevision == ticket.AcceptanceRevision {
			statements = append(statements, row.Evidence...)
		}
	}
	reason := "no-evidence"
	if len(statements) == 0 {
		missing("no-criterion-evidence")
	} else {
		reason = "evidence-not-per-criterion"
		missing(reason)
	}
	named := map[string]bool{}
	for _, statement := range statements {
		for _, match := range reviewCriterion.FindAllStringSubmatch(statement, -1) {
			named[match[1]] = true
		}
	}
	for i := range ticket.AcceptanceCriteria {
		if !named[strconv.Itoa(i+1)] {
			s.finding(reviewcheck.FindingCriterion, fmt.Sprintf("%s criterion %d at acceptance revision %s", s.in.Ticket, i+1, ticket.AcceptanceRevision), reason, "")
		}
	}
	return nil
}

// reviewCriterion reads the criterion an evidence statement names, counted from one.
var reviewCriterion = regexp.MustCompile(`(?i)\bcriterion[ #:-]*([1-9][0-9]*)\b`)

// mainCheckout is the checkout that holds the repository's Git directory, "" when there is none.
func (s *reviewState) mainCheckout() string {
	raw, err := hermeticGitCommand(s.ctx, s.git, s.in.Root, "rev-parse", "--path-format=absolute", "--git-common-dir").Output()
	common := strings.TrimSuffix(string(raw), "\n")
	if err != nil || filepath.Base(common) != ".git" {
		return ""
	}
	return filepath.Dir(common)
}

// e2eReason names an E2E plan that is not bounded.
func e2eReason(plan *affected.E2EPlan) string {
	reason := "e2e-plan-" + strings.ToLower(plan.Scope)
	if len(plan.Unknown) != 0 {
		reason += ": " + plan.Unknown[0].Reason
	}
	return reason
}
