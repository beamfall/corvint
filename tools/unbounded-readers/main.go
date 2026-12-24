// SPDX-License-Identifier: Apache-2.0
// unbounded-readers is the AFP-V0-025 ratchet: it fails when a test unit selected on
// every change (AFP-V0-012 rule (d)) is not in the repository's recorded set. It
// also ratchets the readers of the record directories every change adds an entry
// to (AFP-V0-2745, records.go).
package main

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
	"github.com/Beamfall/corvint/internal/liveverify/affected/languages"
	"github.com/Beamfall/corvint/internal/liveverify/affected/shell"
)

const (
	profile    = "corvint-unbounded-reader-set/0"
	recordPath = ".corvint/unbounded-readers.json"
	maxInput   = 1 << 16
)

type report struct {
	Profile    string   `json:"profile"`
	OK         bool     `json:"ok"`
	Count      int      `json:"count"`
	Units      []string `json:"units"`
	Unrecorded []string `json:"unrecorded"`
	Unreasoned []string `json:"unreasoned"`
	Stale      []string `json:"stale"`
}

type record struct {
	Profile string            `json:"profile"`
	Units   []string          `json:"units"`
	Reasons map[string]string `json:"reasons"`
}

// readRecord reads the closed {profile, units, reasons} record. units names the
// admitted unbounded test directories, strictly ascending; reasons maps them to
// the unbounded read and why it cannot be declared (AFP-V0-023). A unit without
// a reason is reported by run (AFP-V0-033), not refused here, so the message
// names it.
func readRecord(root string) (record, error) {
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(recordPath)))
	if err != nil {
		return record{}, err
	}
	var out record
	// json/v2 matches member names exactly and refuses a duplicate member or trailing data.
	bad := len(raw) > maxInput || json.Unmarshal(raw, &out, json.RejectUnknownMembers(true)) != nil ||
		out.Profile != profile || out.Units == nil || out.Reasons == nil
	for i, directory := range out.Units {
		bad = bad || directory == "" || i > 0 && out.Units[i-1] >= directory
	}
	for directory, reason := range out.Reasons {
		bad = bad || !slices.Contains(out.Units, directory) || strings.TrimSpace(reason) == ""
	}
	if bad {
		return record{}, fmt.Errorf("%s: want exactly {\"profile\":%q,\"units\":[DIRECTORY...],\"reasons\":{DIRECTORY:REASON}} with units strictly ascending and every reasons directory in units", recordPath, profile)
	}
	return out, nil
}

// unboundedTests lists the directories of the unbounded units that have tests:
// the ones any change selects. A unit whose identity is its one test file (a
// shell test, NSA-V0-011, or a Python test module, AFP-V0-884) is listed by
// that file, since one directory holds many such units. It also maps each listed directory to its unit ids.
func unboundedTests(graph *affected.Graph) ([]string, map[string][]string) {
	directories := []string{}
	ids := map[string][]string{}
	for _, id := range graph.UnboundedReaders() {
		unit, ok := graph.Unit(id)
		directory := ""
		switch {
		case !ok || len(unit.Tests) == 0:
			continue
		case len(unit.Tests) == 1 && (strings.HasSuffix(id, ":"+unit.Tests[0]) || strings.HasPrefix(id, "python:")):
			directory = unit.Tests[0]
		default:
			directory = path.Dir(unit.Tests[0])
		}
		directories = append(directories, directory)
		ids[directory] = append(ids[directory], id)
	}
	sort.Strings(directories)
	return directories, ids
}

// explain names, for one unrecorded unit, the import chain that makes it an
// unbounded reader (AFP-V0-500): the importing unit, each edge, and the unit
// whose own read is unbounded, so a new import is named instead of bisected.
func explain(graph *affected.Graph, id string) string {
	chain, reads := graph.UnboundedChain(id)
	if len(chain) == 0 {
		return id + ": no recorded cause"
	}
	if len(chain) == 1 {
		return fmt.Sprintf("%s: its own read is unbounded (%s)", id, reads)
	}
	edges := make([]string, 0, len(chain)-1)
	for i := len(chain) - 1; i > 0; i-- {
		unit, _ := graph.Unit(chain[i])
		verb := " reaches "
		switch {
		case slices.Contains(unit.Imports, chain[i-1]):
			verb = " imports "
		case slices.Contains(unit.TestImports, chain[i-1]):
			verb = " test-imports "
		}
		edges = append(edges, chain[i]+verb+chain[i-1])
	}
	return fmt.Sprintf("%s: import chain %s; %s is the unbounded reader (%s)", id, strings.Join(edges, ", "), chain[0], reads)
}

