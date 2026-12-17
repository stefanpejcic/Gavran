# Query builder

<!-- description: Build a SELECT without typing SQL: pick columns, criteria and sorting, or drag tables onto a canvas and draw the joins between them. -->

The **Query** tab of a database builds a `SELECT` for you. It works on MySQL and MariaDB.

## By example

Pick the columns you want, one per box. For each, choose whether to show it, how to sort it and what it must match. Tables are joined along their foreign keys.

Criteria can all have to match, or any one of them. **Distinct rows** leaves out repeats, and **Limit** caps the result.

## Visual builder

Drag tables onto the canvas and click the columns you want. Foreign keys join the tables on their own. Drag from one column to another to join tables that have no key between them, and choose the kind of join below.

## Run it

The query is shown as you build it. **Open in SQL editor** puts it in the editor, where you can change it, run it and save it.
