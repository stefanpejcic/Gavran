---
name: gavran-dev
description: Use when working on Gavran (github.com/stefanpejcic/Gavran), the Go web client for MySQL and MariaDB (phpMyAdmin alternative): plan, v0 scope, architecture, SSO with temporary MySQL users, code conventions, testing, CI and GHCR release workflow.
---

# Gavran development

Gavran (Serbian for *raven*) is a lightweight, stateless web client for MySQL and MariaDB written in Go, a phpMyAdmin alternative. Single binary in one small container, no PHP, no database of its own, SSO-ready. Sister project of Golub (webmail): same stack, same rules, same release flow. When in doubt, do it the way Golub does it.

- Repo: `git@github.com:stefanpejcic/Gavran.git`
- Image: `ghcr.io/stefanpejcic/gavran` (GHCR only, lowercase)
- Site: `gavrandb.com`, demo at `demo.gavrandb.com`
- Everything in the repo is in English.
- License: GPL-3.0-or-later. SPDX line `// SPDX-License-Identifier: GPL-3.0-or-later` at the top of each Go and TS source file.
- Positioning: "a lightweight phpMyAdmin alternative". phpMyAdmin is a registered trademark of Software Freedom Conservancy: mention it only to compare, never use its logo, colors or UI look, and keep the "not affiliated" line in the README. Never claim feature parity that does not exist.

## Hard rules

1. **Comments are single-line only**, short, human, explaining why. No AI tells, no emoji, no exhaustive docstrings. Exported Go identifiers get a one-line doc comment.
2. **Panel-agnostic.** Do not name any specific hosting panel in code, docs or commits.
3. **Minimal, targeted changes.** One concern per commit.
4. **Test first.** Failing Go test or Playwright test first, then the smallest code that passes.
5. **Stateless.** No database of its own, no files written at runtime, all config via env, restart safe at any time. Settings, query history and saved queries live in the browser (localStorage), never on the server.
6. **Never commit secrets** or test server credentials.
7. **No hardcoded UI strings and no hardcoded colors.** i18n and theme tokens from the first commit.
8. **Never build SQL by string concatenation of user values.** Values always go through placeholders; identifiers (database, table, column names) always through one quoting helper that backtick-escapes. The SQL editor is the only place raw user SQL runs, and only as the logged-in MySQL user.
9. **MySQL enforces access, Gavran does not.** Gavran never tries to restrict what a user can see by parsing SQL; it always runs user work as a MySQL account whose grants are the limit.

## Stack

- Go (current stable), stdlib `net/http` mux
- Driver: `github.com/go-sql-driver/mysql` (works for MySQL and MariaDB). Behind a small `internal/dialect` layer for MySQL vs MariaDB differences, shaped so PostgreSQL can be added later without rework.
- Frontend: Svelte + Vite, built into `internal/ui/dist`, embedded with `go:embed`
- SQL editor: CodeMirror 6 with the SQL language package, autocomplete from schema
- E2E: Playwright (TypeScript)
- Docker: same multi-stage pattern as Golub, distroless static nonroot

## Repo layout

```
cmd/gavran/          main.go, env wiring
internal/config/     env parsing and validation
internal/tlsx/       server TLS, cert reload (copy from Golub)
internal/auth/       login, SSO token verify, session cookie, temp users
internal/dbx/        connection pool per session, timeouts, kill on cancel
internal/dialect/    MySQL vs MariaDB differences, version detection
internal/schema/     introspection: databases, tables, columns, indexes, FKs, routines
internal/browse/     paging, sort, filter, row CRUD by primary/unique key
internal/query/      SQL editor execution, multi-statement, result streaming
internal/ddl/        structure editing, generates ALTER/CREATE statements
internal/dump/       streaming export (SQL, CSV, JSON) and import
internal/httpapi/    JSON API handlers, /healthz
web/                 Svelte app
web/src/locales/     en.json, sr-Latn.json
web/src/theme/       tokens.css
e2e/                 Playwright tests, docker-compose with MySQL and MariaDB
testdata/sql/        fixture schemas and data (ugly real-world cases)
.github/workflows/   ci.yml, release.yml, pages.yml
```