// sourceLine matches a shell `source`, `.` or bats `load` command and its
// target word.
var sourceLine = regexp.MustCompile(`^\s*(?:source|\.|load)\s+("[^"]*"|'[^']*'|\S+)`)

// dynamicSources names, as file:line hints, each `source`, `.` or `load` line
// of the unit whose own read is shell:dynamic-source, the unit's import chain
// ends at, with a computed target (ASD-V0-614): the line and the literal path
// that would bound it, or, for a script that sources itself through "$0", the
// helper file that would.
func dynamicSources(root string, graph *affected.Graph, id string) []string {
	chain, _ := graph.UnboundedChain(id)
	if len(chain) == 0 {
		return nil
	}
	unit, ok := graph.Unit(chain[0])
	if !ok || unit.UnboundedReads != shell.UnboundedDynamicSource {
		return nil
	}
	var hints []string
	for _, file := range unit.Tests {
		body, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
		if err != nil {
			continue
		}
		for number, line := range strings.Split(string(body), "\n") {
			match := sourceLine.FindStringSubmatch(line)
			if match == nil || !strings.Contains(match[1], "$") {
				continue
			}
			target := strings.Trim(match[1], `"'`)
			hint := fmt.Sprintf("  %s:%d sources %s, a computed path (%s): spell it as a literal path, such as \"$(dirname \"$0\")/NAME.sh\" or a repository-relative path, or add %q to units in %s with a reasons entry naming the read",
				file, number+1, match[1], shell.UnboundedDynamicSource, file, recordPath)
			if target == "$0" || target == "${0}" || target == "${BASH_SOURCE[0]}" {
				hint = fmt.Sprintf("  %s:%d sources itself through %s, a computed path (%s): move the functions it shares into a helper file beside it and source that by a literal path, such as \"$(dirname \"$0\")/NAME-lib.sh\", or add %q to units in %s with a reasons entry naming the read",
					file, number+1, match[1], shell.UnboundedDynamicSource, file, recordPath)
			}
			// V1-4117: the shell declaration is no route for this read.
			hints = append(hints, hint+fmt.Sprintf("; %s bounds only %s units (TSP-V0-950)", affected.ShellReadScopesPath, shell.UnboundedRunsToolchain))
		}
	}
	return hints
}

// droppedDeclarations lists, sorted, the package directories that HEAD's
// committed declaration names and the working tree's copy no longer does. Without Git,
// a commit or a readable committed declaration it lists none. tools/test-read-scopes-check holds
// the same reader; the two main packages cannot share it.
func droppedDeclarations(root string) []string {
	// "HEAD:./" resolves against root, not an enclosing repository's top level.
	command := exec.Command("git", "-C", root, "show", "HEAD:./"+affected.ReadScopesPath)
	command.Stderr = io.Discard
	committed, err := command.Output()
	if err != nil {
		return nil
	}
	current, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(affected.ReadScopesPath)))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	var before, after struct {
		Packages map[string]any `json:"packages"`
	}
	if json.Unmarshal(committed, &before) != nil || len(current) > 0 && json.Unmarshal(current, &after) != nil {
		return nil
	}
	var dropped []string
	for _, directory := range slices.Sorted(maps.Keys(before.Packages)) {
		if _, ok := after.Packages[directory]; !ok {
			dropped = append(dropped, directory)
		}
	}
	return dropped
}

