# Changelog

What changed in each Gavran release, for the people who use and run it. The website's changelog and the release notes on GitHub are made from this file.

## 0.3.1 (2027-01-01)

### New
- `GAVRAN_BRAND_ICON` sets your own icon for the browser tab.

## 0.3.0 (2027-01-01)

### New
- A new look: a dark frame around the page, an overview of the server on the first page and a new login page.
- Your own name, logo and accent colour, set with `GAVRAN_BRAND_NAME`, `GAVRAN_BRAND_LOGO`, `GAVRAN_BRAND_LOGO_DARK` and `GAVRAN_BRAND_ACCENT`, or in WHM on cPanel.

## 0.2.1 (2026-12-17)

### Security
- Built with Go 1.27.5, which fixes two flaws in Go's standard library that let crafted input waste memory and processor time (GO-2026-7038 and GO-2026-7052). The 0.2.0 container image already had the fix; the archives used by the cPanel plugin did not, so update those.

## 0.2.0 (2026-12-17)

### New
- PostgreSQL next to MySQL and MariaDB: browse and edit rows, run SQL, change tables, search, and import and export databases. Mix both kinds of server in one sign-in list, or set `GAVRAN_DB_ENGINE=postgres`.
- PostgreSQL roles and privileges, schemas, sessions, settings, statistics, extensions and replication.
- A plugin for cPanel & WHM puts Gavran next to phpMyAdmin and phpPgAdmin, signed in with the cPanel session.
- Single sign-on creates temporary PostgreSQL roles too, limited to the databases in the token.
- Gavran can run inside a control panel's own session, under any path, with a link back to the panel. OpenPanel uses this from 2.0.37.
- Archives with a static binary for servers without Docker, for amd64 and arm64.

### Faster
- A page of rows reads only the columns and keys it needs, not foreign keys and triggers.

## 0.1.1 (2026-12-04)

### Fixed
- The table list of a database loads once, instead of again and again while a table is open.
- In the query builder and the designer, lines between overlapping tables no longer go around them.

## 0.1.0 (2026-12-03)

The first release, for MySQL and MariaDB.

### New
- Browse, filter, sort and edit rows, with foreign keys picked from a list.
- SQL editor with autocomplete, several statements at once, history, saved queries and charts.
- Tables, columns, indexes, foreign keys, views, routines, triggers, events and partitions, with a designer and a query builder.
- Streamed import and export of databases of any size.
- User accounts, privileges and server pages.
- Single sign-on with temporary database users.
- Light and dark themes, a phone layout, English and Serbian.
