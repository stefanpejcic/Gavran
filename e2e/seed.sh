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
# an empty list seeds none of that kind, an unset one all of them
SERVERS=${SERVERS-mysql80 mysql84 mariadb1011 mariadb114}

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

# PostgreSQL: alice owns shop and edge_cases and may create her own databases, bob may only read shop,
# carol may create roles and databases for the user pages
PG_SERVERS=${PG_SERVERS-postgres16 postgres17}

psql() { # server [database] [role]
  $COMPOSE -f docker-compose.yml exec -T -e PGPASSWORD="${3:+$E2E_PASSWORD}" -e PGPASSWORD_ADMIN="$POSTGRES_PASSWORD" "$1" \
    sh -c "PGPASSWORD=\${PGPASSWORD:-\$PGPASSWORD_ADMIN} exec psql -v ON_ERROR_STOP=1 -q -h 127.0.0.1 -U ${3:-postgres} -d ${2:-postgres}"
}

pg_accounts() {
  cat <<SQL
SELECT format('DROP DATABASE IF EXISTS %I WITH (FORCE)', datname) FROM pg_database WHERE datname IN ('shop', 'edge_cases', 'panel_site') OR datname LIKE 'alice\_%' \gexec
SELECT format('DROP ROLE %I', rolname) FROM pg_roles WHERE rolname LIKE 'gv\_%' \gexec
DROP ROLE IF EXISTS gavran_sso;
DROP ROLE IF EXISTS panel_owner;
DROP ROLE IF EXISTS alice;
DROP ROLE IF EXISTS bob;
DROP ROLE IF EXISTS carol;
CREATE ROLE alice LOGIN CREATEDB PASSWORD '${E2E_PASSWORD}';
CREATE ROLE bob LOGIN PASSWORD '${E2E_PASSWORD}';
CREATE ROLE carol LOGIN CREATEDB CREATEROLE PASSWORD '${E2E_PASSWORD}';
CREATE DATABASE shop OWNER alice;
CREATE DATABASE edge_cases OWNER alice;
REVOKE CONNECT ON DATABASE shop, edge_cases FROM PUBLIC;
GRANT CONNECT ON DATABASE shop TO bob;
-- single sign-on: temporary roles act as the owner of a panel user's databases
CREATE ROLE panel_owner NOLOGIN;
CREATE DATABASE panel_site OWNER panel_owner;
CREATE ROLE gavran_sso LOGIN CREATEROLE PASSWORD '${E2E_PASSWORD}';
GRANT panel_owner TO gavran_sso WITH ADMIN OPTION;
SQL
}

for s in $PG_SERVERS; do
  echo "waiting for $s"
  for i in $(seq 1 60); do
    if echo 'SELECT 1' | psql "$s" >/dev/null 2>&1; then break; fi
    [ "$i" = 60 ] && { echo "$s never accepted connections" >&2; exit 1; }
    sleep 2
  done
  echo "seeding $s"
  pg_accounts | psql "$s"
  # alice loads her own databases, so she owns every object in them
  psql "$s" shop alice < ../testdata/pg/01-shop.sql
  echo 'GRANT USAGE ON SCHEMA public, reports TO bob; GRANT SELECT ON ALL TABLES IN SCHEMA public, reports TO bob;' | psql "$s" shop alice
  psql "$s" edge_cases alice < ../testdata/pg/02-edge.sql
done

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
echo "seeded: $SERVERS $PG_SERVERS"
