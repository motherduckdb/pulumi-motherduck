#!/usr/bin/env bash
# Previews every complete TypeScript and Python program in docs/guides against
# the local build, and checks relative links. No credentials are needed.
set -euo pipefail
# shellcheck source=scripts/lib.sh
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

work="$(temporary_directory docs)"
root="$(native_path "${ROOT_DIR}")"
trap 'rm -rf "${work}"' EXIT
export MOTHERDUCK_TOKEN="not-a-token" MOTHERDUCK_ADMIN_TOKEN="not-a-token"

python3 - "${root}" "${work}" <<'PY'
import pathlib, re, sys

root, work = map(pathlib.Path, sys.argv[1:])
broken = []
for page in [*root.glob("*.md"), *root.glob("docs/**/*.md")]:
    prose = re.sub(r"```.*?```", "", page.read_text(encoding="utf-8"), flags=re.S)
    for link in re.findall(r"\]\((?!https?:|mailto:|#)([^)#]+)", prose):
        if not (page.parent / link).exists():
            broken.append(f"{page.relative_to(root)}: {link}")
    for link in re.findall(r"github\.com/motherduckdb/pulumi-motherduck/(?:blob|tree)/main/([^)#\s]+)", prose):
        if not (root / link).exists():
            broken.append(f"{page.relative_to(root)}: {link}")
if broken:
    sys.exit("Broken links:\n  " + "\n  ".join(broken))

files = {"typescript": "index.ts", "python": "__main__.py"}
for guide in sorted((root / "docs/guides").glob("*.md")):
    for language, body in re.findall(r"^```(typescript|python)\n(.*?)^```", guide.read_text(encoding="utf-8"), flags=re.S | re.M):
        if not body.startswith("import"):
            continue
        project = work / language / guide.stem
        assert not project.exists(), f"{guide.name} has two {language} programs"
        project.mkdir(parents=True)
        (project / files[language]).write_text(body, encoding="utf-8")
        keys = sorted(set(re.findall(r"require(?:Secret|_secret)?\(\"(\w+)\"", body)))
        (project / "keys").write_text(" ".join(keys))
        runtime = "nodejs" if language == "typescript" else "\n  name: python\n  options: { toolchain: pip, virtualenv: ../venv }"
        (project / "Pulumi.yaml").write_text(f"name: {guide.stem}\nruntime: {runtime}\n")
PY

# shellcheck disable=SC2329  # preview_all calls it by name
prepare_typescript() {
  cp "${ROOT_DIR}/examples/typescript/"{package.json,tsconfig.json} "${work}/typescript/"
  cd "${work}/typescript"
  npm install --install-links --no-audit --no-fund "${root}/sdk/nodejs/bin"
  for project in */index.ts; do
    cp package.json tsconfig.json "$(dirname "${project}")/"
    (cd "$(dirname "${project}")" && ../node_modules/.bin/tsc --noEmit -p .)
  done
}
# shellcheck disable=SC2329  # preview_all calls it by name
prepare_python() {
  cd "${work}/python"
  python3 -m venv venv
  local bin=venv/bin
  [[ -d "${bin}" ]] || bin=venv/Scripts
  "./${bin}/python" -m pip install -q "${root}"/sdk/python/dist/*.whl
}

preview_all() {
  local language="$1" status=0 project name
  isolate_pulumi "${work}/pulumi-${language}"
  "prepare_${language}" > "${work}/${language}.log" 2>&1 || { tail -40 "${work}/${language}.log" >&2; return 1; }
  for project in "${work}/${language}"/*/Pulumi.yaml; do
    cd "$(dirname "${project}")"
    name="$(basename "${PWD}")"
    if {
      pulumi stack init test
      read -ra names < keys || true
      for key in ${names[@]+"${names[@]}"}; do pulumi config set --secret "${key}" example; done
      pulumi preview --non-interactive
    } > preview.log 2>&1; then
      echo "PASS: ${name} (${language})"
    else
      echo "FAIL: ${name} (${language})" >&2
      tail -30 preview.log >&2
      status=1
    fi
  done
  return "${status}"
}

preview_all typescript & typescript=$!
preview_all python & python=$!
status=0
wait "${typescript}" || status=1
wait "${python}" || status=1
exit "${status}"
