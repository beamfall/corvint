package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/doccorpus"
	"github.com/Beamfall/corvint/internal/lineanchor"
	"github.com/Beamfall/corvint/internal/mcp/protocol"
	"github.com/Beamfall/corvint/internal/repoenvelope"
)

// The RCF-V1-007 frozen query set and its committed digest.
const (
	rcfQuerySetPath    = "testdata/rcf-v1-qualification/queries.json"
	rcfQuerySetDigest  = "testdata/rcf-v1-qualification/queries.sha256"
	rcfQuerySetSchema  = "corvint-rcf-qualification-queries/1"
	rcfReportSchema    = "corvint-rcf-qualification-report/1"
	rcfQualifyEnv      = "CORVINT_RCF_QUALIFY"
	rcfDigestOnly      = "digest-only"
	rcfMaxQueryBytes   = 1024
	rcfQueriesPerRepo  = 25
	rcfRepositoryCount = 3
)

type rcfQuerySet struct {
	Schema       string          `json:"schema"`
	Requirement  string          `json:"requirement"`
	Frozen       string          `json:"frozen"`
	Limit        int             `json:"limit"`
	Repositories []rcfRepository `json:"repositories"`
}

type rcfRepository struct {
	Name     string     `json:"name"`
	URL      string     `json:"url"`
	Commit   string     `json:"commit"`
	Evidence string     `json:"evidence"`
	Scopes   []string   `json:"scopes"`
	Queries  []rcfQuery `json:"queries"`
}

type rcfQuery struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Query string `json:"query"`
	// docs is the DTP-V1-003 query this one asks; nil for an RCF-V1-007 search.
	docs *dtpQuery
}

// surfaces returns the query's CLI verb, which is also its receipt's operation,
// and flags, and its MCP tool and arguments.
func (q rcfQuery) surfaces(limit int) (verb string, flags []string, tool string, arguments map[string]any, err error) {
	if q.docs == nil {
		return "search", []string{"--query", q.Query}, "corvint.docs_search", map[string]any{"query": q.Query, "limit": limit, "receipt": "full"}, nil
	}
	input, value, err := q.docs.input()
	if err != nil {
		return "", nil, "", nil, err
	}
	return dtpOperations[q.docs.Tool].verb, []string{"--" + input, value}, q.docs.Tool, map[string]any{input: value, "limit": limit}, nil
}

// rcfAnswer is one query's raw output on each surface: the CLI's stdout and
// exit code, and the tool's response line of `corvint-docs mcp`.
type rcfAnswer struct {
	CLI      []byte
	CLICode  int
	MCPFrame []byte
}

// rcfFailure names a failed query and, for a passage failure, the passage.
// A digest-only repository names the passage by digest, never by path.
type rcfFailure struct {
	Query   string `json:"query"`
	Passage string `json:"passage,omitempty"`
	Reason  string `json:"reason"`
}

// rcfRecord is the digest-and-count evidence one query leaves in the report.
type rcfRecord struct {
	Query        string `json:"query"`
	RecordSHA256 string `json:"record_sha256"`
	Results      int    `json:"results"`
	Passages     int    `json:"passages"`
}

type rcfRepositoryReport struct {
	Name             string       `json:"name"`
	Commit           string       `json:"commit"`
	Evidence         string       `json:"evidence"`
	Verdict          string       `json:"verdict"`
	Reason           string       `json:"reason,omitempty"`
	ArtifactSHA256   string       `json:"artifact_sha256,omitempty"`
	StatusBefore     string       `json:"status_before_sha256,omitempty"`
	StatusAfter      string       `json:"status_after_sha256,omitempty"`
	Queries          int          `json:"queries"`
	PassagesVerified int          `json:"passages_verified"`
	Unverified       int          `json:"unverified"`
	Failures         []rcfFailure `json:"failures"`
	Records          []rcfRecord  `json:"records"`
}

type rcfReport struct {
	Schema         string                `json:"schema"`
	QuerySetSHA256 string                `json:"query_set_sha256"`
	Verdict        string                `json:"verdict"`
	Repositories   []rcfRepositoryReport `json:"repositories"`
}

// rcfLoadQuerySet reads the committed query set and checks it against its
// committed digest (RCF-V1-007), returning the set and the digest.
func rcfLoadQuerySet(t *testing.T) (rcfQuerySet, string) {
	t.Helper()
	raw, err := os.ReadFile(rcfQuerySetPath)
	if err != nil {
		t.Fatal(err)
	}
	pinned, err := os.ReadFile(rcfQuerySetDigest)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	digest := hex.EncodeToString(sum[:])
	if want := digest + "  queries.json\n"; string(pinned) != want {
		t.Fatalf("RCF-V1-007: query set digest %s does not match %s %q; an edit starts a new set", digest, rcfQuerySetDigest, pinned)
	}
	var set rcfQuerySet
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&set); err != nil {
		t.Fatal(err)
	}
	return set, digest
}

// RCF-V1-007: the committed query set matches its digest, holds 25 queries
// for each of Corvint, Beamfall and one public proof-set repository, pins
// each to a full commit, and mixes file, symbol and prose queries, each
// within the docs_search query bound.
func TestRCFV1007FrozenQuerySet(t *testing.T) {
	set, _ := rcfLoadQuerySet(t)
	if set.Schema != rcfQuerySetSchema || set.Requirement != "RCF-V1-007" || set.Limit < 1 || set.Limit > doccorpus.MaxResults {
		t.Fatalf("RCF-V1-007: header %+v", set)
	}
	names := []string{}
	ids := map[string]bool{}
	for _, repo := range set.Repositories {
		names = append(names, repo.Name)
		if len(repo.Commit) != 40 || strings.Trim(repo.Commit, "0123456789abcdef") != "" {
			t.Errorf("RCF-V1-007: %s is not pinned to a full commit: %q", repo.Name, repo.Commit)
		}
		if repo.URL == "" || len(repo.Scopes) == 0 || (repo.Evidence != "full" && repo.Evidence != rcfDigestOnly) {
			t.Errorf("RCF-V1-007: %s header %+v", repo.Name, repo)
		}
		if len(repo.Queries) != rcfQueriesPerRepo {
			t.Errorf("RCF-V1-007: %s has %d queries, want %d", repo.Name, len(repo.Queries), rcfQueriesPerRepo)
		}
		kinds := map[string]int{}
		for _, q := range repo.Queries {
			kinds[q.Kind]++
			if ids[q.ID] || !strings.HasPrefix(q.ID, repo.Name+"-") {
				t.Errorf("RCF-V1-007: query id %q duplicated or outside %s", q.ID, repo.Name)
			}
			ids[q.ID] = true
			if strings.TrimSpace(q.Query) == "" || len(q.Query) > rcfMaxQueryBytes {
				t.Errorf("RCF-V1-007: %s query outside the bound", q.ID)
			}
		}
		for _, kind := range []string{"file", "symbol", "prose"} {
			if kinds[kind] < rcfQueriesPerRepo/4 {
				t.Errorf("RCF-V1-007: %s has %d %s queries", repo.Name, kinds[kind], kind)
			}
		}
		if len(kinds) != 3 {
			t.Errorf("RCF-V1-007: %s query kinds %v", repo.Name, kinds)
		}
	}
	if !slices.Equal(names, []string{"corvint", "beamfall", "vue"}) {
		t.Fatalf("RCF-V1-007: repositories %v", names)
	}
	if set.Repositories[1].Evidence != rcfDigestOnly {
		t.Fatal("RCF-V1-008: Beamfall evidence must be digest-only")
	}
}

// rcfCollect asks every query on both surfaces against one corpus artifact:
// the CLI `docs corpus` verb in process, and its MCP tool on one real
// `corvint-docs mcp` session in a child of this test binary. It leaves out a
// query that names no covered tool; rcfCheck fails it.
func rcfCollect(t *testing.T, root, artifact string, limit int, queries []rcfQuery) (map[string]rcfAnswer, error) {
	t.Helper()
	answers := map[string]rcfAnswer{}
	requests := []string{}
	for i, q := range queries {
		verb, flags, tool, input, err := q.surfaces(limit)
		if err != nil {
			continue
		}
		code, out, _ := corpusCLI(t, root, slices.Concat([]string{"docs", "corpus", verb, "--artifact", artifact}, flags, []string{"--limit", strconv.Itoa(limit)})...)
		answers[q.ID] = rcfAnswer{CLI: []byte(out), CLICode: code}
		arguments, err := json.Marshal(input)
		if err != nil {
			return nil, err
		}
		requests = append(requests, fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, i+1, tool, arguments))
	}
	frames, err := rcfMCPSession(root, artifact, requests)
	if err != nil {
		return nil, err
	}
	for i, q := range queries {
		a := answers[q.ID]
		a.MCPFrame = frames[strconv.Itoa(i+1)]
		answers[q.ID] = a
	}
	return answers, nil
}

