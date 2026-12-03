#!/usr/bin/env bash
# SPDX-License-Identifier: GPL-3.0-or-later
# Loads testdata/sql and the test accounts into every database server of the e2e stack; safe to run again.
# COMPOSE picks the engine, for example COMPOSE="podman-compose".
set -euo pipefail

cd "$(dirname "$0")"
set -a
. ./test.env
set +a
COMPOSE=${COMPOSE:-docker compose}
SERVERS=${SERVERS:-mysql80 mysql84 mariadb1011 mariadb114}

sql() {
  $COMPOSE -f docker-compose.yml exec -T -e MYSQL_PWD="$MYSQL_ROOT_PASSWORD" "$1" \
    sh -c 'if command -v mariadb >/dev/null; then exec mariadb -uroot --default-character-set=utf8mb4; else exec mysql -uroot --default-character-set=utf8mb4; fi'
}

# alice owns shop and edge_cases, bob may only read shop, gavran_sso hands out temporary users,
# carol is a server admin for the user and privilege pages
accounts() {
  cat <<SQL
DROP USER IF EXISTS 'alice'@'%', 'bob'@'%', 'gavran_sso'@'%', 'carol'@'%';
CREATE USER 'alice'@'%' IDENTIFIED BY '${E2E_PASSWORD}';
GRANT ALL PRIVILEGES ON shop.* TO 'alice'@'%';
GRANT ALL PRIVILEGES ON edge_cases.* TO 'alice'@'%';
GRANT ALL PRIVILEGES ON \`alice\\_%\`.* TO 'alice'@'%';
CREATE USER 'bob'@'%' IDENTIFIED BY '${E2E_PASSWORD}';
GRANT SELECT ON shop.* TO 'bob'@'%';
CREATE USER 'gavran_sso'@'%' IDENTIFIED BY '${E2E_SSO_ADMIN_PASSWORD}';
GRANT CREATE USER ON *.* TO 'gavran_sso'@'%';
GRANT SELECT ON mysql.user TO 'gavran_sso'@'%';
GRANT ALL PRIVILEGES ON shop.* TO 'gavran_sso'@'%' WITH GRANT OPTION;
GRANT ALL PRIVILEGES ON edge_cases.* TO 'gavran_sso'@'%' WITH GRANT OPTION;
GRANT ALL PRIVILEGES ON \`sso%\`.* TO 'gavran_sso'@'%' WITH GRANT OPTION;
CREATE USER 'carol'@'%' IDENTIFIED BY '${E2E_PASSWORD}';
GRANT ALL PRIVILEGES ON *.* TO 'carol'@'%' WITH GRANT OPTION;
SQL
}

for s in $SERVERS; do
  echo "waiting for $s"
  for i in $(seq 1 60); do
    if echo 'SELECT 1' | sql "$s" >/dev/null 2>&1; then break; fi
    [ "$i" = 60 ] && { echo "$s never accepted connections" >&2; exit 1; }
    sleep 2
  done
  echo "seeding $s"
  cat ../testdata/sql/*.sql | sql "$s"
  accounts | sql "$s"
done
echo "seeded: $SERVERS"
