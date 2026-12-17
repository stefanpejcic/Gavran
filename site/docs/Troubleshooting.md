# Troubleshooting

<!-- description: Fixes for common Gavran problems: connection refused, sign-outs after a restart, missing databases, stopped queries and imports that are too large. -->

Gavran writes its log to the container's output: `docker logs gavran`.

## Gavran stops at startup

Every setting is checked when Gavran starts. A wrong value stops it with a message that names the variable. Fix that variable and start it again.

## It cannot connect to the database server

- Check `GAVRAN_DB_HOST` and `GAVRAN_DB_PORT`, or the list in `GAVRAN_DB_HOSTS`. Inside a container, `localhost` is the container itself.
- In `any` mode private and local addresses are refused unless `GAVRAN_DB_ALLOW_PRIVATE=true`.
- A server with a private certificate needs `GAVRAN_TLS_CA`.
- For a PostgreSQL server, set `GAVRAN_DB_ENGINE=postgres` or put `postgres://` in front of it in the list.

## The right password is refused

MySQL and MariaDB accounts belong to a host: `alice@localhost` cannot sign in from another machine or container. PostgreSQL decides by `pg_hba.conf`. Gavran shows the message the server sent.

## Users are signed out after a restart

Sessions are encrypted with `GAVRAN_SECRET_KEY`. Keep the same key across restarts and on every replica.

## A user cannot see a database or change a table

The database server decides that, not Gavran: every action runs as the user's own account. The **Privileges** tab of a database or table shows who has access there.

## A table cannot be edited

Rows are found by a primary key, or a unique key on columns that cannot be NULL. A table without one is read-only in the grid and can be changed with SQL.

## An import stops because the file is too large

Uploads are limited by `GAVRAN_IMPORT_MAX_SIZE`, 512 MB unless set. A reverse proxy in front of Gavran has a limit of its own.

## A dump from pg_dump does not import

Gavran reads SQL statements, not `COPY` blocks. Make the dump with `pg_dump --inserts`.

## A long query is stopped

Each statement may run for `GAVRAN_QUERY_TIMEOUT`, five minutes unless set.

## Still stuck?

Open an [issue](https://github.com/stefanpejcic/Gavran/issues) with the version from `/healthz`, your database server's version, and what happened. Leave out passwords and private data.
