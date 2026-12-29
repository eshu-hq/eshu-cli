# Reference: telemetry and trace propagation

`eshu-cli` is a thin, short-lived HTTP client. It does not export OTLP spans or
metrics and does not expose a `/metrics` endpoint; server-side tracing and
metrics live in `eshu-api`, `eshu-mcp`, and the core `eshu` stack. What the CLI
owns on the wire is **W3C Trace Context propagation** so every request a
developer or CI script makes can be correlated end to end with server-side
traces and logs.

## Outbound W3C `traceparent` and `tracestate` propagation

Every outbound HTTP request that `eshu-cli` sends to an Eshu API or MCP service
carries a valid W3C `traceparent` header (and `tracestate` when supplied
alongside a valid `traceparent`). Propagation is implemented in
`internal/cli/traceprop` using only the Go standard library (`crypto/rand`,
`encoding/hex`, `net/http`) and wired across:

- `cmd/eshu` (`APIClient` for all query, report, component, workspace, hosted,
  and MCP verification calls, plus `eshu doctor` `/health` probes)
- `internal/cli/mcpsetup` (`HostedPostureProbe` RFC 9728 discovery probes and
  `ListRemoteTools` Streamable HTTP `/mcp` requests)
- `internal/cli/firstrun` (`APIHealthy` `/health` probes)
- `internal/cli/demo` (`probeIndexStatus`, `callMCPTool`, and `callHTTPRoute`)
- `internal/cli/docsverify` (`APIContainerImageResolver` supply-chain lookups)

Requests to external third-party APIs (such as GitHub Dependabot proof checks
in `internal/vulnerabilityparityproof`) do not receive Eshu trace headers.

### Resolution precedence

For each outbound Eshu request, `traceprop.InjectRequest` resolves headers in
this order:

1. **Explicit request header:** if the `*http.Request` already carries a
   non-empty `Traceparent` header, it is left untouched.
2. **Active Go `context.Context`:** if `traceprop.WithContext` attached a
   validated `traceprop.Context` to `req.Context()`, its `Traceparent` (and
   `Tracestate`, when present) is used.
3. **Environment variables:** if `TRACEPARENT` is set to a valid W3C
   `traceparent`, that value is propagated verbatim. When `TRACESTATE` is also
   set and free of invalid HTTP header control bytes (ASCII `0x00`–`0x1f`
   except `\t`, plus `0x7f`), it is propagated as `Tracestate`.
4. **Freshly generated W3C traceparent:** otherwise, `eshu-cli` mints a valid
   version-00 sampled header per request using `crypto/rand`:

   ```text
   00-<32-lowercase-hex-trace-id>-<16-lowercase-hex-span-id>-01
   ```

   Neither the trace ID nor the span ID is ever all zeros.

### Validation and malformed input

`ParseTraceparent` validates `<version>-<trace-id>-<parent-id>-<trace-flags>`
against the W3C Trace Context Level 1 grammar:

- Lowercase hexadecimal digits only (`0-9a-f`) for the core four fields.
- Version is 2 hex digits and not `ff`; version `00` requires exactly 4 fields,
  and future versions require every additional `-`-delimited segment to be
  non-empty.
- Trace ID is 32 hex digits and not all zeros.
- Parent ID is 16 hex digits and not all zeros.
- Trace flags is 2 hex digits.
- Values containing invalid HTTP header control bytes (ASCII `0x00`–`0x1f`
  except `\t`, plus `0x7f`) are rejected.

If `TRACEPARENT` is unset or invalid, `eshu-cli` falls back to generating a
fresh `traceparent` and drops any ambient `TRACESTATE` value so a newly minted
trace never inherits unrelated vendor state.

## Environment variables

| Variable | Required | Default | Effect |
| --- | --- | --- | --- |
| `TRACEPARENT` | No | freshly generated per request | Upstream W3C `traceparent` header propagated to Eshu API and MCP endpoints when valid |
| `TRACESTATE` | No | empty | Upstream W3C `tracestate` header propagated only when `TRACEPARENT` is valid (trimmed; values containing invalid HTTP header control bytes — ASCII `0x00`–`0x1f` except `\t`, plus `0x7f` — are ignored) |

### Example: correlating a CI step with server traces

```bash
export TRACEPARENT="00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
export TRACESTATE="congo=t61rcWkgMzE"
eshu list
```

Every HTTP call `eshu list` sends to `ESHU_SERVICE_URL` carries those exact
`Traceparent` and `Tracestate` headers so server spans in `eshu-api` and
downstream workers join the caller's trace.

Other client transport settings (`ESHU_SERVICE_URL`, `ESHU_API_KEY`,
`ESHU_MCP_TOKEN`, `ESHU_REMOTE_TIMEOUT_SECONDS`, `ESHU_HOME`) are documented in
[Configuration](configuration.md).

## Stdout and stderr behavior

`eshu-cli` keeps machine output and diagnostics strictly separated so scripts
can pipe stdout safely:

- **Stdout (`os.Stdout` / `cmd.OutOrStdout()`):** carries command output only —
  JSON payloads, canonical `{data, truth, error}` envelopes, tables, rendered
  setup snippets, and `eshu version` / `--help` text. `eshu-cli` never prints
  trace IDs, debug logs, or warnings to stdout.
- **Stderr (`os.Stderr` / `cmd.ErrOrStderr()`):** carries errors (`Error: ...`
  and Cobra command errors), non-fatal warnings (`warning: ...`, such as hosted
  auth posture probe fallbacks), and artifact-write notices.
- **Exit codes:** envelope error codes map onto exit codes `0`–`6` via
  `ExitCodeForErrorCode` (see [Configuration](configuration.md#exit-codes)).

## Zero credential logging

Credentials never appear in terminal logs, error summaries, generated snippets,
telemetry headers, or persisted artifacts:

- `ESHU_API_KEY` and `ESHU_MCP_TOKEN` are sent only in the HTTP
  `Authorization: Bearer <token>` header when set, and omitted when unset.
- `eshu mcp setup` snippets reference environment variables (`${ESHU_MCP_TOKEN}`
  or `${ESHU_API_KEY}`), never raw secret values.
- Diagnostic and evidence outputs scrub embedded URL userinfo, sensitive query
  parameters, and free-text `key=value` / `key: value` pairs structurally via
  `internal/cli/evidredact` and `internal/urlredact`.
- `eshu doctor` reports `ESHU_POSTGRES_DSN` by presence only and passes
  `NEO4J_URI` and `APIBaseURL` through `evidredact.Endpoint`.
- `traceparent` and `tracestate` carry only trace correlation identifiers,
  never credentials, tokens, or request bodies.