// rcfMCPSession runs one `corvint-docs mcp` session (the TestMTTV1004DocsMCPHelper
// child) and returns each response line by its request id, unparsed.
func rcfMCPSession(root, artifact string, requests []string) (map[string][]byte, error) {
	binary, err := os.Executable()
	if err != nil {
		return nil, err
	}
	lines := append([]string{
		`{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"rcf","version":"1"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
	}, requests...)
	child := exec.Command(binary, "-test.run=^TestMTTV1004DocsMCPHelper$", "--", "--mtt-docs-mcp", "--root", root, "--corpus-artifact", artifact)
	child.Stdin = strings.NewReader(strings.Join(lines, "\n") + "\n")
	var stdout, stderr bytes.Buffer
	child.Stdout, child.Stderr = &stdout, &stderr
	if err := child.Run(); err != nil {
		return nil, fmt.Errorf("corvint-docs mcp: %v: %s", err, stderr.Bytes())
	}
	frames := map[string][]byte{}
	scanner := bufio.NewScanner(&stdout)
	scanner.Buffer(nil, 4*protocol.MaxMessageBytes)
	for scanner.Scan() {
		var head struct {
			ID jsontext.Value `json:"id"`
		}
		line := slices.Clone(scanner.Bytes())
		if err := json.Unmarshal(line, &head); err != nil {
			return nil, err
		}
		frames[string(head.ID)] = line
	}
	return frames, scanner.Err()
}

// rcfCanonical is the RFC 8785 canonical form of one JSON value.
func rcfCanonical(raw []byte) ([]byte, error) {
	value := jsontext.Value(slices.Clone(bytes.TrimSpace(raw)))
	if err := value.Canonicalize(); err != nil {
		return nil, err
	}
	return value, nil
}

// rcfVerifier checks passages against the repository's pinned Git objects,
// reading each tree entry and blob once.
type rcfVerifier struct {
	root    string
	entries map[string]string
	blobs   map[string][]byte
}

func (v *rcfVerifier) git(args ...string) ([]byte, error) {
	command := exec.Command("git", append([]string{"-C", v.root}, args...)...)
	command.Env = fixtureGitEnvironment()
	return command.Output()
}

// verify returns "" when the anchor's blob is the one its revision holds at
// its path, its whole-file digest matches, and its line span's digest
// matches; otherwise it returns why not.
func (v *rcfVerifier) verify(a lineanchor.Anchor) string {
	if a.Revision == "" || a.Path == "" || a.Blob == "" || a.SHA256 == "" {
		return "passage is not pinned to a revision, path, blob and digest"
	}
	key := a.Revision + ":" + a.Path
	blob, ok := v.entries[key]
	if !ok {
		out, err := v.git("rev-parse", "--verify", "--quiet", key)
		blob = strings.TrimSpace(string(out))
		if err != nil {
			blob = ""
		}
		v.entries[key] = blob
	}
	if blob != a.Blob {
		return "blob is not the one the pinned revision holds at the path"
	}
	data, ok := v.blobs[blob]
	if !ok {
		out, err := v.git("cat-file", "blob", blob)
		if err != nil {
			return "pinned blob cannot be read"
		}
		data = out
		v.blobs[blob] = data
	}
	if doccorpus.Digest(data) != a.SHA256 {
		return "blob digest does not match"
	}
	if a.SpanSHA256 == "" {
		return "line span digest is missing"
	}
	span, ok := v.span(a)
	if !ok {
		return "line span is outside the pinned blob"
	}
	if len(bytes.TrimSpace(span)) == 0 || len(span) > lineanchor.MaxSpanBytes {
		return "line span is empty or exceeds the excerpt bound"
	}
	if doccorpus.Digest(span) != a.SpanSHA256 {
		return "line span digest does not match the pinned blob"
	}
	return ""
}

// span returns the lines the anchor names in its blob, once that blob is read.
func (v *rcfVerifier) span(a lineanchor.Anchor) ([]byte, bool) {
	lines := bytes.SplitAfter(v.blobs[a.Blob], []byte("\n"))
	if len(lines) > 0 && len(lines[len(lines)-1]) == 0 {
		lines = lines[:len(lines)-1]
	}
	if a.Start < 1 || a.End < a.Start || a.End > len(lines) {
		return nil, false
	}
	return bytes.Join(lines[a.Start-1:a.End], nil), true
}

// rcfSearchReceipt is the closed allowlist for the qualification's plain
// search requests (no include=claims or other operation). Dynamic results
// must be Subjects. Unknown fields and forms fail qualification, even when
// all three receipt copies agree. Extending the allowed forms requires
// extending their passage verification here as well.
type rcfSearchReceipt struct {
	Envelope       *doccorpus.TrustEnvelope                   `json:"trust_envelope,omitempty"`
	Meaning        string                                     `json:"meaning,omitempty"`
	Offset         int                                        `json:"offset,omitempty"`
	NextOffset     *int                                       `json:"next_offset,omitempty"`
	Details        map[string]doccorpus.RecordDetails         `json:"details,omitempty"`
	Schema         string                                     `json:"schema"`
	Operation      string                                     `json:"operation"`
	ArtifactSHA256 string                                     `json:"artifact_sha256"`
	Repository     doccorpus.Repository                       `json:"repository"`
	Tree           string                                     `json:"tree"`
	Trust          string                                     `json:"trust"`
	Freshness      string                                     `json:"freshness"`
	State          string                                     `json:"state"`
	Miss           string                                     `json:"miss"`
	Results        []doccorpus.Subject                        `json:"results"`
	Citations      []lineanchor.Anchor                        `json:"citations"`
	Capabilities   []doccorpus.Capability                     `json:"capabilities"`
	Limitations    []string                                   `json:"limitations"`
	Omitted        int                                        `json:"omitted"`
	SymbolAnchors  []doccorpus.SymbolAnchorCheck              `json:"symbol_anchors,omitempty"`
	TextOrigins    map[string]map[string]doccorpus.TextOrigin `json:"text_origins,omitempty"`
	ResultRanks    map[string]doccorpus.ResultRank            `json:"result_ranks,omitempty"`
	UnmatchedTerms []string                                   `json:"unmatched_terms,omitempty"`
	SearchQuality  *doccorpus.SearchQuality                   `json:"search_quality,omitempty"`
}

// rcfAnchors verifies the closed receipt shape before enumerating every
// passage-bearing field, including live symbol locations.
func rcfAnchors(raw []byte, out *[]lineanchor.Anchor) error {
	var receipt rcfSearchReceipt
	if err := jsonv2.Unmarshal(raw, &receipt, jsonv2.RejectUnknownMembers(true)); err != nil {
		return err
	}
	if receipt.Schema != doccorpus.ReceiptSchema {
		return fmt.Errorf("unsupported receipt schema")
	}
	*out = append(*out, receipt.Citations...)
	for _, result := range receipt.Results {
		if result.ID == "" || result.Kind == "" {
			return fmt.Errorf("unsupported search result")
		}
		*out = append(*out, result.Evidence.Anchors...)
	}
	*out = append(*out, rcfSharedAnchors(receipt.ResultRanks, receipt.Envelope, receipt.SymbolAnchors)...)
	return nil
}

// rcfSharedAnchors is every passage a receipt of any operation holds outside
// its citations and results.
func rcfSharedAnchors(ranks map[string]doccorpus.ResultRank, envelope *doccorpus.TrustEnvelope, symbols []doccorpus.SymbolAnchorCheck) []lineanchor.Anchor {
	var out []lineanchor.Anchor
	for _, rank := range ranks {
		if rank.MatchAnchor != nil {
			out = append(out, *rank.MatchAnchor)
		}
	}
	if envelope != nil {
		for _, citation := range envelope.Citations {
			out = append(out, citation.Anchor)
		}
	}
	for _, symbol := range symbols {
		if live := symbol.Live; live != nil {
			out = append(out, lineanchor.Anchor{
				Revision: live.Revision, Path: live.Path, Blob: live.Blob,
				SHA256: live.SHA256, Start: live.Start, End: live.End,
				SpanSHA256: live.SpanSHA256,
			})
		}
	}
	return out
}

func rcfDigest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// rcfPassageName names a passage by path and span, or by digest only.
func rcfPassageName(a lineanchor.Anchor, digestOnly bool) string {
	name := fmt.Sprintf("%s:%d-%d", a.Path, a.Start, a.End)
	if digestOnly {
		return "sha256:" + rcfDigest([]byte(a.Revision+"\x00"+name))
	}
	return name
}

// dtpReceipt is the closed allowlist for the DTP-V1-003 questions: the members
// a receipt of locate, claims or related holds for them. Any other member, such
// as one only a preview input or a supplied record brings, fails qualification
// until its passages are verified here too.
type dtpReceipt struct {
	Envelope       *doccorpus.TrustEnvelope        `json:"trust_envelope,omitempty"`
	Meaning        string                          `json:"meaning,omitempty"`
	Offset         int                             `json:"offset,omitempty"`
	NextOffset     *int                            `json:"next_offset,omitempty"`
	Schema         string                          `json:"schema"`
	Operation      string                          `json:"operation"`
	ArtifactSHA256 string                          `json:"artifact_sha256"`
	Repository     doccorpus.Repository            `json:"repository"`
	Tree           string                          `json:"tree"`
	Trust          string                          `json:"trust"`
	Freshness      string                          `json:"freshness"`
	State          string                          `json:"state"`
	Miss           string                          `json:"miss"`
	Results        []jsontext.Value                `json:"results"`
	Citations      []lineanchor.Anchor             `json:"citations"`
	Capabilities   []doccorpus.Capability          `json:"capabilities"`
	Limitations    []string                        `json:"limitations"`
	Omitted        int                             `json:"omitted"`
	SymbolAnchors  []doccorpus.SymbolAnchorCheck   `json:"symbol_anchors,omitempty"`
	ResultRanks    map[string]doccorpus.ResultRank `json:"result_ranks,omitempty"`
	ClaimKinds     map[string]string               `json:"claim_kinds,omitempty"`
}

// dtpRecord is what the qualification checks of one returned record. claim says
// whether it is a claim, whose text must be its source lines.
type dtpRecord struct {
	id      string
	claim   bool
	text    string
	anchors []lineanchor.Anchor
}

// dtpAnchors decodes the closed receipt and each record in the shape its
// operation returns, and collects every passage of both.
func dtpAnchors(raw []byte, operation string) ([]dtpRecord, []lineanchor.Anchor, error) {
	var receipt dtpReceipt
	if err := jsonv2.Unmarshal(raw, &receipt, jsonv2.RejectUnknownMembers(true)); err != nil {
		return nil, nil, err
	}
	if receipt.Schema != doccorpus.ReceiptSchema {
		return nil, nil, fmt.Errorf("unsupported receipt schema")
	}
	var records []dtpRecord
	anchors := receipt.Citations
	for _, value := range receipt.Results {
		record, err := dtpDecodeRecord(value, operation)
		if err != nil {
			return nil, nil, err
		}
		records = append(records, record)
		anchors = append(anchors, record.anchors...)
	}
	return records, append(anchors, rcfSharedAnchors(receipt.ResultRanks, receipt.Envelope, receipt.SymbolAnchors)...), nil
}

// dtpDecodeRecord reads one record: locate returns subjects and the relations of
// the documents about them, claims returns claims and related returns relations.
func dtpDecodeRecord(value jsontext.Value, operation string) (dtpRecord, error) {
	closed := jsonv2.RejectUnknownMembers(true)
	if operation == "locate" {
		var subject doccorpus.Subject
		if err := jsonv2.Unmarshal(value, &subject, closed); err == nil && subject.ID != "" && subject.Kind != "" {
			return dtpRecord{id: subject.ID, anchors: subject.Evidence.Anchors}, nil
		}
	}
	if operation == "locate" || operation == "related" {
		var relation doccorpus.Relation
		if err := jsonv2.Unmarshal(value, &relation, closed); err == nil && relation.ID != "" && relation.From != "" && relation.To != "" && relation.Type != "" {
			return dtpRecord{id: relation.ID, anchors: relation.Evidence.Anchors}, nil
		}
	}
	if operation == "claims" {
		var claim doccorpus.Claim
		if err := jsonv2.Unmarshal(value, &claim, closed); err == nil && claim.ID != "" && claim.Subject != "" {
			return dtpRecord{id: claim.ID, claim: true, text: claim.Text, anchors: claim.Evidence.Anchors}, nil
		}
	}
	return dtpRecord{}, fmt.Errorf("unsupported %s record", operation)
}

// dtpRecordFailures applies the DTP-V1-004 rules rc.4 does not have: the answer
// matches its stated expectation, every record has an anchor, and a claim's text
// is the lines each of its verified anchors names, less one trailing newline.
func dtpRecordFailures(verifier *rcfVerifier, q dtpQuery, records []dtpRecord, verified map[lineanchor.Anchor]bool, digestOnly bool) []rcfFailure {
	var failures []rcfFailure
	if (len(records) > 0) != (q.Expect == dtpExpectRecords) {
		failures = append(failures, rcfFailure{Reason: fmt.Sprintf("the answer holds %d records, want %s", len(records), q.Expect)})
	}
	for _, record := range records {
		name := record.id
		if digestOnly {
			name = "sha256:" + rcfDigest([]byte(name))
		}
		if len(record.anchors) == 0 {
			failures = append(failures, rcfFailure{Passage: name, Reason: "record has no anchor"})
		}
		for _, anchor := range record.anchors {
			if !record.claim || !verified[anchor] {
				continue // a passage that did not verify already failed
			}
			if span, _ := verifier.span(anchor); strings.TrimSuffix(record.text, "\n") != strings.TrimSuffix(string(span), "\n") {
				failures = append(failures, rcfFailure{Passage: name, Reason: "claim text is not the source lines its anchor names"})
			}
		}
	}
	return failures
}

// rcfCheck applies RCF-V1-008 to every query's answers: CLI success, a full
// MCP result, byte-equal canonical records, the result and frame bounds, the
// pinned source revision, and every returned passage verified. It returns the
// failures and fills the report's counts and per-query records.
func rcfCheck(root, commit, artifactDigest string, limit int, digestOnly bool, queries []rcfQuery, answers map[string]rcfAnswer, report *rcfRepositoryReport) {
	verifier := &rcfVerifier{root: root, entries: map[string]string{}, blobs: map[string][]byte{}}
	fail := func(query, passage, reason string) {
		report.Failures = append(report.Failures, rcfFailure{Query: query, Passage: passage, Reason: reason})
	}
	for _, q := range queries {
		report.Queries++
		verb, _, tool, _, err := q.surfaces(limit)
		if err != nil {
			fail(q.ID, "", err.Error())
			continue
		}
		a, ok := answers[q.ID]
		if !ok {
			fail(q.ID, "", "query was not asked")
			continue
		}
		if a.CLICode != 0 {
			fail(q.ID, "", "docs corpus "+verb+" exited "+strconv.Itoa(a.CLICode))
			continue
		}
		if len(a.MCPFrame) == 0 {
			fail(q.ID, "", tool+" gave no response")
			continue
		}
		if len(a.MCPFrame) > protocol.MaxMessageBytes {
			fail(q.ID, "", tool+" response exceeds the MCP message bound")
		}
		var frame struct {
			Result *struct {
				IsError           bool           `json:"isError"`
				StructuredContent jsontext.Value `json:"structuredContent"`
				Content           []struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"content"`
			} `json:"result"`
		}
		if err := json.Unmarshal(a.MCPFrame, &frame); err != nil || frame.Result == nil || frame.Result.IsError || len(frame.Result.StructuredContent) == 0 {
			fail(q.ID, "", tool+" did not answer with a receipt")
			continue
		}
		cli, cliErr := rcfCanonical(a.CLI)
		mcp, mcpErr := rcfCanonical(frame.Result.StructuredContent)
		if cliErr != nil || mcpErr != nil {
			fail(q.ID, "", "a record is not valid JSON")
			continue
		}
		if !bytes.Equal(cli, mcp) {
			fail(q.ID, "", "CLI and MCP records differ after canonical JSON encoding")
		}
		if len(frame.Result.Content) != 1 || frame.Result.Content[0].Type != "text" {
			fail(q.ID, "", "MCP text receipt is missing or has unexpected content blocks")
		} else {
			text := frame.Result.Content[0].Text
			payload := strings.TrimSuffix(strings.TrimPrefix(text, repoenvelope.Prefix), repoenvelope.Suffix)
			framed, err := repoenvelope.Frame(payload)
			if err != nil || framed != text {
				fail(q.ID, "", "MCP text receipt has an invalid repository envelope")
			} else if record, err := rcfCanonical([]byte(payload)); err != nil || !bytes.Equal(record, mcp) || !bytes.Equal(record, cli) {
				fail(q.ID, "", "MCP text and structured records differ after canonical JSON encoding")
			}
		}
		var receipt doccorpus.Receipt
		if err := json.Unmarshal(a.CLI, &receipt); err != nil {
			fail(q.ID, "", "CLI record is not a corpus receipt")
			continue
		}
		// Parity binds the MCP structured and text copies to this same digest.
		if artifactDigest == "" || receipt.ArtifactSHA256 != artifactDigest {
			fail(q.ID, "", "receipt artifact digest differs from the admitted artifact")
		}
		if receipt.Operation != verb || receipt.Repository.Revision != commit {
			fail(q.ID, "", "receipt is not a "+verb+" of the pinned commit")
		}
		if len(receipt.Results) > limit {
			fail(q.ID, "", fmt.Sprintf("%d results exceed the limit %d", len(receipt.Results), limit))
		}
		var anchors []lineanchor.Anchor
		var records []dtpRecord
		if q.docs == nil {
			err = rcfAnchors(a.CLI, &anchors)
		} else {
			records, anchors, err = dtpAnchors(a.CLI, verb)
		}
		if err != nil {
			fail(q.ID, "", "receipt anchors cannot be read")
			continue
		}
		seen := map[lineanchor.Anchor]bool{}
		verified := map[lineanchor.Anchor]bool{}
		passages := 0
		for _, anchor := range anchors {
			if seen[anchor] {
				continue
			}
			seen[anchor] = true
			passages++
			if reason := verifier.verify(anchor); reason != "" {
				report.Unverified++
				fail(q.ID, rcfPassageName(anchor, digestOnly), reason)
				continue
			}
			verified[anchor] = true
			report.PassagesVerified++
		}
		if q.docs != nil {
			for _, failure := range dtpRecordFailures(verifier, *q.docs, records, verified, digestOnly) {
				fail(q.ID, failure.Passage, failure.Reason)
			}
		}
		report.Records = append(report.Records, rcfRecord{Query: q.ID, RecordSHA256: rcfDigest(cli), Results: len(receipt.Results), Passages: passages})
	}
}

