#!/bin/bash
# SPDX-License-Identifier: GPL-3.0-or-later
# tunnels.sh : forwards the e2e stack on the test server to localhost; run it in the background.
# Apps: 18080 (list mode), 18181 (SSO), 28443 -> 18443 (HTTPS). Databases: 13306-13309 MySQL and MariaDB, 13310-13311 PostgreSQL.
# The server password is read from ~/na, the same file `bash ~/na stefan` uses.
PW=$(sed -n '/"stefan"/,/}/p' ~/na | sed -n 's/.*"password": "\(.*\)".*/\1/p')
exec sshpass -p "$PW" ssh -N -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o ExitOnForwardFailure=yes -o ServerAliveInterval=30 \
  -L 18080:127.0.0.1:18080 -L 18181:127.0.0.1:18181 -L 28443:127.0.0.1:18443 \
  -L 13306:127.0.0.1:13306 -L 13307:127.0.0.1:13307 -L 13308:127.0.0.1:13308 -L 13309:127.0.0.1:13309 -L 13310:127.0.0.1:13310 -L 13311:127.0.0.1:13311 \
  root@185.7.32.112
