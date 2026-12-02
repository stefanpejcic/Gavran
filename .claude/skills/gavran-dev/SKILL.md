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
