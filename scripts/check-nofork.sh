#!/bin/bash
# No-fork diff for the Tier-1/Tier-2 population.
#
# Verifies every copied file is byte-identical to the pinned core commit
# except the module import-path repointing (decision 7 moved-package freeze:
# divergent evolution in either tree is a fork and blocks release).
#
#   scripts/check-nofork.sh                      # offline: dest bytes vs recorded pin hashes
#   scripts/check-nofork.sh --fetch              # CI: sparse-fetch core at the pin SHA and
#                                                # diff file by file (loud skip offline)
#   scripts/check-nofork.sh --fetch --require-fetch  # CI lane: fetch failure is a
#                                                # hard FAIL, never a SKIP
#
# Tier-2 re-pins the whole freeze at the Tier-2 pin (78c5b3d1a4): every
# Tier-1 source is byte-identical between the S1 pin and the Tier-2 pin
# (verified by diffing all mapped files across both SHAs), so one pin covers
# both tiers. Tier-2 rows live in docs/internal/pins/tier2-pin.md; the
# offline check reads both pin files.
#
# Tier-3 reuses the same pin SHA: every Tier-3 source (doctor, evidredact
# endpoint) is byte-identical between the Tier-2 pin and
# eshu origin/main, verified per file before the copy (the urlredact query
# seam moved to eshu-sdk/collector during SDK consolidation).
# Tier-3 rows live in docs/internal/pins/tier3-pin.md. The pin notes are
# maintainer records, so they live under docs/internal/pins/, outside the
# public docs navigation.
set -euo pipefail
cd "$(dirname "$0")/.."

PIN_FILES="docs/internal/pins/tier1-pin.md docs/internal/pins/tier2-pin.md docs/internal/pins/tier3-pin.md"
PIN_SHA=78c5b3d1a4b7f5309a4df6eed4487162634c4010
OLD_PREFIX="github.com/eshu-hq/eshu/go/internal"
NEW_PREFIX="github.com/eshu-hq/eshu-cli/internal"
FAIL=0

