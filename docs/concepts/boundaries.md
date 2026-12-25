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

- `eshu install nornicdb` verifies a NornicDB binary you point it at
  (with `--from`, plus `--sha256` for downloads) and copies it into
  Eshu's managed home. See `cmd/eshu/install.go`.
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
- `eshu mcp setup` prints an MCP client snippet by default. Add
  `--write` and it merges that snippet into your editor's config file
  instead, atomically, via `internal/cli/mcpsetup/write.go`. Hosted
  snippets point at `<service>/mcp` (default `http://localhost:8081/mcp`);
  local ones describe a stdio launch. Either way the snippet references an
  env var, never your raw secret. Note that `eshu mcp start` itself just
  redirects you to the core binary. Server launch didn't move here.
- `eshu assistant install` and `eshu assistant uninstall` write or remove
  a delimited Eshu managed guidance block inside project-scoped
  assistant instruction files (`CLAUDE.md`, `AGENTS.md`,
  `.cursor/rules/eshu.mdc`) under `--path` (default cwd), preserving
  all surrounding operator content. `eshu assistant hook preflight` is
  purely local, read-only, and makes no network or disk writes. See
  `cmd/eshu/assistant.go`, `internal/cli/assistantguidance/`, and
  `internal/cli/hookpreflight/`.
- `eshu demo up|status|down` drives `docker compose` against an
  operator-supplied `docker-compose.demo.yaml` (or
  `compose/docker-compose.demo.yaml` inside an `eshu-deploy` checkout,
  or `ESHU_DEMO_COMPOSE_FILE`), waits for HTTP indexing readiness, and
  executes the first question from the embedded (or on-disk override)
  demo manifest. It never bundles Compose overlays or opens server
  storage handles directly. See `cmd/eshu/demo.go` and
  `internal/cli/demo/`.

## We never touch

- The graph, the server's tables, or its queues. Storing the graph and
  running the server stay in the core (or `eshu-api` for the HTTP
  front door).
- Admin repair work. Removed commands (say, `delete` or `clean`) print
  what to use instead; core-retained stubs (`admin`, `graph`, `watch`,
  `w`) redirect to the core binary; deferred EXTRACT stubs (marked
  `STUB:` in `--help`) cite pinned `v0.0.3-pre-release-21` and their
  tracking issue (`eshu-hq/eshu#13311` for `docs`,
  `eshu-hq/eshu#13312` for `investigation`, `evidence`,
  `evidence-packet-dogfood`, and `competitive-parity`). Follow the
  message rather than guessing around it.

The [command inventory](../contract/cli_extraction_inventory.md)
classifies every command if you want the complete picture, and the
decision behind this line is recorded in
[ADR-0001](../decisions/0001-query-path-http-only.md).