func run(root string, stdout, stderr io.Writer) int {
	root, err := filepath.Abs(root)
	if err != nil {
		fmt.Fprintln(stderr, "unbounded-readers:", err)
		return 2
	}
	recorded, err := readRecord(root)
	if err != nil {
		fmt.Fprintln(stderr, "unbounded-readers:", err)
		return 2
	}
	records, err := readRecordReaders(root)
	if err != nil {
		fmt.Fprintln(stderr, "unbounded-readers:", err)
		return 2
	}
	graph, err := affected.Build(context.Background(), root, languages.All()...)
	if err != nil {
		fmt.Fprintln(stderr, "unbounded-readers:", err)
		return 2
	}
	units, ids := unboundedTests(graph)
	// A set, not a count: two changes that each add a unit and its entry merge to a
	// record that still names both, where two identical edits of a count would not.
	unrecorded, unreasoned, stale := []string{}, []string{}, []string{}
	for i, directory := range units {
		// A second unbounded unit in one directory has no entry of its own.
		if !slices.Contains(recorded.Units, directory) || i > 0 && units[i-1] == directory {
			unrecorded = append(unrecorded, directory)
		}
	}
	for _, directory := range recorded.Units {
		if !slices.Contains(units, directory) {
			stale = append(stale, directory)
		}
		// Every admitted unit names its unbounded read (AFP-V0-033); a stale one
		// still needs it, so removing a reason never passes in place of the entry.
		if _, ok := recorded.Reasons[directory]; !ok {
			unreasoned = append(unreasoned, directory)
		}
	}
	// TSP-V0-831 (V1-4254): a shell read-scope entry the plugin refused leaves its
	// test unbounded; refuse it here so a merge that invalidates one is caught.
	var invalidScopes []string
	for _, reason := range graph.Frontier() {
		if strings.HasPrefix(reason, shell.FrontierShellReadScopesInvalid) {
			invalidScopes = append(invalidScopes, reason)
		}
	}
	out := report{Profile: profile, OK: len(unrecorded) == 0 && len(unreasoned) == 0 && len(invalidScopes) == 0, Count: len(units), Units: units, Unrecorded: unrecorded, Unreasoned: unreasoned, Stale: stale}
	encoded, err := json.Marshal(out, jsontext.WithIndent("  "))
	if err != nil {
		fmt.Fprintln(stderr, "unbounded-readers:", err)
		return 2
	}
	fmt.Fprintln(stdout, string(encoded))
	// A stale entry only reports: failing on it would break a merge of one change
	// that bounds a package with another that still lists it.
	if len(stale) > 0 {
		fmt.Fprintf(stderr, "unbounded-readers: %s records %v, which are not unbounded test packages; remove the entries to keep the gain.\n", recordPath, stale)
	}
	if len(unrecorded) > 0 {
		fmt.Fprintf(stderr, "unbounded-readers: %v are selected on every change and are not in units of %s. Declare each package's reads in %s (AFP-V0-023) or keep them inside its directory; add it to units only when neither is possible, as for a package whose tests launch a nested sandbox recorded in .corvint/test-nested-sandboxes.json (AFP-V0-615); a shell test is registered as described in docs/SHELL-TEST-REGISTRATION.md.\n",
			unrecorded, recordPath, affected.ReadScopesPath)
		dropped := droppedDeclarations(root)
		for _, directory := range slices.Compact(slices.Clone(unrecorded)) {
			// V1-3780, TSP-V0-723: name the record's entry shape, so the last-resort
			// route needs no reading of the record's reader first.
			fmt.Fprintf(stderr, "  %s: to record it, insert %q into units of %s in ascending order and add %q: \"<the unbounded read, and why %s cannot declare it>\" to its reasons\n",
				directory, directory, recordPath, directory, affected.ReadScopesPath)
			if slices.Contains(dropped, directory) {
				// AFP-V0-2540 (V1-4532): a declaration removed from the working
				// tree is the usual cause, and the fix is in the other file.
				fmt.Fprintf(stderr, "  %s: likely cause: its entry in %s, declared at HEAD, was removed from the working tree; restore it, or record the package as above\n",
					directory, affected.ReadScopesPath)
			}
			for _, id := range ids[directory] {
				fmt.Fprintf(stderr, "  %s\n", explain(graph, id))
				for _, hint := range dynamicSources(root, graph, id) {
					fmt.Fprintln(stderr, hint)
				}
				if unit, ok := graph.Unit(id); ok && unit.UnboundedReads == shell.UnboundedRunsToolchain {
					// V1-3320, TSP-V0-951: a toolchain-running shell unit is bounded by
					// the shell read-scope declaration, else recorded in units.
					fmt.Fprintf(stderr, "  %s runs a build or language toolchain (%s): declare the paths it reads outside its directory in %s (TSP-V0-950), or add %q to units in %s with a reasons entry naming the toolchain read; %s is keyed by Go package and cannot bound a shell unit (docs/SHELL-TEST-REGISTRATION.md).\n",
						directory, shell.UnboundedRunsToolchain, affected.ShellReadScopesPath, directory, recordPath, affected.ReadScopesPath)
				}
			}
		}
	}
	if len(unreasoned) > 0 {
		fmt.Fprintf(stderr, "unbounded-readers: %v in units of %s have no entry in reasons. Name the read that is unbounded and why %s cannot declare it (AFP-V0-033).\n",
			unreasoned, recordPath, affected.ReadScopesPath)
	}
	for _, reason := range invalidScopes {
		fmt.Fprintf(stderr, "unbounded-readers: %s refused: %s; remove or fix the entry (TSP-V0-831), and record the test in units of %s if it cannot be bounded.\n",
			affected.ShellReadScopesPath, reason, recordPath)
	}
	// AFP-V0-2745: the record directory readers are a second set on the same graph.
	if !checkRecordReaders(root, graph, records, stderr) || !out.OK {
		return 1
	}
	return 0
}

func main() {
	root := flag.String("root", ".", "repository root")
	flag.Parse()
	if flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "usage: unbounded-readers [--root DIR]")
		os.Exit(2)
	}
	os.Exit(run(*root, os.Stdout, os.Stderr))
}
