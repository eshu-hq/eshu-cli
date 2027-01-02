# `internal/cli/registry`

Shared implementation package for:

- `eshu registry verify <index> [--json]`
- `eshu component index verify <index> [--json]`
- `eshu registry search [query] [--index <file-or-url>] [--type ...] [--channel ...] [--publisher ...] [--json]`

## Boundary Contract

- Decodes and validates `CommunityExtensionIndex` documents via `github.com/eshu-hq/eshu-sdk/registry` (`DecodeIndex`, `ValidateWithOptions`, `MaxIndexBytes`), rejecting core-owned fact kinds loaded from the embedded `specs/fact-kind-registry.v1.yaml` contract.
- HTTP/HTTPS index fetches use stdlib `net/http` with bounded timeout, `MaxIndexBytes` read cap, W3C trace propagation (`internal/cli/traceprop`), and credential redaction (`internal/cli/evidredact`).
- Zero database, Neo4j, SQLite, or `github.com/eshu-hq/eshu/go/internal` imports.
