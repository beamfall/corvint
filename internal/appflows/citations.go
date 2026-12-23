// SPDX-License-Identifier: Apache-2.0
package appflows

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// CitationUnknown is the reason for a citation that names no flow or variation.
const CitationUnknown = "flow-citation-unknown"

// CitationRefusal says why one ticket's flow citations do not hold (TIN-V1-007).
type CitationRefusal struct {
	// Reason is CitationUnknown, E2E_FLOWS_INVALID or the declaration refusal's reason.
	Reason, Ticket string
	// ID is the first citation that does not resolve; empty when the declaration itself is refused.
	ID, Message string
}

func (r *CitationRefusal) Error() string {
	if r.ID == "" {
		return fmt.Sprintf("%s: ticket %s: %s", r.Reason, r.Ticket, r.Message)
	}
	return fmt.Sprintf("%s: ticket %s cites %s: %s", r.Reason, r.Ticket, r.ID, r.Message)
}

// ResolveCitations checks each citation of ticket, FLOW or FLOW/VARIATION, against the flows that
// .corvint/flows.json declares at commit (TIN-V1-007). It reads committed objects only, never the
// working tree. A retired ID is unknown. Any other failure to read is an error, never a pass.
func ResolveCitations(ctx context.Context, root, ticket, commit string, citations []string) error {
	if ticket == "" || len(citations) == 0 {
		return errors.New("a citation check needs a ticket ID and at least one citation")
	}
	rev, err := ResolveRevision(ctx, root, commit)
	if err != nil {
		return err
	}
	declared, err := citedDeclaration(ctx, root, rev, ticket)
	if err != nil {
		return err
	}
	set, err := LoadIntentsAt(ctx, root, declared.Dir, rev)
	if err != nil {
		return err
	}
	known := map[string]bool{}
	for _, flow := range set.Flows {
		known[flow.FlowID] = true
		for _, v := range flow.Variations {
			known[flow.FlowID+"/"+v.VariationID] = true
		}
	}
	for _, id := range citations {
		if !known[id] {
			return &CitationRefusal{Reason: CitationUnknown, Ticket: ticket, ID: id, Message: "no such flow or variation at " + rev}
		}
	}
	return nil
}

// citedDeclaration reads the flows declaration at rev and refuses a commit that also holds the older
// binding file.
func citedDeclaration(ctx context.Context, root, rev, ticket string) (*FlowsDeclaration, error) {
	refuse := func(reason, message string) error {
		return &CitationRefusal{Reason: reason, Ticket: ticket, Message: message}
	}
	out, err := git(ctx, root, "--literal-pathspecs", "ls-tree", "--name-only", "--full-tree", rev, "--", FlowsDeclarationPath, E2EFlowsPath)
	if err != nil {
		return nil, err
	}
	present := strings.Fields(string(out))
	if len(present) == 2 {
		return nil, refuse(affected.UnknownE2EFlowsInvalid, FlowsDeclarationPath+" and "+E2EFlowsPath+" both exist at "+rev)
	}
	if len(present) == 0 || present[0] != FlowsDeclarationPath {
		return nil, refuse(affected.UnknownFlowsDeclarationInvalid, FlowsDeclarationPath+" is absent at "+rev)
	}
	entries, err := flowTree(ctx, root, rev, path.Dir(FlowsDeclarationPath))
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if e.name != path.Base(FlowsDeclarationPath) {
			continue
		}
		raw, err := committedBlob(ctx, root, e)
		if err != nil {
			return nil, err
		}
		declared, err := decodeFlowsDeclaration(raw)
		if refusal := AsFlowsRefusal(err); refusal != nil {
			return nil, refuse(refusal.Reason, refusal.Error())
		}
		return declared, err
	}
	return nil, errors.New(FlowsDeclarationPath + " is unreadable at " + rev)
}