// rcfStatus is `git status --porcelain` of the repository, untracked files included.
func rcfStatus(root string) ([]byte, error) {
	command := exec.Command("git", "-C", root, "status", "--porcelain=v1", "--untracked-files=all", "--ignored=no")
	command.Env = append(fixtureGitEnvironment(), "GIT_OPTIONAL_LOCKS=0")
	return command.Output()
}

// rcfCheckoutSnapshot preserves the porcelain report fields while comparing
// HEAD, the logical index and actual tracked/untracked worktree bytes. Index
// serialization is read-only (no write-tree or refresh). Only regular files,
// symlinks and absent tracked paths are understood; special files and nested
// checkouts fail closed rather than receiving an incomplete content digest.
type rcfCheckoutSnapshot struct {
	status   []byte
	identity string
}

func rcfSnapshot(root string) (rcfCheckoutSnapshot, error) {
	var snapshot rcfCheckoutSnapshot
	var err error
	snapshot.status, err = rcfStatus(root)
	if err != nil {
		return snapshot, err
	}
	git := &rcfVerifier{root: root}
	hash := sha256.New()
	for _, args := range [][]string{{"rev-parse", "--verify", "HEAD"}, {"ls-files", "--stage", "-z"}} {
		data, err := git.git(args...)
		if err != nil {
			return snapshot, err
		}
		fmt.Fprintf(hash, "%d:", len(data))
		hash.Write(data)
	}
	paths, err := git.git("ls-files", "--cached", "--others", "--exclude-standard", "-z")
	if err != nil {
		return snapshot, err
	}
	for _, path := range bytes.Split(paths, []byte{0}) {
		if len(path) == 0 {
			continue
		}
		name := filepath.Join(root, string(path))
		info, err := os.Lstat(name)
		fmt.Fprintf(hash, "%d:%s:", len(path), path)
		if os.IsNotExist(err) {
			hash.Write([]byte("absent;"))
			continue
		}
		if err != nil {
			return snapshot, err
		}
		fmt.Fprintf(hash, "%d:", info.Mode())
		switch {
		case info.Mode().IsRegular():
			file, err := os.Open(name)
			if err != nil {
				return snapshot, err
			}
			content := sha256.New()
			_, readErr := io.Copy(content, file)
			closeErr := file.Close()
			if readErr != nil {
				return snapshot, readErr
			}
			if closeErr != nil {
				return snapshot, closeErr
			}
			hash.Write(content.Sum(nil))
		case info.Mode()&os.ModeSymlink != 0:
			target, err := os.Readlink(name)
			if err != nil {
				return snapshot, err
			}
			fmt.Fprintf(hash, "%d:%s", len(target), target)
		default:
			return snapshot, fmt.Errorf("unsupported checkout entry kind")
		}
	}
	snapshot.identity = hex.EncodeToString(hash.Sum(nil))
	return snapshot, nil
}

// rcfQualify runs one repository's queries on both surfaces and checks them
// (RCF-V1-008). Artifact bytes and checkout content must remain unchanged.
func rcfQualify(t *testing.T, repo rcfRepository, limit int, root, artifact string, tamper func(map[string]rcfAnswer)) rcfRepositoryReport {
	t.Helper()
	report := rcfRepositoryReport{Name: repo.Name, Commit: repo.Commit, Evidence: repo.Evidence, Failures: []rcfFailure{}, Records: []rcfRecord{}}
	raw, err := doccorpus.ReadCorpusFile(root, artifact)
	if err != nil {
		report.Verdict, report.Reason = "FAIL", "corpus artifact cannot be read"
		return report
	}
	report.ArtifactSHA256 = rcfDigest(raw)
	admitted, err := doccorpus.ParseArtifact(raw)
	if err != nil {
		report.Verdict, report.Reason = "FAIL", "corpus artifact cannot be admitted"
		return report
	}
	before, err := rcfSnapshot(root)
	if err != nil {
		report.Verdict, report.Reason = "FAIL", "checkout snapshot failed"
		return report
	}
	answers, err := rcfCollect(t, root, artifact, limit, repo.Queries)
	if err != nil {
		report.Verdict, report.Reason = "FAIL", "corvint-docs mcp session failed"
		return report
	}
	if tamper != nil {
		tamper(answers)
	}
	after, err := rcfSnapshot(root)
	if err != nil {
		report.Verdict, report.Reason = "FAIL", "checkout snapshot failed"
		return report
	}
	report.StatusBefore, report.StatusAfter = rcfDigest(before.status), rcfDigest(after.status)
	final, err := doccorpus.ReadCorpusFile(root, artifact)
	if err != nil || rcfDigest(final) != report.ArtifactSHA256 {
		report.Failures = append(report.Failures, rcfFailure{Query: "*", Reason: "corpus artifact changed during collection"})
	}
	rcfCheck(root, repo.Commit, admitted.SHA256, limit, repo.Evidence == rcfDigestOnly, repo.Queries, answers, &report)
	if before.identity != after.identity {
		report.Failures = append(report.Failures, rcfFailure{Query: "*", Reason: "checkout HEAD, index or worktree content changed"})
	}
	if !bytes.Equal(before.status, after.status) {
		report.Failures = append(report.Failures, rcfFailure{Query: "*", Reason: "git status --porcelain changed"})
	}
	report.Verdict = "PASS"
	if len(report.Failures) > 0 {
		report.Verdict = "FAIL"
	}
	return report
}

// rcfVerdict is PASS only when every repository passed; a FAIL outranks a
// NOT_RUN, and neither is ever reported as a pass.
func rcfVerdict(repos []rcfRepositoryReport) string {
	verdict := "PASS"
	for _, r := range repos {
		if r.Verdict == "FAIL" {
			return "FAIL"
		}
		if r.Verdict != "PASS" {
			verdict = "NOT_RUN"
		}
	}
	return verdict
}

// rcfFixtureRepository is the typed corpus fixture as a one-repository query
// set: its pinned commit is the fixture's source revision.
func rcfFixtureRepository(t *testing.T, evidence string) (string, rcfRepository) {
	t.Helper()
	root, m := typedCorpusCLIFixture(t)
	return root, rcfRepository{Name: "fixture", Commit: m.Repository.Revision, Evidence: evidence, Queries: []rcfQuery{
		{ID: "fixture-01", Kind: "symbol", Query: "Checkout"},
		{ID: "fixture-02", Kind: "file", Query: "proof.go"},
		{ID: "fixture-03", Kind: "prose", Query: "how is checkout declared"},
	}}
}

