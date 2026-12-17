# Browse and edit

<!-- description: Page through rows of any table, filter and sort by column, edit cells in place, follow foreign keys, and search a whole database. -->

![The rows of a table in Gavran, with sorting and filters](/screens/table-light.jpg)

Open a database in the sidebar and click a table to see its rows. Paging, sorting and filters run on the server, so a table of ten million rows opens as fast as a small one.

## Sort and filter

Click a column name to sort. Open the filters to narrow any column:

| Type | Finds |
| --- | --- |
| `text` | Values that contain it |
| `=text`, `!=text` | Equal, not equal |
| `<10`, `<=10`, `>10`, `>=10` | Comparison |
| `^text`, `text$` | Starts with, ends with |
| `~pa_t%` | A LIKE pattern |
| `NULL`, `!NULL` | Empty, not empty |

## Edit rows

- **Double-click a cell** to change it. `Enter` saves, `Esc` cancels.
- The buttons of a row **edit** it in a form, **duplicate** it or **delete** it.
- Tick several rows to delete or export them together.
- **Insert** adds a row.

Every change shows the SQL that ran. Rows are found by the primary key, or a unique key on columns that cannot be NULL. Tables without one are read-only here and can be changed with SQL.

## Foreign keys

A foreign key value is a link to the row it points at. In the form, pick the value from a list instead of typing an id. You choose which column of the other table names the rows.

## Large and binary values

Long text is cut in the grid and loaded whole for editing. BLOB and `bytea` values show as hex with a download link. On PostgreSQL, arrays, `jsonb` and other types are shown and edited in PostgreSQL's own text form.

## Search a database

The **Search** tab of a database looks for a text in every table and says how many rows match in each. Click a table to see them.

## Find and replace

Find and replace in a table's **Search** tab changes a text in one column, in every row. It shows how many rows will change before it runs.
