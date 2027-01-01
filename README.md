<p align="center">
  <img src="web/public/favicon.svg" alt="Gavran logo, a raven" width="96">
</p>

<h1 align="center">Gavran: self-hosted MySQL, MariaDB and PostgreSQL web client in Go</h1>

<p align="center">
  Free, open-source database client for the browser.<br>
  A lightweight phpMyAdmin and pgAdmin alternative in one small container: no PHP, no database of its own, no tracking.
</p>

<p align="center">
  <a href="https://github.com/stefanpejcic/Gavran/releases"><img alt="Release" src="https://img.shields.io/github/v/release/stefanpejcic/Gavran"></a>
  <a href="https://github.com/stefanpejcic/Gavran/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/stefanpejcic/Gavran/actions/workflows/ci.yml/badge.svg"></a>
  <img alt="Go version" src="https://img.shields.io/github/go-mod/go-version/stefanpejcic/Gavran">
  <a href="LICENSE"><img alt="License" src="https://img.shields.io/github/license/stefanpejcic/Gavran"></a>
</p>

---

**Gavran is a free, open-source web client for MySQL, MariaDB and PostgreSQL, written in Go.** It lets people browse and edit data, run SQL, change table structure, manage users and privileges, and export or import databases from the browser. It is a lightweight alternative to phpMyAdmin and Adminer, and to the everyday part of pgAdmin.

