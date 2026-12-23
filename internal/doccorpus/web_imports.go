package doccorpus

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/Beamfall/corvint/internal/contextindex"
)

// webImportGapNames bounds the specifiers one gap names; the gap still counts them all.
const (
	webImportGapNames     = 16
	webImportGapNameBytes = 128
)

// webImportGaps are the reasons a recorded TypeScript or JavaScript specifier leaves no relation
// (DCP-V1-863), in the order one file reports them.
var webImportGaps = []string{
	webImportUnresolved: "no relation, because the import resolver finds neither one repository file nor a declared package",
	webImportOutside:    "no relation to a file, because the imported repository file is not among this provider's collected inputs",
	webImportNameTaken:  "no relation to a package, because the package name is unusable as an identifier or its identifier names another record",
	webImportNoAnchor:   "no relation, because the import line cannot be anchored or the relation has no usable identifier",
}

const (
	webImportUnresolved = iota
	webImportOutside
	webImportNameTaken
	webImportNoAnchor
)

// webImportsUnread are the file types whose imports the index records from a text scan, which no
// relation reads: their importers get one gap instead (DCP-V1-860, DCP-V1-864).
var webImportsUnread = []string{".mts", ".cts", ".vue", ".svelte"}

const webImportFileType = "no relation, because the imports of this file type are not read as evidence"

// webImporter is a native provider with the identifiers of its file subjects.
type webImporter struct {
	provider Provider
	files    map[string]bool
}

// webImportState is what the web imports of one compile share: the import resolver of each
// revision, the identifiers taken so far, the package subjects they created and, for one provider
// at a time, how many imports had a relation to record and how many the record bound dropped.
type webImportState struct {
	resolvers          map[string]*contextindex.WebImportResolver
	taken, packages    map[string]bool
	relatable, dropped int
	firstDropped       string
}

// webImports records what each native TypeScript or JavaScript input imports (DCP-V1-860 to
// DCP-V1-866, proposed). The specifiers are the ones the index records, and contextindex's import
// resolver alone decides what each one names: a repository file, a package, both for a workspace
// package mapped to its own source, or nothing. It runs after every other subject, claim and
// relation of the compile is known, and only adds what fits beside them and takes no identifier
// of theirs, so none of them depends on a web input.
func (c *compiler) webImports() {
	state := &webImportState{resolvers: map[string]*contextindex.WebImportResolver{}, packages: map[string]bool{}}
	gaps, relations := len(c.artifact.Gaps), len(c.artifact.Relations)
	for _, importer := range c.webImporters {
		if c.derivation.webRefusal != "" {
			c.refusedWebImports(importer)
			continue
		}
		state.relatable, state.dropped, state.firstDropped = 0, 0, ""
		for _, in := range c.manifest.Inputs {
			if from, ok := c.webImportSource(importer, in); ok {
				c.webImportsOf(importer, in, from, state)
			}
		}
		if state.dropped > 0 {
			c.webImportBoundGap(importer.provider, fmt.Sprintf("record bound %d records (%s) reached; related %d of %d imports that name a file or a package, %d dropped, the first %s", c.manifest.recordLimit(), c.manifest.Schema, state.relatable-state.dropped, state.relatable, state.dropped, state.firstDropped))
		}
	}
	// A compile already without them has no smaller retry left.
	c.webRecorded = c.derivation.webRefusal == "" && (len(c.artifact.Gaps) > gaps || len(c.artifact.Relations) > relations)
}

// webImportRemedy names the manifest schema that raises the record and output bounds, when m has the
// lower ones.
func (m Manifest) webImportRemedy() string {
	if m.Schema != ManifestSchema {
		return ""
	}
	return "; a " + ManifestSchemaV2 + " manifest raises the record and output bounds"
}

// webImportBoundGap states that a bound kept web imports out.
func (c *compiler) webImportBoundGap(provider Provider, reason string) {
	c.artifact.Gaps = append(c.artifact.Gaps, Gap{provider.ID + ":web-imports", "not-collected", "web import bound: " + reason + c.manifest.webImportRemedy()})
}

