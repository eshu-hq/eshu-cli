# Boundaries: HTTP for queries, local disk only where named

Older wording in this repo said the CLI goes through HTTP for
everything. That's true for queries and false as a blanket claim, so
here's the honest version — this page is its home.

## The rule

**Query commands go through HTTP only.** They never open the graph
store, a database table, or a queue — and neither does anything else
here. We hold no server storage handles at all. The picture is in
[Diagrams](../diagrams/README.md).

## We own

- The commands and their API clients: turning `eshu list`, `eshu find`,
  `eshu trace`, and friends into HTTP calls, then printing JSON.
- Command output, flags, and exit codes.
- The local setup surface listed below — and nothing beyond it.

## The local actions that touch your machine

By design, and only these:

- `eshu index [path]` and `eshu scan [path]` (and `eshu first-run`,
  which reuses `scan`) don't index anything themselves. `index` finds
  `eshu-bootstrap-index` in your `PATH` and hands over to it with
  `syscall.Exec`; `scan` executes `eshu-bootstrap-index` via
  `internal/cli/procexec` and polls the API over HTTP until the
  pipeline reports ready. No bootstrap binary, no indexing. See
  `runIndex` in `cmd/eshu/basic.go` and `cmd/eshu/scan.go`.
- `eshu config set <key> <value>` writes to `~/.eshu/.env` (mode
  `0600`, because it holds API keys). `config show` reads it back and
  `config reset` clears it. The write lives in
  `internal/cli/config/env.go`.
- `eshu local index|dead-code|mcp|hooks` delegates to the separate
  `eshu-local` companion binary (the local SQLite code graph) and never
  opens SQLite itself. Resolution is strict: `ESHU_LOCAL_BIN` when set
  (must resolve and must not be the running `eshu` binary, or it fails
  closed), else a sibling `eshu-local` next to the running binary (or
  its symlink target), else `eshu-local` on `PATH` with empty/relative
  entries skipped and the running binary itself skipped. On Unix the
  process is replaced via `syscall.Exec`, so stdio MCP traffic keeps a
  zero-process hop. See `cmd/eshu/local.go`.
- `eshu mcp setup` prints an MCP client snippet by default. Add
  `--write` and it merges that snippet into your editor's config file
  instead, atomically, via `internal/cli/mcpsetup/write.go`. Hosted
  snippets point at `<service>/mcp` (default `http://localhost:8081/mcp`);
  local ones describe a stdio launch invoking `eshu-local mcp`. Either
  way the snippet references an env var, never your raw secret. Note
  that `eshu mcp start` itself just redirects you to the core binary.
  Server launch didn't move here.
- `eshu assistant install` and `eshu assistant uninstall` write or remove
  a delimited Eshu managed guidance block inside project-scoped
  assistant instruction files (`CLAUDE.md`, `AGENTS.md`,
  `.cursor/rules/eshu.mdc`) under `--path` (default cwd), preserving
  all surrounding operator content. `eshu assistant hook preflight` is
  purely local, read-only, and makes no network or disk writes. See
  `cmd/eshu/assistant.go`, `internal/cli/assistantguidance/`, and
  `internal/cli/hookpreflight/`.
- `eshu vuln-scan repo [path]` runs against a configured service URL
  (`--service-url` / `ESHU_SERVICE_URL`) over HTTP when one is set.
  When no service URL is configured, it negotiates the core
  `local-host/v1` subprocess boundary (`internal/cli/localhost`) with
  the core `eshu` binary (`ESHU_LOCAL_HOST_BIN`, `eshu-core`, or
  non-self `eshu` on `PATH`): it verifies `local-host handshake`,
  starts `local-host session`, reads one bounded redacted JSON
  discovery record containing only a loopback `api_url` and metadata,
  delegates `bootstrap-index` back to the core binary, queries the
  loopback API over HTTP, and shuts the session down via stdin EOF /
  `SIGTERM`. Zero database, graph, or supervisor packages or
  credentials enter `eshu-cli`. See `cmd/eshu/vuln_scan.go` and
  `internal/cli/localhost/`.
- `eshu demo up|status|down` drives `docker compose` against an
  operator-supplied `docker-compose.demo.yaml` (or
  `compose/docker-compose.demo.yaml` inside an `eshu-deploy` checkout,
  or `ESHU_DEMO_COMPOSE_FILE`), waits for HTTP indexing readiness, and
  executes the first question from the embedded (or on-disk override)
  demo manifest. It never bundles Compose overlays or opens server
  storage handles directly. See `cmd/eshu/demo.go` and
  `internal/cli/demo/`.

- `eshu docs verify` reads local Markdown, `.tf`/`.tf.json`, and
  Docker/Compose files under the target path, checks claims against the
  embedded (or `--truth-file`) `specs/docs-truth-surface.v1.json` contract
  merged with `eshu-cli`'s own command tree, and optionally queries the
  HTTP API for `--image-truth api`. `--persist` stays core-internal and
  fails closed. See `cmd/eshu/docs.go` and
  `internal/cli/docsverify/README.md`.

- `eshu pack validate|test|diff` validates correlation packs and optional
  manifests, runs the offline six-cell correlation-DSL conformance suite,
  and evaluates fixture diffs locally over operator-supplied YAML/JSON
  files via `eshu-sdk/rulepack`. Live shadow-plan diffs (`eshu pack diff`
  without `--facts`) talk exclusively over HTTP to
  `POST /api/v0/rule-packs/diff`. See `cmd/eshu/pack.go` and
  `internal/cli/pack/README.md`.

- `eshu collector-pack validate` and `eshu collector-pack test` validate
  collector-pack/v1 files and run the offline six-cell cassette
  conformance suite over operator-supplied YAML/JSON packs, fixtures,
  and corpus directories via `eshu-sdk/collectorpack`. Both verbs stay
  on local disk and never open a network connection. See
  `cmd/eshu/collector_pack.go` and `internal/cli/collectorpack/README.md`.

- `eshu registry verify|search` (and `eshu component index verify`)
  verifies local `CommunityExtensionIndex` YAML files and searches local
  files or HTTP(S) index URLs via `eshu-sdk/registry` with a bounded
  `MaxIndexBytes` read cap and W3C trace propagation. See
  `cmd/eshu/registry.go` and `internal/cli/registry/README.md`.

## We never touch

- The graph, the server's tables, or its queues. Storing the graph and
  running the server stay in the core (or `eshu-api` for the HTTP
  front door).
- Admin repair work and removed commands. Removed commands (such as
  `delete`, `clean`, and `install nornicdb`) exit `1` without touching
  local state and print what to use instead; core-retained stubs (`admin`,
  `graph`, `watch`, `w`, marked `STUB:` in `--help`) redirect `admin` to
  the `eshu-admin` Postgres ops CLI and note that the embedded-Postgres
  local mode is retired, pointing `graph`/`watch`/`w` at `eshu local`
  (the `eshu-local` SQLite companion) or `eshu demo up`. Every active
  EXTRACT command family is owned and implemented
  directly in `eshu-cli`. Follow the message rather than guessing around
  it.

The [command inventory](../contract/cli_extraction_inventory.md)
classifies every command if you want the complete picture, and the
decision behind this line is recorded in
[ADR-0001](../decisions/0001-query-path-http-only.md).