// rcfRewrite decodes one JSON document, applies edit and re-encodes it.
func rcfRewrite(t *testing.T, raw []byte, edit func(map[string]any)) []byte {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	edit(doc)
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// rcfRewriteAnswer keeps all three receipt copies equal while injecting a
// passage defect, so transport parity cannot mask the verifier regression.
func rcfRewriteAnswer(t *testing.T, a rcfAnswer, edit func(map[string]any)) rcfAnswer {
	t.Helper()
	a.CLI = rcfRewrite(t, a.CLI, edit)
	a.MCPFrame = rcfRewrite(t, a.MCPFrame, func(frame map[string]any) {
		result := frame["result"].(map[string]any)
		edit(result["structuredContent"].(map[string]any))
		framed, err := repoenvelope.Frame(string(a.CLI))
		if err != nil {
			t.Fatal(err)
		}
		result["content"] = []any{map[string]any{"type": "text", "text": framed}}
	})
	return a
}

// RCF-V1-008: on the typed fixture every query answers on both surfaces with
// byte-equal canonical records, every passage verifies against its pinned
// blob, the bounds hold and the repository's status is unchanged.
func TestRCFV1008QualificationPassesOnAFixture(t *testing.T) {
	root, repo := rcfFixtureRepository(t, "full")
	report := rcfQualify(t, repo, 20, root, "corpus.json", nil)
	if report.Verdict != "PASS" || report.Queries != 3 || report.PassagesVerified == 0 || report.Unverified != 0 || len(report.Records) != 3 {
		t.Fatalf("RCF-V1-008: %+v", report)
	}
	if report.StatusBefore != report.StatusAfter {
		t.Fatal("RCF-V1-008: status changed", report)
	}
	if got := rcfVerdict([]rcfRepositoryReport{report}); got != "PASS" {
		t.Fatal(got)
	}
}

// RCF-V1-008 scenario "One unverified passage": a returned passage whose span
// digest does not match its pinned blob fails the run and names the query
// and the passage, even though both surfaces agree on it.
func TestRCFV1008UnverifiedPassageFailsTheRun(t *testing.T) {
	root, repo := rcfFixtureRepository(t, "full")
	report := rcfQualify(t, repo, 20, root, "corpus.json", func(answers map[string]rcfAnswer) {
		a := answers["fixture-01"]
		edit := func(doc map[string]any) {
			citations, _ := doc["citations"].([]any)
			if len(citations) == 0 {
				t.Fatal("fixture-01 returned no citation")
			}
			citations[0].(map[string]any)["span_sha256"] = doccorpus.Digest([]byte("tampered\n"))
		}
		answers["fixture-01"] = rcfRewriteAnswer(t, a, edit)
	})
	if report.Verdict != "FAIL" || report.Unverified != 1 || len(report.Failures) != 1 {
		t.Fatalf("RCF-V1-008: an unverified passage passed: %+v", report)
	}
	f := report.Failures[0]
	if f.Query != "fixture-01" || f.Passage != "proof.go:2-2" || !strings.Contains(f.Reason, "span digest") {
		t.Fatalf("RCF-V1-008: failure does not name the query and passage: %+v", f)
	}
	if got := rcfVerdict([]rcfRepositoryReport{report}); got != "FAIL" {
		t.Fatal(got)
	}
}

// RCF-V1-008: incomplete anchors at each defined location fail even when
// the CLI and both MCP receipt copies agree on the malformed object.
func TestRCFV1008IncompleteAnchorFailsTheRun(t *testing.T) {
	root, repo := rcfFixtureRepository(t, "full")
	locations := []struct {
		name string
		put  func(map[string]any, any)
	}{
		{"citations", func(doc map[string]any, a any) { doc["citations"] = []any{a} }},
		{"result evidence", func(doc map[string]any, a any) {
			doc["results"].([]any)[0].(map[string]any)["evidence"].(map[string]any)["anchors"] = []any{a}
		}},
		{"rank match", func(doc map[string]any, a any) {
			doc["result_ranks"] = map[string]any{"proof:flow": map[string]any{"match_anchor": a}}
		}},
		{"envelope citations", func(doc map[string]any, a any) {
			doc["trust_envelope"].(map[string]any)["citations"] = []any{a}
		}},
	}
	for _, location := range locations {
		for _, field := range []string{"blob", "path", "revision", "sha256"} {
			t.Run(location.name+"/"+field, func(t *testing.T) {
				report := rcfQualify(t, repo, 20, root, "corpus.json", func(answers map[string]rcfAnswer) {
					// First prove the same location with an intact anchor passes.
					answers["fixture-01"] = rcfRewriteAnswer(t, answers["fixture-01"], func(doc map[string]any) {
						location.put(doc, doc["citations"].([]any)[0])
					})
					var baseline rcfRepositoryReport
					rcfCheck(root, repo.Commit, rcfFixtureArtifactDigest(t, root), 20, false, repo.Queries, answers, &baseline)
					if len(baseline.Failures) != 0 || baseline.PassagesVerified == 0 {
						t.Fatalf("RCF-V1-008: invalid baseline: %+v", baseline)
					}
					answers["fixture-01"] = rcfRewriteAnswer(t, answers["fixture-01"], func(doc map[string]any) {
						original := doc["citations"].([]any)[0].(map[string]any)
						anchor := map[string]any{}
						for key, value := range original {
							anchor[key] = value
						}
						delete(anchor, field)
						location.put(doc, anchor)
					})
				})
				if report.Verdict != "FAIL" || report.Unverified != 1 || len(report.Failures) != 1 {
					t.Fatalf("RCF-V1-008: incomplete anchor passed: %+v", report)
				}
				if f := report.Failures[0]; f.Query != "fixture-01" || !strings.Contains(f.Reason, "not pinned") {
					t.Fatalf("RCF-V1-008: failure does not name the query: %+v", f)
				}
			})
		}
	}
}

// RCF-V1-008 / DCP-V1-004: a matching whole-blob hash cannot excuse a
// missing, invalid, vacuous or oversized passage, even with a matching span hash.
func TestRCFV1008InvalidSpanFailsTheRun(t *testing.T) {
	root, repo := rcfFixtureRepository(t, "full")
	blank := " \t\r\n"
	oversized := strings.Repeat("x", lineanchor.MaxSpanBytes) + "\n"
	data := "valid\n" + blank + oversized
	// This commit is confined to the disposable fixture repository.
	cemWrite(t, root, "spans.txt", data)
	cemGit(t, root, "add", "spans.txt")
	cemGit(t, root, "commit", "-qm", "span verification fixture")
	revision := cemGit(t, root, "rev-parse", "HEAD")
	blob := cemGit(t, root, "rev-parse", revision+":spans.txt")
	for _, tc := range []struct {
		name   string
		start  int
		end    int
		digest string
		reason string
	}{
		{"missing span", 0, 0, "", "span digest is missing"},
		{"missing digest", 1, 1, "", "span digest is missing"},
		{"zero coordinates", 0, 0, doccorpus.Digest(nil), "outside the pinned blob"},
		{"negative start", -1, 1, doccorpus.Digest([]byte("valid\n")), "outside the pinned blob"},
		{"reversed coordinates", 2, 1, doccorpus.Digest(nil), "outside the pinned blob"},
		{"past last line", 1, 4, doccorpus.Digest([]byte(data)), "outside the pinned blob"},
		{"whitespace only", 2, 2, doccorpus.Digest([]byte(blank)), "empty or exceeds"},
		{"oversized", 3, 3, doccorpus.Digest([]byte(oversized)), "empty or exceeds"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report := rcfQualify(t, repo, 20, root, "corpus.json", func(answers map[string]rcfAnswer) {
				answers["fixture-01"] = rcfRewriteAnswer(t, answers["fixture-01"], func(doc map[string]any) {
					a := doc["citations"].([]any)[0].(map[string]any)
					a["revision"], a["path"], a["blob"], a["sha256"] = revision, "spans.txt", blob, doccorpus.Digest([]byte(data))
					a["start_line"], a["end_line"], a["span_sha256"] = 1, 1, doccorpus.Digest([]byte("valid\n"))
				})
				var baseline rcfRepositoryReport
				rcfCheck(root, repo.Commit, rcfFixtureArtifactDigest(t, root), 20, false, repo.Queries, answers, &baseline)
				if len(baseline.Failures) != 0 || baseline.PassagesVerified == 0 {
					t.Fatalf("RCF-V1-008: invalid baseline: %+v", baseline)
				}
				answers["fixture-01"] = rcfRewriteAnswer(t, answers["fixture-01"], func(doc map[string]any) {
					a := doc["citations"].([]any)[0].(map[string]any)
					a["start_line"], a["end_line"], a["span_sha256"] = tc.start, tc.end, tc.digest
				})
			})
			if report.Verdict != "FAIL" || report.Unverified != 1 || len(report.Failures) != 1 {
				t.Fatalf("RCF-V1-008: invalid span passed: %+v", report)
			}
			if f := report.Failures[0]; f.Query != "fixture-01" || !strings.Contains(f.Reason, tc.reason) {
				t.Fatalf("RCF-V1-008: failure does not name the query: %+v", f)
			}
		})
	}
}

// RCF-V1-008 / DCP-V1-016: corrupting only the model-facing text fails the
// run while the CLI and MCP structured receipts still agree.
func TestRCFV1008MCPTextMismatchFailsTheRun(t *testing.T) {
	root, repo := rcfFixtureRepository(t, "full")
	for _, mode := range []string{"missing", "different", "unframed", "invalid JSON", "terminator collision", "hidden character"} {
		t.Run(mode, func(t *testing.T) {
			reason := "invalid repository envelope"
			switch mode {
			case "missing":
				reason = "missing or has unexpected content blocks"
			case "different", "invalid JSON":
				reason = "records differ"
			}
			report := rcfQualify(t, repo, 20, root, "corpus.json", func(answers map[string]rcfAnswer) {
				a := answers["fixture-02"]
				a.MCPFrame = rcfRewrite(t, a.MCPFrame, func(frame map[string]any) {
					result := frame["result"].(map[string]any)
					text := result["content"].([]any)[0].(map[string]any)
					switch mode {
					case "missing":
						delete(result, "content")
					case "different":
						raw := rcfRewrite(t, a.CLI, func(doc map[string]any) { doc["freshness"] = "stale" })
						framed, err := repoenvelope.Frame(string(raw))
						if err != nil {
							t.Fatal(err)
						}
						text["text"] = framed
					case "unframed":
						text["text"] = string(a.CLI)
					case "invalid JSON":
						text["text"] = repoenvelope.Prefix + "{" + repoenvelope.Suffix
					case "terminator collision":
						text["text"] = repoenvelope.Prefix + `{"text":"` + repoenvelope.Terminator + `"}` + repoenvelope.Suffix
					case "hidden character":
						text["text"] = repoenvelope.Prefix + "{\"text\":\"\u2028\"}" + repoenvelope.Suffix
					}
				})
				answers["fixture-02"] = a
			})
			if report.Verdict != "FAIL" || len(report.Failures) != 1 || report.Unverified != 0 {
				t.Fatalf("RCF-V1-008: MCP text mismatch passed: %+v", report)
			}
			if f := report.Failures[0]; f.Query != "fixture-02" || !strings.Contains(f.Reason, reason) {
				t.Fatalf("RCF-V1-008: failure does not name the query: %+v", f)
			}
		})
	}
}

