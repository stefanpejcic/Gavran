#!/bin/bash
# SPDX-License-Identifier: GPL-3.0-or-later
# redeploy.sh [services] : ships the working tree to the test server and rebuilds the app containers of the e2e stack.
# Default services: gavran gavran-sso gavran-tls. Add "seed" as the only argument to reload test data and accounts.
cd "$(git -C "$(dirname "$0")" rev-parse --show-toplevel)" || exit 1
{
  echo 'rm -rf /root/gavran-build && mkdir -p /root/gavran-build && cd /root/gavran-build && base64 -d <<"B64EOF" | tar xz'
  git ls-files -co --exclude-standard | grep -v -e node_modules -e '^web/.vitest' | tar cz -T - | base64
  echo 'B64EOF'
  echo 'cd e2e && ./make-cert.sh && export E2E_HTTP_PORT=18080 E2E_SSO_HTTP_PORT=18181 E2E_TLS_PORT=18443;'
  if [ "$1" = seed ]; then
    echo 'COMPOSE=podman-compose ./seed.sh 2>&1 | tail -2'
  else
    # each app service has its own image, so build every one that is restarted
    echo "podman-compose -f docker-compose.yml build ${*:-gavran gavran-sso gavran-tls} 2>&1 | grep -iE 'error|fail' | head -5;"
    echo "podman-compose -f docker-compose.yml up -d --no-deps ${*:-gavran gavran-sso gavran-tls} 2>&1 | tail -2; sleep 3; curl -s localhost:18080/healthz"
  fi
} | bash ~/na stefan 2>&1 | tail -3
