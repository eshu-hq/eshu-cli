# Troubleshoot eshu-cli

The common messages, what they're trying to tell you, and the fix.
Start at the top — the first two cover most bad days.

## `request failed`

The URL is wrong or nothing is listening there. Check
`ESHU_SERVICE_URL`, your saved config (`eshu config show`), and
whether a `--service-url` flag or profile is quietly winning. The
resolution order in [Auth setup](auth-setup.md) explains why.

## `API error 401`

Your key is missing or doesn't match what the service expects. Confirm
`ESHU_API_KEY` (or the saved value) is the one the service was started
with. Remember the key is only sent when set, so an empty value looks
exactly like no key at all.

## A `STUB:` message

The stub families redirect rather than run here: `admin` points at
the separate `eshu-admin` Postgres ops CLI, and `graph`/`watch`/`w`
report the embedded-Postgres local mode retired, pointing at
`eshu local` (the `eshu-local` SQLite companion) or `eshu demo up`.
Follow the pointer the message names — it's not a failure in your
setup. Same for a "removed" message from commands like `delete` or
`clean`: follow the pointer to the flow it names.

## `eshu index` can't find its helper

`eshu-bootstrap-index binary not found in PATH` means indexing hands
over to that separate binary (see
[Boundaries](../concepts/boundaries.md)). The error prints the install
and build hint: `./scripts/install-local-binaries.sh` (or
`cd go && go build -o bin/eshu-bootstrap-index ./cmd/bootstrap-index`
in the core tree). Install or build it, put it on your `PATH`, and
retry.

## `eshu install nornicdb` refuses to run

`eshu install nornicdb` has been removed and always exits `1` without
touching `ESHU_HOME` or downloading files. Neo4j is the canonical
supported graph backend for deployments: configure it with
`eshu neo4j setup` or deploy the stack with `eshu-deploy` (Compose or
Helm). For local single-workspace development, embedded NornicDB is
built into the core `eshu` binary (`./scripts/install-local-binaries.sh`)
with no separate install required; explicit process-mode testing remains
in the core `eshu` binary.

## `eshu config set` fails with a path error

The message names the directory or file it couldn't write under
`ESHU_HOME` (default `~/.eshu`). Fix permissions there. The file is
written `0600`, so a config owned by someone else will bounce.

## `eshu mcp setup --write` has no safe target

Some clients don't have a merge target we trust yet. Print the snippet
(drop `--write`) and paste it into the file the message names.
`--target` can also point the write somewhere explicit.

## Everything works but slowly

Or calls time out at 30 seconds. Raise
`ESHU_REMOTE_TIMEOUT_SECONDS` while you work out whether the service
or the network is the slow part.

## One last trick: read the exit code

In scripts, check the exit code before you parse output. A `4` means
the index is building or stale, which often just means "wait and
retry", while a `2` means the request itself was wrong. The full table
is in [Reference: configuration](../reference/configuration.md).
