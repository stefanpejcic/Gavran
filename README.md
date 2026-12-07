<h1 align="center">Gavran: self-hosted MySQL and MariaDB web client in Go</h1>

<p align="center">
  A lightweight phpMyAdmin alternative in one small container: no PHP, no database of its own, no tracking.
</p>

---

> **Status: 0.1.0 is out**, as a signed image at `ghcr.io/stefanpejcic/gavran` for amd64 and arm64. It is young: expect changes before 1.0. The roadmap below shows what is done and what comes next.

**[Try the live demo](https://stefanpejcic.github.io/gavran-demo/)**: made-up data in your browser, nothing is sent anywhere. **[Website](https://stefanpejcic.github.io/Gavran/)**

**Gavran is a free, open-source web client for MySQL and MariaDB, written in Go.** It lets people browse and edit data, run SQL, change table structure, and export or import databases from the browser. It ships as one small container, with nothing to install next to it and nothing written to disk.

The name is Serbian for *raven*. Gavran is a sister project of [Golub](https://github.com/stefanpejcic/Golub), the Go webmail client.

## Goals

- **One small container.** A single Go binary with the interface built in. No PHP, no web server, no extensions.
- **Stateless.** No configuration storage database and no files written at runtime. Sessions live in an encrypted cookie; preferences, query history and saved queries stay in the browser. Restart it whenever you like.
- **MySQL decides who sees what.** Every query runs as a real MySQL account, so access is limited by MySQL's own privileges, not by the web interface.
- **Single sign-on for hosting panels.** A host app signs a short-lived token with the list of databases a user may open; Gavran creates a temporary MySQL user limited to exactly those databases and drops it on logout or expiry.
- **Fast on big tables.** Paging, sorting and filtering happen on the server, results stream to the browser, and long queries can be cancelled.
- **Safe by default.** Strict Content Security Policy, CSRF protection, login rate limiting, and every value escaped on screen.
- **Shows its SQL.** Every action in the interface shows the statement it ran, so you can learn from it and copy it.
- Dark mode, a mobile layout, keyboard shortcuts, English and Serbian.

## Roadmap

### 0.1: first usable release

**Login and connections**
- [x] Log in with a MySQL username and password
- [x] One fixed server (default), a list of named servers, or any server the user types (private addresses blocked unless allowed)
- [x] Single sign-on with temporary MySQL users scoped to the databases in the token
- [x] TLS to the database server, with a custom CA
- [x] Optional HTTPS with certificate reload, `/healthz`

**Navigation**
- [x] Database list with sizes; create and drop databases
- [x] Table and view list with row counts, sizes, engine and collation
- [x] Quick filter for databases and tables

**Browse and edit data**
- [x] Server-side paging, sorting and per-column filters
- [x] Insert, edit inline, duplicate and delete rows
- [x] Select many rows to delete or export
- [x] Foreign key values link to the referenced row
- [x] Correct handling of NULL, BLOB, BIT, JSON, ENUM/SET and large numbers
- [x] Download BLOB values

**SQL editor**
- [x] Syntax highlighting and autocomplete for databases, tables and columns
- [x] Run several statements at once, with one result per statement
- [x] Affected rows, warnings and timing
- [x] EXPLAIN
- [x] Cancel a running query; query time limit

**Structure**
- [x] Columns, indexes, foreign keys and triggers at a glance
- [x] Create, rename, copy, truncate and drop tables
- [x] Add, change, drop and reorder columns
- [x] Add and drop indexes and foreign keys
- [x] Change engine, charset and collation

**Export and import**
- [x] Export a database, several tables or one table as SQL or CSV
- [x] Structure only, data only, or both
- [x] Import SQL and CSV files, gzip compressed or not
- [x] Streaming in both directions, so large databases work at constant memory
- [x] Import progress, and the exact statement where an import failed

**Interface**
- [x] Light and dark themes
- [x] English and Serbian
- [x] Keyboard shortcuts
- [x] Mobile layout

### 0.2: database objects and operations

- [x] Views: create, edit and drop
- [x] Stored procedures and functions: create, edit, drop and execute
- [x] Triggers and events: create, edit and drop
- [x] Table maintenance: check, analyze, optimize and repair
- [x] Rename and copy databases
- [x] Search for a value in all tables of a database
- [x] Find and replace in a column
- [x] Choose a display column for foreign keys and pick values from a dropdown
- [x] Query history and saved queries, kept in the browser
- [x] Export as JSON, Markdown and XLSX
- [x] Published benchmarks against phpMyAdmin and Adminer: memory, image size, page and export times, with the method ([Benchmarks](#benchmarks))

### 0.3: server

- [x] Server overview: version, uptime, connections and traffic
- [x] Running processes, with kill
- [x] Server variables and status variables, with search
- [x] Character sets, collations, storage engines and plugins
- [x] Binary log viewer
- [x] Replication status (read only)

### 0.4: users and privileges

- [x] User accounts: create, edit, lock and drop
- [x] Global, database, table and column privileges
- [x] Roles (MySQL 8 and MariaDB)
- [x] Change your own password

### Later

- [x] Designer: diagram of tables and relations, export as SVG
- [x] Charts from query results
- [x] Partitions: view, maintain, partition by HASH or KEY, remove partitioning (RANGE and LIST start as an example in the SQL editor)
- [x] Spatial data preview: geometry from browse and SQL results drawn as SVG, without a background map
- [x] Query by example: columns, criteria and sorting, joined along foreign keys
- [x] Visual query builder: tables dragged onto a canvas, columns picked by clicking, joins drawn between columns
- [x] Import from XLSX and JSON into a table
- [x] PostgreSQL support, in three steps:
  - [x] Basics: login in every connection mode, databases, schemas and tables, browse and edit rows by primary key, SQL editor with cancel, read-only structure, export to CSV, JSON and XLSX; MySQL-only pages hidden
  - [x] Changes: structure editing (columns, indexes, keys), import of CSV, JSON and XLSX, SQL export
  - [x] Admin: roles and privileges, server pages (activity, settings), SSO with temporary roles
  - [x] Published benchmarks against pgAdmin, Adminer and pgweb ([Benchmarks](#gavran-pgadmin-adminer-and-pgweb-on-postgresql))
- [x] cPanel plugin: next to phpMyAdmin and phpPgAdmin, signed in with the cPanel session, settings and updates in WHM ([Control panels](#control-panels))

### Not planned

Some phpMyAdmin features do not fit a stateless tool or are better done elsewhere:

- **Configuration storage database** (bookmarks, tracking, central columns, favorites on the server). Gavran keeps nothing on the server; history and saved queries live in the browser.
- **Change tracking of tables.** Use the binary log or audit plugins.
- **Normalization wizard.**
- **Setup script.** Configuration is environment variables only.
- **Browser transformations plugins.** Common cases (images, hex, JSON) are shown built in.

## Benchmarks

### Gavran, phpMyAdmin and Adminer

**Smallest image, least memory, six times the requests per second, and the only one that exports a 10-million-row table in seconds.** Adminer, a single PHP page, sends the least to the browser.

All three clients read the same MySQL 8.4 on the same server: a table of 10,000,000 rows (about 1 GB) and a small table of 5 rows. The best value in each row is in bold.

| | Gavran 0.1.0 | phpMyAdmin 5.2.3 | Adminer 6.3.1 |
|---|---|---|---|
| Image download (amd64) | **5.8 MB** | 197 MB | 54.3 MB |
| Image unpacked | **14.3 MB** | 589 MB | 175 MB |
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

² 0.1.0 asks for the database's table list again and again while a table is open. That is fixed after the release: the same session is 244 KB in 25 requests.

Gavran **streams exports and page results** instead of building them in memory, so a dump of any size takes the same few megabytes, and it **keeps no PHP process per request**, so memory stays flat as users are added.

How it was measured, on 3 December 2026: a 4-core VPS with 9 GB of RAM that also runs other services, MySQL 8.4.13, and each client's official image with its defaults: phpMyAdmin on Apache with mod_php, Adminer on PHP's own web server. Gavran connects without TLS, as the other two do. The load rows come from ten sessions per client, each sending 200 requests one after another with ApacheBench; every client asks for the same page of 50 rows, and peak RAM is the cgroup peak of the client's container (MySQL is the same for all and not counted). The export row is one session using each client's own SQL export, structure and data. The page rows are medians of five runs in Chromium from a workstation to the server, so they include the network. The setup and scripts are in [`e2e/bench`](e2e/bench).

### Gavran, pgAdmin, Adminer and pgweb on PostgreSQL

**Smallest image, least memory, and an SQL export of 10 million rows in 18 MB of RAM. pgweb, which only browses and runs SQL, serves pages more than three times as fast as Gavran**; Gavran serves them 30 times as fast as pgAdmin and 20 times as fast as Adminer.

All four clients read the same PostgreSQL 17 on the same server: a table of 10,000,000 rows (1.4 GB on disk) and a small table of 5 rows. Gavran has no release with PostgreSQL yet; it is built from `main` at fa73d29. The best value in each row is in bold.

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

## Quick start

```sh
docker run -d --name gavran -p 8080:8080 \
  -e GAVRAN_SECRET_KEY="$(openssl rand -base64 32)" \
  -e GAVRAN_DB_HOST=db.example.internal \
  ghcr.io/stefanpejcic/gavran:stable
```

Open `http://localhost:8080` and sign in with a MySQL or MariaDB account. Keep the same `GAVRAN_SECRET_KEY` across restarts and replicas, or everyone is signed out. Put Gavran behind HTTPS, either its own (`GAVRAN_TLS_CERT` and `GAVRAN_TLS_KEY`) or a reverse proxy.

## Control panels

**cPanel & WHM.** A plugin puts Gavran in cPanel's Databases section, next to phpMyAdmin and phpPgAdmin. Users open it the same way, already signed in with their cPanel session, on the cPanel port and without a separate login. It uses the temporary database login cPanel creates for the session, so it reaches only the account's own MySQL and PostgreSQL databases. Administrators change its settings and update it in WHM under Plugins > Gavran, and WHM's Service Manager keeps it running. Install it as root from the release archive:

```sh
curl -fsSLO https://github.com/stefanpejcic/Gavran/releases/latest/download/gavran-linux-amd64.tar.gz
tar xzf gavran-linux-amd64.tar.gz && sh cpanel/install.sh
```

![Gavran next to phpMyAdmin and phpPgAdmin in cPanel's Databases section](site/screens/cpanel-databases.png)

See [cPanel](https://gavrandb.com/docs/#cpanel) in the documentation and [integrations/cpanel](integrations/cpanel) for how it works.

**Other panels** can sign their users in with [single sign-on](#single-sign-on), or embed Gavran under their own session with `GAVRAN_EMBED_SECRET`, as the cPanel plugin does.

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

## Keyboard shortcuts

| Keys | Where | Does |
| --- | --- | --- |
| `/` | anywhere | Focus the database or table filter in the sidebar |
| `Ctrl+Enter` | SQL editor | Run everything, or the selection |
| `Ctrl+Shift+Enter` | SQL editor | Run the statement under the cursor |
| `Ctrl+Space` | SQL editor | Suggest keywords, tables and columns |
| Double-click | table grid | Edit a cell; `Enter` saves, `Esc` cancels |
| `Enter` | column filter | Apply the filters |

## Single sign-on

A host app (a control panel, for example) can open Gavran for a user without asking for a MySQL password. There are two ways, chosen by whether an admin account is configured.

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

## License

Gavran is free software under the [GNU General Public License v3.0 or later](LICENSE).

Gavran is not affiliated with or endorsed by the phpMyAdmin project. phpMyAdmin is a trademark of Software Freedom Conservancy.