// refusedWebImports counts the web imports of a corpus that was refused with them.
func (c *compiler) refusedWebImports(importer webImporter) {
	files, specifiers, unread := 0, 0, 0
	for _, in := range c.manifest.Inputs {
		if _, ok := c.webImportSource(importer, in); !ok {
			continue
		}
		index := c.indexes[in.Revision]
		if n := len(index.Imports[in.Path]); n > 0 {
			files++
			specifiers += n
		}
		if text, valid, loaded := index.Sources[in.Path].Text(); valid && loaded && contextindex.WebSource(in.Path) {
			_, calls := contextindex.WebImportStatements(text)
			unread += calls
		}
	}
	if files == 0 && unread == 0 {
		return
	}
	reason := fmt.Sprintf("the compile with web imports was refused (%s); none of the %s of %s has a relation", c.derivation.webRefusal, plural(specifiers, "imported specifier"), plural(files, "file"))
	if unread > 0 {
		reason += "; " + unreadWebImports(unread)
	}
	c.webImportBoundGap(importer.provider, reason)
}

// unreadWebImports counts the calls that may import a module no one can read off the text.
func unreadWebImports(calls int) string {
	if calls == 1 {
		return "1 require() or computed import() call is not read as an import"
	}
	return fmt.Sprintf("%d require() or computed import() calls are not read as imports", calls)
}

// webImportSource is the subject of an input whose imports are read or counted: a file of the
// provider with a TypeScript or JavaScript suffix, or with one of webImportsUnread and an import.
func (c *compiler) webImportSource(importer webImporter, in Input) (string, bool) {
	unread := slices.Contains(webImportsUnread, path.Ext(in.Path)) && len(c.indexes[in.Revision].Imports[in.Path]) > 0
	if in.Provider != importer.provider.ID || !unread && !contextindex.WebSource(in.Path) {
		return "", false
	}
	from := importer.provider.ID + ":file:" + c.manifest.nativeQualifier(in.Revision) + in.Path
	return from, importer.files[from]
}

// webImportsOf records the imports of one input as relations of the subject from.
func (c *compiler) webImportsOf(importer webImporter, in Input, from string, state *webImportState) {
	provider, index, q := importer.provider, c.indexes[in.Revision], c.manifest.nativeQualifier(in.Revision)
	gap := func(reason string) {
		c.artifact.Gaps = append(c.artifact.Gaps, Gap{from, "not-collected", reason})
	}
	specifiers := slices.Sorted(maps.Keys(index.Imports[in.Path]))
	if !contextindex.WebSource(in.Path) {
		gap(webImportGap(webImportFileType, specifiers))
		return
	}
	text, valid, loaded := index.Sources[in.Path].Text()
	if !valid || !loaded {
		return
	}
	resolver := state.resolvers[in.Revision]
	if resolver == nil {
		resolver = contextindex.NewWebImportResolver(index)
		state.resolvers[in.Revision] = resolver
	}
	if state.taken == nil {
		state.taken = c.takenIDs()
	}
	lines, unread := contextindex.WebImportStatements(text)
	missed := make([][]string, len(webImportGaps))
	for _, specifier := range specifiers {
		line, stated := lines[specifier]
		if !stated && unread > 0 {
			// Only a computed import() holds it, and the unread gap counts that call.
			continue
		}
		miss := func(reason int) { missed[reason] = append(missed[reason], specifier) }
		resolution := resolver.Resolve(in.Path, specifier)
		name, isPackage := resolver.Package(in.Path, specifier, resolution)
		target := ""
		if resolution.State == contextindex.WebImportRepository {
			if target = provider.ID + ":file:" + q + resolution.Target; !importer.files[target] {
				miss(webImportOutside)
				target = ""
			}
		} else if !isPackage {
			miss(webImportUnresolved)
			continue
		}
		to := provider.ID + ":package:" + name
		if isPackage && (!identifier(to) || !textOK(name) || state.taken[to] && !state.packages[to]) {
			miss(webImportNameTaken)
			isPackage = false
		}
		if target == "" && !isPackage {
			continue
		}
		evidence, ok := c.webImportEvidence(in, line)
		var relations []Relation
		var subjects []Subject
		if isPackage {
			relations = append(relations, Relation{provider.ID + ":imports:" + q + in.Path + ":" + specifier, from, to, "imports", provider.ID, evidence})
			if !state.packages[to] {
				subjects = append(subjects, Subject{to, "package", name, provider.ID, evidence, nil})
			}
		}
		if target != "" {
			relations = append(relations, Relation{provider.ID + ":imports-file:" + q + in.Path + ":" + specifier, from, target, "imports", provider.ID, evidence})
		}
		if !ok || slices.ContainsFunc(relations, func(r Relation) bool { return !identifier(r.ID) || state.taken[r.ID] }) {
			miss(webImportNoAnchor)
			continue
		}
		state.relatable++
		if limit := c.manifest.recordLimit(); len(c.artifact.Subjects)+len(subjects) > limit || len(c.artifact.Relations)+len(relations) > limit {
			if state.dropped++; state.dropped == 1 {
				state.firstDropped = shownSpecifier(specifier) + " of " + q + in.Path
			}
			continue
		}
		for _, s := range subjects {
			state.taken[s.ID], state.packages[s.ID] = true, true
		}
		for _, r := range relations {
			state.taken[r.ID] = true
		}
		c.artifact.Subjects = append(c.artifact.Subjects, subjects...)
		c.artifact.Relations = append(c.artifact.Relations, relations...)
	}
	for reason, names := range missed {
		if len(names) > 0 {
			gap(webImportGap(webImportGaps[reason], names))
		}
	}
	if unread > 0 {
		gap(unreadWebImports(unread))
	}
}

