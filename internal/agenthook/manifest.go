// SPDX-License-Identifier: Apache-2.0

package agenthook

import (
	"cmp"
	"slices"
	"strings"

	"github.com/Beamfall/corvint/internal/capcatalog"
)

// ManifestSchema names the manifest's shape. Any change to the fields or to what they
// mean needs a new number (AGT-V1-004).
const ManifestSchema = "corvint-agent-manifest/1"

// Skills are the skills every package ships (AGT-V1-011).
var Skills = []string{"tests", "docs", "tasks"}

// Manifest is what a package generator needs to know about this binary.
type Manifest struct {
	Schema     string           `json:"schema"`
	Version    string           `json:"version"`
	KillSwitch string           `json:"killSwitch"`
	Hosts      []ManifestHost   `json:"hosts"`
	Budgets    []ManifestBudget `json:"budgets"`
	MCPServers []ManifestServer `json:"mcpServers"`
	Skills     []string         `json:"skills"`
	Reasons    []ManifestReason `json:"reasons"`
}

// ManifestHost is one host and the events its shim forwards.
type ManifestHost struct {
	Name string `json:"name"`
	// Payload is "native", the host's own JSON, or "envelope", the wrapper the
	// shim builds around the native event.
	Payload string `json:"payload"`
	// EndOfTurn is "block-decision" or "printed-text" (AGT-V1-013).
	EndOfTurn string          `json:"endOfTurn"`
	Events    []ManifestEvent `json:"events"`
}

// ManifestEvent is one native event and the moment it stands for.
type ManifestEvent struct {
	Name   string `json:"name"`
	Moment Kind   `json:"moment"`
	API    string `json:"api,omitempty"`
}

// ManifestBudget is the time budget of one moment (AGT-V1-015).
type ManifestBudget struct {
	Moment       Kind  `json:"moment"`
	Milliseconds int64 `json:"milliseconds"`
}

// ManifestServer is one MCP server a package registers (AGT-V1-010).
type ManifestServer struct {
	Command []string `json:"command"`
	// WhenInstalled is set for a server a package registers only when its
	// binary is there.
	WhenInstalled bool           `json:"whenInstalled"`
	Tools         []ManifestTool `json:"tools"`
}

// ManifestTool is one tool of a server.
type ManifestTool struct {
	Name         string `json:"name"`
	Availability string `json:"availability"`
	// OptIn is the server argument that adds the tool, when it is not on by default.
	OptIn string `json:"optIn,omitempty"`
}

// ManifestReason is one code a hook may print after "UNKNOWN, run all".
type ManifestReason struct {
	Code    string `json:"code"`
	Meaning string `json:"meaning"`
}

// NewManifest describes the binary of the given version.
func NewManifest(version string) Manifest {
	manifest := Manifest{Schema: ManifestSchema, Version: version, KillSwitch: KillSwitch, Skills: Skills}
	for _, host := range hosts {
		entry := ManifestHost{Name: host.Name, Payload: "native", EndOfTurn: "printed-text"}
		if host.Wrapped {
			entry.Payload = "envelope"
		}
		if host.Decision {
			entry.EndOfTurn = "block-decision"
		}
		for _, event := range host.Events {
			entry.Events = append(entry.Events, ManifestEvent{Name: event.Name, Moment: event.Kind, API: event.API})
		}
		manifest.Hosts = append(manifest.Hosts, entry)
	}
	for _, kind := range kinds {
		manifest.Budgets = append(manifest.Budgets, ManifestBudget{Moment: kind, Milliseconds: Budget(kind).Milliseconds()})
	}
	for _, server := range []string{capcatalog.ServerCore, capcatalog.ServerDocs} {
		entry := ManifestServer{Command: strings.Fields(server), WhenInstalled: server != capcatalog.ServerCore}
		for _, tool := range capcatalog.MCPToolsFor(server) {
			entry.Tools = append(entry.Tools, ManifestTool{Name: tool.Name, Availability: tool.Availability, OptIn: tool.OptIn})
		}
		manifest.MCPServers = append(manifest.MCPServers, entry)
	}
	for _, reason := range reasons {
		manifest.Reasons = append(manifest.Reasons, ManifestReason(reason))
	}
	slices.SortFunc(manifest.Reasons, func(a, b ManifestReason) int { return cmp.Compare(a.Code, b.Code) })
	return manifest
}
