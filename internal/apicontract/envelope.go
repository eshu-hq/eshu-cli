// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package apicontract

import (
	runtimeprofile "github.com/eshu-hq/eshu-cli/internal/runtime/profile"
)

// EnvelopeMIMEType selects the stable Eshu response envelope.
const EnvelopeMIMEType = "application/eshu.envelope+json"

// QueryProfile re-exports the runtime QueryProfile enum for wire envelopes.
type QueryProfile = runtimeprofile.QueryProfile

// GraphBackend re-exports the runtime GraphBackend enum for wire envelopes.
type GraphBackend = runtimeprofile.GraphBackend

const (
	// ProfileLocalLightweight identifies the lightweight local query profile.
	ProfileLocalLightweight = runtimeprofile.ProfileLocalLightweight
	// ProfileLocalAuthoritative identifies the authoritative local query profile.
	ProfileLocalAuthoritative = runtimeprofile.ProfileLocalAuthoritative
	// ProfileLocalFullStack identifies the full-stack local query profile.
	ProfileLocalFullStack = runtimeprofile.ProfileLocalFullStack
	// ProfileProduction identifies the production query profile.
	ProfileProduction = runtimeprofile.ProfileProduction

	// GraphBackendNeo4j selects the canonical Neo4j graph backend.
	GraphBackendNeo4j = runtimeprofile.GraphBackendNeo4j
	// GraphBackendNornicDB selects the NornicDB graph backend.
	GraphBackendNornicDB = runtimeprofile.GraphBackendNornicDB
)