## Connection modes

Set by the admin with `GAVRAN_DB_MODE`:

- `fixed` (default): one server from `GAVRAN_DB_HOST` and `GAVRAN_DB_PORT`. Login form asks only for username and password.
- `list`: `GAVRAN_DB_HOSTS` is a comma-separated list of `name=host:port`; the login form shows a dropdown of names. The browser never sends a raw host, only a name.
- `any`: the user types host and port, like Adminer. Resolve DNS and refuse loopback, private, link-local and metadata addresses unless `GAVRAN_DB_ALLOW_PRIVATE=true`. Check the resolved IP on connect, not only the name, to stop DNS rebinding.

## Authentication

- **Normal login:** MySQL username and password, verified by connecting. Credentials go into an AES-GCM encrypted cookie (`GAVRAN_SECRET_KEY`), `HttpOnly`, `SameSite=Lax`, `Secure` over HTTPS. No server-side session store.
- **SSO with temporary users** (needs `GAVRAN_SSO_SECRET`, `GAVRAN_SSO_ADMIN_USER`, `GAVRAN_SSO_ADMIN_PASSWORD`):
  1. The host app signs `HMAC-SHA256(secret, user|dbs|exp|nonce|lang|theme)`, where `dbs` is the list of databases the user may use, and redirects to `/sso?token=...`. TTL 60 s, single use (nonce cache in memory).
  2. Gavran connects with the SSO admin account and creates a temporary user `gv_<exp base36>_<random>` with a random password, `GRANT <GAVRAN_SSO_GRANTS> ON db.*` for each database in the token. Default grants `ALL PRIVILEGES` minus `GRANT OPTION`.
  3. All user work runs as that temporary user; MySQL enforces the database scope. The temp credentials live in the session cookie.
  4. Logout drops the temp user. A background sweep (on startup and every few minutes) drops every `gv_*` user whose encoded expiry has passed, so nothing depends on Gavran's memory and several replicas can share one server.
  5. The SSO admin account never runs user SQL. Document the minimal grants it needs (`CREATE USER` plus the granted privileges `WITH GRANT OPTION` on the panel's databases).
- Login rate limiting per IP and per username, in memory.
- CSRF: `SameSite=Lax` plus a per-session token header on every state-changing request.

## Query execution

- One small `*sql.DB` per session (max 2-3 conns), closed after idle timeout. Losing it on restart is fine.
- Every query gets a timeout: `GAVRAN_QUERY_TIMEOUT` via `MAX_EXECUTION_TIME` (MySQL, SELECT only) / `max_statement_time` (MariaDB) plus a context deadline; on cancel or timeout send `KILL QUERY <id>` on a separate connection.
- Results stream to the client in chunks; the grid caps at `GAVRAN_MAX_ROWS` with a "load more", never loads a whole table into memory.
- Numbers that do not fit a JS double (BIGINT, DECIMAL) travel as strings. BLOB/BINARY shown as hex preview with size and download, never as raw bytes in JSON.
- Browse edits target rows by primary key, else a unique non-null key; tables with neither are read-only in the grid (editable through SQL), with a clear notice.
- Destructive statements from the UI (DROP, TRUNCATE, DELETE without WHERE) need a confirm dialog showing the exact SQL.
- Every UI action that changes something shows the SQL it ran ("show query"), so users can learn and copy it.

## Export and import

- Streaming both ways, constant memory, no temp files. Export writes straight to the response (optionally gzip); import reads the upload stream and executes statement by statement with a proper SQL splitter (quotes, comments, `DELIMITER`).
- Formats in v0: SQL, CSV. Later: JSON, XLSX, Markdown, XML.
- `GAVRAN_IMPORT_MAX_SIZE` caps uploads. Import reports progress and the statement number where it failed.
- SQL export must restore cleanly with the `mysql` CLI; test round trips in CI.

## Dark mode, localization

Identical to Golub: tokens in `web/src/theme/tokens.css`, `system`/`light`/`dark`, applied before first paint; `en` source locale plus `sr-Latn`, ICU plurals, `Intl` formatting, CSS logical properties, locale-key CI check. API errors are stable codes (`auth.invalid_credentials`), MySQL errors pass through with their error number and message.

## Config (env)

`GAVRAN_LISTEN`, `GAVRAN_TLS_CERT`, `GAVRAN_TLS_KEY`, `GAVRAN_TRUST_PROXY`, `GAVRAN_DB_MODE`, `GAVRAN_DB_HOST`, `GAVRAN_DB_PORT`, `GAVRAN_DB_HOSTS`, `GAVRAN_DB_ALLOW_PRIVATE`, `GAVRAN_DB_TLS` (`preferred`, `required`, `none`), `GAVRAN_TLS_CA`, `GAVRAN_SECRET_KEY`, `GAVRAN_SSO_SECRET`, `GAVRAN_SSO_ADMIN_USER`, `GAVRAN_SSO_ADMIN_PASSWORD`, `GAVRAN_SSO_GRANTS`, `GAVRAN_SESSION_TTL`, `GAVRAN_QUERY_TIMEOUT`, `GAVRAN_MAX_ROWS`, `GAVRAN_IMPORT_MAX_SIZE`, `GAVRAN_DEFAULT_LOCALE`, `GAVRAN_DEFAULT_THEME`, `GAVRAN_LOG_LEVEL`.

All validated at startup; invalid or contradictory values exit non-zero naming the variable. Never an "insecure skip verify" option.

## v0 scope (first usable release, 0.1.0)

- Login: normal login in all three connection modes, SSO with temporary users, logout
- Navigation: database list, table and view list with row counts and sizes, create and drop database
- Browse: server-side paging, sort, column filters, NULL handling, FK values as links, inline edit, insert, duplicate, delete, bulk delete
- SQL editor: autocomplete, multiple statements, result grid per statement, affected rows and timing, EXPLAIN, cancel running query
- Structure: columns, indexes, foreign keys, triggers (read); create, alter, rename, drop and truncate tables; add, change, drop and reorder columns; add and drop indexes and foreign keys; change engine, charset and collation
- Export and import: database or table, SQL and CSV, gzip, streaming
- Dark mode, `en` and `sr-Latn`, optional HTTPS with cert reload, `/healthz`

Out of v0: users and privileges, routines/events editing, server status pages, designer, charts, PostgreSQL. See the README roadmap for order.

## Milestones

Track in the README roadmap; tick items there.

1. Skeleton: module, config validation, TLS (from Golub), `/healthz`, Dockerfile, Svelte shell with theme and i18n, CI green
2. Test env: `e2e/docker-compose.yml` with MySQL 8.0, MySQL 8.4 LTS, MariaDB 10.11 and MariaDB 11.4, seed script loading `testdata/sql/`
3. Auth: normal login, three connection modes, session cookie, logout, then SSO with temp users and the sweep
4. Navigation and schema introspection, dialect detection
5. Browse and row editing
6. SQL editor with streaming results and cancel
7. Structure editing
8. Export and import with round-trip tests
9. Hardening, perf budgets, then tag `v0.1.0`

## Testing

- Go unit tests (table-driven): config, identifier quoting, SQL splitter, SSO token, temp user naming and sweep, SSRF guard for `any` mode, DDL generation, export escaping.
- Integration tests run against every server in the compose matrix.
- `testdata/sql/` grows with every bug: utf8mb4 emoji, latin1 and cp1250 tables, reserved words and backticks in names, unicode identifiers, zero dates, unsigned BIGINT max, DECIMAL(65,30), JSON, generated columns, ENUM/SET, BIT, spatial types, BLOBs, tables without primary key, composite keys, very wide tables, 10M-row table.
- XSS: cell values, column names and table names containing HTML and script payloads; assert nothing executes.
- Scope test: a temp SSO user must fail `SHOW DATABASES` beyond its scope, `SELECT` from other databases and `GRANT`.
- Playwright smoke in both themes and both locales, once over HTTPS.
- Perf budgets in CI: first page of a 10M-row table under 300 ms, export of a 1 GB table at flat memory.

## CI and release

Same as Golub: `gofmt`, `go vet`, `golangci-lint`, `go test -race`, `govulncheck`, frontend build and lint, locale and SPDX checks, docker build, compose matrix, Playwright, perf budgets. Release on tag `v*`: multi-arch buildx to GHCR, tags `X.Y.Z`, `X.Y`, `stable`/`beta`, SBOM, provenance, cosign keyless, changelog from commits, version via `-ldflags "-X main.version=..."` shown in `/healthz`.

## Commits

Conventional style, English, short subject: `feat(auth): add SSO temporary users`, `fix(dump): escape backslashes in CSV`.

## Working state (update this section when you stop)

**OpenPanel feature (2026-12-07, paused, in progress).** The user wants Gavran as a feature of its own named `gavran` (next to phpMyAdmin, not in its place), served like on cPanel: inside the user panel on port 2083 and the panel's domain. Do not touch `UPDATES/2.0.33` yet; test on the stefan server first.
- Gavran side, pushed (ee6d366): `GAVRAN_DB_SOCKETS` takes named sockets (`MySQL=/home/*/sockets/mysqld/mysqld.sock,PostgreSQL=/home/*/sockets/postgres/.s.PGSQL.5432`, server `MySQL:<user>` or `PostgreSQL:<user>`, engine from a `.s.PGSQL.<port>` name), and `GAVRAN_EMBED_FROM` admits embedded requests from the panel container (172.20.0.5/32).
- OpenPanel side, branch `gavran-feature` (pushed, not merged): `openpanel/internal/modules/gavran` proxies `/gavran/mysql/` and `/gavran/postgresql/` to `http://172.20.0.8:8080` with X-Gavran-Embed-* headers (root and MYSQL_ROOT_PASSWORD, POSTGRES_USER and POSTGRES_PASSWORD from `/home/<context>/.env`), with the secret from `/etc/openpanel/gavran/gavran.env`. `/mysql/gavran` and `/postgresql/gavran` redirect there (a subtree under /mysql/ would clash with `GET /mysql/{action}/{db_name}`). It is registered as module `gavran`, with sidebar links in both sidebars; it has tests.
- Still to do: the gavran service in `~/openpanel-configuration/docker/compose/docker-compose.yml` (172.20.0.8, no published port, `/home:/home:ro`, env_file `/etc/openpanel/gavran/gavran.env` with GAVRAN_SECRET_KEY and GAVRAN_EMBED_SECRET, GAVRAN_DB_MODE=socket, the sockets above, GAVRAN_EMBED_FROM=172.20.0.5/32) and `.env` (GAVRAN_VERSION, CPU and RAM); feature `gavran` in `openadmin/config/features.json` and `openpanel/features/default.txt`. Then on the stefan server: put phpMyAdmin back on 8888 (an older attempt runs a `gavran` container on 8888 in its place, with `/etc/openpanel/mysql/gavran/gavran.env`), run the new gavran container from `localhost/gavran:openpanel` (built from /root/gavran-build), build and deploy the OpenPanel branch, add `gavran` to enabled_modules and the plan's features, and test user testinguser (MySQL and PostgreSQL).

**cPanel plugin (2026-12-07): done and pushed** (917d4b1, 29b8c0d, f2e6e00). `integrations/cpanel/` (install.sh, PHP proxy in 3rdparty, WHM page, gavran-update, chkservd), embedded mode in `internal/httpapi/embed.go` (`GAVRAN_EMBED_SECRET`, X-Gavran-Embed-* headers), `?source=` on servers for cPanel's PostgreSQL PAM login from 127.0.0.200, release job building `gavran-linux-{amd64,arm64}.tar.gz`. Installed on the cPanel test server teamrs.devnet.rs (account aleksandar); the user liked it. Still on that server and to restore when the user says so: Openpanel feature list (mysql, phpmyadmin turned on; original in /root/gavran-restore), test databases aleksandar_gavran and aleksandar_gavranpg, Gavran itself (`uninstall.sh --purge`). **Next:** the OpenPanel plugin.

**PostgreSQL (2026-12-04): all three steps done and pushed** (basics, changes, admin, SSO with temporary roles). Code: `internal/pg` (catalog reads, roles), `internal/ddl/postgres.go` and `pgroles.go`, `internal/dump/pgdump.go`, `internal/query/split_pg*.go`, `internal/auth/temprole_pg.go`; handlers branch on `c.srv.IsPostgres()`, tables carry their schema (`?schema=` in the UI, `/schemas/{s}/tables/` in the API). Test stack: PostgreSQL 16 and 17 on 13310/13311, `GAVRAN_IT_PG_SERVERS`; seed adds `panel_owner`, `panel_site` and PG `gavran_sso` for SSO. Last full Playwright run 80 passed before the SSO commit; the SSO commit was checked with check.sh and all Go integration tests. Not done on PG: designer, query builder, routines/triggers pages, server transfer, a Playwright test for PG SSO, demo stand-ins (the demo is SQLite as MySQL).

**PostgreSQL benchmarks (2026-12-07): done**, in the README next to the MySQL ones. Scripts: `e2e/bench/compose-pg.yml`, `pg-big.sql` (alice_perf.public.big, 10M rows on postgres17), `pg-bench.py load|export` (Python driver, because pgAdmin needs several requests per page), `pg-pages.mjs`. Containers on the test server: bench-gavran-pg (image localhost/gavran-bench:fa73d29), bench-pgadmin (account bench@example.com, password bench-only-pgadmin), bench-pgweb, on 127.0.0.1:18113-18115; Adminer is the MySQL bench's bench-adminer on 18112. pgweb pages are 3.4 times as fast as Gavran's (one query a page); measuring found that every row page read foreign keys and triggers, fixed in fa73d29 (196 to 418 pages/s). Commits fa73d29, b85a6e4, bd2d39a were not pushed when this was written. **Next:** the cPanel plugin (waiting on WHM access), then the OpenPanel plugin.

Last updated 2026-12-03 (afternoon). CI was green up to the demo test fix (7079276); the commits after it may still be local, check `git log origin/main..`.

**Done:** all of v0 (0.1) and, beyond it:
- 0.2: views, procedures and functions, triggers and events, table maintenance, copy and rename databases, search in all tables and in all columns of a table, find and replace in a column, foreign key value picker with a display column, query history and saved queries, export as JSON, Markdown and XLSX.
- 0.3: server pages at `/server/<tab>` (overview, processes with kill, variables, status, charsets, collations, engines, plugins, replication with binlog viewer).
- 0.4: user accounts, privileges per server, database, table or column, roles, own password.
- Later list: designer (`/db/<name>/designer`, SVG export, positions in localStorage) and charts from SQL results (bar and line, series colors are `--color-series-1..8` tokens, checked for color vision deficiency).
- Layout follows phpMyAdmin by function (the user asked for this; look stays Gavran's own): home page with general and appearance settings plus server and Gavran panels, breadcrumb, and one tab bar in `TopTabs.svelte` driven by `lib/tabs.ts` for server, database (`/db/<name>/<tab>`) and table (`/db/<name>/table/<name>/<tab>`) levels. The users list has phpMyAdmin's columns, an "Edit privileges" link and removal of selected accounts. New features go under the tab phpMyAdmin uses for them.
- Database structure rows carry Browse, Structure, Search, Insert, Empty and Drop links; database and table Privileges tabs list who has access (`/api/databases/{db}[/tables/{t}]/privileges`); Query tab builds a SELECT in the browser (`lib/qbe.ts`) and hands it to the SQL editor; partitions sit at the end of the table Structure page.
- The breadcrumb sits in the header; "All databases" is pinned at the bottom of the sidebar.
- Benchmarks (3 December 2026) are in the README and on the site's home page; scripts in `e2e/bench` (compose.yml, load.sh, export.sh, pages.mjs). The bench containers bench-gavran, bench-phpmyadmin and bench-adminer still run on the test server on 127.0.0.1:18110-18112, on the e2e network, next to Golub's bench containers. The 10M-row table is alice_perf.big on MySQL 8.4, built by internal/httpapi/perf_test.go.
- Site: published on GitHub Pages at https://stefanpejcic.github.io/Gavran/ (Pages from GitHub Actions) and the demo at https://stefanpejcic.github.io/gavran-demo/ (the gavran-demo repo, DEMO_REPO and DEMO_DEPLOY_KEY set, Pages from its main branch). gavrandb.com is not registered yet; `SITE_BASE`, `SITE_ORIGIN` and `DEMO_URL` in site/build.mjs switch the addresses. `node site/serve.mjs` previews it on 4793.
- The site's mascot is a raven (site/raven.html, used on the home page and the 404): it peeks from behind the screenshot and attacks the pointer when it comes near, lingers on the screenshot or clicks it. The user shaped it step by step; keep it slim, dark-headed, wedge-tailed and attacking, not hiding.
- The footer has an "Ask AI about Gavran" row (site/ask-ai.html), the same as uptime.rs and Golub.
- Also: resizable sidebar, demo with a WordPress database, gavrandb.com site in `site/`.

**Next on the roadmap:** PostgreSQL (planned below, postponed by the user on 2026-12-03). Everything else in the README roadmap is ticked, the benchmarks included. `v0.1.0` and `v0.1.1` (the table-list loop fix, the benchmarks) are tagged and published on GHCR.

**Panel integrations (decided 2026-12-04):** a cPanel plugin first, built like Golub's `integrations/cpanel` (the user gives access to a cPanel/WHM server for testing). The OpenPanel integration comes only after PostgreSQL support, and as a plugin, not built into the panel like Golub's webmail. Findings for it: OpenPanel has no plugin mechanism today; every module is compiled-in Go, resolved from `enabled_modules` by the static map in `openpanel/internal/modules/registry.go`. The only trace of plugins is a `/etc/openpanel/modules/:/modules/plugins/` mount added in 1.5.0 and unused. phpMyAdmin runs as one shared container (`phpmyadmin`, port 8888, or 2053 with HTTPS) that mounts `/home` read-only and reaches each user's own MySQL through `/home/<user>/sockets/mysqld/mysqld.sock`; the panel writes a token to `/home/<user>/pma.token` and opens `pma.php`, which reads `MYSQL_ROOT_PASSWORD` from the user's `.env`. Gavran's `socket` mode and the credentials SSO (`v2` tokens) already fit that shape. The earlier built-in Gavran changes in `~/OpenPanel` are no longer in its working tree.

**PostgreSQL plan (agreed, not started):** about 30 Go files are MySQL-specific (information_schema, SHOW, mysql.* tables, backtick quoting), and the browser side assumes MySQL in the DDL forms, types and generated SQL (`lib/sql.ts`, `lib/qbe.ts`). It needs a driver (pgx through database/sql) and PostgreSQL 16 and 17 in `e2e/docker-compose.yml`, the test server and CI. Three steps, each released on its own:
1. Basics: login in all three connection modes, databases then schemas then tables with counts and sizes, browse with paging, sort and filters, row edits by primary key, SQL editor with cancel, read-only structure, export to CSV, JSON and XLSX. Pages that only exist for MySQL are hidden for PostgreSQL, not broken.
2. Changes: structure editing (columns, indexes, keys), import of CSV, JSON and XLSX, SQL export.
3. Admin: roles and privileges, server pages (pg_stat_activity, settings), SSO with temporary roles.
Start by widening `internal/dialect` (Flavor PostgreSQL, quoting with double quotes, a placeholder style) and the `quoteIdent` helper in the browser to follow the server's flavor.

**Waiting on the user, do not do on your own:** the `v0.1.0` tag (publishes the GHCR image), registering gavrandb.com, the demo repository with `DEMO_REPO` and `DEMO_DEPLOY_KEY`, enabling Pages. Gavran is not close to launch.

### Test server

- `bash ~/na stefan` opens a root shell on the test server (185.7.32.112), reading commands from stdin. It needs `~/na` on this machine. Podman only, no docker.
- The e2e stack runs from `/root/gavran-build/e2e`: MySQL 8.0, 8.4, MariaDB 10.11, 11.4 on 13306-13309, the app on 18080 (list mode), SSO on 18181, HTTPS on 18443.
- Test accounts (password `user-e2e-only`): alice (own databases), bob (read shop), carol (server admin, for users and privileges), gavran_sso.
- Persistent systemd units on the server: `gavran-fwd-18090` and `gavran-fwd-18091` (the app and SSO opened to the user's IP), `gavran-site` (18092), `gavran-demo` (18094, HTTPS with the server's certificate). Ports are closed by csf except for the user's IP; never open them to everyone.
- Links the user tests with: app http://185.7.32.112:18090, site http://185.7.32.112:18092, demo https://server.tests.openpanel.org:18094.

### Loop

1. `scripts/tunnels.sh` (in this skill's folder) in the background: local 18080, 18181, 28443 and 13306-13309 reach the server. Reopen it if the server restarts.
2. Write the failing test first: Go unit tests, integration tests with
   `GAVRAN_IT_SERVERS=127.0.0.1:13306,127.0.0.1:13307,127.0.0.1:13308,127.0.0.1:13309 go test ./internal/httpapi/ -run TestIntegrationX -count=1`,
   Playwright with `GAVRAN_URL=http://localhost:18080 npx playwright test <file> --project=chromium` (add `GAVRAN_SSO_URL=http://localhost:18181 GAVRAN_TLS_URL=https://localhost:28443` for the sso and https projects).
3. `scripts/redeploy.sh` rebuilds the app containers from the working tree before Playwright runs; `scripts/redeploy.sh seed` reloads test data and accounts.
4. `scripts/check.sh` before every commit: gofmt, vet, SPDX, golangci-lint, Go tests, eslint, svelte-check, locales, vitest. It must print ALL-OK.
5. Every UI feature also gets a stand-in in the demo (`web/src/demo/server.ts`), or a clear "needs the real server" error; `npm run build:demo` then `npx playwright test --project demo` against a static server on 4794.
6. Deploy the demo to the server by untarring `web/dist-demo` into `/root/gavran-demo`.

### Lessons

- MariaDB keeps routine, trigger and event statements as typed, so `db`.`name` in their head must be stripped in dumps; MySQL normalizes them.
- MariaDB roles have no host (`DROP ROLE`, `GRANT ... TO 'role'`); account flags live in JSON in `mysql.global_priv`, where JSON_VALUE reads true as 1. MariaDB wants `SET PASSWORD = PASSWORD(...)` for one's own password.
- SQLite index names are per database, so the demo prefixes them with the table name.
- The locale check refuses words in markup, eslint refuses `{'literal'}`: put SQL keywords in an `{#each [...]}` or a script constant.
- Statements with string literals from the user (passwords, names) run with NO_BACKSLASH_ESCAPES off.
- CI serves the demo with `python3 -m http.server`, which has no SPA fallback: a demo test opens `/` first so the service worker answers deep links.
- The SSH key in `~/.ssh/config` for github.com was refused on 2026-12-03; pushing worked over HTTPS with `git -c credential.helper= -c credential.helper='!gh auth git-credential' push https://github.com/stefanpejcic/Gavran.git main`, then `git update-ref refs/remotes/origin/main HEAD`.
- The user wants commits without the Co-Authored-By line.

### Host panel integration (outside this repository)

The panel side of single sign-on and the switch between phpMyAdmin and Gavran is deployed on the test server only. The admin part (the `~/openadmin` repo) is committed; the changes in `~/OpenPanel` (autologin, 2.0.33 UPDATE.sh and changelog), `~/openpanel-configuration` (compose service) and `~/opencli` (sentinel) are uncommitted working-tree edits on the user's first computer. Never commit or push there without asking. Other sessions work in `~/openadmin` at the same time: commit there by pathspec, never `git add -A`.
