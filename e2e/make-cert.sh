#!/bin/sh
# SPDX-License-Identifier: GPL-3.0-or-later
# Makes a throwaway self-signed certificate for the HTTPS test; it is never committed.
set -eu
dir=$(dirname "$0")/tls
mkdir -p "$dir"
[ -f "$dir/cert.pem" ] && exit 0
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 30 \
  -subj "/CN=localhost" -addext "subjectAltName=DNS:localhost,IP:127.0.0.1" \
  -keyout "$dir/key.pem" -out "$dir/cert.pem" 2>/dev/null
# the image runs as a non-root user, so the test key must be readable
chmod 644 "$dir/key.pem" "$dir/cert.pem"
