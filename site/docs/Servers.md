# Servers

<!-- description: How Gavran reaches a database server: one fixed server, a list to pick from, any host the user types, or a unix socket per account. -->

`GAVRAN_DB_MODE` decides how people reach a server.

| Mode | Set | At sign-in |
| --- | --- | --- |
| `fixed` (default) | `GAVRAN_DB_HOST`, `GAVRAN_DB_PORT` | User name and password |
| `list` | `GAVRAN_DB_HOSTS` | A list of names to pick from, never a host |
| `any` | nothing | The user types host and port |
| `socket` | `GAVRAN_DB_SOCKETS` | The account the database belongs to |

## One server

```
GAVRAN_DB_HOST=db.example.internal
GAVRAN_DB_PORT=3306
```

`GAVRAN_DB_ENGINE=postgres` makes it a PostgreSQL server, on port 5432 unless set.

## A list

```
GAVRAN_DB_MODE=list
GAVRAN_DB_HOSTS=Production=mysql.example.internal:3306,Reports=postgres://pg.example.internal:5432
```

MySQL, MariaDB and PostgreSQL servers can stand in the same list. `postgres://` in front of an address marks a PostgreSQL server. `?source=IP` after one sets the local address its connections leave from, for servers that admit clients by address.

## Any server

In `any` mode loopback, private, link-local and cloud metadata addresses are refused, so Gavran cannot be used to reach into your network. The check runs on the address each connection really uses. `GAVRAN_DB_ALLOW_PRIVATE=true` turns it off for a Gavran that only your own people can open.

## A socket per account

`GAVRAN_DB_MODE=socket` with `GAVRAN_DB_SOCKETS=/home/*/sockets/mysqld/mysqld.sock` reaches one server per account through unix sockets, for hosts that give every account its own MySQL or MariaDB. The name in place of `*` is the server name: letters, digits, `.`, `_` and `-`, never a path. Mount the socket directories into the container read-only. For accounts with both MySQL and PostgreSQL, name each socket: `GAVRAN_DB_SOCKETS=MySQL=/home/*/sockets/mysqld/mysqld.sock,PostgreSQL=/home/*/sockets/postgres/.s.PGSQL.5432`. The server is then `MySQL:alice` or `PostgreSQL:alice`, and a socket named `.s.PGSQL.<port>` is PostgreSQL's.

## TLS to the database

`GAVRAN_DB_TLS` is `preferred` unless set: TLS when the server offers it. `required` refuses a connection without it. `none` is only allowed for private hosts. `GAVRAN_TLS_CA` names the CA file for a server with a private certificate.

## Tested versions

MySQL 8.0 and 8.4, MariaDB 10.11 and 11.4, and PostgreSQL 16 and 17 are tested on every change. Other versions may work.
