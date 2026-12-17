# Export and import

<!-- description: Export a database or table as SQL, CSV, JSON, Markdown or Excel, and import SQL, CSV, JSON and Excel files, streamed so size does not matter. -->

![Exporting a database as SQL](/screens/export.jpg)

Both directions are streamed, so a dump of any size takes the same few megabytes of memory.

## Export

| What | Formats |
| --- | --- |
| A database, or tables you choose | SQL |
| One table | SQL, CSV, JSON, Markdown, Excel |
| Selected rows | SQL, CSV, JSON, Markdown |

SQL can hold the structure, the rows or both, with or without DROP statements. Any export can be gzip compressed. A dump restores in Gavran, with the `mysql` client, or with `psql`.

## Import

- **SQL** into a database, from its **Import** tab
- **CSV, JSON or Excel** into a table, from the table's **Import** tab

Files can be gzip compressed. The import shows its progress. If a statement or row fails, it stops there, and tells you its number, the line in the file and the error from the server. What ran before stays.

## Good to know

- Dumps made with `pg_dump` need `--inserts`.
- Restoring triggers on MySQL with binary logging needs the SUPER privilege or `log_bin_trust_function_creators=1` on the server.
- The largest file is set with `GAVRAN_IMPORT_MAX_SIZE`.
