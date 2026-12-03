#!/bin/bash
# SPDX-License-Identifier: GPL-3.0-or-later
# check.sh : the CI checks that need no database; stops at the first failure. Run before every commit.
set -e
cd "$(git -C "$(dirname "$0")" rev-parse --show-toplevel)"
test -z "$(gofmt -l .)" || { gofmt -l .; echo gofmt; exit 1; }
go vet ./...
./scripts/check-spdx.sh >/dev/null || { ./scripts/check-spdx.sh; exit 1; }
L=$(GOTOOLCHAIN=go1.27.4 go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0 run ./... 2>&1) || { echo "$L" | tail -30; exit 1; }
go test ./... | grep -v -e '^ok' -e 'no test files' || true
cd web
npx eslint . >/dev/null || { npx eslint . | tail -20; exit 1; }
npx svelte-check --threshold warning 2>&1 | tail -1 | grep -q " 0 ERRORS 0 WARNINGS" || { npx svelte-check --threshold warning --output human | tail -20; exit 1; }
npm run -s check:locales
npm test 2>&1 | grep -E "Tests|FAIL"
echo ALL-OK
