// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package capabilitycatalog

// SurfaceCategory classifies one of the six platform surface families tracked
// by the generated surface inventory.
type SurfaceCategory string

const (
	// SurfaceCommand is a built command binary.
	SurfaceCommand SurfaceCategory = "command"
	// SurfaceCollector is a collector family.
	SurfaceCollector SurfaceCategory = "collector"
	// SurfaceReducerDomain is a reducer domain.
	SurfaceReducerDomain SurfaceCategory = "reducer_domain"
	// SurfaceAPIRoute is an HTTP API route.
	SurfaceAPIRoute SurfaceCategory = "api_route"
	// SurfaceMCPTool is an MCP tool.
	SurfaceMCPTool SurfaceCategory = "mcp_tool"
	// SurfaceConsolePage is a console page component.
	SurfaceConsolePage SurfaceCategory = "console_page"
)

var surfaceCategories = []SurfaceCategory{
	SurfaceCommand,
	SurfaceCollector,
	SurfaceReducerDomain,
	SurfaceAPIRoute,
	SurfaceMCPTool,
	SurfaceConsolePage,
}

// AllSurfaceCategories returns every surface category in a stable order.
func AllSurfaceCategories() []SurfaceCategory {
	return append([]SurfaceCategory(nil), surfaceCategories...)
}

// SurfaceRecord is one reconciled row of the surface inventory.
type SurfaceRecord struct {
	Category          SurfaceCategory    `json:"category"`
	Name              string             `json:"name"`
	Readiness         ReadinessLane      `json:"readiness"`
	Owner             string             `json:"owner,omitempty"`
	Proof             string             `json:"proof,omitempty"`
	Docs              []string           `json:"docs,omitempty"`
	Notes             string             `json:"notes,omitempty"`
	CollectorContract *CollectorContract `json:"collector_contract,omitempty"`
}

// SurfaceInventory is the generated, reconciled inventory of platform surfaces.
type SurfaceInventory struct {
	Version  string          `json:"version"`
	Surfaces []SurfaceRecord `json:"surfaces"`
}

// CollectorContract maps one collector family to the facts it emits and the
// projection/read surfaces that consume those facts.
type CollectorContract struct {
	FactKinds          []string `json:"fact_kinds,omitempty"`
	ProjectionSurfaces []string `json:"projection_surfaces,omitempty"`
	ReadSurfaces       []string `json:"read_surfaces,omitempty"`
	ProofGates         []string `json:"proof_gates,omitempty"`
	FixtureRefs        []string `json:"fixture_refs,omitempty"`
	TruthProfile       string   `json:"truth_profile,omitempty"`
}
