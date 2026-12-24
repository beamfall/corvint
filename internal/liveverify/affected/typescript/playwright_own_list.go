package typescript

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// playwrightDefaultTestMatch is the testMatch a listing reports for a project that declares none.
const playwrightDefaultTestMatch = "**/*.@(spec|test).?(c|m)[jt]s?(x)"

// playwrightOwnList reads membership from the project settings of a listing the caller itself ran,
// when only a top-level spread keeps the config from being static (TJAA-V0-1164).
type playwrightOwnList struct {
	root, realRoot string
	listed         jsontext.Value
	// source is why and how the listing decided membership, or "" when the config did.
	source string
}

// PlaywrightDiscoveryFromOwnList is PlaywrightDiscoveryFromList for a caller that ran the listing
// itself, in this working tree, just before. When a top-level spread the config file does not
// prove is all that keeps the config's membership from being static, the listing's own resolved
// projects (name, testDir, testMatch and testIgnore) decide it, and membership says so and names
// the spread; it is "" when the config decides (TJAA-V0-1164). Every other check is unchanged: the
// listing must still name exactly the files those projects select in the bound sources.
func PlaywrightDiscoveryFromOwnList(root, configPath, revision string, listing []byte) (receipt []byte, membership string, err error) {
	own := &playwrightOwnList{}
	receipt, err = playwrightDiscoveryFromLists(root, configPath, revision, listing, nil, "", own)
	if err != nil {
		return nil, "", err
	}
	return receipt, own.source, nil
}

// projects is the playwrightMembership of the listing's config. The literal keys beside the spread
// must still be static, so the listing replaces nothing but what the spread hides.
func (own *playwrightOwnList) projects(configPath string, configBytes []byte, dynamicGrep bool) ([]PlaywrightProject, string, error) {
	projects, globalTestDir, static := staticPlaywrightProjects(configPath, configBytes, dynamicGrep)
	if static == nil {
		return projects, globalTestDir, nil
	}
	clean, err := stripComments(string(configBytes), false)
	if err != nil {
		return nil, "", static
	}
	export := readPlaywrightExport(clean)
	if export.spread == "" {
		return nil, "", static
	}
	literal, literalTestDir, unknown := parsePlaywrightProperties(configPath, clean, export.properties)
	if _, _, err := staticPlaywrightMembership(literal, literalTestDir, unknown, dynamicGrep); err != nil {
		return nil, "", err
	}
	projects, err = own.listedProjects()
	if err != nil {
		return nil, "", fmt.Errorf("%w; the listing's own projects cannot replace it: %w", static, err)
	}
	own.source = export.spread + "; projects, testDir, testMatch and testIgnore were read from the listing"
	return projects, ".", nil
}

// listedProjects reads the resolved projects of the listing.
func (own *playwrightOwnList) listedProjects() ([]PlaywrightProject, error) {
	var listed []struct {
		Name       *string  `json:"name"`
		TestDir    string   `json:"testDir"`
		TestMatch  []string `json:"testMatch"`
		TestIgnore []string `json:"testIgnore"`
	}
	if len(own.listed) == 0 {
		return nil, errors.New("it reports no projects")
	}
	if err := json.Unmarshal(own.listed, &listed); err != nil {
		return nil, fmt.Errorf("they are not readable: %v", err)
	}
	if len(listed) == 0 {
		return nil, errors.New("it reports no projects")
	}
	projects, names := []PlaywrightProject{}, map[string]bool{}
	for _, entry := range listed {
		if entry.Name == nil || names[*entry.Name] {
			return nil, errors.New("a project has no name of its own")
		}
		names[*entry.Name] = true
		directory, ok := own.directory(entry.TestDir)
		if !ok {
			return nil, fmt.Errorf("project %q testDir %q is not a directory under the repository root", *entry.Name, entry.TestDir)
		}
		project := PlaywrightProject{Name: *entry.Name, TestDir: directory, TestMatch: entry.TestMatch, TestIgnore: entry.TestIgnore}
		if len(entry.TestMatch) == 0 {
			return nil, fmt.Errorf("project %q reports no testMatch", *entry.Name)
		}
		if len(entry.TestMatch) != 1 || entry.TestMatch[0] != playwrightDefaultTestMatch {
			if project.matchers, ok = playwrightListedMatchers(entry.TestMatch); !ok {
				return nil, fmt.Errorf("project %q testMatch contains an unsupported matcher", *entry.Name)
			}
		}
		if project.ignores, ok = playwrightListedMatchers(entry.TestIgnore); !ok {
			return nil, fmt.Errorf("project %q testIgnore contains an unsupported matcher", *entry.Name)
		}
		projects = append(projects, project)
	}
	return projects, nil
}

// directory returns the repository-relative path of a listed absolute testDir. It does not resolve
// symbolic links, so checkPlaywrightSkippedDirectories still refuses a testDir reached through one.
func (own *playwrightOwnList) directory(absolute string) (string, bool) {
	root, err := filepath.Abs(own.root)
	if err != nil || !filepath.IsAbs(absolute) {
		return "", false
	}
	for _, base := range []string{own.realRoot, root} {
		relative, err := filepath.Rel(base, absolute)
		if err != nil {
			continue
		}
		if relative = filepath.ToSlash(relative); relative == "." || affected.ValidRelativePath(relative) {
			return relative, true
		}
	}
	return "", false
}

// playwrightListedMatchers compiles the matchers a listing reports: a glob as its text, and a
// regular expression as its literal.
func playwrightListedMatchers(values []string) ([]playwrightMatcher, bool) {
	matchers := []playwrightMatcher{}
	for _, value := range values {
		raw := value
		if _, _, regex := playwrightRegexLiteral(value); !regex {
			raw = strconv.Quote(value)
		}
		matcher, ok := compilePlaywrightMatcher(raw)
		if !ok {
			return nil, false
		}
		matchers = append(matchers, matcher)
	}
	return matchers, true
}
