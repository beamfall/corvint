package doccorpus

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Beamfall/corvint/internal/cem/wire"
)

const (
	// revisionUndeclaredCode refuses an anchor at a revision the manifest declares nowhere
	// (DCP-V1-850).
	revisionUndeclaredCode = "corpus-revision-undeclared"
	// repositoryUnsupported is the reason token that opens a corpus-refused message about evidence
	// in a declared additional repository its reader does not span (DCP-V1-851).
	repositoryUnsupported = "repository-unsupported"
	// pathAmbiguousCode refuses a get path that several subjects of one repository are anchored
	// at (DCP-V1-853).
	pathAmbiguousCode = "corpus-path-ambiguous"
)

// declaresRevision reports whether the manifest pins revision in any repository: the primary
// revision, an additional repository's pinned revisions, or a scope or input revision.
func (m Manifest) declaresRevision(revision string) bool {
	if revision == m.Repository.Revision {
		return true
	}
	if _, ok := m.additionalRepository(revision); ok {
		return true
	}
	return slices.ContainsFunc(m.Scopes, func(s Scope) bool { return s.Revision == revision }) ||
		slices.ContainsFunc(m.Inputs, func(in Input) bool { return in.Revision == revision })
}

// undeclaredRevision refuses an anchor at a revision the manifest declares nowhere, naming the
// repository and revision it gave (DCP-V1-850). A malformed identity is left to the caller's own
// refusal, so its text is never echoed.
func (c *compiler) undeclaredRevision(a Anchor) error {
	if _, pinned := c.sources[inputKey(a.Revision, a.Path)]; pinned {
		return nil
	}
	if !wire.IsGitOid(a.Repository) || !wire.IsGitOid(a.Revision) || !validPath(a.Path) || c.manifest.declaresRevision(a.Revision) {
		return nil
	}
	return &Error{Code: revisionUndeclaredCode, Message: fmt.Sprintf("anchor at %s names repository %s at revision %s, which the manifest does not declare", boundedText(a.Path, 256), a.Repository, a.Revision)}
}

func unsupportedRepository(what, id, revision, reason string) string {
	return fmt.Sprintf("%s: %s not support additional repository %s at revision %s: %s", repositoryUnsupported, what, id, revision, reason)
}

// primaryOnlyAnchor refuses an anchor naming a declared additional repository where only the
// primary repository is read (DCP-V1-851).
func (c *compiler) primaryOnlyAnchor(what string, a Anchor) error {
	if a.Repository == c.manifest.Repository.ID || !c.manifest.declaresRepository(a.Repository) || !wire.IsGitOid(a.Revision) {
		return nil
	}
	return fail(unsupportedRepository(what+" anchors do", a.Repository, a.Revision, "only the primary repository is read"))
}

// unsupportedNativeInput refuses a native input in a declared additional repository that the
// native provider does not read; any other revision is left to the caller (DCP-V1-851).
func (m Manifest) unsupportedNativeInput(revision string) error {
	r, ok := m.additionalRepository(revision)
	if !ok || m.nativeRevision(revision) {
		return nil
	}
	reason := "only its declared revision is read"
	if r.Alias == "" {
		reason = "it declares no workspace alias"
	}
	return fail(unsupportedRepository("native inputs do", r.ID, revision, reason))
}

// noRecordID stands for the ID of a path no record answers. No record can have it (identifier), so
// a request that carries it matches nothing, and it never reaches a receipt.
const noRecordID = "\x00"

// getPathID resolves path in repository to the one subject get returns (DCP-V1-853): the native
// file subject when the corpus holds it, else the single subject anchored at the path in that
// repository. No subject resolves to the native ID, or to none where native inputs do not reach
// or the native ID is another file's.
func getPathID(a *Artifact, repository, path string) (string, error) {
	native, err := a.Manifest.nativeFileID(repository, path)
	if err != nil || a.nativeIDElsewhere(native, repository, path) {
		native = ""
	}
	anchored := []string{}
	for _, s := range a.Subjects {
		if !anchoredAt(s, repository, path) {
			continue
		}
		if native != "" && s.ID == native {
			return native, nil
		}
		anchored = append(anchored, s.ID)
	}
	switch len(anchored) {
	case 0:
		return native, nil
	case 1:
		return anchored[0], nil
	}
	slices.Sort(anchored)
	shown := anchored[:min(len(anchored), 8)]
	return "", &Error{Code: pathAmbiguousCode, Message: fmt.Sprintf("%d subjects are anchored at %s in repository %s; get one by id: %s", len(anchored), boundedText(path, 256), repository, strings.Join(shown, ", "))}
}

// anchoredAt reports whether s has an anchor at exactly path in repository.
func anchoredAt(s Subject, repository, path string) bool {
	return slices.ContainsFunc(s.Evidence.Anchors, func(x Anchor) bool { return x.Path == path && x.Repository == repository })
}

// nativeIDElsewhere reports whether id, the native file ID spelled for path in repository, is
// another file's (DCP-V1-853). A colon in a path makes that possible: "e2e:a.md" in the primary
// repository and "a.md" in the repository aliased e2e spell one ID, and "a.md:excerpt" spells the
// ID of a claim of "a.md". A build refuses both files together, so at most one owns the ID.
func (a *Artifact) nativeIDElsewhere(id, repository, path string) bool {
	for _, s := range a.Subjects {
		if s.ID == id {
			return !anchoredAt(s, repository, path)
		}
	}
	if slices.ContainsFunc(a.Claims, func(c Claim) bool { return c.ID == id }) {
		return true
	}
	// A file without a subject still has gaps under its ID.
	elsewhere := false
	pinned := func(provider, revision, p string) bool {
		if provider+":file:"+a.Manifest.nativeQualifier(revision)+p != id {
			return false
		}
		owner, _ := a.Manifest.revisionRepository("", revision)
		elsewhere = elsewhere || p != path || owner != repository
		return p == path && owner == repository
	}
	for _, in := range a.Manifest.Inputs {
		if pinned(in.Provider, in.Revision, in.Path) {
			return false
		}
	}
	for _, in := range a.Manifest.OverBoundInputs {
		if pinned(in.Provider, in.Revision, in.Path) {
			return false
		}
	}
	return elsewhere
}