// RCF-V1-008 scenario "Surfaces disagree": a docs_search record that differs
// from the `docs corpus search` record for one query fails the run and names
// that query only.
func TestRCFV1008SurfaceMismatchFailsTheRun(t *testing.T) {
	root, repo := rcfFixtureRepository(t, "full")
	report := rcfQualify(t, repo, 20, root, "corpus.json", func(answers map[string]rcfAnswer) {
		a := answers["fixture-02"]
		a.MCPFrame = rcfRewrite(t, a.MCPFrame, func(frame map[string]any) {
			frame["result"].(map[string]any)["structuredContent"].(map[string]any)["freshness"] = "stale"
		})
		answers["fixture-02"] = a
	})
	if report.Verdict != "FAIL" || len(report.Failures) != 2 {
		t.Fatalf("RCF-V1-008: a surface mismatch passed: %+v", report)
	}
	for _, f := range report.Failures {
		if f.Query != "fixture-02" || f.Passage != "" || !strings.Contains(f.Reason, "records differ") {
			t.Fatalf("RCF-V1-008: failure does not name the query: %+v", f)
		}
	}
}

// RCF-V1-008: a digest-only repository's report keeps digests and counts
// only; no query text, path or passage text reaches it, even for a failure.
func TestRCFV1008DigestOnlyReport(t *testing.T) {
	root, repo := rcfFixtureRepository(t, rcfDigestOnly)
	report := rcfQualify(t, repo, 20, root, "corpus.json", func(answers map[string]rcfAnswer) {
		a := answers["fixture-01"]
		edit := func(doc map[string]any) {
			citations, _ := doc["citations"].([]any)
			citations[0].(map[string]any)["sha256"] = doccorpus.Digest([]byte("tampered"))
		}
		answers["fixture-01"] = rcfRewriteAnswer(t, a, edit)
	})
	if report.Verdict != "FAIL" || len(report.Failures) == 0 || !strings.HasPrefix(report.Failures[0].Passage, "sha256:") {
		t.Fatalf("RCF-V1-008: %+v", report)
	}
	raw, err := json.Marshal(rcfReport{Schema: rcfReportSchema, Verdict: rcfVerdict([]rcfRepositoryReport{report}), Repositories: []rcfRepositoryReport{report}})
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{"proof.go", "Checkout", "checkout", "func ", "package cache"} {
		if bytes.Contains(raw, []byte(leak)) {
			t.Fatalf("RCF-V1-008: digest-only report leaks %q: %s", leak, raw)
		}
	}
}

// rcfRunConfig names, for the opt-in run, each repository's checkout at its
// pinned commit and its corpus artifact relative to that root, and where the
// report is written.
type rcfRunConfig struct {
	Report       string `json:"report"`
	Repositories map[string]struct {
		Root     string `json:"root"`
		Artifact string `json:"artifact"`
	} `json:"repositories"`
}

