# User accounts

<!-- description: Manage MySQL and MariaDB accounts and PostgreSQL roles: create, lock and drop them, grant privileges down to columns, and see who has access. -->

The **User accounts** tab of the server lists every account. It needs an account that may manage others, such as one with `CREATE USER` on MySQL or `CREATEROLE` on PostgreSQL.

## Accounts

Create, rename, lock and drop accounts, and change their passwords. Passwords never appear in the SQL that is shown.

On PostgreSQL the same page lists roles. A role that cannot sign in is a group; memberships and attributes such as `CREATEDB` are edited in the same place.

## Privileges

**Edit privileges** of an account shows everything it holds and grants more:

- on the whole server, a database, a table or single columns
- on PostgreSQL, also on a schema
- roles, on MySQL 8, MariaDB and PostgreSQL

Every grant can be taken back with one click, and shows its SQL first.

## Who has access

The **Privileges** tab of a database or table answers the other question: who can use it, and how.

## Your own password

Change it from the start page. Temporary single sign-on accounts and accounts inside a control panel have no password of their own to change.