It runs as one small container: no PHP, no web server, nothing written to disk. Restart it whenever you like; there is nothing to migrate. On [cPanel](#control-panels) it installs as a plugin, and [OpenPanel](#control-panels) has it built in.

The name is Serbian for *raven*. Gavran is a sister project of [Golub](https://github.com/stefanpejcic/Golub), the Go webmail client.

**[Try the live demo](https://stefanpejcic.github.io/gavran-demo/)**: the real interface with made-up data, running entirely in your browser. Pick MySQL or PostgreSQL at sign-in. More on the [website](https://stefanpejcic.github.io/Gavran/).

![The rows of a table in Gavran, with sorting and filters](site/screens/table-light.jpg)

<table>
  <tr>
    <td><img src="site/screens/pg-sql.jpg" alt="A query on jsonb and arrays in Gavran's SQL editor, on PostgreSQL"></td>
    <td><img src="site/screens/pg-table.jpg" alt="The rows of a PostgreSQL table with arrays and jsonb"></td>
  </tr>
  <tr>
    <td align="center">SQL editor, on PostgreSQL</td>
    <td align="center">A PostgreSQL table with arrays and jsonb</td>
  </tr>
  <tr>
    <td><img src="site/screens/table-dark.jpg" alt="The rows of a MySQL table in the dark theme"></td>
    <td><img src="site/screens/designer.jpg" alt="A diagram of a database's tables and the foreign keys between them"></td>
  </tr>
  <tr>
    <td align="center">Dark theme</td>
    <td align="center">Designer</td>
  </tr>
</table>

## Safe by design

A database client can read and change everything, so Gavran is built to add no access of its own and to keep nothing.

- **The database server decides who sees what.** Every query runs as the user's own MySQL account or PostgreSQL role. Gavran never parses SQL to hide things; the server's grants are the only limit.
- **Nothing stored on the server.** No configuration database and no files written at runtime. The session lives in an encrypted cookie; settings, query history and saved queries stay in the browser.
- **No tracking, no analytics, no third-party requests.** Everything the page loads comes from Gavran itself.
- **Asks before it hurts.** DROP, TRUNCATE, and DELETE or UPDATE without WHERE need a confirmation that shows the exact statement.
- **Shows its SQL.** Every action in the interface shows the statement it ran, so you can learn from it and copy it.
- **Careful with addresses.** When users may type any server, private and cloud metadata addresses are refused, checked on every connection.
- **Strict defaults.** A strict Content Security Policy, CSRF protection, login rate limiting, and every value escaped on screen.

## Features

**Browse and edit**
- Server-side paging, sorting and filters on every column, fast on tables with millions of rows
- Insert, edit inline, duplicate and delete rows; select many to delete or export
- Foreign key values link to the row they point at, and are picked from a list in the form
- Correct handling of NULL, BLOB, BIT, JSON, ENUM, arrays, `jsonb` and large numbers
- Search for a value in every table of a database; find and replace in a column

**SQL editor**
- Syntax highlighting and autocomplete for databases, tables and columns
- Several statements at once, with one result per statement, affected rows, warnings and timing
- EXPLAIN, cancel of a running query, and a time limit
- Query history and saved queries, kept in the browser
- Charts and map previews from results

**Structure**
- Create, rename, copy, move, empty and drop tables; columns, indexes and foreign keys
- Views; on MySQL and MariaDB also procedures, functions, triggers, events, partitions and table maintenance
- Designer: a diagram of tables and relations, saved as SVG
- Query builder: by example, or tables dragged onto a canvas

**Export and import**
- Export as SQL, CSV, JSON, Markdown and Excel; import SQL, CSV, JSON and Excel, gzip compressed or not
- Streamed in both directions, so large databases work at constant memory
- Import progress, and the exact statement or row where an import failed

**Users and server**
- MySQL and MariaDB accounts and PostgreSQL roles: create, edit, lock and drop, with privileges down to columns
- Server overview, running sessions with stop and kill, settings, statistics and replication

**For hosting**
- One server, a list to pick from, any server, or a unix socket per account
- Single sign-on from a control panel, with temporary database users limited to the databases in a signed token
- Plugin for cPanel & WHM, built into OpenPanel
- Branding with your own name, logo and accent colour
- Light and dark themes, a mobile layout, English and Serbian

## Benchmarks

### Gavran, phpMyAdmin and Adminer

**Smallest image, least memory, six times the requests per second, and the only one that exports a 10-million-row table in seconds.** Adminer, a single PHP page, sends the least to the browser.

All three clients read the same MySQL 8.4 on the same server: a table of 10,000,000 rows (about 1 GB) and a small table of 5 rows. The best value in each row is in bold.

| | Gavran 0.1.0 | phpMyAdmin 5.2.3 | Adminer 6.3.1 |
|---|---|---|---|
| Image download (amd64) | **6.9 MB**³ | 197 MB | 54.3 MB |
| Image unpacked | **18.5 MB**³ | 589 MB | 175 MB |
| RAM at idle | **3.6 MB** | 26 MB | 22 MB |
| Peak RAM, 10 users | **10 MB** | 104 MB | 26 MB |
| First 50 rows of the 10M-row table, 10 users | **313 req/s**, 31 ms | 45 req/s, 218 ms | 50 req/s, 197 ms |
| Small table, 10 users | **266 req/s**, 37 ms | 53 req/s, 186 ms | 78 req/s, 128 ms |
| SQL export of the 10M-row table | **27 s**, 16 MB RAM | stopped after 600 s at row 6,998,443¹ | 106 s, 33 MB RAM |
| Login page download | 227 KB, 8 requests | 505 KB, 43 requests | **23 KB, 6 requests** |
| Sign in to the start page | 143 ms | 243 ms | **130 ms** |
| Open the 10M-row table | 105 ms | 394 ms | **71 ms** |
| Whole session download | 301 KB, 120 requests² | 669 KB, 215 requests | **79 KB, 19 requests** |

¹ phpMyAdmin's default time limit ends the export with "Maximum execution time of 600 seconds exceeded", written into the file. Its peak RAM was 55 MB.

² 0.1.0 asks for the database's table list again and again while a table is open. That is fixed since 0.1.1: the same session is 244 KB in 25 requests.

³ Image sizes are of Gavran 0.2.0, the first release with PostgreSQL; the other rows were measured on 0.1.0.

Gavran **streams exports and page results** instead of building them in memory, so a dump of any size takes the same few megabytes, and it **keeps no PHP process per request**, so memory stays flat as users are added.

How it was measured, on 3 December 2026: a 4-core VPS with 9 GB of RAM that also runs other services, MySQL 8.4.13, and each client's official image with its defaults: phpMyAdmin on Apache with mod_php, Adminer on PHP's own web server. Gavran connects without TLS, as the other two do. The load rows come from ten sessions per client, each sending 200 requests one after another with ApacheBench; every client asks for the same page of 50 rows, and peak RAM is the cgroup peak of the client's container (MySQL is the same for all and not counted). The export row is one session using each client's own SQL export, structure and data. The page rows are medians of five runs in Chromium from a workstation to the server, so they include the network. The setup and scripts are in [`e2e/bench`](e2e/bench).

### Gavran, pgAdmin, Adminer and pgweb on PostgreSQL

**Smallest image, least memory, and an SQL export of 10 million rows in 18 MB of RAM. pgweb, which only browses and runs SQL, serves pages more than three times as fast as Gavran**; Gavran serves them 30 times as fast as pgAdmin and 20 times as fast as Adminer.

All four clients read the same PostgreSQL 17 on the same server: a table of 10,000,000 rows (1.4 GB on disk) and a small table of 5 rows. Gavran was built from `main` at fa73d29, before 0.2.0, the first release with PostgreSQL. The best value in each row is in bold.

| | Gavran (main) | pgAdmin 9.19 | Adminer 6.3.1 | pgweb 0.17.0 |
|---|---|---|---|---|
| Image download (amd64) | **6.8 MB** | 160 MB | 54.3 MB | 68.7 MB |
| Image unpacked | **18.4 MB** | 423 MB | 175 MB | 182 MB |
| RAM at idle | **3.3 MB** | 266 MB | 22 MB | 7.8 MB |
| Peak RAM, 10 users | **10 MB** | 316 MB | 39 MB | 15 MB |
| First 50 rows of the 10M-row table, 10 users | 418 pages/s, 24 ms | 14 pages/s, 716 ms¹ | 20 pages/s, 510 ms | **1,425 pages/s, 7 ms** |
| Small table, 10 users | 441 pages/s, 22 ms | 15 pages/s, 689 ms¹ | 23 pages/s, 431 ms | **1,480 pages/s, 7 ms** |
| SQL export of the 10M-row table | 31 s, **18 MB RAM** | **12 s**, 808 MB RAM² | 102 s, 2.2 GB RAM³ | 20 s, 44 MB RAM² |
| Login page download | 229 KB, 8 requests | 2.7 MB, 13 requests | **23 KB, 6 requests** | 784 KB, 19 requests |
| Sign in to the start page | 152 ms | 1,850 ms | 154 ms | **150 ms** |
| Open the 10M-row table | 130 ms | 1,474 ms⁴ | 104 ms | **72 ms**⁴ |
| Whole session download | 246 KB, 25 requests | 4.4 MB, 170 requests | **79 KB, 19 requests** | 861 KB, 26 requests |

¹ pgAdmin has no 50-row view; its "View/Edit Data, First 100 Rows" opens a query tool session, runs the query, polls for the result and closes it, four requests per page.

² pgAdmin and pgweb run `pg_dump`, which writes `COPY` blocks; Gavran and Adminer write `INSERT` statements. pgAdmin's backup runs as a background job into its own storage: the time is until the job ends, and the file is still to be downloaded; its peak includes the page cache of the 1 GB file it writes. pgweb compresses the dump as it sends it: 103 MB on the wire, 1,036 MB unpacked.

³ Adminer reads the whole result into memory before writing it.

⁴ pgweb and pgAdmin have no address for a table, so the time starts at the click: in pgweb's table list, and in pgAdmin's object tree, which is opened beforehand (pgAdmin's sign-in does not reach the database; the role's password is asked in the tree). pgweb shows 100 rows, pgAdmin 100.

pgweb is the fastest because a page is one query. Gavran also reads the table's columns and keys, so every page can be edited in place, and the row count; Adminer and pgAdmin pay for a PHP or Python request on top. Measuring this found that Gavran read the foreign keys and triggers of a table for every page as well; reading only what a page needs doubled its rate (fa73d29).

How it was measured, on 7 December 2026: the same server as above, PostgreSQL 17.12, and each client's official image with its defaults: pgAdmin in server mode with its own sign-in, Adminer on PHP's own web server, pgweb with `--sessions` so that each user signs in with their own role. The load rows come from ten sessions per client, each opening the page 200 times one after another, where a page is every request the client's own table view makes, from a small Python driver (pgAdmin needs several requests per page, which ApacheBench cannot do). The other rows were measured as for MySQL. The setup and scripts are in [`e2e/bench`](e2e/bench): `compose-pg.yml`, `pg-big.sql`, `pg-bench.py` and `pg-pages.mjs`.

Side-by-side comparisons are on the website: [Gavran vs phpMyAdmin](https://stefanpejcic.github.io/Gavran/alternatives/phpmyadmin/), [Gavran vs pgAdmin](https://stefanpejcic.github.io/Gavran/alternatives/pgadmin/), [Gavran vs Adminer](https://stefanpejcic.github.io/Gavran/alternatives/adminer/) and [Gavran vs pgweb](https://stefanpejcic.github.io/Gavran/alternatives/pgweb/).

## Documentation

The [documentation](https://stefanpejcic.github.io/Gavran/docs/) covers installation, every configuration option, single sign-on, control panels, and every part of the interface.

## Quick start

Point Gavran at your database server:

```yaml
services:
  gavran:
    image: ghcr.io/stefanpejcic/gavran:stable
    restart: unless-stopped
    ports:
      - "8080:8080"
    environment:
      GAVRAN_DB_HOST: db.example.internal
      # GAVRAN_DB_ENGINE: postgres      # for a PostgreSQL server
      GAVRAN_SECRET_KEY: "..."          # required, create with: openssl rand -base64 32
```

Or offer several servers at sign-in, MySQL and PostgreSQL side by side:

```yaml
      GAVRAN_DB_MODE: list
      GAVRAN_DB_HOSTS: "MySQL=mysql.example.internal:3306,PostgreSQL=postgres://pg.example.internal:5432"
```

Open `http://localhost:8080` and sign in with an account of the database server. Keep the same `GAVRAN_SECRET_KEY` across restarts and replicas, or everyone is signed out. Put Gavran behind HTTPS, either its own (`GAVRAN_TLS_CERT` and `GAVRAN_TLS_KEY`) or a reverse proxy.

Images are published for `linux/amd64` and `linux/arm64`, signed with cosign and carry an SBOM and build provenance. `GET /healthz` reports the running version. More ways to install, the image tags and how to check the signature are on the [download page](https://stefanpejcic.github.io/Gavran/download/).

## Control panels

**cPanel & WHM.** A plugin puts Gavran in cPanel's Databases section, next to phpMyAdmin and phpPgAdmin. Users open it the same way, already signed in with their cPanel session, on the cPanel port and without a separate login. It uses the temporary database login cPanel creates for the session, so it reaches only the account's own MySQL and PostgreSQL databases. Administrators change its settings and update it in WHM under Plugins > Gavran, and WHM's Service Manager keeps it running. Install it as root from the release archive:

```sh
curl -fsSLO https://github.com/stefanpejcic/Gavran/releases/latest/download/gavran-linux-amd64.tar.gz
tar xzf gavran-linux-amd64.tar.gz && sh cpanel/install.sh
```

![Gavran next to phpMyAdmin and phpPgAdmin in cPanel's Databases section](site/screens/cpanel-databases.png)

See [cPanel](https://stefanpejcic.github.io/Gavran/docs/cpanel/) in the documentation and [integrations/cpanel](integrations/cpanel) for how it works.

**OpenPanel.** [OpenPanel](https://openpanel.com) has Gavran built in as a module from version 2.0.37, for MySQL, MariaDB and PostgreSQL. Turn it on in OpenAdmin under Settings > Modules, and users open it from **MySQL > Gavran** and **PostgreSQL > Gavran**, inside their panel and already signed in. See [OpenPanel](https://stefanpejcic.github.io/Gavran/docs/openpanel/) in the documentation.

**Other panels** can sign their users in with [single sign-on](#single-sign-on), or embed Gavran under their own session with `GAVRAN_EMBED_SECRET`, as the two above do.

## Configuration

Everything is set with environment variables, checked at startup: a wrong or contradictory value stops Gavran with a message naming the variable.

| Variable | Default | Meaning |
| --- | --- | --- |
| `GAVRAN_SECRET_KEY` | required | 32 random bytes, base64; encrypts the session cookie |
| `GAVRAN_LISTEN` | `:8080` | Address to listen on |
| `GAVRAN_TLS_CERT`, `GAVRAN_TLS_KEY` | | Serve HTTPS with these PEM files; reloaded on change and on `SIGHUP` |
| `GAVRAN_TRUST_PROXY` | | Comma-separated CIDRs of proxies whose `X-Forwarded-For` is believed |
| `GAVRAN_DB_MODE` | `fixed` | `fixed`: one server; `list`: named servers to pick from; `any`: the user types host and port |
| `GAVRAN_DB_ENGINE` | `mysql` | `mysql` (MySQL and MariaDB) or `postgres`, in `fixed`, `any` and `socket` modes; see [PostgreSQL](#postgresql) |
| `GAVRAN_DB_HOST`, `GAVRAN_DB_PORT` | port `3306`, `5432` for PostgreSQL | The server, in `fixed` mode |
| `GAVRAN_DB_HOSTS` | | `name=host:port,...`, in `list` mode; `name=postgres://host:port` adds a PostgreSQL server; `?source=IP` after a server sets the local address its connections leave from |
| `GAVRAN_DB_ALLOW_PRIVATE` | `false` | In `any` mode, allow private and loopback addresses |
| `GAVRAN_DB_TLS` | `preferred` | `preferred`, `required` or `none` (`none` only for private hosts, never in `any` mode) |
| `GAVRAN_TLS_CA` | | PEM file with the CA that signed the database server's certificate |
| `GAVRAN_SSO_SECRET`, `GAVRAN_SSO_ADMIN_USER`, `GAVRAN_SSO_ADMIN_PASSWORD`, `GAVRAN_SSO_GRANTS` | | Single sign-on, see below |
| `GAVRAN_EMBED_SECRET` | | Lets a panel on this machine serve Gavran under its own session, as the [cPanel plugin](#control-panels) does; at least 32 characters, not in `any` mode |
| `GAVRAN_EMBED_FROM` | | Comma-separated CIDRs besides loopback that may send embedded requests, for a panel in another container |
| `GAVRAN_SESSION_TTL` | `12h` | How long a sign-in lasts |
| `GAVRAN_QUERY_TIMEOUT` | `5m` | Longest a statement may run |
| `GAVRAN_MAX_ROWS` | `1000` | Most rows one page or one result shows |
| `GAVRAN_IMPORT_MAX_SIZE` | `512M` | Largest file an import accepts |
| `GAVRAN_DEFAULT_LOCALE` | `en` | `en` or `sr-Latn`, until the browser or user picks |
| `GAVRAN_DEFAULT_THEME` | `system` | `system`, `light` or `dark` |
| `GAVRAN_BRAND_NAME` | `Gavran` | Name in the browser tab and on the login page |
| `GAVRAN_BRAND_LOGO`, `GAVRAN_BRAND_LOGO_DARK` | | Paths to `.png`, `.jpg`, `.svg` or `.webp` logos up to 512 KB, the second for dark surfaces |
| `GAVRAN_BRAND_ICON` | | Path to the icon for the browser tab, `.png`, `.jpg`, `.svg`, `.webp` or `.ico`, up to 512 KB |
| `GAVRAN_BRAND_ACCENT` | | Accent colour, like `#2563eb` |
| `GAVRAN_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error` |

## PostgreSQL

PostgreSQL 16 and 17 are tested. Add a server with a scheme in the list, `PostgreSQL=postgres://db.example.internal:5432`, or set `GAVRAN_DB_ENGINE=postgres` in the other modes. In `socket` mode the pattern names PostgreSQL's socket file, such as `/home/*/run/.s.PGSQL.5432`.

What works:

- Signing in with a PostgreSQL role in every connection mode, and both kinds of single sign-on
- The databases the role may connect to, and in each the tables, views and materialized views of every schema it may use
- Browsing, sorting, filtering and searching rows, one table or the whole database; editing rows by their key; find and replace; foreign key values as links
- The SQL editor: several statements at once, `$$` function bodies, `RETURNING`, errors with their SQLSTATE, cancel and the time limit
- Creating and dropping databases; creating, changing, copying, moving between schemas, emptying and dropping tables, each change in one transaction; creating and changing views
- Import of SQL, CSV, JSON and XLSX; export as SQL (restorable with `psql` or Gavran), CSV, JSON, Markdown and XLSX. SQL files from `pg_dump` need `--inserts`
- Roles: create, rename, lock and drop them; attributes, memberships, and grants on databases, schemas, tables and columns
- Server pages: sessions with cancel and terminate, settings, statistics, collations, extensions and replication

Single sign-on with temporary roles: the temporary role becomes a member of the role that owns the token's databases and acts as it, so what it creates belongs to the owner. The token must list every database of that owner, and only one owner; otherwise sign-on is refused. The admin role needs `CREATEROLE` and, on PostgreSQL 16 and later, `ADMIN OPTION` on the owner roles (`GRANT owner TO gavran_sso WITH ADMIN OPTION`). `GAVRAN_SSO_GRANTS` does not apply.

Not on PostgreSQL yet: the designer, the query builder, routines and triggers pages, and server-to-server transfer. A connection to PostgreSQL belongs to one database, so Gavran keeps a small pool per database a user opens.

## Single sign-on

A host app (a control panel, for example) can open Gavran for a user without asking for a database password. There are two ways, chosen by whether an admin account is configured.

### Temporary users

For one shared server. It needs `GAVRAN_DB_MODE=fixed`, `GAVRAN_SSO_SECRET` (at least 32 characters), and an admin account in `GAVRAN_SSO_ADMIN_USER` and `GAVRAN_SSO_ADMIN_PASSWORD`.

The host app builds the payload

```
user|db1,db2|expiry|nonce|lang|theme
```

- `user`: who this is in the host app, only logged
- `db1,db2`: the databases the user may open
- `expiry`: Unix time, at most 60 seconds ahead
- `nonce`: at least 16 random characters; each token works once
- `lang` and `theme`: optional, `en` or `sr-Latn`, and `system`, `light` or `dark`

and redirects to `/sso?token=<base64url(payload)>.<base64url(HMAC-SHA256(secret, payload))>`, without padding. [`e2e/sso-link.sh`](e2e/sso-link.sh) shows it in a few lines of shell.

Gavran then creates a temporary MySQL user named `gv_<expiry>_<random>` with a random password, grants it `GAVRAN_SSO_GRANTS` (default `ALL PRIVILEGES`, never `GRANT OPTION`) on exactly those databases, and runs all of the user's work as that account, so MySQL itself enforces the scope. The user is dropped on logout, and every Gavran instance drops expired `gv_` users on startup and every five minutes, so several replicas can share one server.

The admin account never runs user SQL. It needs:

```sql
CREATE USER 'gavran_sso'@'%' IDENTIFIED BY '...';
GRANT CREATE USER ON *.* TO 'gavran_sso'@'%';
GRANT SELECT ON mysql.user TO 'gavran_sso'@'%';
-- for every database (or name pattern) users may be given, the privileges Gavran hands out:
GRANT ALL PRIVILEGES ON `customer\_%`.* TO 'gavran_sso'@'%' WITH GRANT OPTION;
```

### Credentials from the host app

For hosts where each account has its own server, or that already hold the MySQL login. Set `GAVRAN_SSO_SECRET` and no admin account; it works in `fixed`, `list` and `socket` modes, never in `any`. The host app encrypts a JSON object

```json
{"server": "alice", "user": "root", "password": "…", "database": "shop", "exp": 1800000030, "nonce": "16+ random characters", "lang": "en", "theme": "dark"}
```

where `server` is a server name from the current mode (in `socket` mode, the name that fills the `*`), `database`, `lang` and `theme` are optional, and `exp` is at most 60 seconds ahead. It encrypts it with AES-256-GCM, key `SHA-256("gavran-sso-v2|" + secret)`, a random 12-byte nonce and additional data `gavran-sso-credentials-v2`, and redirects to `/sso?token=v2.<base64url(nonce + ciphertext)>`, without padding. Each token works once; the password never appears in the clear, not even in the browser's history.

### Socket mode

`GAVRAN_DB_MODE=socket` with `GAVRAN_DB_SOCKETS=/home/*/sockets/mysqld/mysqld.sock` reaches one server per account through unix sockets, for hosts that give every account its own MySQL or MariaDB. The name in place of `*` is the server name: letters, digits, `.`, `_` and `-`, never a path. Mount the socket directories into the container read-only. For accounts with both MySQL and PostgreSQL, name each socket: `GAVRAN_DB_SOCKETS=MySQL=/home/*/sockets/mysqld/mysqld.sock,PostgreSQL=/home/*/sockets/postgres/.s.PGSQL.5432`. The server is then `MySQL:alice` or `PostgreSQL:alice`, and a socket named `.s.PGSQL.<port>` is PostgreSQL's.

## Keyboard shortcuts

| Keys | Where | Does |
| --- | --- | --- |
| `/` | anywhere | Focus the database or table filter in the sidebar |
| `Ctrl+Enter` | SQL editor | Run everything, or the selection |
| `Ctrl+Shift+Enter` | SQL editor | Run the statement under the cursor |
| `Ctrl+Space` | SQL editor | Suggest keywords, tables and columns |
| Double-click | table grid | Edit a cell; `Enter` saves, `Esc` cancels |
| `Enter` | column filter | Apply the filters |

## Updating

Gavran keeps no state, so updating is pulling a newer image and recreating the container. Pin an exact version in production and check `/healthz` after the update. What changed in each version is in the [changelog](CHANGELOG.md).

## Development

```sh
cd web && npm ci && npm run build && cd ..
go test -race ./...
go run ./cmd/gavran
```

The frontend is Svelte and builds into `internal/ui/dist`, which the Go binary embeds. `npm run build:demo` builds the static demo into `web/dist-demo`: the same app, with the API answered by a service worker. On MySQL that is a stand-in over SQLite (`web/src/demo`); on PostgreSQL it is Gavran's own API and PostgreSQL itself ([PGlite](https://pglite.dev)), both as WebAssembly (`cmd/gavran-demo`). The website lives in [`site/`](site): plain HTML pages and Markdown docs in a shared layout, built with `node site/build.mjs`, checked with `node site/check.mjs` and previewed with `node site/serve.mjs`. End-to-end tests run Playwright against real servers in containers; see [`e2e/`](e2e). The screenshots are made by `e2e/screenshots/site.mjs` from the demo.

Gavran follows [semantic versioning](https://semver.org).

## Translations

Gavran ships in English and Serbian (Latin). Each language is one JSON file in [`web/src/locales`](web/src/locales), keyed by message id, with English (`en.json`) as the source. `npm run check:locales` in `web/` reports missing keys and plural forms. How to fix a translation or add a language is in the [documentation](https://stefanpejcic.github.io/Gavran/docs/languages/); send the change as a pull request.

## FAQ

**What is Gavran?**
A self-hosted web client for databases: a web app for browsing and editing data, running SQL, changing tables, and moving databases in and out. It connects to an existing MySQL, MariaDB or PostgreSQL server; it is not a database itself.

**Is Gavran a phpMyAdmin alternative?**
Yes. It covers the everyday work and the administration pages in a single Go binary instead of a PHP application, and uses far less memory (see [Benchmarks](#benchmarks)). A few features that would need storage on the server, such as change tracking, are left out on purpose.

**Is Gavran a pgAdmin alternative?**
For looking at data, running SQL, changing tables, managing roles, and import and export, yes. For debugging functions, graphical query plans and full backups, pgAdmin does more.

**Which servers does it work with?**
MySQL 8.0 and 8.4, MariaDB 10.11 and 11.4, and PostgreSQL 16 and 17 are tested on every change.

**Does Gavran need a database of its own?**
No. The session lives in an encrypted cookie, and settings and history stay in the browser.

**Can a control panel or app log users in automatically?**
Yes, with [single sign-on](#single-sign-on). On cPanel and OpenPanel it already works that way.

**Is Gavran free?**
Yes. It is open source under GPL-3.0-or-later, with no paid edition and no telemetry.

## Roadmap

Gavran is young: expect changes before 1.0. Next:

- PostgreSQL: the designer, the query builder, and pages for functions and triggers
- More languages

Not planned, because they do not fit a stateless tool or are better done elsewhere: a configuration database on the server (bookmarks, tracking, central columns), change tracking of tables, a normalization wizard, and a setup script.

## License

Gavran is free software under the [GNU General Public License v3.0 or later](LICENSE).

Gavran is not affiliated with or endorsed by the phpMyAdmin, pgAdmin or Adminer projects. phpMyAdmin is a trademark of Software Freedom Conservancy.
