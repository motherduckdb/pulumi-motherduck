#!/usr/bin/env bash
# Downloads the official DuckDB library for Windows into .duckdb/ and prints
# the directory. The version and checksum come from the Go bindings, so the
# library always matches the bindings that the Terraform provider pins.
#
# The bindings link a MinGW build of DuckDB by default. MotherDuck publishes
# its extension only for the official build, which reports another platform.
set -euo pipefail
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
module="$(cd "${ROOT_DIR}/provider" && go mod download -json github.com/duckdb/duckdb-go-bindings | jq -er .Dir | tr -d '\r')"
release="${module//\\//}/duckdb-release.json"
field() { jq -er "$1" "${release}" | tr -d '\r'; }

target="${ROOT_DIR}/.duckdb/$(field .duckdb_version)-windows-amd64"
if [[ ! -f "${target}/duckdb.dll" ]]; then
  archive="duckdb-shared-libs-$(field '.platforms["windows-amd64"].shared').tar.gz"
  mkdir -p "${target}.tmp"
  curl -fsSL --retry 3 -o "${target}.tmp/${archive}" "$(field .base_url)/${archive}"
  echo "$(field '.platforms["windows-amd64"].shared_sha256')  ${target}.tmp/${archive}" | sha256sum -c - >&2
  tar -C "${target}.tmp" -xzf "${target}.tmp/${archive}" duckdb.dll duckdb.lib
  rm "${target}.tmp/${archive}"
  mv "${target}.tmp" "${target}"
fi
echo "${target}"