// TestRCFV1008Qualification is the owner-run qualification (task 2.3): with
// CORVINT_RCF_QUALIFY naming a run configuration, it asks the frozen query
// set on both surfaces for every configured repository and writes a
// digest-and-count report. A repository left unconfigured is NOT_RUN, and the
// run passes only when every repository passes. Without the variable it skips.
// `make rcf-qualify RCF_QUALIFY_DIR=/abs/dir` prepares the checkouts, artifacts
// and configuration (TestRCFV1008Prepare) and then runs it.
func TestRCFV1008Qualification(t *testing.T) {
	path := os.Getenv(rcfQualifyEnv)
	if path == "" {
		t.Skip(rcfQualifyEnv + " is not set; the RCF-V1-008 qualification is owner-run")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var config rcfRunConfig
	if err := json.Unmarshal(raw, &config); err != nil {
		t.Fatal(err)
	}
	if config.Report == "" || !filepath.IsAbs(config.Report) {
		t.Fatal("RCF-V1-008: the run configuration needs an absolute report path")
	}
	set, digest := rcfLoadQuerySet(t)
	if len(set.Repositories) != rcfRepositoryCount {
		t.Fatalf("RCF-V1-007: %d repositories", len(set.Repositories))
	}
	report := rcfReport{Schema: rcfReportSchema, QuerySetSHA256: digest}
	for _, repo := range set.Repositories {
		target, ok := config.Repositories[repo.Name]
		if !ok || target.Root == "" || target.Artifact == "" {
			report.Repositories = append(report.Repositories, rcfRepositoryReport{Name: repo.Name, Commit: repo.Commit, Evidence: repo.Evidence, Verdict: "NOT_RUN", Reason: "repository not configured", Failures: []rcfFailure{}, Records: []rcfRecord{}})
			continue
		}
		report.Repositories = append(report.Repositories, rcfQualify(t, repo, set.Limit, target.Root, target.Artifact, nil))
	}
	report.Verdict = rcfVerdict(report.Repositories)
	encoded, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config.Report, append(encoded, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	if report.Verdict != "PASS" {
		var failures []string
		for _, r := range report.Repositories {
			failures = append(failures, fmt.Sprintf("%s %s %s %d failures", r.Name, r.Verdict, r.Reason, len(r.Failures)))
		}
		t.Fatalf("RCF-V1-008: qualification %s (report %s): %s", report.Verdict, config.Report, strings.Join(failures, "; "))
	}
}

// rcfFixtureArtifactDigest is the admitted content digest, which deliberately
// differs from the report's SHA-256 of the encoded artifact file.
func rcfFixtureArtifactDigest(t *testing.T, root string) string {
	t.Helper()
	raw, err := doccorpus.ReadCorpusFile(root, "corpus.json")
	if err != nil {
		t.Fatal(err)
	}
	artifact, err := doccorpus.ParseArtifact(raw)
	if err != nil {
		t.Fatal(err)
	}
	return artifact.SHA256
}

// RCF-V1-008: agreement between surfaces cannot excuse a bad live span.
func TestRCFV1008LiveSymbolSpanFailsTheRun(t *testing.T) {
	root, repo := rcfFixtureRepository(t, "full")
	baseline := rcfQualify(t, repo, 20, root, "corpus.json", func(answers map[string]rcfAnswer) {
		answers["fixture-01"] = rcfRewriteAnswer(t, answers["fixture-01"], func(doc map[string]any) { rcfAddLiveSymbol(doc) })
	})
	if baseline.Verdict != "PASS" {
		t.Fatalf("invalid live location baseline: %+v", baseline)
	}
	report := rcfQualify(t, repo, 20, root, "corpus.json", func(answers map[string]rcfAnswer) {
		answers["fixture-01"] = rcfRewriteAnswer(t, answers["fixture-01"], func(doc map[string]any) {
			live := rcfAddLiveSymbol(doc)
			live["span_sha256"] = doccorpus.Digest([]byte("corrupt live span"))
		})
	})
	if report.Verdict != "FAIL" || report.Unverified != 1 || len(report.Failures) != 1 {
		t.Fatalf("RCF-V1-008: live span corruption passed: %+v", report)
	}
	if f := report.Failures[0]; f.Query != "fixture-01" || f.Passage != "proof.go:2-2" || !strings.Contains(f.Reason, "span digest") {
		t.Fatalf("RCF-V1-008: failure lacks query and passage: %+v", f)
	}
}

// RCF-V1-008: unknown receipt forms are unproven even when all copies agree.
func TestRCFV1008UnknownReceiptFormFailsClosed(t *testing.T) {
	root, repo := rcfFixtureRepository(t, "full")
	for _, location := range []string{"receipt", "result", "evidence", "live", "result variant", "null result", "schema"} {
		t.Run(location, func(t *testing.T) {
			report := rcfQualify(t, repo, 20, root, "corpus.json", func(answers map[string]rcfAnswer) {
				answers["fixture-01"] = rcfRewriteAnswer(t, answers["fixture-01"], func(doc map[string]any) {
					target := doc
					result := doc["results"].([]any)[0].(map[string]any)
					switch location {
					case "result":
						target = result
					case "evidence":
						target = result["evidence"].(map[string]any)
					case "live":
						target = rcfAddLiveSymbol(doc)
					case "schema":
						doc["schema"] = "unknown-receipt/99"
						return
					case "null result":
						doc["results"] = []any{nil}
						return
					case "result variant":
						doc["results"] = []any{map[string]any{"unexpected_variant": "unproven", "evidence": result["evidence"]}}
						return
					}
					target["future_passage"] = map[string]any{"span": "unverified"}
				})
			})
			if report.Verdict != "FAIL" || len(report.Failures) != 1 || report.Failures[0].Query != "fixture-01" || report.Failures[0].Reason != "receipt anchors cannot be read" {
				t.Fatalf("RCF-V1-008: unknown form passed: %+v", report)
			}
		})
	}
}

// RCF-V1-008: valid replacement corpora with the same source revision must
// neither change the collected artifact nor masquerade as the admitted one.
func TestRCFV1008ArtifactReplacementFailsTheRun(t *testing.T) {
	for _, mode := range []string{"after collection", "replacement answers", "restored after replacement answers"} {
		t.Run(mode, func(t *testing.T) {
			root, repo := rcfFixtureRepository(t, "full")
			original, err := doccorpus.ReadCorpusFile(root, "corpus.json")
			if err != nil {
				t.Fatal(err)
			}
			admitted, err := doccorpus.ParseArtifact(original)
			if err != nil {
				t.Fatal(err)
			}
			manifest := admitted.Manifest
			manifest.BuiltAt = "2026-10-01T00:00:00Z"
			replacement, err := doccorpus.Build(context.Background(), root, manifest)
			if err != nil {
				t.Fatal(err)
			}
			raw, err := doccorpus.Encode(replacement)
			if err != nil {
				t.Fatal(err)
			}
			if replacement.SHA256 == admitted.SHA256 || replacement.Manifest.Repository.Revision != repo.Commit {
				t.Fatal("replacement must differ at the same repository revision")
			}
			// Inside .git, the review's replacement leaves porcelain unchanged.
			cemWrite(t, root, ".git/corpus.json", string(original))
			report := rcfQualify(t, repo, 20, root, ".git/corpus.json", func(answers map[string]rcfAnswer) {
				cemWrite(t, root, ".git/corpus.json", string(raw))
				if mode != "after collection" {
					other, err := rcfCollect(t, root, ".git/corpus.json", 20, repo.Queries)
					if err != nil {
						t.Fatal(err)
					}
					for id, answer := range other {
						answers[id] = answer
					}
				}
				if mode == "restored after replacement answers" {
					cemWrite(t, root, ".git/corpus.json", string(original))
				}
			})
			if report.Verdict != "FAIL" || report.StatusBefore != report.StatusAfter || report.ArtifactSHA256 != rcfDigest(original) {
				t.Fatalf("RCF-V1-008: artifact replacement passed: %+v", report)
			}
			want := "corpus artifact changed during collection"
			count := 1
			if mode != "after collection" {
				want = "receipt artifact digest differs from the admitted artifact"
				count = len(repo.Queries)
			}
			found := 0
			for _, failure := range report.Failures {
				if failure.Reason == want {
					found++
				}
			}
			if found != count {
				t.Fatalf("RCF-V1-008: missing binding failures: %+v", report)
			}
		})
	}
}

// RCF-V1-008: porcelain-equivalent changes to HEAD, the logical index or
// already dirty/untracked bytes cannot pass the read-only check.
func TestRCFV1008CheckoutMutationFailsTheRun(t *testing.T) {
	for _, mode := range []string{"dirty tracked bytes", "untracked bytes", "index", "HEAD"} {
		t.Run(mode, func(t *testing.T) {
			root, repo := rcfFixtureRepository(t, "full")
			switch mode {
			case "dirty tracked bytes":
				cemWrite(t, root, "proof.go", "package cache\nfunc Checkout() {} // dirty one\n")
			case "untracked bytes":
				cemWrite(t, root, "untracked.txt", "one")
			case "index":
				cemWrite(t, root, "proof.go", "package cache\nfunc Checkout() {} // staged one\n")
				cemGit(t, root, "add", "proof.go")
				cemWrite(t, root, "proof.go", "package cache\nfunc Checkout() {} // unstaged\n")
			}
			report := rcfQualify(t, repo, 20, root, "corpus.json", func(_ map[string]rcfAnswer) {
				switch mode {
				case "dirty tracked bytes":
					cemWrite(t, root, "proof.go", "package cache\nfunc Checkout() {} // dirty two\n")
				case "untracked bytes":
					cemWrite(t, root, "untracked.txt", "two")
				case "index":
					cemWrite(t, root, "proof.go", "package cache\nfunc Checkout() {} // staged two\n")
					cemGit(t, root, "add", "proof.go")
					// Restore the worktree bytes; only the index changes identity.
					cemWrite(t, root, "proof.go", "package cache\nfunc Checkout() {} // unstaged\n")
				case "HEAD":
					cemGit(t, root, "commit", "--allow-empty", "-qm", "move clean HEAD")
				}
			})
			if report.Verdict != "FAIL" {
				t.Fatalf("RCF-V1-008: checkout mutation passed: %+v", report)
			}
			if report.StatusBefore != report.StatusAfter {
				t.Fatalf("regression must preserve porcelain: %+v", report)
			}
			found := false
			for _, f := range report.Failures {
				if f.Reason == "checkout HEAD, index or worktree content changed" {
					found = true
				}
			}
			if !found {
				t.Fatalf("RCF-V1-008: missing identity failure: %+v", report)
			}
		})
	}
}

// RCF-V1-008: directories replacing tracked files (including gitlinks) are
// not silently hashed as empty files. Unsupported checkout forms fail closed.
func TestRCFV1008UnknownCheckoutFormFailsClosed(t *testing.T) {
	root, repo := rcfFixtureRepository(t, "full")
	if err := os.Remove(filepath.Join(root, "proof.go")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "proof.go"), 0700); err != nil {
		t.Fatal(err)
	}
	report := rcfQualify(t, repo, 20, root, "corpus.json", nil)
	if report.Verdict != "FAIL" || report.Reason != "checkout snapshot failed" || report.Queries != 0 {
		t.Fatalf("RCF-V1-008: unknown checkout form passed: %+v", report)
	}
}

// rcfAddLiveSymbol injects a valid live location from a pinned fixture
// citation. The provider fixture otherwise reports an unresolved symbol.
func rcfAddLiveSymbol(doc map[string]any) map[string]any {
	citation := doc["citations"].([]any)[0].(map[string]any)
	live := map[string]any{}
	for _, key := range []string{"revision", "path", "blob", "sha256", "start_line", "end_line", "span_sha256"} {
		live[key] = citation[key]
	}
	doc["symbol_anchors"] = []any{map[string]any{"anchor": "fixture-live", "state": "live", "reason": "pinned fixture location", "live": live}}
	return live
}

// The DTP-V1-003 frozen query set of the three docs tools and its committed digest.
const (
	dtpQuerySetPath   = "testdata/dtp-v1-qualification/queries.json"
	dtpQuerySetDigest = "testdata/dtp-v1-qualification/queries.sha256"
	dtpQuerySetSchema = "corvint-dtp-qualification-queries/1"
	dtpQueriesPerTool = 5
	dtpExpectRecords  = "records"
	dtpExpectEmpty    = "empty"
)

type dtpQuerySet struct {
	Schema       string          `json:"schema"`
	Requirement  string          `json:"requirement"`
	Frozen       string          `json:"frozen"`
	Limit        int             `json:"limit"`
	Repositories []dtpRepository `json:"repositories"`
}

type dtpRepository struct {
	Name     string     `json:"name"`
	URL      string     `json:"url"`
	Commit   string     `json:"commit"`
	Evidence string     `json:"evidence"`
	Scopes   []string   `json:"scopes"`
	Queries  []dtpQuery `json:"queries"`
}

// dtpQuery is one question for one docs tool: its MCP arguments, whether the
// answer must hold records or be empty, and the question in words.
type dtpQuery struct {
	ID        string            `json:"id"`
	Tool      string            `json:"tool"`
	Arguments map[string]string `json:"arguments"`
	Expect    string            `json:"expect"`
	Question  string            `json:"question"`
}

// dtpOperations is every tool the DTP-V1-004 qualification covers: its CLI verb,
// which is also its receipt's operation, and the inputs a query may use. Every
// other input of these tools is a preview input (DTP-V1-002) or not a question.
var dtpOperations = map[string]struct {
	verb   string
	inputs []string
}{
	"corvint.docs_locate":       {"locate", []string{"path"}},
	"corvint.docs_claims":       {"claims", []string{"path", "query"}},
	"corvint.docs_find_related": {"related", []string{"id"}},
}

// input returns the query's one stable input and its value, or an error that
// names the entry.
func (q dtpQuery) input() (string, string, error) {
	operation, ok := dtpOperations[q.Tool]
	if !ok {
		return "", "", fmt.Errorf("%s: the qualification does not cover the tool %q", q.ID, q.Tool)
	}
	for name := range q.Arguments {
		if !slices.Contains(operation.inputs, name) {
			return "", "", fmt.Errorf("%s: %s input %q is not one the set may use", q.ID, q.Tool, name)
		}
	}
	if len(q.Arguments) != 1 {
		return "", "", fmt.Errorf("%s: %d inputs, want exactly one of %v", q.ID, len(q.Arguments), operation.inputs)
	}
	for name, value := range q.Arguments {
		if strings.TrimSpace(value) == "" || len(value) > rcfMaxQueryBytes {
			return "", "", fmt.Errorf("%s: %s is outside the query bound", q.ID, name)
		}
		return name, value, nil
	}
	return "", "", fmt.Errorf("%s: no input", q.ID)
}

// dtpParseQuerySet checks a query set against its digest file (DTP-V1-003) and
// every rule the requirement gives, and returns the set and its digest.
func dtpParseQuerySet(raw, pinned []byte) (dtpQuerySet, string, error) {
	var set dtpQuerySet
	digest := rcfDigest(raw)
	if want := digest + "  queries.json\n"; string(pinned) != want {
		return set, digest, fmt.Errorf("query set digest %s does not match %s %q; an edit starts a new set and a new run", digest, dtpQuerySetDigest, pinned)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&set); err != nil {
		return set, digest, err
	}
	if set.Schema != dtpQuerySetSchema || set.Requirement != "DTP-V1-003" || set.Limit < 1 || set.Limit > doccorpus.MaxResults {
		return set, digest, fmt.Errorf("header %s %s limit %d", set.Schema, set.Requirement, set.Limit)
	}
	ids := map[string]bool{}
	for _, repo := range set.Repositories {
		asked, records := map[string]int{}, map[string]int{}
		for _, q := range repo.Queries {
			if ids[q.ID] || !strings.HasPrefix(q.ID, repo.Name+"-") {
				return set, digest, fmt.Errorf("query id %q is duplicated or outside %s", q.ID, repo.Name)
			}
			ids[q.ID] = true
			input, _, err := q.input()
			if err != nil {
				return set, digest, err
			}
			if q.Expect != dtpExpectRecords && q.Expect != dtpExpectEmpty {
				return set, digest, fmt.Errorf("%s: expectation %q", q.ID, q.Expect)
			}
			if strings.TrimSpace(q.Question) == "" {
				return set, digest, fmt.Errorf("%s: no question", q.ID)
			}
			asked[q.Tool]++
			asked[q.Tool+" "+input]++
			if q.Expect == dtpExpectRecords {
				records[q.Tool]++
			}
		}
		for tool := range dtpOperations {
			if asked[tool] != dtpQueriesPerTool || records[tool] < dtpQueriesPerTool-1 {
				return set, digest, fmt.Errorf("%s: %s has %d queries, %d of which expect records", repo.Name, tool, asked[tool], records[tool])
			}
		}
		if asked["corvint.docs_claims path"] < 2 || asked["corvint.docs_claims query"] < 2 {
			return set, digest, fmt.Errorf("%s: corvint.docs_claims needs two path and two text queries", repo.Name)
		}
	}
	return set, digest, nil
}

// dtpLoadQuerySet reads the committed DTP-V1-003 set and returns it with its digest.
func dtpLoadQuerySet(t *testing.T) (dtpQuerySet, string) {
	t.Helper()
	raw, err := os.ReadFile(dtpQuerySetPath)
	if err != nil {
		t.Fatal(err)
	}
	pinned, err := os.ReadFile(dtpQuerySetDigest)
	if err != nil {
		t.Fatal(err)
	}
	set, digest, err := dtpParseQuerySet(raw, pinned)
	if err != nil {
		t.Fatalf("DTP-V1-003: %v", err)
	}
	return set, digest
}

// DTP-V1-003: the committed set matches its digest, asks each of the three tools
// five questions about each repository the RCF-V1-007 set pins, and uses no
// preview input. An edited set and an entry with a preview input are refused.
func TestDTPV1003FrozenQuerySet(t *testing.T) {
	set, _ := dtpLoadQuerySet(t)
	pinned, _ := rcfLoadQuerySet(t)
	if len(set.Repositories) != len(pinned.Repositories) {
		t.Fatalf("DTP-V1-003: %d repositories, want the %d of RCF-V1-007", len(set.Repositories), len(pinned.Repositories))
	}
	for i, repo := range set.Repositories {
		want := pinned.Repositories[i]
		if repo.Name != want.Name || repo.URL != want.URL || repo.Commit != want.Commit || repo.Evidence != want.Evidence || !slices.Equal(repo.Scopes, want.Scopes) {
			t.Errorf("DTP-V1-003: %s is not the repository RCF-V1-007 pins as %s", repo.Name, want.Name)
		}
	}

	raw, err := os.ReadFile(dtpQuerySetPath)
	if err != nil {
		t.Fatal(err)
	}
	digest, err := os.ReadFile(dtpQuerySetDigest)
	if err != nil {
		t.Fatal(err)
	}
	for _, edit := range []struct{ name, from, to string }{
		{"query", "internal/doccorpus/query.go", "internal/doccorpus/read.go"},
		{"expectation", `"expect": "empty"`, `"expect": "records"`},
	} {
		edited := bytes.Replace(raw, []byte(edit.from), []byte(edit.to), 1)
		if bytes.Equal(edited, raw) {
			t.Fatalf("the %s edit changed nothing", edit.name)
		}
		if _, _, err := dtpParseQuerySet(edited, digest); err == nil || !strings.Contains(err.Error(), "an edit starts a new set") {
			t.Errorf("DTP-V1-003: an edited %s passed: %v", edit.name, err)
		}
	}

	for _, preview := range []struct {
		entry, tool string
		inputs      []string
	}{
		{"corvint-01", "corvint.docs_locate", []string{"query", "kind", "paths"}},
		{"corvint-06", "corvint.docs_claims", []string{"paths", "kind", "exclude_kind", "state", "qualifier", "run"}},
	} {
		for _, input := range preview.inputs {
			edited, err := json.Marshal(dtpWithInput(set, preview.entry, input))
			if err != nil {
				t.Fatal(err)
			}
			_, _, err = dtpParseQuerySet(edited, []byte(rcfDigest(edited)+"  queries.json\n"))
			if err == nil || !strings.Contains(err.Error(), preview.entry+":") || !strings.Contains(err.Error(), strconv.Quote(input)) {
				t.Errorf("DTP-V1-003: %s with the preview input %s passed or is not named: %v", preview.tool, input, err)
			}
		}
	}
}

// dtpWithInput copies the set with one entry's input replaced by the named one.
func dtpWithInput(set dtpQuerySet, entry, input string) dtpQuerySet {
	set.Repositories = slices.Clone(set.Repositories)
	for i := range set.Repositories {
		set.Repositories[i].Queries = slices.Clone(set.Repositories[i].Queries)
		for j := range set.Repositories[i].Queries {
			if q := &set.Repositories[i].Queries[j]; q.ID == entry {
				q.Arguments = map[string]string{input: "value"}
			}
		}
	}
	return set
}

// rcf is the repository as the shared runner takes it.
func (r dtpRepository) rcf() rcfRepository {
	repo := rcfRepository{Name: r.Name, URL: r.URL, Commit: r.Commit, Evidence: r.Evidence, Scopes: r.Scopes}
	for _, q := range r.Queries {
		repo.Queries = append(repo.Queries, rcfQuery{ID: q.ID, docs: &q})
	}
	return repo
}

// dtpFixtureRepository is a committed Go and Markdown source whose native corpus
// answers five questions of each tool, the last one of each with no record.
func dtpFixtureRepository(t *testing.T, name, evidence string) (string, dtpRepository) {
	t.Helper()
	root := taskContextRepository(t)
	for _, file := range []string{"cart", "order", "price", "ship"} {
		cemWrite(t, root, "cache/"+file+".go", "package cache\n\nimport \"fmt\"\n\nfunc "+strings.ToUpper(file)+"() { fmt.Println(1) }\n")
	}
	cemWrite(t, root, "cache/cart.md", "# Cart\n\nThe cart totals the order,\nthen prints the price.\n")
	cemGit(t, root, "add", "cache")
	cemGit(t, root, "commit", "-qm", "docs tools fixture")
	repo := dtpRepository{Name: name, Commit: cemGit(t, root, "rev-parse", "HEAD"), Evidence: evidence}
	writeCorpusFixture(t, root, repo.Commit, "cache")
	for _, group := range []struct{ tool, input, values string }{
		{"corvint.docs_locate", "path", "cache/cart.go cache/cart.md cache/demux.go cache/order.go cache/none.go"},
		{"corvint.docs_claims", "path", "cache/cart.md cache/cart.go"},
		{"corvint.docs_claims", "query", "cart Split zebra"},
		{"corvint.docs_find_related", "id", "native:file:cache/cart.go native:file:cache/order.go native:file:cache/price.go native:file:cache/ship.go native:file:cache/cart.md"},
	} {
		for _, value := range strings.Fields(group.values) {
			q := dtpQuery{ID: fmt.Sprintf("%s-%02d", name, len(repo.Queries)+1), Tool: group.tool, Arguments: map[string]string{group.input: value}, Expect: dtpExpectRecords, Question: "fixture"}
			if len(repo.Queries)%dtpQueriesPerTool == dtpQueriesPerTool-1 {
				q.Expect = dtpExpectEmpty
			}
			repo.Queries = append(repo.Queries, q)
		}
	}
	return root, repo
}

// dtpFixtureRun writes a configuration that names every repository of the set at
// root, except the unconfigured ones, and runs it.
func dtpFixtureRun(t *testing.T, root string, set dtpQuerySet, reportPath string, unconfigured ...string) (rcfReport, error) {
	t.Helper()
	targets := map[string]any{}
	for _, repo := range set.Repositories {
		if !slices.Contains(unconfigured, repo.Name) {
			targets[repo.Name] = map[string]string{"root": root, "artifact": "corpus.json"}
		}
	}
	raw, err := json.Marshal(map[string]any{"report": reportPath, "repositories": targets})
	if err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(config, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return dtpQualify(t, config, set, "digest")
}

// dtpFixtureSet asks the fixture's questions as three repositories, the second
// of them digest-only.
func dtpFixtureSet(t *testing.T) (string, dtpQuerySet) {
	t.Helper()
	root, repo := dtpFixtureRepository(t, "fixture", "full")
	second, third := repo, repo
	second.Name, second.Evidence, third.Name = "second", rcfDigestOnly, "third"
	return root, dtpQuerySet{Limit: 20, Repositories: []dtpRepository{repo, second, third}}
}

// DTP-V1-004 scenario "Clean run": 45 answered questions pass, and the report
// holds only digests and counts for the digest-only repository.
func TestDTPV1004QualificationPassesOnAFixture(t *testing.T) {
	root, set := dtpFixtureSet(t)
	path := filepath.Join(t.TempDir(), "report.json")
	report, err := dtpFixtureRun(t, root, set, path)
	if err != nil {
		t.Fatal(err)
	}
	if report.Schema != "corvint-dtp-qualification-report/1" || report.QuerySetSHA256 != "digest" || report.Verdict != "PASS" || len(report.Repositories) != 3 {
		t.Fatalf("DTP-V1-004: %+v", report)
	}
	for _, repo := range report.Repositories {
		if repo.Verdict != "PASS" || repo.Queries != 15 || len(repo.Records) != 15 || repo.PassagesVerified == 0 || repo.Unverified != 0 || repo.StatusBefore != repo.StatusAfter {
			t.Errorf("DTP-V1-004: %+v", repo)
		}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var written rcfReport
	if err := json.Unmarshal(raw, &written); err != nil || written.Verdict != "PASS" || len(written.Repositories) != 3 {
		t.Fatalf("DTP-V1-004: written report %s: %v", raw, err)
	}
	digests, err := json.Marshal(report.Repositories[1])
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{"cart", "native:", "Println"} {
		if bytes.Contains(digests, []byte(leak)) {
			t.Errorf("DTP-V1-004: digest-only report leaks %q: %s", leak, digests)
		}
	}
}

// DTP-V1-004: a run that leaves out a repository or a question is NOT_RUN, not a
// pass, and a failure outranks it.
func TestDTPV1004PartialRunIsNotRun(t *testing.T) {
	root, set := dtpFixtureSet(t)
	report, err := dtpFixtureRun(t, root, set, filepath.Join(t.TempDir(), "report.json"), "third")
	if err != nil || report.Verdict != "NOT_RUN" || report.Repositories[2].Verdict != "NOT_RUN" {
		t.Fatalf("DTP-V1-004: an unconfigured repository: %+v %v", report, err)
	}
	set.Repositories[0].Queries = set.Repositories[0].Queries[1:]
	report, err = dtpFixtureRun(t, root, set, filepath.Join(t.TempDir(), "report.json"))
	if err != nil || report.Verdict != "NOT_RUN" || report.Repositories[0].Verdict != "NOT_RUN" || report.Repositories[0].Reason == "" {
		t.Fatalf("DTP-V1-004: 44 questions: %+v %v", report, err)
	}
	set.Repositories[1].Queries = slices.Clone(set.Repositories[1].Queries)
	set.Repositories[1].Queries[0].Expect = dtpExpectEmpty
	report, err = dtpFixtureRun(t, root, set, filepath.Join(t.TempDir(), "report.json"))
	if err != nil || report.Verdict != "FAIL" {
		t.Fatalf("DTP-V1-004: a failure in a partial run: %+v %v", report, err)
	}
}

// DTP-V1-004: the run refuses, before it asks anything, a report path that is not
// absolute, lies in this checkout or a repository under test, or exists.
func TestDTPV1004ReportPathIsRefused(t *testing.T) {
	root, set := dtpFixtureSet(t)
	checkout, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "old.json"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(checkout, filepath.Join(outside, "link")); err != nil {
		t.Skipf("symlinks are not available: %v", err)
	}
	for _, tc := range []struct{ name, path, want string }{
		{"missing", "", "absolute"},
		{"relative", "report.json", "absolute"},
		{"in the checkout", filepath.Join(checkout, "dtp-report.json"), "outside"},
		{"in the checkout by a link", filepath.Join(outside, "link", "dtp-report.json"), "outside"},
		{"in a repository under test", filepath.Join(root, "dtp-report.json"), "outside"},
		{"existing", filepath.Join(outside, "old.json"), "exists"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report, err := dtpFixtureRun(t, root, set, tc.path)
			if err == nil || !strings.Contains(err.Error(), tc.want) || len(report.Repositories) != 0 {
				t.Fatalf("DTP-V1-004: report path %q: %v %+v", tc.path, err, report)
			}
		})
	}
	if raw, err := os.ReadFile(filepath.Join(outside, "old.json")); err != nil || string(raw) != "old" {
		t.Fatalf("DTP-V1-004: the existing report changed: %q %v", raw, err)
	}
	for _, path := range []string{filepath.Join(checkout, "dtp-report.json"), filepath.Join(root, "dtp-report.json")} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Errorf("DTP-V1-004: %s: %v", path, err)
		}
	}
}

