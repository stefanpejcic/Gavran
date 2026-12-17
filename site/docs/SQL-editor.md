# SQL editor

<!-- description: Run several SQL statements at once with a result for each, with autocomplete, EXPLAIN, cancel, query history, saved queries, charts and maps. -->

![The SQL editor with a query and its result](/screens/sql.jpg)

The **SQL** tab runs any SQL as your own database account. The editor colours the syntax and suggests keywords, tables and columns of the chosen database.

## Run

- `Ctrl+Enter` runs everything, or only what is selected.
- `Ctrl+Shift+Enter` runs the statement under the cursor.
- Statements run one after another on one connection, so `USE`, variables, transactions and temporary tables carry over.
- Each statement gets its own result: rows, affected rows, warnings and time. The first error stops the rest.

On PostgreSQL, `$$` function bodies and `RETURNING` work, and errors come with their SQLSTATE.

## Explain and cancel

**Explain** shows the plan of the statement under the cursor. **Cancel query** stops a running statement on the server, not only in the browser. Every statement also has a time limit the administrator sets.

## Confirmation

DROP, TRUNCATE, and DELETE or UPDATE without WHERE ask first and show the exact statement.

## History and saved queries

**History** lists what you ran, and **Saved** the queries you gave a name. Both stay in your browser and never reach the server.

## Charts and maps

A result with numbers can be drawn as a bar or line chart. A result with geometry can be drawn as a map preview, without a background map.