// takenIDs are the identifiers of every record of the artifact so far, which no web import may take
// (DCP-V1-865).
func (c *compiler) takenIDs() map[string]bool {
	taken := map[string]bool{}
	for _, s := range c.artifact.Subjects {
		taken[s.ID] = true
		for _, id := range s.AlternateIDs {
			taken[id] = true
		}
	}
	for _, claim := range c.artifact.Claims {
		taken[claim.ID] = true
	}
	for _, r := range c.artifact.Relations {
		taken[r.ID] = true
	}
	for _, o := range c.artifact.Observations {
		taken[o.Link.ID] = true
	}
	for _, g := range c.artifact.SuppliedGaps {
		taken[g.ID] = true
	}
	for _, j := range c.artifact.Journeys {
		taken[j.ID] = true
	}
	return taken
}

// webImportEvidence is the evidence rule of a Go import at the line that holds the specifier. ok is
// false when there is no such line or it cannot be anchored, as one line over the span bound of a
// minified source cannot: that costs the import its relation, not the corpus its build.
func (c *compiler) webImportEvidence(in Input, line int) (Evidence, bool) {
	if line == 0 {
		return Evidence{}, false
	}
	anchor, err := c.anchor(in.Revision, in.Path, line, line, "syntax", "source", "native TypeScript or JavaScript import declaration")
	if err != nil {
		return Evidence{}, false
	}
	return Evidence{Derivation: "source-derived", Trust: "generated", State: "supported", Freshness: "fresh", Anchors: []Anchor{anchor}, Limitations: []string{"syntactic import only; runtime applicability and dependency contents unknown"}}, true
}

// webImportGap is one gap for every specifier of a file that lacks a relation for one reason.
func webImportGap(reason string, specifiers []string) string {
	shown := make([]string, 0, webImportGapNames)
	for _, specifier := range specifiers[:min(len(specifiers), webImportGapNames)] {
		shown = append(shown, shownSpecifier(specifier))
	}
	more := ""
	if hidden := len(specifiers) - len(shown); hidden > 0 {
		more = fmt.Sprintf(" and %d more", hidden)
	}
	have := "have"
	if len(specifiers) == 1 {
		have = "has"
	}
	return fmt.Sprintf("%s %s %s: %s%s", plural(len(specifiers), "imported specifier"), have, reason, strings.Join(shown, ", "), more)
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

func shownSpecifier(specifier string) string {
	if len(specifier) > webImportGapNameBytes {
		specifier = strings.ToValidUTF8(specifier[:webImportGapNameBytes], "") + "..."
	}
	return strconv.Quote(specifier)
}
