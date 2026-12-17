# PostgreSQL

<!-- description: Gavran as a PostgreSQL web client: add a server, schemas, SQL editor, roles and privileges, sessions, import and export, and what is not there yet. -->

Gavran works with PostgreSQL the way it does with MySQL: the same pages, the same editor, the same exports. Where the two differ, it follows PostgreSQL, with schemas, roles and `SQLSTATE` errors.

Try it in the [live demo](https://demo.gavrandb.com/): pick **PostgreSQL** at sign-in. It runs a real PostgreSQL in your browser.

## Add a server

PostgreSQL 16 and 17 are tested. Add a server with a scheme in the list, `PostgreSQL=postgres://db.example.internal:5432`, or set `GAVRAN_DB_ENGINE=postgres` in the other modes. In `socket` mode the pattern names PostgreSQL's socket file, such as `/home/*/run/.s.PGSQL.5432`.

## What works

- Signing in with a PostgreSQL role in every connection mode, and both kinds of single sign-on
- The databases the role may connect to, and in each the tables, views and materialized views of every schema it may use
- Browsing, sorting, filtering and searching rows, one table or the whole database; editing rows by their key; find and replace; foreign key values as links
- The SQL editor: several statements at once, `$$` function bodies, `RETURNING`, errors with their SQLSTATE, cancel and the time limit
- Creating and dropping databases; creating, changing, copying, moving between schemas, emptying and dropping tables, each change in one transaction; creating and changing views
- Import of SQL, CSV, JSON and XLSX; export as SQL (restorable with `psql` or Gavran), CSV, JSON, Markdown and XLSX. SQL files from `pg_dump` need `--inserts`
- Roles: create, rename, lock and drop them; attributes, memberships, and grants on databases, schemas, tables and columns
- Server pages: sessions with cancel and terminate, settings, statistics, collations, extensions and replication

## Single sign-on

With temporary roles, the temporary role becomes a member of the role that owns the token's databases and acts as it, so what it creates belongs to the owner. The token must list every database of that owner, and only one owner; otherwise sign-on is refused. The admin role needs `CREATEROLE` and, on PostgreSQL 16 and later, `ADMIN OPTION` on the owner roles (`GRANT owner TO gavran_sso WITH ADMIN OPTION`). `GAVRAN_SSO_GRANTS` does not apply.

## Not on PostgreSQL yet

Missing so far: the designer, the query builder, routines and triggers pages, and server-to-server transfer. A connection to PostgreSQL belongs to one database, so Gavran keeps a small pool per database a user opens.
