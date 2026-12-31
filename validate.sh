#!/bin/bash
set -e

# A hook run in a worktree gets variables that point git at that worktree. The
# tests make repositories of their own, which git would then not look at.
mapfile -t git_variables < <(git rev-parse --local-env-vars)
unset "${git_variables[@]}"

# mise
eval "$(mise activate bash)"
mise fmt
mise install

# Run shared lint tasks
mise run gha-lint
mise run shell-lint
mise run docker-lint Dockerfile.selftest

# Exercise shared shell-file discovery against real temporary repositories.
bash tests/shell-lint-e2e.sh

# Exercise optional action lockfile checks with real lint tools and dependencies.
bash tests/gha-lint-e2e.sh

# Exercise license decisions with real installed local dependencies.
bash tests/licenses-e2e.sh

# Check the programs that the tables task runs, and exercise it in each language.
gofmt -l -w checks
go vet checks/tables-go/*.go
go test checks/tables-go/*.go
ruff check --fix checks
ruff format checks
uv run --script checks/tables-python/run_tests.py
bash tests/tables-e2e.sh
# They are held to it themselves.
mise run tables go
mise run tables python

# Check for uncommitted changes
git diff --exit-code
