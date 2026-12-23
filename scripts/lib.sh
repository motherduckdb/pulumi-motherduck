# Shared helpers. Source this file, do not run it.
# shellcheck shell=bash

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

# native_path <path> prints a path that Windows programs understand. Git Bash
# uses its own form. It is still needed for PATH.
native_path() {
  if command -v cygpath > /dev/null; then cygpath -m "$1"; else echo "$1"; fi
}

# temporary_directory <name>
temporary_directory() {
  native_path "$(mktemp -d "${TMPDIR:-/tmp}/pulumi-motherduck-$1.XXXXXX")"
}

# isolate_pulumi <dir> keeps the login, plugins, and state of a test run in
# <dir>, away from the developer's own Pulumi setup.
isolate_pulumi() {
  mkdir -p "$1/home" "$1/state"
  export PULUMI_HOME="$1/home"
  export PULUMI_BACKEND_URL="file://$1/state"
  export PULUMI_CONFIG_PASSPHRASE="test-only"
  export PULUMI_SKIP_UPDATE_CHECK=1
  # The local plugin must win over a released one.
  export PATH="${ROOT_DIR}/bin:${PATH}"
  unset PULUMI_ACCESS_TOKEN PULUMI_STACK
}
