// SPDX-License-Identifier: Apache-2.0

package agenthook

import "github.com/Beamfall/corvint/internal/runevidence"

// The reason codes a hook prints after "UNKNOWN, run all" (AGT-V1-004,
// AGT-V1-013) or as the reason no receipt counts (AGT-V1-014). A code of the affected
// planner or of CORVINT_SELECTION may appear in the same place; those keep the names
// their own commands give them.
const (
	ReasonPayloadTooLarge     = "payload-too-large"
	ReasonPayloadInvalid      = "payload-invalid"
	ReasonPayloadUnrecognized = "payload-unrecognized"
	ReasonPayloadNoSession    = "payload-session-missing"
	ReasonTimeout             = "timeout"
	ReasonInternalError       = "internal-error"
	ReasonStateUnavailable    = "session-state-unavailable"
	ReasonPathsIncomplete     = "recorded-paths-incomplete"
	ReasonPathOutsideDiff     = "recorded-path-outside-diff"
	ReasonNoStartCommit       = "no-start-commit"
	ReasonStartUnavailable    = "start-commit-unavailable"
	ReasonUnbornHead          = "unborn-head"
	ReasonRepository          = "repository-unavailable"
	ReasonPlanFailed          = "plan-failed"
	ReasonPlanInvalid         = "plan-invalid"
	ReasonSelectionUnknown    = "kill-switch-value-unknown"
	ReasonOutputWithheld      = "output-withheld"

	ReasonReceiptsNotAccountable = "receipts-not-accountable"
	ReasonReceiptsUnreadable     = "receipts-unreadable"
	ReasonReceiptOtherTool       = "receipt-other-tool"
	ReasonRunEvidenceCorrupt     = runevidence.ReasonCorrupt
)

var reasons = []struct{ Code, Meaning string }{
	{ReasonSelectionUnknown, "CORVINT_SELECTION holds a value this build does not know; the report names it"},
	{ReasonInternalError, "the hook failed inside; no selection was made"},
	{ReasonNoStartCommit, "the session has no recorded start commit, so its changes have no base"},
	{ReasonOutputWithheld, "the report matched the secret screen and was withheld"},
	{ReasonPayloadInvalid, "the host payload is not one JSON object"},
	{ReasonPayloadNoSession, "the host payload names no session"},
	{ReasonPayloadTooLarge, "the host payload is larger than the hook reads"},
	{ReasonPayloadUnrecognized, "the host payload does not have its documented shape"},
	{ReasonPlanFailed, "corvint affected failed without a code of its own"},
	{ReasonPlanInvalid, "corvint affected returned a plan this build cannot read"},
	{ReasonPathOutsideDiff, "a recorded edit is outside what the Git diff shows, so the plan may miss it"},
	{ReasonPathsIncomplete, "not every edited path could be recorded"},
	{ReasonReceiptOtherTool, "a run names another corvint build or command, or none, so its passes do not count"},
	{ReasonReceiptsNotAccountable, "the working tree has files no receipt covers: a submodule, a nested repository or hidden index entries"},
	{ReasonReceiptsUnreadable, "the stored receipts could not be read or checked"},
	{ReasonRepository, "the repository could not be read"},
	{ReasonRunEvidenceCorrupt, "a stored run record cannot be read, so the tests it may hold count as open"},
	{ReasonStateUnavailable, "the session state could not be read or written"},
	{ReasonStartUnavailable, "the session's start commit is no longer in the repository"},
	{ReasonTimeout, "the time budget of the event ran out"},
	{ReasonUnbornHead, "the repository has no commit yet"},
}

// meaning is the sentence the manifest gives for code.
func meaning(code string) string {
	for _, reason := range reasons {
		if reason.Code == code {
			return reason.Meaning
		}
	}
	return "the receipts could not be used"
}
