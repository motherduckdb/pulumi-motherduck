#!/usr/bin/env bash
# Runs the plugin in bin/ and checks that it reaches MotherDuck. MotherDuck has
# to reject a made-up token, which proves that the plugin starts, installs and
# loads the MotherDuck extension for this platform, and connects. No credentials
# are needed.
set -euo pipefail
# shellcheck source=scripts/lib.sh
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

work="$(temporary_directory connection)"
trap 'rm -rf "${work}"' EXIT
isolate_pulumi "${work}/pulumi"
mkdir "${work}/program"
cd "${work}/program"
cat > Pulumi.yaml <<'YAML'
name: motherduck-connection
runtime: yaml
variables:
  user:
    fn::invoke: { function: "motherduck:getCurrentUser", arguments: {}, return: value }
outputs: { user: "${user}" }
YAML
pulumi stack init test --non-interactive > /dev/null 2>&1
if MOTHERDUCK_TOKEN="not-a-token" pulumi preview --non-interactive > output.log 2>&1; then
  echo "MotherDuck accepted a made-up token" >&2
  exit 1
fi
if ! grep -q 'MotherDuck rejected the SQL token' output.log; then
  cat output.log >&2
  exit 1
fi
echo "PASS: the plugin reaches MotherDuck"
