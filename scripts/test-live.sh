#!/usr/bin/env bash
# Runs the full lifecycle against MotherDuck: create, no-op, in-place update,
# replacement under the same name, import, and destroy. It creates one database
# and one secret with a unique name and removes them, also after a failure.
set -euo pipefail
# shellcheck source=scripts/lib.sh
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"
: "${MOTHERDUCK_TOKEN:?MOTHERDUCK_TOKEN is required for the live test}"

umask 077
name="pulumi_live_$(date +%Y%m%d%H%M%S)_$$"
work="$(mktemp -d "${TMPDIR:-/tmp}/pulumi-motherduck-live.XXXXXX")"
isolate_pulumi "${work}/pulumi"
mkdir "${work}/program"
cp "${ROOT_DIR}/test/live/Pulumi.yaml" "${work}/program/"
cd "${work}/program"

finish() {
  local status=$?
  trap - EXIT
  if [[ "${status}" -ne 0 ]]; then
    echo "FAIL: last output:" >&2
    tail -30 "${work}/last.log" >&2 || true
  fi
  # A failure right after the import leaves a view without recorded
  # dependencies, and the first attempt can then drop things out of order.
  if ! pulumi destroy --yes --non-interactive --skip-preview > "${work}/cleanup.log" 2>&1 &&
    ! pulumi destroy --yes --non-interactive --skip-preview >> "${work}/cleanup.log" 2>&1; then
    echo "Cleanup failed. Drop database and secret ${name} by hand. State: ${work}" >&2
    exit 1
  fi
  rm -rf "${work}"
  exit "${status}"
}

run() { pulumi "$@" --non-interactive > "${work}/last.log" 2>&1; }
configure() { while [[ $# -gt 0 ]]; do run config set --plaintext "$1" "$2"; shift 2; done; }
expect() {
  if ! grep -qE -- "$1" "${work}/last.log"; then echo "Expected output matching: $1" >&2; exit 1; fi
}

run stack init live
trap finish EXIT
configure name "${name}" labelType VARCHAR viewLimit 1 secretRegion us-east-1

run up --yes --skip-preview
expect '6 created'
run preview --expect-no-changes --refresh
echo "PASS: create, then refresh with no changes"

# Secret inputs are kept in the state. They must be encrypted there.
pulumi stack export --non-interactive > "${work}/state.json" 2> "${work}/last.log"
if grep -q 'pulumi-live-placeholder' "${work}/state.json"; then
  echo "A secret parameter is in the state as plain text" >&2
  exit 1
fi
python3 - "${work}/state.json" <<'PY'
import json, sys

resources = json.load(open(sys.argv[1]))["deployment"]["resources"]
secret = next(r for r in resources if r["type"].endswith(":Secret"))
assert "ciphertext" in secret["inputs"]["params"], "params is expected as an encrypted input"
PY
echo "PASS: secret parameters are encrypted in the state"

configure labelType INTEGER viewLimit 2 secretRegion eu-central-1
run up --yes --skip-preview --diff
expect '1 replaced'
# The view and the secret. A changed credential has to reach MotherDuck.
expect '2 updated'
run preview --expect-no-changes --refresh
[[ "$(pulumi stack output labelType)" == "INTEGER" ]]
echo "PASS: in-place updates and replacement under the same name"

run state delete "$(pulumi stack export | python3 -c 'import json,sys; print(next(r["urn"] for r in json.load(sys.stdin)["deployment"]["resources"] if r["type"].endswith(":View")))')" --yes
run import motherduck:index/view:View view "${name}.app.recent_facts" --yes --protect=false
# MotherDuck returns the view body in its own formatting. The first update
# after an import records the program's text and the dependencies.
run up --yes --skip-preview
expect '1 updated'
run preview --expect-no-changes --refresh
echo "PASS: import"

run destroy --yes --skip-preview
# Look both objects up again. Each lookup has to fail because the object is
# gone, not because of a connection or login problem.
gone() {
  local function="$1" message="$2" dir="${work}/$1"
  mkdir "${dir}"
  cat > "${dir}/Pulumi.yaml" <<YAML
name: motherduck-gone
runtime: yaml
variables:
  lookup:
    fn::invoke: { function: "motherduck:${function}", arguments: { name: "${name}" } }
outputs: { found: "\${lookup.name}" }
YAML
  cd "${dir}"
  run stack init "${function}"
  if run preview; then echo "${function} still finds ${name} after destroy" >&2; exit 1; fi
  expect "${message}"
}
(gone getDatabase 'MotherDuck database not found')
(gone getSecret 'MotherDuck secret not found')
echo "PASS: destroy"
