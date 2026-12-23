#!/usr/bin/env bash
# Builds and packages the plugin for the current platform in the layout the
# Pulumi CLI downloads. The embedded DuckDB client needs cgo, so every platform
# is built on its own runner. On Windows the script needs Git Bash and gcc.
set -euo pipefail
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
VERSION="${VERSION:?VERSION is required, for example 0.1.0}"
os="$(go env GOOS)"
arch="$(go env GOARCH)"
name="pulumi-resource-motherduck"
archive="${ROOT_DIR}/dist/${name}-v${VERSION}-${os}-${arch}.tar.gz"
work="$(mktemp -d)"
trap 'rm -rf "${work}"' EXIT
mkdir -p "${ROOT_DIR}/dist"

binary="${name}"
files=(LICENSE README.md DuckDB-LICENSE)
tags=""
flags="-O2"
ldflags="-O2"
case "${os}" in
  darwin)
    export MACOSX_DEPLOYMENT_TARGET=13.0
    flags="${flags} -mmacosx-version-min=13.0"
    ldflags="${ldflags} -mmacosx-version-min=13.0"
    ;;
  linux)
    # Link libstdc++ statically, so the plugin does not depend on the C++
    # runtime of the build host. The bindings pass -lstdc++, and a directory
    # with only the static archive makes the linker choose it.
    static="$("${CXX:-g++}" -print-file-name=libstdc++.a)"
    [[ -f "${static}" ]] || { echo "Static libstdc++.a was not found" >&2; exit 1; }
    mkdir "${work}/static"
    ln -s "${static}" "${work}/static/libstdc++.a"
    ldflags="${ldflags} -L${work}/static -static-libgcc"
    ;;
  windows)
    [[ "${arch}" == amd64 ]] || { echo "MotherDuck has no extension for ${os}-${arch}" >&2; exit 1; }
    binary="${name}.exe"
    duckdb="$("${ROOT_DIR}/scripts/duckdb-windows.sh")"
    cp "${duckdb}/duckdb.dll" "${work}/"
    files+=(duckdb.dll)
    tags="duckdb_use_lib"
    ldflags="${ldflags} -L$(cygpath -m "${duckdb}") -static-libgcc"
    ;;
  *) echo "Unsupported platform ${os}" >&2; exit 1 ;;
esac

(
  cd "${ROOT_DIR}/provider"
  CGO_ENABLED=1 CGO_CFLAGS="${flags}" CGO_CXXFLAGS="${flags}" CGO_LDFLAGS="${ldflags}" go build -trimpath -tags "${tags}" \
    -ldflags "-s -w -X github.com/motherduckdb/pulumi-motherduck/provider/pkg/version.Version=${VERSION}" \
    -o "${work}/${binary}" "./cmd/${name}"
)
if [[ "${os}" == linux ]]; then
  libraries="$(ldd "${work}/${binary}")"
  if [[ "${libraries}" == *libstdc++* ]]; then
    echo "The plugin still links libstdc++ dynamically" >&2
    exit 1
  fi
fi
if [[ "${os}" == windows ]]; then
  # The C runtime of the build tools is not on the user's machine.
  libraries="$(objdump -p "${work}/${binary}" | grep 'DLL Name')"
  if grep -qiE 'libgcc|libstdc|winpthread|msys' <<< "${libraries}"; then
    echo "The plugin needs libraries of the build host: ${libraries}" >&2
    exit 1
  fi
fi
# Start the binary, so a broken build never becomes an archive.
reported="$("${work}/${binary}" -version | tr -d '\r')"
if [[ "${reported}" != "${VERSION}" ]]; then
  echo "The plugin reports version '${reported}', expected '${VERSION}'" >&2
  exit 1
fi
cp "${ROOT_DIR}/LICENSE" "${ROOT_DIR}/README.md" "${ROOT_DIR}/licenses/DuckDB-LICENSE" "${work}/"
tar -C "${work}" -czf "${archive}" "${binary}" "${files[@]}"
if [[ "${os}" == windows ]]; then
  # Windows on Arm runs the amd64 plugin through emulation, but Pulumi asks for
  # an arm64 archive there.
  cp "${archive}" "${archive/-amd64/-arm64}"
fi
echo "${archive}"
