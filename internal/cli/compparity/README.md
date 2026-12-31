# `internal/cli/compparity`

Logic behind `eshu competitive-parity validate`, the offline gate that checks
shipped Eshu surfaces against the peer-baseline expectations in
`internal/competitiveparity`. This package assembles the live inventory and
runs the local exercises that prove sibling artifact paths stay wired.

## Ownership boundary

This package owns inventory assembly and exercise execution. Scoring,
expectations, and report rendering belong to `internal/competitiveparity`.
Cobra registration, flags, streams, `rootCmd` walking, and exit codes stay in
`cmd/eshu/competitive_parity_cmd.go`.

## Dependencies

Exact imports (`go list -f '{{.Imports}}' ./internal/cli/compparity`):

- Standard library: `bytes`, `encoding/json`, `fmt`, `os`, `path/filepath`,
  `sort`
- External: `github.com/eshu-hq/eshu-sdk/runtimecontract/querycontract`
- Intra-repo: `github.com/eshu-hq/eshu-cli/internal/apicontract/packet`,
  `github.com/eshu-hq/eshu-cli/internal/capabilitycatalog`,
  `github.com/eshu-hq/eshu-cli/internal/cli/evidpacket`,
  `github.com/eshu-hq/eshu-cli/internal/cli/firstrun`,
  `github.com/eshu-hq/eshu-cli/internal/cli/opdigest`,
  `github.com/eshu-hq/eshu-cli/internal/competitiveparity`,
  `github.com/eshu-hq/eshu-cli/internal/packetdogfood`

## Invariants

- Filesystem access is read-only: committed parity docs at `docPaths` and the
  dogfood fixture benchmark joined onto `repoRoot`. No file is written, no
  environment variable is read, and no subprocess or network call is made.
- Missing doc files are skipped by `Inventory` so the validator reports them as
  failed doc checks; other read errors surface directly.
- Exercise failure details are static per-ID share-safe strings.
