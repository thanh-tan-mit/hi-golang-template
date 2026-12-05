#!/usr/bin/env bash
# Generate a service repo from service/ plus the root files a service needs
# on its own. kit/ is not copied.
#
# Without KIT_VERSION, go.mod replaces the kit module with this checkout.
# CI and docker build of that repo cannot see the replace, so they do not
# work until kit is tagged.
#
# KIT_VERSION=v0.1.0 requires that version, writes no replace, and runs
# go mod tidy so go.sum can build on its own. If that version cannot be
# downloaded, the script removes the directory it started and exits.
# The generated Dockerfile and CI workflow build that module by itself.
set -euo pipefail

if [[ $# -ne 2 ]]; then
  echo "usage: scripts/new-service.sh <target-dir> <module-path>" >&2
  echo "optional: KIT_VERSION=v0.1.0" >&2
  exit 2
fi

target=$1
module=$2
root=$(cd "$(dirname "$0")/.." && pwd)
kit=$root/kit
kit_version=${KIT_VERSION:-}

if [[ -e $target ]]; then
  echo "target already exists: $target" >&2
  exit 1
fi
if [[ $module != *.*/* ]]; then
  echo "module path must look like example.com/demo" >&2
  exit 1
fi
if [[ -n $kit_version && ! $kit_version =~ ^v[0-9]+\.[0-9]+\.[0-9]+([-.+][0-9A-Za-z.]+)?$ ]]; then
  echo "KIT_VERSION must look like v0.1.0" >&2
  exit 2
fi

mkdir -p "$target"
trap 'status=$?; if [[ $status -ne 0 ]]; then rm -rf "$target"; fi' EXIT
cp -R "$root/service/." "$target/"
cp "$root/Makefile" "$root/.golangci.yml" "$root/.gitignore" "$root/.dockerignore" "$root/.env.example" "$root/docker-compose.yml" "$target/"
mkdir -p "$target/.github/workflows"
cp "$root/scripts/templates/Dockerfile" "$target/Dockerfile"
cp "$root/scripts/templates/ci.yml" "$target/.github/workflows/ci.yml"
cp "$root/scripts/templates/README.md" "$target/README.md"
mkdir -p "$target/scripts"
cp "$root/scripts/dev.sh" "$target/scripts/dev.sh"

python3 - "$target" "$module" "$kit" "$kit_version" <<'PY'
import os
import sys

target, module, kit, kit_version = sys.argv[1:]
old = "github.com/thanh-tan-mit/hi-golang-template/service"
kit_module = "github.com/thanh-tan-mit/hi-golang-template/kit"
rel = os.path.relpath(kit, target)
for dirpath, dirnames, filenames in os.walk(target):
    dirnames[:] = [name for name in dirnames if name not in {".git", "vendor"}]
    for name in filenames:
        path = os.path.join(dirpath, name)
        if not name.endswith((".go", ".mod", ".md")):
            continue
        with open(path, encoding="utf-8") as handle:
            text = handle.read()
        updated = text.replace(old, module)
        if name == "go.mod":
            lines = []
            for line in updated.splitlines(keepends=True):
                stripped = line.strip()
                if kit_version and stripped.startswith("//") and "replace" in stripped:
                    continue
                if stripped.startswith("replace " + kit_module + " "):
                    if kit_version:
                        continue
                    line = f"replace {kit_module} => {rel}\n"
                if kit_version and stripped.startswith(kit_module + " "):
                    indent = line[: len(line) - len(line.lstrip(" \t"))]
                    line = f"{indent}{kit_module} {kit_version}\n"
                lines.append(line)
            updated = "".join(lines)
            if updated and not updated.endswith("\n"):
                updated += "\n"
        if updated != text:
            with open(path, "w", encoding="utf-8") as handle:
                handle.write(updated)
PY

gofmt_bin="$(go env GOROOT)/bin/gofmt"
if [[ ! -x $gofmt_bin ]]; then
  echo "gofmt not found at $gofmt_bin" >&2
  exit 1
fi
if ! "$gofmt_bin" -w "$target"; then
  echo "gofmt failed; removed $target" >&2
  exit 1
fi

if [[ -n $kit_version ]]; then
  if ! (cd "$target" && GOWORK=off go mod tidy); then
    echo "KIT_VERSION=$kit_version: go mod tidy failed; could not download github.com/thanh-tan-mit/hi-golang-template/kit@$kit_version. Removed $target" >&2
    exit 1
  fi
  echo "wrote $target (module $module, kit $kit_version, no replace)"
else
  echo "wrote $target (module $module, kit replace => $(python3 -c 'import os,sys; print(os.path.relpath(sys.argv[1], sys.argv[2]))' "$kit" "$target"))"
fi
