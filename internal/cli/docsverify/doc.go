// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

// Package docsverify implements `eshu docs verify`: bounded Markdown inventory,
// deterministic claim extraction, and active verification against Eshu truth
// sources without Postgres or core-internal dependencies.
//
// Verify is the entry point. It loads the published docs-truth-surface.v1.json
// snapshot (from an explicit --truth-file / ESHU_DOCS_TRUTH_FILE override or
// the embedded specs snapshot), merges core_commands with the CLI's own Cobra
// commands supplied via Deps.CommandTruth, inventories Markdown documents
// within Limit and MaxDocumentBytes bounds, and checks all six supported claim
// types:
//
//   - cli_command: merged core + CLI command paths
//   - http_endpoint: HTTP routes from docs-truth-surface.v1.json
//   - environment_variable: default ESHU_* variables plus reachable reference docs
//   - local_path: workspace-bounded local filesystem existence checks
//   - container_image_ref: workspace manifests (local) or Eshu supply-chain API
//   - terraform_address: workspace .tf and .tf.json block declarations
//
// Unsupported shell command claims (terraform, kubectl, helm, aws) are reported
// with status unsupported_claim_type rather than silently dropped.
//
// This package holds no process state, reads no CLI flags, calls no os.Exit,
// and imports no Postgres, storage, or core go/internal packages.
package docsverify
