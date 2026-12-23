#!/usr/bin/env bash
# Previews every example against the locally built plugin and SDKs. Planning
# does not contact MotherDuck, so no credentials are needed. Languages run in
# parallel. Pass language names to run a subset.
set -euo pipefail
# shellcheck source=scripts/lib.sh
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

languages=("$@")
[[ $# -gt 0 ]] || languages=(yaml typescript python go csharp)

work="$(mktemp -d "${TMPDIR:-/tmp}/pulumi-motherduck-examples.XXXXXX")"
trap 'rm -rf "${work}"' EXIT
export MOTHERDUCK_TOKEN="not-a-token"
unset MOTHERDUCK_ADMIN_TOKEN

# link_sdk points an example at the SDK built from this checkout.
link_sdk() {
  case "$1" in
    typescript)
      npm install --no-audit --no-fund "${ROOT_DIR}/sdk/nodejs/bin" >/dev/null
      npx tsc
      ;;
    python)
      python3 -m venv venv
      ./venv/bin/pip install -q "${ROOT_DIR}"/sdk/python/dist/*.whl
      ;;
    go)
      go mod edit -replace "github.com/motherduckdb/pulumi-motherduck/sdk=${ROOT_DIR}/sdk"
      go mod tidy
      ;;
    csharp)
      cat > nuget.config <<XML
<configuration><packageSources>
  <add key="local" value="${ROOT_DIR}/sdk/dotnet/bin/Release" />
  <add key="nuget.org" value="https://api.nuget.org/v3/index.json" />
</packageSources></configuration>
XML
      # Pin the local build. A range could pick a released version instead, and
      # it never matches a prerelease.
      sed -i.bak "s/\(MotherDuckDB.MotherDuck\" Version=\"\)[^\"]*/\1[$(cat "${ROOT_DIR}/VERSION")]/" ./*.csproj
      # A rebuilt package keeps its version, so do not reuse a cached copy.
      export NUGET_PACKAGES="${work}/nuget"
      ;;
  esac
}

run() {
  local language="$1" dir="${work}/$1"
  isolate_pulumi "${work}/pulumi-${language}"
  cp -R "${ROOT_DIR}/examples/${language}" "${dir}"
  cd "${dir}"
  link_sdk "${language}"
  pulumi stack init test
  pulumi config set databaseName example_preview
  pulumi preview --non-interactive --json > preview.json
  python3 - <<'PY'
import json

preview = json.load(open("preview.json"))
created = sorted(s["newState"]["type"].split(":")[-1] for s in preview["steps"] if s["op"] == "create")
expected = ["Database", "Schema", "Stack", "Table", "View"]
assert created == expected, f"planned {created}, expected {expected}"
PY
}

pids=()
for language in "${languages[@]}"; do
  (run "${language}") > "${work}/${language}.log" 2>&1 &
  pids+=($!)
done
status=0
for i in "${!languages[@]}"; do
  if wait "${pids[$i]}"; then
    echo "PASS: ${languages[$i]}"
  else
    status=1
    echo "FAIL: ${languages[$i]}" >&2
    tail -40 "${work}/${languages[$i]}.log" >&2
    [[ ! -s "${work}/${languages[$i]}/preview.json" ]] || tail -c 2000 "${work}/${languages[$i]}/preview.json" >&2
  fi
done
exit "${status}"
