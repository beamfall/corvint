// SPDX-License-Identifier: Apache-2.0

// The replay reads exact historical trees with a caller-selected implementation.
// It never installs declarations from a different revision into those trees.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

type unknown struct {
	Reason string `json:"reason"`
	Detail string `json:"detail"`
}
type selection struct {
	UnitID string   `json:"unitId"`
	Tests  []string `json:"tests"`
	// Argv, when present, is the command the selection runs; its test filter
	// bounds which of the unit's tests count as selected (AZU-V0-009).
	Argv []string `json:"argv,omitempty"`
}
type plan struct {
	Raw                []byte      `json:"-"`
	Selected           []selection `json:"selected"`
	Excluded           []selection `json:"excluded"`
	Unknown            []unknown   `json:"unknown"`
	GoAdditiveExcluded []selection `json:"goAdditiveExcluded"`
}
type envelope struct {
	OK   bool `json:"ok"`
	Plan plan `json:"plan"`
}
type observation struct {
	Unit    string `json:"unit"`
	Test    string `json:"test"`
	Outcome string `json:"outcome"`
}
type suite struct {
	Revision  string        `json:"revision"`
	Inventory []string      `json:"inventory"`
	Complete  bool          `json:"complete"`
	Results   []observation `json:"results"`
}
type mutant struct {
	ID       string        `json:"id"`
	Side     string        `json:"side"`
	Path     string        `json:"path"`
	Line     int           `json:"line"`
	KilledBy []observation `json:"killedBy"`
}

// safetyReceipt is refused unless its Format is recordFormat: the meaning of an
// older one is not the current one.
type safetyReceipt struct {
	Format           int      `json:"format"`
	Merge            string   `json:"merge"`
	Parent           string   `json:"parent"`
	ParentSuite      suite    `json:"parentSuite"`
	MergeSuite       suite    `json:"mergeSuite"`
	MutationComplete bool     `json:"mutationComplete"`
	Mutants          []mutant `json:"mutants"`
}
type safetyResult struct {
	Status string   `json:"status"`
	Digest string   `json:"digest,omitempty"`
	Misses []string `json:"misses"`
	Detail string   `json:"detail,omitempty"`
}
type row struct {
	Merge           string         `json:"merge"`
	Parent          string         `json:"parent"`
	Tree            string         `json:"tree"`
	Unknown         []unknown      `json:"unknown"`
	UnknownByReason map[string]int `json:"unknownByReason"`
	// UnknownByCategory counts the unknown entries per reason category: the
	// reason for every reason but LANGUAGE_FRONTIER, and `LANGUAGE_FRONTIER
	// <plugin>:<category>` for a frontier entry, so progress per frontier
	// class is measurable across merges (V1-5124, AZU-V0-009).
	UnknownByCategory map[string]int `json:"unknownByCategory"`
	Selected          int            `json:"selected"`
	Tests             int            `json:"tests"`
	WallMillis        int64          `json:"wallMillis"`
	Safety            safetyResult   `json:"safety"`
	BaselineUnknown   []unknown      `json:"baselineUnknown,omitempty"`
	BaselineSelected  *int           `json:"baselineSelected,omitempty"`
	RemovedUnknown    []unknown      `json:"removedUnknown,omitempty"`
	AddedSelections   []string       `json:"addedSelections,omitempty"`
	DroppedSelections []string       `json:"droppedSelections,omitempty"`
}
type report struct {
	Profile              string `json:"profile"`
	ImplementationSHA256 string `json:"implementationSha256"`
	BaselineSHA256       string `json:"baselineSha256,omitempty"`
	FrozenListSHA256     string `json:"frozenListSha256"`
	Through              string `json:"through"`
	// Anchor is the merge after which later merges were listed: the first
	// frozen merge, or its copy in a rewritten history (AZU-V0-10043).
	Anchor string `json:"anchor,omitempty"`
	// Part is "I/N" for a replay of one contiguous slice of the merge list.
	// A slice is never accepted (AZU-V0-10043).
	Part string `json:"part,omitempty"`
	// Planned is how many merges this run set out to replay. A run that was
	// cut off holds fewer rows.
	Planned  int   `json:"planned"`
	Accepted bool  `json:"accepted"`
	Merges   []row `json:"merges"`
}

