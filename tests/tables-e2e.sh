#!/bin/bash
# Run the shared task on a repository in each language: one whose pure
# functions all have tables passes, and one that leaves some out is told which.
set -euo pipefail
cd "$(dirname "$0")/.."

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
repo="$tmp/repo"
git init -q "$repo"
printf '[task_config]\nincludes = ["%s/.mise/tasks"]\n' "$PWD" >"$repo/mise.toml"
# The temporary caller provides the languages, just as a real caller does.
printf '\n[env]\n_.path = ["%s", "%s"]\n' \
  "$(dirname "$(mise which go)")" "$(dirname "$(mise which uv)")" >>"$repo/mise.toml"
mise trust -q "$repo/mise.toml"

printf 'module example.com/tables\n\ngo 1.27\n' >"$repo/go.mod"
cat >"$repo/sum_logic.go" <<'GO'
package tables

func double(n int) int { return 2 * n }
GO
cat >"$repo/sum_logic_test.go" <<'GO'
package tables

import "testing"

func TestDouble(t *testing.T) {
	for _, tt := range []struct{ n, want int }{{0, 0}, {2, 4}} {
		if got := double(tt.n); got != tt.want {
			t.Errorf("double(%d) = %d, want %d", tt.n, got, tt.want)
		}
	}
}
GO

cat >"$repo/sum_logic.py" <<'PY'
def double(n: int) -> int:
    return 2 * n
PY
cat >"$repo/test_sum_logic.py" <<'PY'
import pytest

from sum_logic import double


@pytest.mark.parametrize(("n", "expected"), [(0, 0), (2, 4)])
def test_double(n: int, expected: int):
    assert double(n) == expected
PY
git -C "$repo" add .

mise -C "$repo" run tables go
mise -C "$repo" run tables python

printf '\nfunc triple(n int) int { return 3 * n }\n' >>"$repo/sum_logic.go"
printf '\n\ndef triple(n: int) -> int:\n    return 3 * n\n' >>"$repo/sum_logic.py"
printf '\n\ndef test_zero():\n    assert double(0) == 0\n' >>"$repo/test_sum_logic.py"

if mise -C "$repo" run tables go >"$tmp/go" 2>&1; then
  echo 'tables passed a Go function without a table' >&2
  exit 1
fi
grep -Fq 'triple has no table' "$tmp/go"
if mise -C "$repo" run tables python >"$tmp/python" 2>&1; then
  echo 'tables passed a Python function without a table' >&2
  exit 1
fi
grep -Fq 'triple has no table' "$tmp/python"
grep -Fq 'test_zero has no table' "$tmp/python"
