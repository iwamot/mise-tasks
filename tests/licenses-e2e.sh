#!/bin/bash
# Exercise the shared task with real aube metadata and installed local packages.
set -euo pipefail
cd "$(dirname "$0")/.."

tmp=$(mktemp -d)
trap 'if [[ $? != 0 && -f "$tmp/output" ]]; then cat "$tmp/output" >&2; fi; rm -rf "$tmp"' EXIT
repo="$tmp/repo"
mkdir -p "$repo/deps"
printf '[task_config]\nincludes = ["%s/.mise/tasks"]\n' "$PWD" >"$repo/mise.toml"
# The temporary caller provides the test tools, just as a real caller does.
aube_bin=$(mise which aube)
node_bin=$(mise which node)
printf '\n[env]\n_.path = ["%s", "%s"]\n' "$(dirname "$aube_bin")" "$(dirname "$node_bin")" >>"$repo/mise.toml"

# Reject installed GPL and unapproved expressions, accept MIT and explicit
# exceptions, and omit an optional package absent from disk. Failures must name
# the package, its version, and the exact license that needs a decision.
node - "$repo" <<'JS'
const { mkdirSync, writeFileSync } = require("node:fs");
const { join } = require("node:path");
const root = process.argv[2];
const dependencies = {};
const optionalDependencies = {};
for (const [name, license, os] of [
  ["allowed", "MIT"],
  ["copyleft", "GPL-3.0-only"],
  ["expression", "(MIT OR GPL-3.0-only)"],
  ["other-platform", "GPL-3.0-only", ["!" + process.platform]],
]) {
  const path = join(root, "deps", name);
  mkdirSync(path);
  writeFileSync(join(path, "package.json"), JSON.stringify({ name, version: "1.0.0", license, ...(os ? { os } : {}) }));
  (os ? optionalDependencies : dependencies)[name] = os ? "file:./other-platform.tgz" : "file:./deps/" + name;
}
writeFileSync(join(root, "package.json"), JSON.stringify({ name: "license-task-test", version: "1.0.0", private: true, dependencies, optionalDependencies }));
JS

# A packed optional dependency has its own installed directory rather than a
# symlink to the fixture sources.
mkdir -p "$tmp/optional/package"
cp "$repo/deps/other-platform/package.json" "$tmp/optional/package/"
tar -czf "$repo/other-platform.tgz" -C "$tmp/optional" package
(cd "$repo" && "$aube_bin" install --offline --ignore-scripts)

# An optional package may have a lock entry without an installed directory.
(cd "$repo" && "$aube_bin" licenses --json --long) >"$tmp/packages.json"
node - "$repo" "$tmp/packages.json" <<'JS'
const { readFileSync, rmSync } = require("node:fs");
const packages = JSON.parse(readFileSync(process.argv[3], "utf8"));
const optional = packages.find((pkg) => pkg.name === "other-platform");
if (!optional.path.startsWith(process.argv[2] + "/")) throw new Error("Fixture package must be inside the temporary project");
rmSync(optional.path, { recursive: true });
JS

run_task() {
  mise -C "$repo" run licenses node "$@" >"$tmp/output" 2>&1
}

if run_task; then
  echo 'licenses accepted an installed GPL dependency' >&2
  exit 1
fi
grep -Fxq 'copyleft@1.0.0: GPL-3.0-only' "$tmp/output"
grep -Fxq 'expression@1.0.0: (MIT OR GPL-3.0-only)' "$tmp/output"
if grep -Fq 'other-platform@' "$tmp/output"; then
  echo 'licenses checked an uninstalled optional dependency' >&2
  exit 1
fi

# An exception for one string must not approve a different SPDX expression.
if run_task "GPL-3.0-only"; then
  echo 'licenses accepted an unapproved expression' >&2
  exit 1
fi
grep -Fxq 'expression@1.0.0: (MIT OR GPL-3.0-only)' "$tmp/output"
if grep -Fq 'copyleft@' "$tmp/output"; then
  echo 'licenses ignored an explicit exception' >&2
  exit 1
fi

run_task "GPL-3.0-only" "(MIT OR GPL-3.0-only)"

