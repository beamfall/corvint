// SPDX-License-Identifier: Apache-2.0

package affected

import "slices"

// OpenImport is one import of a source file for which the graph may hold no edge: a specifier the
// plugin did not resolve to a module it owns, or resolved to one its unit has no edge to, and did
// not prove to name an external package. It says what the import may name, so a reader that must
// not miss a reach can tell where the graph's edges end. It selects nothing.
type OpenImport struct {
	// Specifier is the import as the file writes it, less a loader prefix, query and fragment. It is
	// empty for loading whose target the plugin could not read: a computed import, or source it could
	// not parse.
	Specifier string `json:"specifier"`
	// Paths are the repository paths the specifier may name, as the import writes them: each a file,
	// or one less its extension or its index file.
	Paths []string `json:"paths,omitempty"`
	// Directories are the repository directories the import loads files of. A module there
	// that the plugin owns and the import may load is linked, or is an open import of its own.
	Directories []string `json:"directories,omitempty"`
	// Unproved is set when nothing proves that the import names only Paths and Directories, so it may
	// load any file when none of them exists. It is unset for a relative path and for a package known
	// to be external, whose Paths an alias might name instead.
	Unproved bool `json:"unproved,omitzero"`
}

// OpenImports lists the imports of a repository file for which the graph may hold no edge.
func (graph *Graph) OpenImports(file string) []OpenImport {
	return slices.Clone(graph.openImports[file])
}
