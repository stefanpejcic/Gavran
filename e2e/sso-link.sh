#!/usr/bin/env bash
# SPDX-License-Identifier: GPL-3.0-or-later
# Prints a one-time SSO link, signed the way a host app would sign it.
# usage: sso-link.sh [base-url] [databases] [user] [lang] [theme]
set -euo pipefail

BASE=${1:-http://localhost:8081}
DBS=${2:-shop,sso_a_b}
USER_NAME=${3:-panel-user}
LANG_CODE=${4:-}
THEME=${5:-}
SECRET=${GAVRAN_SSO_SECRET:-e2e-only-sso-secret-at-least-32-characters}

b64url() { base64 -w0 | tr '+/' '-_' | tr -d '='; }

exp=$(( $(date +%s) + 60 ))
nonce=$(openssl rand -hex 16)
payload="${USER_NAME}|${DBS}|${exp}|${nonce}|${LANG_CODE}|${THEME}"
sig=$(printf '%s' "$payload" | openssl dgst -sha256 -hmac "$SECRET" -binary | b64url)
echo "${BASE}/sso?token=$(printf '%s' "$payload" | b64url).${sig}"
