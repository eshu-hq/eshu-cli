// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package capabilitycatalog

// SurfaceKind classifies how a capability tool is exposed.
type SurfaceKind string

const (
	// SurfaceMCP is a tool served through the MCP registry.
	SurfaceMCP SurfaceKind = "mcp"
	// SurfaceAPI is a tool served through an HTTP API route.
	SurfaceAPI SurfaceKind = "api"
	// SurfaceLogical is a documented logical surface name with no single tool.
	SurfaceLogical SurfaceKind = "logical"
	// SurfaceUnknown marks a declared tool with no matching evidence.
	SurfaceUnknown SurfaceKind = "unknown"
)

// Catalog is the reconciled capability catalog consumed by CLI inspection
// and competitive-parity validation.
type Catalog struct {
	Version       string               `json:"version"`
	Authorization AuthorizationCatalog `json:"authorization"`
	Entries       []Entry              `json:"entries"`
}

// Entry is one capability's reconciled catalog record.
type Entry struct {
	Capability      string                  `json:"capability"`
	AnsweringStores []string                `json:"answering_stores"`
	DisplayName     string                  `json:"display_name"`
	OwnerPackage    string                  `json:"owner_package,omitempty"`
	Maturity        Maturity                `json:"maturity"`
	DerivedMaturity Maturity                `json:"derived_maturity"`
	MaturityReason  string                  `json:"maturity_reason,omitempty"`
	Surfaces        []Surface               `json:"surfaces"`
	Profiles        map[string]EntryProfile `json:"profiles"`
	ProofSignals    []ProofSignal           `json:"proof_signals"`
	KnownGaps       []string                `json:"known_gaps,omitempty"`
	LinkedIssues    []int                   `json:"linked_issues,omitempty"`
	Docs            []string                `json:"docs,omitempty"`
	Console         bool                    `json:"console"`
	Authorization   CapabilityAuthorization `json:"authorization"`
}

// Surface is one classified public surface for a capability.
type Surface struct {
	Tool string      `json:"tool"`
	Kind SurfaceKind `json:"kind"`
}

// EntryProfile summarizes a capability's support in one runtime profile.
type EntryProfile struct {
	Status          string `json:"status"`
	MaxTruthLevel   string `json:"max_truth_level,omitempty"`
	RequiredRuntime string `json:"required_runtime,omitempty"`
	P95LatencyMS    *int   `json:"p95_latency_ms,omitempty"`
	MaxScopeSize    string `json:"max_scope_size,omitempty"`
}

// ProofSignal is one deduplicated verification signal.
type ProofSignal struct {
	Kind string `json:"kind"`
	Ref  string `json:"ref"`
}

// AuthorizationCatalog defines the built-in role, data-class, and permission
// family model attached to the generated catalog.
type AuthorizationCatalog struct {
	Version            string               `json:"version"`
	Roles              []BuiltInRole        `json:"roles"`
	DataClasses        []DataClass          `json:"data_classes"`
	PermissionFamilies []PermissionFamily   `json:"permission_families"`
	BootstrapOwner     BootstrapOwnerPolicy `json:"bootstrap_owner"`
	CustomPolicy       CustomPolicyPosture  `json:"custom_policy"`
}

// BuiltInRole is one product role in the v1 authorization model.
type BuiltInRole struct {
	Role             string      `json:"role"`
	DisplayName      string      `json:"display_name"`
	Description      string      `json:"description,omitempty"`
	BootstrapDefault bool        `json:"bootstrap_default,omitempty"`
	Grants           []RoleGrant `json:"grants"`
}

// RoleGrant maps a role to an action and optional data classes.
type RoleGrant struct {
	Action      string   `json:"action"`
	DataClasses []string `json:"data_classes,omitempty"`
	ScopeLevels []string `json:"scope_levels,omitempty"`
}

// DataClass names one class of data that can be granted independently.
type DataClass struct {
	DataClass   string `json:"data_class"`
	Sensitivity string `json:"sensitivity"`
	Description string `json:"description"`
}

// PermissionFamily maps capability id prefixes to a closed action,
// data-class, and default-role grant.
type PermissionFamily struct {
	Family             string   `json:"family"`
	Description        string   `json:"description,omitempty"`
	Planned            bool     `json:"planned,omitempty"`
	CapabilityPrefixes []string `json:"capability_prefixes"`
	Action             string   `json:"action"`
	DataClasses        []string `json:"data_classes,omitempty"`
	ScopeLevels        []string `json:"scope_levels,omitempty"`
	DefaultRoles       []string `json:"default_roles"`
}

// BootstrapOwnerPolicy records the first-owner grant posture.
type BootstrapOwnerPolicy struct {
	Role                          string   `json:"role"`
	StartsWithAdmin               bool     `json:"starts_with_admin"`
	StartsWithSensitiveDataGrants bool     `json:"starts_with_sensitive_data_grants"`
	DelegableRoles                []string `json:"delegable_roles"`
}

// CustomPolicyPosture records that v1 defers custom policy logic.
type CustomPolicyPosture struct {
	Status string `json:"status"`
	Note   string `json:"note"`
}

// CapabilityAuthorization is the grant metadata attached to one capability.
type CapabilityAuthorization struct {
	Family        string   `json:"family"`
	Action        string   `json:"action"`
	DataClasses   []string `json:"data_classes,omitempty"`
	ScopeLevels   []string `json:"scope_levels,omitempty"`
	DefaultRoles  []string `json:"default_roles"`
	SensitiveData bool     `json:"sensitive_data"`
}