func digest(body []byte) string { sum := sha256.Sum256(body); return hex.EncodeToString(sum[:]) }
func git(root string, args ...string) (string, error) {
	argv := append([]string{"-c", "core.hooksPath=/dev/null", "-C", root}, args...)
	out, err := exec.Command("git", argv...).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out)), nil
}
func units(p plan) []string {
	set := map[string]bool{}
	for _, list := range [][]selection{p.Selected, p.Excluded, p.GoAdditiveExcluded} {
		for _, s := range list {
			set[s.UnitID] = true
		}
	}
	out := make([]string, 0, len(set))
	for id := range set {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}
func selected(p plan) map[string]bool {
	out := map[string]bool{}
	for _, s := range p.Selected {
		out[s.UnitID] = true
	}
	return out
}

// runFilters maps each selected unit to the -run patterns of its selections.
// A nil pattern runs every test of the unit. A filter the replay cannot
// evaluate refuses the safety check instead of counting the unit as run.
func runFilters(p plan) (map[string][]*regexp.Regexp, error) {
	out := map[string][]*regexp.Regexp{}
	for _, s := range p.Selected {
		filter, err := runFilter(s.Argv)
		if err != nil {
			return nil, fmt.Errorf("selection %s: %w", s.UnitID, err)
		}
		out[s.UnitID] = append(out[s.UnitID], filter)
	}
	return out, nil
}

// runFilter reads the go test -run pattern from argv. Go matches the pattern
// unanchored against the top-level test name; subtest levels ("/"), -skip
// and -list change which tests run in ways this check does not model.
func runFilter(argv []string) (*regexp.Regexp, error) {
	pattern, found := "", false
	for i := 0; i < len(argv); i++ {
		if !strings.HasPrefix(argv[i], "-") || argv[i] == "-" || argv[i] == "--" {
			continue
		}
		name, value, inline := strings.Cut(strings.TrimLeft(argv[i], "-"), "=")
		name = strings.TrimPrefix(name, "test.")
		switch name {
		case "run":
		case "skip", "list":
			return nil, fmt.Errorf("unsupported test filter %q", argv[i])
		default:
			continue
		}
		if found {
			return nil, errors.New("repeated -run test filter")
		}
		if !inline {
			if i+1 >= len(argv) {
				return nil, errors.New("-run test filter without a pattern")
			}
			i++
			value = argv[i]
		}
		pattern, found = value, true
	}
	if pattern == "" {
		return nil, nil
	}
	if strings.Contains(pattern, "/") {
		return nil, fmt.Errorf("subtest -run filter %q", pattern)
	}
	return regexp.Compile(pattern)
}

// runs reports whether a selected unit's filters run the named test.
func runs(filters map[string][]*regexp.Regexp, unit, test string) bool {
	top, _, _ := strings.Cut(test, "/")
	for _, filter := range filters[unit] {
		if filter == nil || filter.MatchString(top) {
			return true
		}
	}
	return false
}

// selfBinaryStale is the refusal code of a binary built from a commit whose
// Go sources differ from the checkout it plans (AFP-V0-846, AFP-V0-9730).
const selfBinaryStale = "self-binary-stale"

// staleRefusal reports whether a planner's stderr is the self-binary-stale
// refusal document.
func staleRefusal(stderr []byte) bool {
	var refusal struct {
		Code string `json:"code"`
	}
	return json.NewDecoder(bytes.NewReader(stderr)).Decode(&refusal) == nil && refusal.Code == selfBinaryStale
}

// readPlan plans base in root. The replay runs a caller-selected binary on
// historical trees, so the binary is stale against every replayed tree by
// construction; a self-binary-stale refusal is retried once with
// --accept-stale-binary (AZU-V0-10031). An older binary that never refuses
// is never passed the flag. Wall time is the accepted invocation's alone.
func readPlan(binary, root, base string) (plan, int64, error) {
	raw, elapsed, stderr, err := invokePlanner(binary, root, base)
	if err != nil && staleRefusal(stderr) {
		raw, elapsed, stderr, err = invokePlanner(binary, root, base, "--accept-stale-binary")
	}
	if err != nil {
		return plan{}, elapsed, fmt.Errorf("affected %s: %w: %s", base, err, stderr)
	}
	var result envelope
	if err := json.Unmarshal(raw, &result); err != nil {
		return plan{}, elapsed, err
	}
	if !result.OK || result.Plan.Selected == nil || result.Plan.Unknown == nil || result.Plan.Excluded == nil {
		return plan{}, elapsed, errors.New("incomplete affected plan")
	}
	result.Plan.Raw = raw
	return result.Plan, elapsed, nil
}

func invokePlanner(binary, root, base string, extra ...string) ([]byte, int64, []byte, error) {
	start := time.Now()
	argv := append([]string{"--root", root, "affected", "--no-cache", "--full", "--base", base}, extra...)
	cmd := exec.Command(binary, argv...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	raw, err := cmd.Output()
	return raw, time.Since(start).Milliseconds(), stderr.Bytes(), err
}

// diffHeaderPath decodes Git's C-quoted paths. Unquoted spaces belong to
// the path; a literal tab separates the path from an optional header suffix.
func diffHeaderPath(header, prefix string) string {
	name, _, _ := strings.Cut(header, "\t")
	if strings.HasPrefix(name, `"`) {
		decoded, err := strconv.Unquote(name)
		if err != nil {
			return ""
		}
		name = decoded
	}
	if !strings.HasPrefix(name, prefix) {
		return "" // Includes /dev/null for added and deleted files.
	}
	return strings.TrimPrefix(name, prefix)
}

func changedLines(diff string) map[string]map[int]bool {
	lines := map[string]map[int]bool{}
	oldFile, newFile := "", ""
	headers, hunk := false, false
	oldLine, newLine := 0, 0
	mark := func(side, file string, coordinate int) {
		if file == "" || coordinate < 1 {
			return
		}
		key := side + ":" + file
		if lines[key] == nil {
			lines[key] = map[int]bool{}
		}
		lines[key][coordinate] = true
	}
	for _, line := range strings.Split(diff, "\n") {
		if strings.HasPrefix(line, "diff --git ") {
			oldFile, newFile = "", ""
			headers, hunk = true, false
			continue
		}
		if headers && strings.HasPrefix(line, "--- ") {
			oldFile = diffHeaderPath(strings.TrimPrefix(line, "--- "), "a/")
			continue
		}
		if headers && strings.HasPrefix(line, "+++ ") {
			newFile = diffHeaderPath(strings.TrimPrefix(line, "+++ "), "b/")
			continue
		}
		if strings.HasPrefix(line, "@@ ") {
			headers, hunk = false, false
			fields := strings.Fields(line)
			if len(fields) < 3 {
				continue
			}
			// Hunk ranges include unchanged context. Only +/- records
			// below contribute mutation coordinates (AZU-V0-8903).
			oldStart, _, _ := strings.Cut(strings.TrimPrefix(fields[1], "-"), ",")
			newStart, _, _ := strings.Cut(strings.TrimPrefix(fields[2], "+"), ",")
			var oldErr, newErr error
			oldLine, oldErr = strconv.Atoi(oldStart)
			newLine, newErr = strconv.Atoi(newStart)
			hunk = oldErr == nil && newErr == nil
			continue
		}
		if !hunk || line == "" {
			continue
		}
		switch line[0] {
		case '-':
			mark("parent", oldFile, oldLine)
			oldLine++
		case '+':
			mark("merge", newFile, newLine)
			newLine++
		case ' ':
			oldLine++
			newLine++
		}
	}
	return lines
}

func checkSuite(s suite, rev string, inventory []string) error {
	if s.Revision != rev || !s.Complete || !slices.Equal(s.Inventory, inventory) {
		return errors.New("full-suite revision, completeness or inventory mismatch")
	}
	covered := map[string]bool{}
	seen := map[string]bool{}
	for _, r := range s.Results {
		key := r.Unit + "\x00" + r.Test
		if r.Test == "" || !slices.Contains(inventory, r.Unit) || seen[key] || (r.Outcome != "pass" && r.Outcome != "fail" && r.Outcome != "skip") {
			return errors.New("invalid or duplicate full-suite result")
		}
		covered[r.Unit] = true
		seen[key] = true
	}
	for _, id := range inventory {
		if !covered[id] {
			return fmt.Errorf("full-suite result absent for %s", id)
		}
	}
	return nil
}
func safety(body []byte, merge, parent string, before, after plan, lines map[string]map[int]bool) safetyResult {
	result := safetyResult{Status: "NOT_PRODUCED", Misses: []string{}}
	fail := func(err error) safetyResult { result.Detail = err.Error(); return result }
	var receipt safetyReceipt
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&receipt); err != nil {
		return fail(err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return fail(errors.New("trailing safety receipt data"))
	}
	result.Digest = digest(body)
	if receipt.Format != recordFormat {
		return fail(fmt.Errorf("safety receipt has format %d, not %d", receipt.Format, recordFormat))
	}
	if receipt.Merge != merge || receipt.Parent != parent {
		return fail(errors.New("safety receipt revision mismatch"))
	}
	if err := checkSuite(receipt.ParentSuite, parent, units(before)); err != nil {
		return fail(err)
	}
	if err := checkSuite(receipt.MergeSuite, merge, units(after)); err != nil {
		return fail(err)
	}
	if !receipt.MutationComplete || len(receipt.Mutants) == 0 {
		return fail(errors.New("complete changed-line mutation receipt absent"))
	}
	old := map[string]string{}
	for _, r := range receipt.ParentSuite.Results {
		old[r.Unit+"\x00"+r.Test] = r.Outcome
	}
	current := map[string]bool{}
	for _, r := range receipt.MergeSuite.Results {
		current[r.Unit+"\x00"+r.Test] = true
	}
	for key := range old {
		if !current[key] {
			return fail(errors.New("parent test outcome absent from merge full suite"))
		}
	}
	chosen, err := runFilters(after)
	if err != nil {
		return fail(err)
	}
	coordinates := map[string]bool{}
	for _, m := range receipt.Mutants {
		coordinate := fmt.Sprintf("%s:%s:%d", m.Side, m.Path, m.Line)
		if m.ID == "" || (m.Side != "parent" && m.Side != "merge") || !lines[m.Side+":"+m.Path][m.Line] || coordinates[m.ID] {
			return fail(fmt.Errorf("mutant is duplicate or outside changed lines: %s", coordinate))
		}
		coordinates[m.ID] = true
		for _, killer := range m.KilledBy {
			knownKiller := slices.ContainsFunc(receipt.MergeSuite.Results, func(r observation) bool { return r.Unit == killer.Unit && r.Test == killer.Test })
			if killer.Test == "" || !knownKiller || !slices.Contains(units(after), killer.Unit) {
				return fail(errors.New("unknown mutant killer"))
			}
		}
	}
	result.Misses = misses(old, receipt, chosen)
	result.Status = "OBSERVED_NO_MISS"
	if len(result.Misses) > 0 {
		result.Status = "UNSAFE_DROP"
	}
	return result
}

// misses lists the changed or new outcomes and the mutant killers that the
// selection does not run. A newly discovered test also differs from the
// parent's absent outcome.
func misses(old map[string]string, receipt safetyReceipt, chosen map[string][]*regexp.Regexp) []string {
	out := []string{}
	for _, r := range receipt.MergeSuite.Results {
		if old[r.Unit+"\x00"+r.Test] != r.Outcome && !runs(chosen, r.Unit, r.Test) {
			out = append(out, "outcome:"+r.Unit+":"+r.Test)
		}
	}
	for _, m := range receipt.Mutants {
		for _, killer := range m.KilledBy {
			if !runs(chosen, killer.Unit, killer.Test) {
				out = append(out, fmt.Sprintf("mutant:%s:%s:%d:%s:%s", m.Side, m.Path, m.Line, killer.Unit, killer.Test))
			}
		}
	}
	sort.Strings(out)
	return slices.Compact(out)
}

func compare(r *row, before, after plan) {
	n := len(before.Selected)
	r.BaselineSelected = &n
	r.BaselineUnknown = before.Unknown
	for _, u := range before.Unknown {
		if !slices.Contains(after.Unknown, u) {
			r.RemovedUnknown = append(r.RemovedUnknown, u)
		}
	}
	a, b := selected(before), selected(after)
	for id := range b {
		if !a[id] {
			r.AddedSelections = append(r.AddedSelections, id)
		}
	}
	for id := range a {
		if !b[id] {
			r.DroppedSelections = append(r.DroppedSelections, id)
		}
	}
	sort.Strings(r.AddedSelections)
	sort.Strings(r.DroppedSelections)
}

var frozenMergePrefix = []string{
	"8e2c13aa926fcaf1731fae71b27c41c41c8f09af",
	"39c03198086681fb24f509fbd00b34696d3268c4",
	"d436dff76de1b8e75c427069ae7f80003ae99bc2",
	"6c33df33bc5670131482f5263b410cb980580657",
	"ea770fa17992b970aeda570ed74686a16dbc441e",
	"24d8c04f9f5ffaaed86759951e520cb775dc2eff",
	"f13f52b1607222033b089144a744fedae0d35239",
	"9fdc2f02efc11ce9ed582d8529b63fe0478fcad2",
}

// unknownCategory is the key UnknownByCategory counts an entry under: the
// reason, or for LANGUAGE_FRONTIER the reason and the entry's
// `<plugin>:<category>` (V1-5124).
func unknownCategory(u unknown) string {
	if u.Reason != "LANGUAGE_FRONTIER" {
		return u.Reason
	}
	fields := strings.SplitN(u.Detail, ":", 3)
	if len(fields) < 2 {
		return u.Reason + " " + u.Detail
	}
	return u.Reason + " " + fields[0] + ":" + fields[1]
}

// categorySummary renders UnknownByCategory for the per-merge line, sorted
// by category, as ` categories=a=1,b=2`; empty for a plan without unknowns.
func categorySummary(counts map[string]int) string {
	if len(counts) == 0 {
		return ""
	}
	keys := make([]string, 0, len(counts))
	for key := range counts {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, fmt.Sprintf("%s=%d", key, counts[key]))
	}
	return " categories=" + strings.Join(parts, ",")
}

func validFrozenPrefix(refs []string) bool {
	return len(refs) >= len(frozenMergePrefix) && slices.Equal(refs[:len(frozenMergePrefix)], frozenMergePrefix)
}

// replayMerges appends the first-parent merges after the frozen anchor through
// the tip. It returns the list, the tip and the anchor used in that history.
func replayMerges(root string, refs []string, through string) ([]string, string, string, error) {
	seen := map[string]bool{}
	for _, ref := range refs {
		if seen[ref] {
			return nil, "", "", fmt.Errorf("duplicate frozen merge %s", ref)
		}
		seen[ref] = true
	}
	tip, err := git(root, "rev-parse", through+"^{commit}")
	if err != nil {
		return nil, "", "", err
	}
	anchor := refs[0]
	if _, err := git(root, "merge-base", "--is-ancestor", anchor, tip); err != nil {
		anchor, err = rewrittenAnchor(root, anchor, tip)
		if err != nil {
			return nil, "", "", err
		}
	}
	later, err := git(root, "rev-list", "--first-parent", "--merges", "--reverse", anchor+".."+tip)
	if err != nil {
		return nil, "", "", err
	}
	merged := slices.Clone(refs)
	for _, ref := range strings.Fields(later) {
		if !seen[ref] {
			merged = append(merged, ref)
			seen[ref] = true
		}
	}
	return merged, tip, anchor, nil
}

// rewrittenAnchor finds the frozen anchor in a history whose commit IDs were
// rewritten: the one first-parent merge through tip with the anchor's tree
// and the anchor's first-parent tree. Anything else is refused, so a list
// never silently starts at a different change (AZU-V0-10043).
func rewrittenAnchor(root, anchor, tip string) (string, error) {
	refused := errors.New("through revision is not a descendant of the frozen anchor, and does not hold exactly one merge with its tree and first-parent tree")
	trees := func(rev string) (string, error) {
		return git(root, "rev-parse", rev+"^{tree}", rev+"^1^{tree}")
	}
	want, err := trees(anchor)
	if err != nil {
		return "", err
	}
	tree, _, _ := strings.Cut(want, "\n")
	history, err := git(root, "log", "--first-parent", "--merges", "--format=%H %T", tip)
	if err != nil {
		return "", err
	}
	found := ""
	for _, line := range strings.Split(history, "\n") {
		commit, same, _ := strings.Cut(line, " ")
		if same != tree {
			continue
		}
		got, err := trees(commit)
		if err != nil {
			return "", err
		}
		if got != want {
			continue
		}
		if found != "" {
			return "", refused
		}
		found = commit
	}
	if found == "" {
		return "", refused
	}
	return found, nil
}

func sourceDiff(root, parent, ref string) (string, error) {
	// AZU-V0-8903: coordinates refer to source bytes, independently of local
	// diff presentation settings or attributes enabling a textconv driver.
	return git(root, "diff", "--no-ext-diff", "--no-textconv", "--no-renames", "--src-prefix=a/", "--dst-prefix=b/", "--unified=0", "--inter-hunk-context=0", parent, ref)
}

// prepareOut creates out, keeping every clone and raw artifact outside the
// repository, and returns the absolute repository root.
func prepareOut(root, out string) (string, error) {
	rootAbs, _ := filepath.Abs(root)
	outAbs, _ := filepath.Abs(out)
	if outAbs == rootAbs || strings.HasPrefix(outAbs, rootAbs+string(os.PathSeparator)) {
		return "", errors.New("replay output must be outside repository")
	}
	if err := os.MkdirAll(out, 0700); err != nil {
		return "", err
	}
	resolvedOut, err := filepath.EvalSymlinks(outAbs)
	if err != nil {
		return "", err
	}
	resolvedRoot, err := filepath.EvalSymlinks(rootAbs)
	if err != nil {
		return "", err
	}
	if resolvedOut == resolvedRoot || strings.HasPrefix(resolvedOut, resolvedRoot+string(os.PathSeparator)) {
		return "", errors.New("replay output resolves inside repository")
	}
	return rootAbs, nil
}

// slicePart returns part "I/N" of refs: N contiguous slices that together
// hold every merge exactly once, in order. An empty part is the whole list.
func slicePart(refs []string, part string) ([]string, error) {
	if part == "" {
		return refs, nil
	}
	left, right, found := strings.Cut(part, "/")
	index, indexErr := strconv.Atoi(left)
	count, countErr := strconv.Atoi(right)
	if !found || indexErr != nil || countErr != nil || index < 1 || index > count || count > len(refs) {
		return nil, fmt.Errorf("invalid part %q: want I/N with 1 <= I <= N <= %d merges", part, len(refs))
	}
	return refs[(index-1)*len(refs)/count : index*len(refs)/count], nil
}

func run(root, binary, baseline, list, through, part, out, safetyDir string) error {
	rootAbs, err := prepareOut(root, out)
	if err != nil {
		return err
	}
	// A run that ends before its first report must not leave an earlier one.
	if err := os.Remove(filepath.Join(out, "report.json")); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	absolute, err := filepath.Abs(binary)
	if err != nil {
		return err
	}
	binary = absolute
	implementation, err := os.ReadFile(binary)
	if err != nil {
		return err
	}
	frozen, err := os.ReadFile(list)
	if err != nil {
		return err
	}
	refs := strings.Fields(string(frozen))
	if !validFrozenPrefix(refs) {
		return errors.New("frozen merge list must start with the contractual eight full SHAs")
	}
	refs, tip, anchor, err := replayMerges(root, refs, through)
	if err != nil {
		return err
	}
	refs, err = slicePart(refs, part)
	if err != nil {
		return err
	}
	scratch, err := os.MkdirTemp(out, "snapshots-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(scratch)
	if err := cloneSnapshot(root, rootAbs, scratch); err != nil {
		return err
	}
	output := report{Profile: "affected-zero-unknown-replay/0", ImplementationSHA256: digest(implementation), FrozenListSHA256: digest(frozen), Through: tip, Anchor: anchor, Part: part, Merges: []row{}}
	if baseline != "" {
		baseline, err = filepath.Abs(baseline)
		if err != nil {
			return err
		}
		body, err := os.ReadFile(baseline)
		if err != nil {
			return err
		}
		output.BaselineSHA256 = digest(body)
	}
	return replayRevisions(root, scratch, binary, baseline, out, safetyDir, refs, output)
}

// cloneSnapshot makes a self-contained clone. A --shared clone leaves an
// objects/info/alternates file that the candidate's immutable Git reader
// refuses, which silently widens its plans and can hide selection misses.
func cloneSnapshot(root, source, scratch string) error {
	_, err := git(root, "clone", "--quiet", "--no-local", "--no-checkout", source, scratch)
	return err
}

// replayRevisions keeps intermediate and failed reports unaccepted. Only a
// completed replay of every pinned revision may promote the aggregate result.
func replayRevisions(root, scratch, binary, baseline, out, safetyDir string, refs []string, output report) (replayErr error) {
	writeReport := func() error {
		encoded, err := json.MarshalIndent(output, "", "  ")
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(out, "report.json"), append(encoded, '\n'), 0600)
	}
	output.Accepted, output.Planned = false, len(refs)
	if err := writeReport(); err != nil {
		return err
	}
	var pending *row
	defer func() {
		if replayErr != nil && pending != nil {
			pending.Safety.Detail = "replay incomplete: " + replayErr.Error()
			output.Merges = append(output.Merges, *pending)
			// Preserve the original replay error even if the report cannot be
			// updated; the previously written report is already unaccepted.
			_ = writeReport()
		}
	}()
	qualified := len(refs) > 0
	seen := map[string]bool{}
	for _, ref := range refs {
		pending = &row{Merge: ref, Unknown: []unknown{}, UnknownByReason: map[string]int{}, Safety: safetyResult{Status: "NOT_PRODUCED", Misses: []string{}}}
		if len(ref) != 40 {
			return fmt.Errorf("frozen merge must be full SHA: %s", ref)
		}
		if seen[ref] {
			return fmt.Errorf("duplicate frozen merge %s", ref)
		}
		seen[ref] = true
		parents, err := git(root, "rev-list", "--parents", "-n", "1", ref)
		if err != nil {
			return err
		}
		fields := strings.Fields(parents)
		if len(fields) < 3 || fields[0] != ref {
			return fmt.Errorf("not a pinned merge: %s", ref)
		}
		parent := fields[1]
		pending.Parent = parent
		if _, err := git(scratch, "checkout", "--quiet", "--detach", "--force", ref); err != nil {
			return err
		}
		p, elapsed, err := readPlan(binary, scratch, parent)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(out, ref+".candidate.json"), p.Raw, 0600); err != nil {
			return err
		}
		tree, err := git(root, "rev-parse", ref+"^{tree}")
		if err != nil {
			return err
		}
		r := row{Merge: ref, Parent: parent, Tree: tree, Unknown: p.Unknown, UnknownByReason: map[string]int{}, UnknownByCategory: map[string]int{}, Selected: len(p.Selected), WallMillis: elapsed, Safety: safetyResult{Status: "NOT_PRODUCED", Detail: "full-suite and changed-line mutation receipts unavailable", Misses: []string{}}}
		for _, u := range p.Unknown {
			r.UnknownByReason[u.Reason+":"+u.Detail]++
			r.UnknownByCategory[unknownCategory(u)]++
		}
		for _, s := range p.Selected {
			r.Tests += len(s.Tests)
		}
		pending = &r
		if baseline != "" {
			b, _, err := readPlan(baseline, scratch, parent)
			if err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(out, ref+".baseline.json"), b.Raw, 0600); err != nil {
				return err
			}
			compare(&r, b, p)
		}
		if safetyDir != "" {
			body, err := os.ReadFile(filepath.Join(safetyDir, ref+".json"))
			if err != nil {
				return err
			}
			diff, err := sourceDiff(root, parent, ref)
			if err != nil {
				return err
			}
			if _, err := git(scratch, "checkout", "--quiet", "--detach", "--force", parent); err != nil {
				return err
			}
			// The inventory depends on the tree, not the dirty range. Planning the
			// parent against itself enumerates selected plus excluded tests.
			b, _, err := readPlan(binary, scratch, parent)
			if err != nil {
				return err
			}
			r.Safety = safety(body, ref, parent, b, p, changedLines(diff))
		}
		if len(r.Unknown) > 0 || r.Safety.Status != "OBSERVED_NO_MISS" {
			qualified = false
		}
		output.Merges = append(output.Merges, r)
		pending = nil
		if err := writeReport(); err != nil {
			return err
		}
		fmt.Printf("merge=%s unknown=%d selected=%d tests=%d wallMs=%d safety=%s%s\n", ref, len(r.Unknown), r.Selected, r.Tests, r.WallMillis, r.Safety.Status, categorySummary(r.UnknownByCategory))
	}
	output.Accepted = qualified && output.Part == ""
	if err := writeReport(); err != nil {
		return err
	}
	if output.Part != "" && qualified {
		return fmt.Errorf("AZU-V0-009 NOT_ACCEPTED: part %s of the merge list only; see report.json", output.Part)
	}
	if !output.Accepted {
		return errors.New("AZU-V0-009 NOT_ACCEPTED: unknowns or missing/failed safety evidence; see report.json")
	}
	return nil
}
func main() {
	root := flag.String("root", ".", "repository root")
	binary := flag.String("corvint", "", "absolute candidate binary built from the tested implementation (required)")
	baseline := flag.String("baseline", "", "optional frozen baseline binary for unknown/selection deltas")
	list := flag.String("merges", "", "frozen full-SHA merge list (default script/affected-zero-unknown-merges.txt)")
	through := flag.String("through", "origin/main", "include all later first-parent merges through this revision")
	out := flag.String("out", "", "private evidence directory outside repository (required)")
	part := flag.String("part", "", "replay only slice I of N of the merge list, as I/N; a part is never accepted")
	observed := flag.String("observe", "", "instead of replaying, run the Go suites and changed-line mutants of this one full merge SHA and write its safety receipt")
	budget := flag.Duration("budget", 0, "with --observe, start no further test unit after this long; repeat the command to continue (default no limit)")
	receipts := flag.String("safety", "", "external full-suite/mutation receipt directory; absent stays NOT_PRODUCED")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "Usage: script/affected-zero-unknown-replay.sh --corvint /abs/corvint --out /abs/evidence [--baseline /abs/base] [--safety /abs/receipts] [--part I/N]\n       script/affected-zero-unknown-replay.sh --corvint /abs/corvint --out /abs/evidence --observe FULL_SHA [--budget 5m]\nReplays each exact frozen merge tree and subsequent first-parent merges. No safety receipt means NOT_ACCEPTED.")
		flag.PrintDefaults()
	}
	flag.Parse()
	observing := *observed != ""
	if *binary == "" || *out == "" || flag.NArg() != 0 || *budget < 0 || (!observing && *budget != 0) || (observing && (*baseline != "" || *receipts != "" || *part != "")) {
		flag.Usage()
		os.Exit(2)
	}
	if *list == "" {
		*list = filepath.Join(*root, "script/affected-zero-unknown-merges.txt")
	}
	var err error
	if observing {
		err = observe(*root, *binary, *list, *through, *observed, *out, *budget, os.Stdout)
	} else {
		err = run(*root, *binary, *baseline, *list, *through, *part, *out, *receipts)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
