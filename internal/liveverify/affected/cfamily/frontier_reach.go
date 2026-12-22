// SPDX-License-Identifier: Apache-2.0
package cfamily

import (
	"path"
	"strings"
)

// proseSuffixes name documents no C-family build description is written in. A
// text file is absent on purpose: `CMakeLists.txt` is one.
var proseSuffixes = []string{".md", ".markdown", ".rst", ".adoc", ".asciidoc"}

// SourceBoundFrontiers names the permanent link-graph reason (AFP-V0-511,
// SATS-V0-771). Its hidden edge joins two owned sources through a build
// description, and a unit that names a foreign file records it as a path token.
// Every other reason hides an include or a file nothing could read, which may
// bind any path, so it stays path-open.
func (Language) SourceBoundFrontiers() []string { return []string{FrontierLinkGraph} }

// SourceOnlyFrontiers states that the bare link-graph reason needs no located
// site to exclude a foreign path. The files whose own reads the plugin cannot
// bound are its recorded sites (affected.Result.FrontierSites), and while there
// is one the reason bears on every unowned path (SATS-V0-771).
func (language Language) SourceOnlyFrontiers() []string { return language.SourceBoundFrontiers() }

// FixtureClosedFrontiers names no reason: an unread build description may lie in
// any directory.
func (Language) FixtureClosedFrontiers() []string { return nil }

// ResolutionInput reports every path but prose (SATS-V0-771). The plugin
// resolves includes against every repository file and reads no build
// description, so it cannot tell a build input from any other file, and only a
// document is known to be none.
func (Language) ResolutionInput(relative string) bool {
	return !hasAnySuffix(strings.ToLower(path.Base(relative)), proseSuffixes)
}