# With nothing installed there is no license to read, so nothing was checked.
mv "$repo/node_modules" "$tmp/node_modules"
if run_task "GPL-3.0-only" "(MIT OR GPL-3.0-only)"; then
  echo 'licenses accepted a project with no dependency installed' >&2
  exit 1
fi
grep -Fq 'No dependency is installed' "$tmp/output"
mv "$tmp/node_modules" "$repo/node_modules"

# A listing error must fail rather than become an empty successful inspection.
printf '{broken' >"$repo/package.json"
if run_task "GPL-3.0-only" "(MIT OR GPL-3.0-only)"; then
  echo 'licenses accepted a failed dependency listing' >&2
  exit 1
fi

# A Go dependency counts on every system, not only on the one the task runs on.
go_repo="$tmp/go"
mkdir -p "$go_repo/app" "$go_repo/unlicensed"
printf '[task_config]\nincludes = ["%s/.mise/tasks"]\n' "$PWD" >"$go_repo/app/mise.toml"
printf '\n[env]\n_.path = ["%s", "%s"]\n' "$(dirname "$(mise which go)")" "$(dirname "$(mise which go-licenses)")" >>"$go_repo/app/mise.toml"
printf 'module example.com/unlicensed\n\ngo 1.27\n' >"$go_repo/unlicensed/go.mod"
printf 'package unlicensed\n\nfunc F() {}\n' >"$go_repo/unlicensed/unlicensed.go"
# Short enough to write out here, and not on the shared allowlist.
cat >"$go_repo/unlicensed/LICENSE" <<'LICENSE'
This is free and unencumbered software released into the public domain.

Anyone is free to copy, modify, publish, use, compile, sell, or
distribute this software, either in source code form or as a compiled
binary, for any purpose, commercial or non-commercial, and by any
means.

In jurisdictions that recognize copyright laws, the author or authors
of this software dedicate any and all copyright interest in the
software to the public domain. We make this dedication for the benefit
of the public at large and to the detriment of our heirs and
successors. We intend this dedication to be an overt act of
relinquishment in perpetuity of all present and future rights to this
software under copyright law.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND,
EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF
MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT.
IN NO EVENT SHALL THE AUTHORS BE LIABLE FOR ANY CLAIM, DAMAGES OR
OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE,
ARISING FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR
OTHER DEALINGS IN THE SOFTWARE.

For more information, please refer to <https://unlicense.org>
LICENSE
cp LICENSE "$go_repo/app/LICENSE"
cat >"$go_repo/app/go.mod" <<'GOMOD'
module example.com/app

go 1.27

require example.com/unlicensed v0.0.0

replace example.com/unlicensed => ../unlicensed
GOMOD
printf 'package main\n\nfunc main() {}\n' >"$go_repo/app/main.go"

run_go_task() {
  mise -C "$go_repo/app" run licenses go "$@" >"$tmp/output" 2>&1
}

run_go_task

# Imported for one system alone, whichever it is, it fails the task, and only
# that system is named.
for system in linux darwin windows; do
  import="$go_repo/app/import_$system.go"
  printf 'package main\n\nimport "example.com/unlicensed"\n\nfunc init() { unlicensed.F() }\n' >"$import"
  if run_go_task; then
    echo "licenses accepted an unapproved dependency of the $system build" >&2
    exit 1
  fi
  [[ "$(grep -o 'GOOS=[a-z]*' "$tmp/output")" == "GOOS=$system" ]]
  grep -Fq "'Unlicense' found for library 'example.com/unlicensed'" "$tmp/output"
  run_go_task Unlicense
  rm "$import"
done

# Imported for all of them, it is described once and every system is named.
printf 'package main\n\nimport "example.com/unlicensed"\n\nfunc main() { unlicensed.F() }\n' >"$go_repo/app/main.go"
if run_go_task; then
  echo 'licenses accepted an unapproved dependency' >&2
  exit 1
fi
[[ "$(grep -Fc "'Unlicense' found for library 'example.com/unlicensed'" "$tmp/output")" == 1 ]]
for system in linux darwin windows; do
  grep -Fq "GOOS=$system failed" "$tmp/output"
done