// DTP-V1-005: each injected defect, on both surfaces alike unless it is about
// their difference, fails the run and names its query and passage. Questions 01,
// 06 and 11 are the first of each tool; 05 expects no record.
func TestDTPV1005InjectedFailures(t *testing.T) {
	root, repo := dtpFixtureRepository(t, "fixture", "full")
	first := func(doc map[string]any) map[string]any { return doc["results"].([]any)[0].(map[string]any) }
	empty := func(doc map[string]any) { doc["results"], doc["citations"] = []any{}, []any{} }
	both := func(query string, edit func(map[string]any)) func(*testing.T, map[string]rcfAnswer) {
		return func(t *testing.T, answers map[string]rcfAnswer) {
			answers[query] = rcfRewriteAnswer(t, answers[query], edit)
		}
	}
	type injection struct {
		name, query, reason string
		passage             bool
		tamper              func(*testing.T, map[string]rcfAnswer)
	}
	cases := []injection{
		{"altered claim text", "fixture-06", "claim text is not the source lines", true, both("fixture-06", func(doc map[string]any) {
			first(doc)["text"] = first(doc)["text"].(string) + "!"
		})},
		{"claim text with a second trailing newline", "fixture-06", "claim text is not the source lines", true, both("fixture-06", func(doc map[string]any) {
			first(doc)["text"] = strings.TrimSuffix(first(doc)["text"].(string), "\n") + "\n\n"
		})},
		{"records where none are expected", "fixture-05", "want empty", false, func(t *testing.T, answers map[string]rcfAnswer) {
			answers["fixture-05"] = answers["fixture-01"]
		}},
		{"claim in a locate answer", "fixture-01", "receipt anchors cannot be read", false, both("fixture-01", func(doc map[string]any) {
			record := first(doc)
			delete(record, "kind")
			delete(record, "name")
			record["subject"], record["text"] = "native:file:cache/cart.go", "package cache"
		})},
	}
	for _, q := range []string{"fixture-01", "fixture-06", "fixture-11"} {
		cases = append(cases,
			injection{"altered passage digest", q, "line span digest does not match", true, both(q, func(doc map[string]any) {
				doc["citations"].([]any)[0].(map[string]any)["span_sha256"] = doccorpus.Digest([]byte("tampered"))
			})},
			injection{"record with no anchor", q, "record has no anchor", true, both(q, func(doc map[string]any) {
				first(doc)["evidence"].(map[string]any)["anchors"] = []any{}
			})},
			injection{"empty answer", q, "want records", false, both(q, empty)},
			injection{"unknown operation", q, "receipt is not a", false, both(q, func(doc map[string]any) { doc["operation"] = "search" })},
			injection{"another revision", q, "of the pinned commit", false, both(q, func(doc map[string]any) {
				doc["repository"].(map[string]any)["revision"] = strings.Repeat("0", 40)
			})},
			injection{"unknown record member", q, "receipt anchors cannot be read", false, both(q, func(doc map[string]any) { first(doc)["future"] = "passage" })},
			injection{"unknown receipt member", q, "receipt anchors cannot be read", false, both(q, func(doc map[string]any) { doc["future"] = "passage" })},
			injection{"null record", q, "receipt anchors cannot be read", false, both(q, func(doc map[string]any) { doc["results"].([]any)[0] = nil })},
			injection{"too many records", q, "exceed the limit 20", false, both(q, func(doc map[string]any) {
				for len(doc["results"].([]any)) <= 20 {
					doc["results"] = append(doc["results"].([]any), first(doc))
				}
			})},
		)
	}
	for _, tc := range cases {
		t.Run(tc.name+"/"+tc.query, func(t *testing.T) {
			report := rcfQualify(t, repo.rcf(), 20, root, "corpus.json", func(answers map[string]rcfAnswer) { tc.tamper(t, answers) })
			if report.Verdict != "FAIL" || len(report.Failures) != 1 {
				t.Fatalf("DTP-V1-005: %+v", report.Failures)
			}
			if f := report.Failures[0]; f.Query != tc.query || !strings.Contains(f.Reason, tc.reason) || (f.Passage != "") != tc.passage {
				t.Fatalf("DTP-V1-005: failure does not name the query, passage and cause: %+v", f)
			}
		})
	}
}

