# Structure

<!-- description: Create and change tables, columns, indexes, foreign keys, views, routines and triggers, see every SQL statement before it runs, and draw the schema. -->

![Editing a column of a table](/screens/structure.jpg)

The **Structure** tab of a table lists its columns, indexes, foreign keys and triggers, and changes them. Every change shows its SQL first and runs only when you confirm.

## Tables

Create, copy, rename, empty and drop tables. On MySQL and MariaDB you can also change the engine, collation and comment, and move a table to another database. On PostgreSQL a table moves between schemas, and each change runs in one transaction.

## Columns and indexes

Add, change and drop columns, and reorder them on MySQL and MariaDB. Add and drop indexes, unique keys and foreign keys.

## Views

Create and change views in an editor with the same autocomplete as the SQL page.

## Only on MySQL and MariaDB

- **Routines, triggers and events:** create, change and drop them, and run procedures and functions.
- **Partitions:** see and maintain them, and partition a table by HASH or KEY.
- **Maintenance:** check, analyze, optimize and repair tables.
- **Designer:** a diagram of the database's tables and the foreign keys between them. Drag the tables around and save it as SVG.

## Databases

Create and drop databases. On MySQL and MariaDB you can also copy or rename one, with or without its rows.
