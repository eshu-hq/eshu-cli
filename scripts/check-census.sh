#!/bin/bash
# Closure + hygiene census for the Tier-1 population.
#
# Fails closed on:
#   1. any populated closure containing a forbidden package (query, mcp,
#      serviceintel, doctruth, component, storage, eshulocal,
#      localsupervisor) or any core import (github.com/eshu-hq/eshu/go);
#   2. per-family internal-package counts drifting from the verdict census;
#   3. go.mod carrying a replace directive or a go.work file;
#   4. credential material (assigned secrets, keys, tokens) in Go sources.
set -euo pipefail
cd "$(dirname "$0")/.."

FAIL=0

# 1. per-family internal closure counts (verdict census, corroborated here
#    with go list -deps; the counts were first established with git grep).
check_count() {
  local pkg="$1" want="$2" got
  got="$(go list -deps "./internal/$pkg" 2>/dev/null | grep -c "eshu-cli/internal" || true)"
  if [ "$got" != "$want" ]; then
    echo "FAIL: internal/$pkg closes over $got internal packages, want $want"
    FAIL=1
  else
    echo "PASS: internal/$pkg closes over $got internal packages"
  fi
}

check_count cli/trace 1
check_count cli/apierr 1
check_count cli/playbooks 2
check_count cli/change 3
check_count cli/entitymap 2
check_count cli/freshness 2
check_count cli/config 1
check_count cli/reposelector 1
check_count cli/mcpsetup 4
check_count cli/opdigest 1
check_count cli/component 2
check_count cli/evidredact 2
check_count urlredact 1
check_count cli/jsonwrite 1
check_count cli/traceprop 1
check_count cli/doctor 3
# Restored standalone CLI families (demo, demo-benchmark, vuln-scan, scan,
# first-run, first-run-benchmark, hosted-setup, hosted-onboard, assistant,
# evidence, evidence-packet-dogfood, investigation, competitive-parity) and
# their stdlib/bounded support packages; zero forbidden packages and zero core
# go/internal imports.
check_count runtime/profile 1
check_count apicontract 1
check_count apicontract/answer 3
check_count apicontract/evidence 1
check_count apicontract/packet 4
check_count apicontract/toolcatalog 1
check_count apicontract/playbook 1
check_count capabilitycatalog 1
check_count cli/firstrun 7
check_count cli/firstrunbench 8
check_count cli/demo 9
check_count cli/docsverify 2
check_count cli/hosted 10
check_count cli/localhost 1
check_count cli/pack 3
check_count cli/collectorpack 2
check_count cli/assistantguidance 6
check_count cli/hookpreflight 1
check_count cli/procexec 1
check_count cli/registry 5
check_count cli/scan 2
check_count cli/vulnscan 8
check_count cli/evbundle 3
check_count cli/evidpacket 2
check_count cli/investigation 6
check_count cli/compparity 17
check_count competitiveparity 1
check_count evidencebundle 2
check_count packetdogfood 1
check_count redact 1
check_count exports 1
check_count vulnerabilityparity 1
check_count vulnerabilityparityproof 2
# Tier-3 note: evidredact 1->2 and mcpsetup 3->4 come from the endpoint.go
# move (Endpoint walks urlredact.Query). Core shows the same edge:
# go/internal/cli/evidredact closes over urlredact plus itself at the pin.
# No new forbidden package; the closure stays urlredact-only beyond itself.
# SDK consolidation note: mcpsetup 4->3 (the resultshape copy is deleted;
# importers read the SDK type), playbooks/change/component/vulnscan +1 (they
# delegate to the new jsonwrite helper), hosted 12->11 and assistantguidance
# 6->5 (the resultshape edge is gone).
# Outbound observability note: cli/traceprop (stdlib-only W3C
# traceparent/tracestate helper, closure 1) adds +1 to mcpsetup, firstrun,
# firstrunbench, demo, docsverify, hosted, assistantguidance, and compparity.
# SDK modernization: internal/buildinfo and internal/packageidentity are
# deleted in favor of eshu-sdk runtimecontract/buildinfo and
# factschema/packageidentity; cli/vulnscan 10->8, vulnerabilityparity 2->1,
# vulnerabilityparityproof 3->2.
# SDK querycontract deduplication: internal/apicontract truth, freshness,
# rowvalue, capability, and envelope duplicates are replaced by
# eshu-sdk/runtimecontract/querycontract; apicontract 2->1,
# apicontract/answer 4->3, apicontract/packet 5->4, apicontract/playbook 3->1,
# cli/hosted 12->10, cli/investigation 7->6, cli/compparity 18->17.

# 2. forbidden packages and core imports nowhere in any populated closure.
FORBIDDEN="query|mcp|serviceintel|doctruth|component|storage|eshulocal|localsupervisor"
if go list -deps ./... 2>/dev/null | grep -E "eshu-cli/internal/($FORBIDDEN)"; then
  echo "FAIL: populated closure contains a forbidden package"
  FAIL=1
else
  echo "PASS: no forbidden package in any populated closure"
fi

if go list -deps ./... 2>/dev/null | grep -F "eshu-hq/eshu/go/internal"; then
  echo "FAIL: destination imports core go/internal"
  FAIL=1
else
  echo "PASS: zero core go/internal imports"
fi

if grep -rF "eshu-hq/eshu/go/internal" --include='*.go' cmd internal; then
  echo "FAIL: core import path text remains in sources"
  FAIL=1
else
  echo "PASS: no core import path text in sources"
fi

# 3. go.mod pins: exact versions, no replace, no go.work.
if grep -E "^replace" go.mod; then
  echo "FAIL: go.mod carries a replace directive"
  FAIL=1
else
  echo "PASS: no replace directive"
fi
if [ -e go.work ] || [ -e ../go.work ]; then
  echo "FAIL: go.work present"
  FAIL=1
else
  echo "PASS: no go.work"
fi
echo "--- pinned modules ---"
grep -E "^require|^\s+github" go.mod

# 4. credential material: assigned secret values in Go sources and scripts.
#    Env-var NAMES (ESHU_API_KEY etc.) are the contract and are allowed;
#    assigned secret VALUES are not. The redaction canary C4N4RY* is synthetic.
if grep -rEni '(password|passwd|secret|api[_-]?key|bearer)[[:space:]]*[:=][[:space:]]*"[^"]{4,}"' --include='*.go' cmd internal | grep -v "C4N4RY"; then
  echo "FAIL: possible credential material in Go sources"
  FAIL=1
else
  echo "PASS: no credential material in Go sources"
fi
if grep -rEn 'BEGIN (RSA |EC |OPENSSH )?PRIVATE KEY|AKIA[0-9A-Z]{16}|ghp_[A-Za-z0-9]{20,}|xox[bpas]-[A-Za-z0-9-]+' --include='*.go' --include='*.sh' --include='*.py' cmd internal scripts testdata 2>/dev/null; then
  echo "FAIL: key material pattern in tree"
  FAIL=1
else
  echo "PASS: no key material patterns"
fi

if [ "$FAIL" != 0 ]; then
  echo "CENSUS FAILED"
  exit 1
fi
echo "CENSUS PASSED"