# Moved files: "<dest-path> <core-path>". Destination-authored files (new
# commands and their tests, plus the Tier-1 seeds, plus families retired from
# core and now canonically owned by eshu-cli):
# - internal/cli/mcpsetup/* (--platform antigravity, Streamable HTTP /mcp on
#   port 8081, remote tools/list)
# - demo, demo-benchmark, vuln-scan and their support packages
# - internal/cli/jsonwrite/* (the single canonical-envelope JSON writer the
#   six renderers delegate to)
# - internal/urlredact/* (the Authority/query/escape seam now comes from
#   eshu-sdk/collector; only the CLI-specific FreeText walk and its boundary
#   corpus stay)
# (retired during SDK consolidation: internal/cli/resultshape/* — importers now
# read the SDK wirecontract/resultshape type)
# (retired during SDK modernization: internal/buildinfo/* and
# internal/packageidentity/* — importers now read eshu-sdk
# runtimecontract/buildinfo and factschema/packageidentity)
# Their contract is pinned by parity goldens and unit tests, not the freeze.
moved_files() {
  find cmd/eshu internal -name '*.go' | sort | while read -r dest; do
    case "$dest" in
      cmd/eshu/doc.go | cmd/eshu/neo4j.go | cmd/eshu/stubs.go | cmd/eshu/stubs_test.go | \
        cmd/eshu/client_bearer_test.go | cmd/eshu/client_traceparent_test.go | \
        cmd/eshu/report.go | cmd/eshu/report_test.go | \
        cmd/eshu/service_report.go | cmd/eshu/service_report_test.go | \
        cmd/eshu/scorecard.go | cmd/eshu/scorecard_test.go | \
        cmd/eshu/config.go | cmd/eshu/config_test.go | \
        cmd/eshu/component.go | cmd/eshu/component_test.go | \
        cmd/eshu/mcp.go | cmd/eshu/mcp_test.go | \
        cmd/eshu/local.go | cmd/eshu/local_boundary_test.go | cmd/eshu/local_exec_other.go | cmd/eshu/local_exec_unix.go | cmd/eshu/local_exec_unix_test.go | cmd/eshu/local_test.go | \
        cmd/eshu/doctor.go | cmd/eshu/doctor_test.go | \
        cmd/eshu/workspace.go | cmd/eshu/workspace_test.go | \
        cmd/eshu/install.go | cmd/eshu/install_test.go | \
        cmd/eshu/change_impact_command_test.go | cmd/eshu/config_command_test.go | \
        cmd/eshu/freshness_map_selector_test.go | cmd/eshu/remote_commands_test.go | \
        cmd/eshu/trace_service_test.go | \
        internal/cli/change/redaction_helper_test.go | internal/cli/config/credential_roundtrip_test.go | \
        internal/cli/apierr/apierr_cli_test.go | \
        internal/cli/evidredact/evidredact_cli_test.go | \
        internal/cli/playbooks/playbooks_cli_test.go | \
        internal/cli/reposelector/reposelector_cli_test.go | \
        internal/cli/component/component_cli_test.go | \
        internal/cli/trace/trace_cli_test.go | \
        internal/cli/opdigest/opdigest_cli_test.go | \
        internal/cli/mcpsetup/* | \
        internal/urlredact/* | \
        internal/cli/doctor/doctor_cli_test.go | \
        internal/cli/config/config_cli_test.go | \
        internal/cli/freshness/freshness_cli_test.go | \
        internal/cli/freshness/freshness_render_cli_test.go | \
        internal/cli/entitymap/entitymap_cli_test.go | \
        internal/cli/entitymap/entitymap_render_cli_test.go | \
        internal/cli/change/change_cli_test.go | \
        internal/cli/change/change_render_cli_test.go | \
        cmd/eshu/demo.go | cmd/eshu/demo_benchmark_cmd_test.go | cmd/eshu/demo_cmd_test.go | \
        cmd/eshu/docs*.go | \
        cmd/eshu/scan.go | cmd/eshu/scan_flag_name_test.go | cmd/eshu/scan_parity_test.go | cmd/eshu/scan_test.go | \
        cmd/eshu/first_run.go | cmd/eshu/first_run_benchmark_cmd_test.go | cmd/eshu/first_run_cmd_cli_test.go | cmd/eshu/first_run_evidence_cmd_test.go | cmd/eshu/first_run_test.go | \
        cmd/eshu/hosted.go | cmd/eshu/hosted_cmd_cli_test.go | cmd/eshu/hosted_probe_test.go | cmd/eshu/hosted_setup_cmd_test.go | \
        cmd/eshu/assistant.go | cmd/eshu/assistant_cmd_cli_test.go | cmd/eshu/assistant_guidance_test.go | cmd/eshu/assistant_hook_preflight_bench_test.go | cmd/eshu/assistant_hook_preflight_test.go | \
        cmd/eshu/evidence.go | cmd/eshu/evidence_bundle_cmd_test.go | cmd/eshu/evidence_bundle_live_cmd_test.go | cmd/eshu/evidence_bundle_share_safety_test.go | cmd/eshu/evidence_packet_dogfood_cmd_test.go | \
        cmd/eshu/investigation_cmd.go | cmd/eshu/investigation_cmd_families_test.go | cmd/eshu/investigation_cmd_test.go | cmd/eshu/investigation_render_contract_test.go | \
        cmd/eshu/competitive_parity_cmd.go | cmd/eshu/competitive_parity_cmd_test.go | \
        cmd/eshu/command_tree_test.go | \
        cmd/eshu/pack.go | cmd/eshu/pack_test.go | \
        cmd/eshu/collector_pack.go | cmd/eshu/collector_pack_test.go | \
        cmd/eshu/registry.go | cmd/eshu/registry_test.go | \
        cmd/eshu/vuln_scan.go | cmd/eshu/vuln_scan_cli_test.go | cmd/eshu/vuln_scan_test.go | \
        internal/apicontract/* | \
        internal/capabilitycatalog/* | \
        internal/competitiveparity/* | \
        internal/evidencebundle/* | \
        internal/packetdogfood/* | \
        internal/redact/* | \
        internal/runtime/profile/* | \
        internal/cli/assistantguidance/* | \
        internal/cli/compparity/* | \
        internal/cli/demo/* | \
        internal/cli/docsverify/* | \
        internal/cli/jsonwrite/* | \
        internal/cli/evbundle/* | \
        internal/cli/evidpacket/* | \
        internal/cli/evidredact/text.go | internal/cli/evidredact/text_test.go | \
        internal/cli/firstrun/* | \
        internal/cli/firstrunbench/* | \
        internal/cli/hookpreflight/* | \
        internal/cli/hosted/* | \
        internal/cli/investigation/* | \
        internal/cli/localhost/* | \
        internal/cli/pack/* | \
        internal/cli/collectorpack/* | \
        internal/cli/procexec/* | \
        internal/cli/registry/* | \
        internal/cli/scan/* | \
        internal/cli/traceprop/* | \
        internal/cli/vulnscan/* | \
        internal/exports/* | \
        internal/vulnerabilityparity/* | \
        internal/vulnerabilityparityproof/*)
        continue
        ;;
    esac
    case "$dest" in
      cmd/eshu/*) echo "$dest go/$dest" ;;
      internal/*) echo "$dest go/$dest" ;;
    esac
  done
}

WANT_FETCH=0
REQUIRE_FETCH=0
for arg in "$@"; do
  case "$arg" in
    --fetch) WANT_FETCH=1 ;;
    --require-fetch) REQUIRE_FETCH=1 ;;
  esac
done

fail_or_skip_fetch() {
  if [ "$REQUIRE_FETCH" = 1 ]; then
    echo "FAIL(fetch): $1 (--require-fetch is set, the independent leg must run)"
    FAIL=1
  else
    echo "SKIP(fetch): $1; offline pin-hash check below still enforces the freeze"
  fi
}

if [ "$WANT_FETCH" = 1 ]; then
  CORE_D="$(mktemp -d)"
  trap 'rm -rf "$CORE_D"' EXIT
  if ! git clone -q --filter=blob:none --no-checkout https://github.com/eshu-hq/eshu.git "$CORE_D" 2>/dev/null; then
    fail_or_skip_fetch "cannot reach github.com"
  elif ! git -C "$CORE_D" fetch -q --depth 1 origin "$PIN_SHA" >/dev/null 2>&1; then
    fail_or_skip_fetch "cannot fetch pin SHA $PIN_SHA"
  else
    git -C "$CORE_D" checkout -q "$PIN_SHA" >/dev/null 2>&1
    while read -r dest core; do
      if [ ! -f "$CORE_D/$core" ]; then
        echo "FAIL(fetch): $core missing at pin SHA"
        FAIL=1
        continue
      fi
      # Recorded-delta verification: the live diff of import-normalized core
      # vs destination must equal the committed patch (absent patch file
      # means the file must be identical). Word-matching filters cannot
      # express "this hunk is the recorded surgery", so the patch is the
      # oracle: any unrecorded hunk fails the freeze.
      sed "s|$OLD_PREFIX|$NEW_PREFIX|g" "$CORE_D/$core" >"$CORE_D/.norm"
      patch="testdata/parity/deltas/$dest.patch"
      actual="$(diff -u --label "core/$core" --label "dest/$dest" "$CORE_D/.norm" "$dest" || true)"
      if [ ! -f "$patch" ]; then
        if [ -z "$actual" ]; then
          echo "PASS(fetch): $dest identical to pin except import paths"
        else
          echo "FAIL(fetch): $dest differs from pin beyond import paths:"
          echo "$actual" | head -20
          FAIL=1
        fi
      elif [ "$actual" = "$(cat "$patch")" ]; then
        echo "PASS(fetch): $dest matches pin except imports and the recorded delta"
      else
        echo "FAIL(fetch): $dest differs from the recorded delta $patch:"
        diff "$patch" <(printf '%s\n' "$actual") | head -30
        FAIL=1
      fi
    done < <(moved_files)
  fi
fi

# Offline pin-hash check: destination bytes must match the pin files
# (docs/internal/pins/tier1-pin.md for Tier-1 rows,
# docs/internal/pins/tier2-pin.md for Tier-2 rows, and
# docs/internal/pins/tier3-pin.md for Tier-3 rows).
while read -r dest core; do
  want=""
  for pin in $PIN_FILES; do
    want="$(grep -F "| \`$dest\` |" "$pin" | sed -n 's/.*| \([0-9a-f]\{64\}\) |.*/\1/p' | head -1 || true)"
    [ -n "$want" ] && break
  done
  if [ -z "$want" ]; then
    echo "FAIL(pin): no pin hash for $dest in $PIN_FILES"
    FAIL=1
    continue
  fi
  got="$(sha256sum "$dest" | cut -d' ' -f1)"
  if [ "$got" != "$want" ]; then
    echo "FAIL(pin): $dest drifted from pin ($got != $want)"
    FAIL=1
  fi
done < <(moved_files)
if [ "$FAIL" = 0 ]; then
  echo "NOFORK PIN CHECK PASSED"
fi
exit "$FAIL"
