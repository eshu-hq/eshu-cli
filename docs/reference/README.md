# Reference: eshu-cli

Exact values, no narrative. If you want the why, start in
[Concepts](../concepts/README.md); come here for the what.

| Page | Covers |
| --- | --- |
| [Configuration](configuration.md) | Flags, env vars, profiles, saved settings, MCP setup flags, and exit codes |
| [Telemetry](telemetry.md) | Outbound W3C `traceparent`/`tracestate` propagation, stdout/stderr behavior, and zero credential logging |
| [Assistant fast-path hooks](assistant-fast-path-hooks.md) | `assistant_fast_path_hook.v1` contract for `eshu assistant hook preflight` |
| [Command inventory](../contract/cli_extraction_inventory.md) | Every command, flag, and exit behaviour, classified |

Per-command flags vary a lot, so treat `eshu <command> --help` as the
authority and [Configuration](configuration.md) as the map.