// DTP-V1-004: one trailing newline is no difference between a claim and its lines.
func TestDTPV1004ClaimTextIgnoresOneTrailingNewline(t *testing.T) {
	root, repo := dtpFixtureRepository(t, "fixture", "full")
	for _, end := range []string{"", "\n"} {
		report := rcfQualify(t, repo.rcf(), 20, root, "corpus.json", func(answers map[string]rcfAnswer) {
			answers["fixture-06"] = rcfRewriteAnswer(t, answers["fixture-06"], func(doc map[string]any) {
				for _, record := range doc["results"].([]any) {
					claim := record.(map[string]any)
					claim["text"] = strings.TrimSuffix(claim["text"].(string), "\n") + end
				}
			})
		})
		if report.Verdict != "PASS" {
			t.Errorf("DTP-V1-004: claim text ending in %q: %+v", end, report.Failures)
		}
	}
}

// DTP-V1-005: an MCP answer that differs from the CLI answer fails the run.
func TestDTPV1005SurfaceMismatchFailsTheRun(t *testing.T) {
	root, repo := dtpFixtureRepository(t, "fixture", "full")
	for _, query := range []string{"fixture-01", "fixture-06", "fixture-11"} {
		report := rcfQualify(t, repo.rcf(), 20, root, "corpus.json", func(answers map[string]rcfAnswer) {
			a := answers[query]
			a.MCPFrame = rcfRewrite(t, a.MCPFrame, func(frame map[string]any) {
				frame["result"].(map[string]any)["structuredContent"].(map[string]any)["freshness"] = "stale"
			})
			answers[query] = a
		})
		if report.Verdict != "FAIL" || len(report.Failures) == 0 {
			t.Fatalf("DTP-V1-005: a surface mismatch passed: %+v", report)
		}
		for _, f := range report.Failures {
			if f.Query != query || !strings.Contains(f.Reason, "records differ") {
				t.Errorf("DTP-V1-005: %+v", f)
			}
		}
	}
}

// DTP-V1-005: a checkout that changes during the run fails it.
func TestDTPV1005ChangedCheckoutFailsTheRun(t *testing.T) {
	root, repo := dtpFixtureRepository(t, "fixture", "full")
	report := rcfQualify(t, repo.rcf(), 20, root, "corpus.json", func(map[string]rcfAnswer) { cemWrite(t, root, "left-behind.txt", "x") })
	if report.Verdict != "FAIL" || report.StatusBefore == report.StatusAfter || !slices.ContainsFunc(report.Failures, func(f rcfFailure) bool { return f.Reason == "git status --porcelain changed" }) {
		t.Fatalf("DTP-V1-005: %+v", report)
	}
}

// DTP-V1-005: a question for a tool the runner does not cover fails, not skips.
func TestDTPV1005UnknownToolFailsTheRun(t *testing.T) {
	root, repo := dtpFixtureRepository(t, "fixture", "full")
	repo.Queries[2].Tool = "corvint.docs_get"
	report := rcfQualify(t, repo.rcf(), 20, root, "corpus.json", nil)
	if report.Verdict != "FAIL" || report.Queries != 15 || len(report.Failures) != 1 || report.Failures[0].Query != "fixture-03" || !strings.Contains(report.Failures[0].Reason, "does not cover the tool") {
		t.Fatalf("DTP-V1-005: %+v", report)
	}
}

// DTP-V1-004: a digest-only repository names a failed record by digest.
func TestDTPV1004DigestOnlyFailure(t *testing.T) {
	root, repo := dtpFixtureRepository(t, "fixture", rcfDigestOnly)
	report := rcfQualify(t, repo.rcf(), 20, root, "corpus.json", func(answers map[string]rcfAnswer) {
		answers["fixture-06"] = rcfRewriteAnswer(t, answers["fixture-06"], func(doc map[string]any) {
			doc["results"].([]any)[0].(map[string]any)["text"] = "altered"
		})
	})
	raw, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	if report.Verdict != "FAIL" || len(report.Failures) != 1 || !strings.HasPrefix(report.Failures[0].Passage, "sha256:") || bytes.Contains(raw, []byte("cart")) || bytes.Contains(raw, []byte("altered")) {
		t.Fatalf("DTP-V1-004: %s", raw)
	}
}

// The DTP-V1-004 run: its opt-in variable and its report schema.
const (
	dtpQualifyEnv   = "CORVINT_DTP_QUALIFY"
	dtpReportSchema = "corvint-dtp-qualification-report/1"
)

// dtpQualify runs the set on the repositories the configuration at path names
// and writes the report there. It returns an error, having asked nothing, when
// the configuration cannot give a run that leaves every checkout alone. A
// repository that is not configured or has a question missing is NOT_RUN.
func dtpQualify(t *testing.T, path string, set dtpQuerySet, digest string) (rcfReport, error) {
	t.Helper()
	report := rcfReport{Schema: dtpReportSchema, QuerySetSHA256: digest}
	raw, err := os.ReadFile(path)
	if err != nil {
		return report, err
	}
	var config rcfRunConfig
	if err := json.Unmarshal(raw, &config); err != nil {
		return report, err
	}
	if len(set.Repositories) != rcfRepositoryCount {
		return report, fmt.Errorf("the query set has %d repositories, want %d", len(set.Repositories), rcfRepositoryCount)
	}
	checkouts := []string{filepath.Join("..", "..")}
	for _, target := range config.Repositories {
		if target.Root != "" {
			checkouts = append(checkouts, target.Root)
		}
	}
	if err := dtpReportPath(config.Report, checkouts); err != nil {
		return report, err
	}
	for _, repo := range set.Repositories {
		target, ok := config.Repositories[repo.Name]
		if !ok || target.Root == "" || target.Artifact == "" {
			report.Repositories = append(report.Repositories, rcfRepositoryReport{Name: repo.Name, Commit: repo.Commit, Evidence: repo.Evidence, Verdict: "NOT_RUN", Reason: "repository not configured", Failures: []rcfFailure{}, Records: []rcfRecord{}})
			continue
		}
		result := rcfQualify(t, repo.rcf(), set.Limit, target.Root, target.Artifact, nil)
		if want := len(dtpOperations) * dtpQueriesPerTool; result.Verdict == "PASS" && result.Queries != want {
			result.Verdict, result.Reason = "NOT_RUN", fmt.Sprintf("%d of %d queries asked", result.Queries, want)
		}
		report.Repositories = append(report.Repositories, result)
	}
	report.Verdict = rcfVerdict(report.Repositories)
	encoded, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return report, err
	}
	file, err := os.OpenFile(config.Report, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return report, err
	}
	_, err = file.Write(append(encoded, '\n'))
	return report, errors.Join(err, file.Close())
}

// dtpReportPath refuses a report path that is not absolute, already exists or,
// links resolved, lies in one of the checkouts.
func dtpReportPath(path string, checkouts []string) error {
	if !filepath.IsAbs(path) {
		return fmt.Errorf("the run configuration needs an absolute report path: %q", path)
	}
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("the report exists: %s", path)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	dir, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return err
	}
	for _, checkout := range checkouts {
		root, err := filepath.Abs(checkout)
		if err != nil {
			return err
		}
		if root, err = filepath.EvalSymlinks(root); err != nil {
			return err
		}
		if rel, err := filepath.Rel(root, dir); err == nil && filepath.IsLocal(rel) {
			return fmt.Errorf("the report must be outside the checkout %s: %s", root, path)
		}
	}
	return nil
}

// TestDTPV1004Qualification is the owner-run qualification of the three docs
// tools (task 4.4). CORVINT_DTP_QUALIFY names its run configuration, which has the
// form of the RCF-V1-008 one; without it the test skips. It asks the frozen
// DTP-V1-003 set on both surfaces and writes a digest-and-count report. The
// checkouts and corpora that TestRCFV1008Prepare makes serve this run too.
func TestDTPV1004Qualification(t *testing.T) {
	path := os.Getenv(dtpQualifyEnv)
	if path == "" {
		t.Skip(dtpQualifyEnv + " is not set; the DTP-V1-004 qualification is owner-run")
	}
	set, digest := dtpLoadQuerySet(t)
	report, err := dtpQualify(t, path, set, digest)
	if err != nil {
		t.Fatalf("DTP-V1-004: %v", err)
	}
	for _, repo := range report.Repositories {
		t.Logf("%s %s %s: %d queries, %d passages verified, %d unverified", repo.Name, repo.Verdict, repo.Reason, repo.Queries, repo.PassagesVerified, repo.Unverified)
		for _, f := range repo.Failures {
			t.Logf("  %s %s: %s", f.Query, f.Passage, f.Reason)
		}
	}
	if report.Verdict != "PASS" {
		t.Fatalf("DTP-V1-004: qualification %s", report.Verdict)
	}
}
