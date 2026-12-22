package doccorpus

import (
	"fmt"
	"path"
	"sort"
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

// nativeWebImports records what each native TypeScript or JavaScript input imports (DCP-V1-860 to
// DCP-V1-864, proposed). The specifiers are the ones the index records, and contextindex's import
// resolver alone decides what each one names: a repository file, a package, both for a workspace
// package mapped to its own source, or nothing. It runs after every Go import of the provider, so
// a Go package identifier is always known first and no Go record depends on a web input.
func (c *compiler) nativeWebImports(provider Provider, files map[string]bool) error {
	resolvers := map[string]*contextindex.WebImportResolver{}
	var used *webImportIDs
	packages := map[string]bool{}
	for _, in := range c.manifest.Inputs {
		if in.Provider != provider.ID || !contextindex.WebSource(in.Path) {
			continue
		}
		index, q := c.indexes[in.Revision], c.manifest.nativeQualifier(in.Revision)
		from := provider.ID + ":file:" + q + in.Path
		if !files[from] {
			continue
		}
		text, valid, loaded := index.Sources[in.Path].Text()
		if !valid || !loaded {
			continue
		}
		if used == nil {
			used = c.webImportIDs(provider)
		}
		resolver := resolvers[in.Revision]
		if resolver == nil {
			resolver = contextindex.NewWebImportResolver(index)
			resolvers[in.Revision] = resolver
		}
		specifiers := []string{}
		for specifier := range index.Imports[in.Path] {
			specifiers = append(specifiers, specifier)
		}
		sort.Strings(specifiers)
		lines, unrecorded := contextindex.WebImportStatements(text)
		gaps := make([][]string, len(webImportGaps))
		for _, specifier := range specifiers {
			gap := func(reason int) { gaps[reason] = append(gaps[reason], specifier) }
			resolution := resolver.Resolve(in.Path, specifier)
			name, isPackage := resolver.Package(in.Path, specifier, resolution)
			target := ""
			if resolution.State == contextindex.WebImportRepository {
				if target = provider.ID + ":file:" + q + resolution.Target; !files[target] {
					gap(webImportOutside)
					target = ""
				}
			} else if !isPackage {
				gap(webImportUnresolved)
				continue
			}
			to := provider.ID + ":package:" + name
			if isPackage && (!identifier(to) || !textOK(name) || used.names(to)) {
				gap(webImportNameTaken)
				isPackage = false
			}
			if target == "" && !isPackage {
				continue
			}
			evidence, ok := c.webImportEvidence(in, lines[specifier])
			packageRelation := provider.ID + ":imports:" + q + in.Path + ":" + specifier
			fileRelation := provider.ID + ":imports-file:" + q + in.Path + ":" + specifier
			if !ok || !identifier(fileRelation) || used.records[packageRelation] || used.records[fileRelation] {
				gap(webImportNoAnchor)
				continue
			}
			if isPackage {
				if !packages[to] {
					c.artifact.Subjects = append(c.artifact.Subjects, Subject{to, "package", name, provider.ID, evidence, nil})
					packages[to] = true
				}
				c.artifact.Relations = append(c.artifact.Relations, Relation{packageRelation, from, to, "imports", provider.ID, evidence})
			}
			if target != "" {
				c.artifact.Relations = append(c.artifact.Relations, Relation{fileRelation, from, target, "imports", provider.ID, evidence})
			}
			if len(c.artifact.Subjects) > c.manifest.recordLimit() || len(c.artifact.Relations) > c.manifest.recordLimit() {
				return fail("native relation bound exceeded")
			}
		}
		for reason, names := range gaps {
			if len(names) > 0 {
				c.artifact.Gaps = append(c.artifact.Gaps, Gap{from, "not-collected", webImportGap(webImportGaps[reason], names)})
			}
		}
		if unrecorded > 0 {
			c.artifact.Gaps = append(c.artifact.Gaps, Gap{from, "not-collected", fmt.Sprintf("%d require() or computed import() calls are not read as imports", unrecorded)})
		}
	}
	return nil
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

// webImportIDs are the identifiers a web import must not take: records holds every record so far,
// manifests the package identifiers the repository inventory derives from manifest paths later,
// each of which also prefixes the identifiers of its claims.
type webImportIDs struct {
	records, manifests map[string]bool
}

func (c *compiler) webImportIDs(provider Provider) *webImportIDs {
	used := &webImportIDs{records: map[string]bool{}, manifests: map[string]bool{}}
	for _, s := range c.artifact.Subjects {
		used.records[s.ID] = true
	}
	for _, claim := range c.artifact.Claims {
		used.records[claim.ID] = true
	}
	for _, r := range c.artifact.Relations {
		used.records[r.ID] = true
	}
	for _, in := range c.manifest.Inputs {
		if base := path.Base(in.Path); base == "package.json" || base == "go.mod" || strings.HasSuffix(base, ".gemspec") {
			used.manifests[provider.ID+":package:"+c.manifest.nativeQualifier(in.Revision)+in.Path] = true
		}
	}
	return used
}

// names reports whether a package identifier already names another record.
func (used *webImportIDs) names(id string) bool {
	if used.records[id] || used.manifests[id] {
		return true
	}
	for i, character := range id {
		if character == ':' && used.manifests[id[:i]] {
			return true
		}
	}
	return false
}

// webImportGap is one gap for every specifier of a file that lacks a relation for one reason.
func webImportGap(reason string, specifiers []string) string {
	shown := make([]string, 0, webImportGapNames)
	for _, specifier := range specifiers[:min(len(specifiers), webImportGapNames)] {
		if len(specifier) > webImportGapNameBytes {
			specifier = strings.ToValidUTF8(specifier[:webImportGapNameBytes], "") + "..."
		}
		shown = append(shown, strconv.Quote(specifier))
	}
	more := ""
	if hidden := len(specifiers) - len(shown); hidden > 0 {
		more = fmt.Sprintf(" and %d more", hidden)
	}
	return fmt.Sprintf("%d imported specifiers have %s: %s%s", len(specifiers), reason, strings.Join(shown, ", "), more)
}
