// SPDX-License-Identifier: GPL-3.0-or-later
// Structure changes in the demo. The SQL shown is the MySQL the real server would run; SQLite gets
// the same change by rebuilding the table, since it cannot change or move a column in place.

import { DemoError, type Engine, type FKMeta, kindOf, q, quoteValue, sq, sqliteType } from './engine';

export interface ColumnDef {
  name: string;
  type: string;
  nullable: boolean;
  default: { kind: string; value: string } | null;
  autoIncrement: boolean;
  onUpdateNow?: boolean;
  collation?: string;
  comment?: string;
  generated?: unknown;
}

interface IndexDef {
  name: string;
  kind: string;
  columns: { column: string; length?: number }[];
}

interface FKDef {
  name: string;
  columns: string[];
  refDatabase?: string;
  refTable: string;
  refColumns: string[];
  onDelete?: string;
  onUpdate?: string;
}

interface Op {
  op: string;
  name?: string;
  column?: ColumnDef;
  position?: { first?: boolean; after?: string };
  index?: IndexDef;
  foreignKey?: FKDef;
  options?: { engine?: string; collation?: string; comment?: string; convert?: boolean };
}

const invalid = (msg: string) => new DemoError(400, 'ddl.invalid', msg);
const TYPES = /^(tinyint|smallint|mediumint|int|integer|bigint|decimal|numeric|float|double|real|bit|bool|boolean|char|varchar|binary|varbinary|tinytext|text|mediumtext|longtext|tinyblob|blob|mediumblob|longblob|enum|set|json|date|datetime|timestamp|time|year)(\s*\((\s*\d+\s*(,\s*\d+\s*)?|\s*'(?:[^']|'')*'(\s*,\s*'(?:[^']|'')*')*\s*)\))?(\s+(unsigned|zerofill))*$/i;

function checkName(kind: string, n: string | undefined) {
  if (!n || n.length > 64 || n.endsWith(' ')) throw invalid(`invalid ${kind} name "${n ?? ''}"`);
}

function normType(t: string): string {
  const s = t.trim().replace(/\s+/g, ' ');
  if (!TYPES.test(s)) throw invalid(`unknown type "${t}"`);
  return s.toLowerCase().replace(/\(\s*/, '(').replace(/\s*\)/, ')').replace(/\s*,\s*/g, ',');
}

function defaultSQL(c: ColumnDef, forSQLite: boolean): string {
  if (!c.default) return '';
  if (c.default.kind === 'null') return ' DEFAULT NULL';
  if (c.default.kind === 'expression') {
    const v = c.default.value.trim();
    if (/^(current_timestamp|now)(\(\d?\))?$/i.test(v)) return ' DEFAULT CURRENT_TIMESTAMP';
    return forSQLite ? ` DEFAULT (${v})` : ` DEFAULT (${v})`;
  }
  return forSQLite ? ` DEFAULT ${sqliteLiteral(c.default.value)}` : ` DEFAULT ${quoteValue(c.default.value)}`;
}

const sqliteLiteral = (v: string) => "'" + v.replaceAll("'", "''") + "'";

export function mysqlColumn(c: ColumnDef): string {
  checkName('column', c.name);
  const type = normType(c.type);
  let s = `${q(c.name)} ${type}`;
  if (c.collation && ['text', 'enum', 'set'].includes(kindOf(type))) s += ` COLLATE ${c.collation}`;
  s += c.nullable ? ' NULL' : ' NOT NULL';
  s += defaultSQL(c, false);
  if (c.onUpdateNow) s += ' ON UPDATE CURRENT_TIMESTAMP';
  if (c.autoIncrement) s += ' AUTO_INCREMENT';
  if (c.comment) s += ` COMMENT ${quoteValue(c.comment)}`;
  return s;
}

function sqliteColumn(c: ColumnDef, autoPK: boolean): string {
  if (autoPK) return `${sq(c.name)} INTEGER PRIMARY KEY AUTOINCREMENT`;
  return `${sq(c.name)} ${sqliteType(c.type)}${c.nullable ? '' : ' NOT NULL'}${defaultSQL(c, true)}`;
}

function indexSQL(ix: IndexDef): string {
  if (!ix.columns?.length) throw invalid('an index needs columns');
  const cols = ix.columns.map((p) => q(p.column) + (p.length ? `(${p.length})` : '')).join(', ');
  const name = ix.name ? ' ' + q(ix.name) : '';
  switch (ix.kind) {
    case 'primary':
      return `PRIMARY KEY (${cols})`;
    case 'unique':
      return `UNIQUE KEY${name} (${cols})`;
    case 'fulltext':
    case 'spatial':
      throw new DemoError(422, 'db.error', `${ix.kind.toUpperCase()} indexes are not available in the demo`, 1214);
    default:
      return `KEY${name} (${cols})`;
  }
}

function fkSQL(db: string, fk: FKDef): string {
  if (!fk.columns?.length || fk.columns.length !== fk.refColumns?.length) throw invalid('a foreign key needs the same number of columns on both sides');
  checkName('table', fk.refTable);
  let s = (fk.name ? `CONSTRAINT ${q(fk.name)} ` : '') + `FOREIGN KEY (${fk.columns.map(q).join(', ')}) REFERENCES ${q(fk.refDatabase || db)}.${q(fk.refTable)} (${fk.refColumns.map(q).join(', ')})`;
  if (fk.onDelete) s += ' ON DELETE ' + fk.onDelete;
  if (fk.onUpdate) s += ' ON UPDATE ' + fk.onUpdate;
  return s;
}

interface Shape {
  columns: ColumnDef[];
  primary: string[];
  indexes: { name: string; unique: boolean; columns: string[] }[];
  fks: FKMeta[];
}

function currentShape(e: Engine, db: string, table: string): Shape {
  const s = e.structure(db, table);
  return {
    columns: s.definitions as ColumnDef[],
    primary: s.indexes.find((i) => i.primary)?.columns ?? [],
    indexes: s.indexes.filter((i) => !i.primary).map((i) => ({ name: i.name, unique: i.unique, columns: i.columns })),
    fks: e.meta(db, table).foreignKeys,
  };
}

// build makes the table from a shape; with from set it copies the shared columns' rows over and swaps the tables
function build(e: Engine, db: string, table: string, shape: Shape, from?: { table: string; columns: Record<string, string> }) {
  const autoPK = shape.primary.length === 1 && shape.columns.find((c) => c.name === shape.primary[0])?.autoIncrement;
  const defs = shape.columns.map((c) => sqliteColumn(c, !!autoPK && c.name === shape.primary[0]));
  if (shape.primary.length && !autoPK) defs.push(`PRIMARY KEY (${shape.primary.map(sq).join(', ')})`);
  for (const ix of shape.indexes.filter((i) => i.unique)) defs.push(`CONSTRAINT ${sq(ix.name)} UNIQUE (${ix.columns.map(sq).join(', ')})`);
  for (const fk of shape.fks) defs.push(`FOREIGN KEY (${fk.columns.map(sq).join(', ')}) REFERENCES ${sq(fk.refTable)} (${fk.refColumns.map(sq).join(', ')})`);
  const target = from ? `__gavran_new_${table}` : table;
  // renaming must not check or rewrite the views that name the table, they point at it again once it is back
  e.run(db, 'PRAGMA legacy_alter_table = ON');
  const triggers = from ? e.exec(db, "SELECT sql FROM sqlite_master WHERE type = 'trigger' AND tbl_name = ?", [from.table]).values.map((v) => String(v[0])) : [];
  e.run(db, 'SAVEPOINT ddl');
  try {
    e.run(db, `CREATE TABLE ${sq(target)} (${defs.join(', ')})`);
    if (from) {
      const pairs = Object.entries(from.columns);
      if (pairs.length) e.run(db, `INSERT INTO ${sq(target)} (${pairs.map(([n]) => sq(n)).join(', ')}) SELECT ${pairs.map(([, o]) => sq(o)).join(', ')} FROM ${sq(from.table)}`);
      e.run(db, `DROP TABLE ${sq(from.table)}`);
      e.run(db, `ALTER TABLE ${sq(target)} RENAME TO ${sq(table)}`);
    }
    // SQLite index names are per database and MySQL ones per table, so the table name goes in front
    for (const ix of shape.indexes.filter((i) => !i.unique)) e.run(db, `CREATE INDEX ${sq(`${table}.${ix.name}`)} ON ${sq(table)} (${ix.columns.map(sq).join(', ')})`);
    // a trigger that names a dropped column cannot come back, the rest do
    for (const t of triggers) {
      try {
        e.run(db, t);
      } catch {
        // left out, like MySQL refusing a trigger on a missing column
      }
    }
    e.run(db, 'RELEASE ddl');
  } catch (err) {
    e.run(db, 'ROLLBACK TO ddl');
    e.run(db, 'RELEASE ddl');
    throw err;
  }
  const meta = e.meta(db, table);
  meta.columns = {};
  for (const c of shape.columns) {
    meta.columns[c.name] = { type: normType(c.type), comment: c.comment || undefined, autoIncrement: c.autoIncrement || undefined, collation: c.collation || undefined, onUpdateNow: c.onUpdateNow || undefined };
  }
  meta.foreignKeys = shape.fks;
}

export function createTable(e: Engine, db: string, body: { name: string; columns: ColumnDef[]; indexes?: IndexDef[]; foreignKeys?: FKDef[]; options?: { engine?: string; collation?: string; comment?: string } }, preview: boolean) {
  checkName('table', body.name);
  if (!body.columns?.length) throw invalid('a table needs at least one column');
  const defs = [...body.columns.map(mysqlColumn), ...(body.indexes ?? []).map(indexSQL), ...(body.foreignKeys ?? []).map((f) => fkSQL(db, f))];
  const o = body.options ?? {};
  const opts = [o.engine ? `ENGINE=${o.engine}` : '', o.collation ? `DEFAULT CHARSET=${o.collation.split('_')[0]} COLLATE=${o.collation}` : '', o.comment ? `COMMENT=${quoteValue(o.comment)}` : ''].filter(Boolean).join(' ');
  const sql = `CREATE TABLE ${q(db)}.${q(body.name)} (\n  ${defs.join(',\n  ')}\n)${opts ? ' ' + opts : ''}`;
  if (preview) return sql;
  if (e.tableNames(db).includes(body.name)) throw new DemoError(422, 'db.error', `Table '${body.name}' already exists`, 1050);
  const primary = body.indexes?.find((i) => i.kind === 'primary')?.columns.map((c) => c.column) ?? [];
  build(e, db, body.name, {
    columns: body.columns,
    primary,
    indexes: (body.indexes ?? []).filter((i) => i.kind !== 'primary').map((i, n) => ({ name: i.name || `${body.name}_idx${n + 1}`, unique: i.kind === 'unique', columns: i.columns.map((c) => c.column) })),
    fks: (body.foreignKeys ?? []).map((f, n) => ({ name: f.name || `${body.name}_ibfk_${n + 1}`, columns: f.columns, refTable: f.refTable, refColumns: f.refColumns })),
  });
  const meta = e.meta(db, body.name);
  meta.engine = o.engine || 'InnoDB';
  meta.collation = o.collation || meta.collation;
  meta.comment = o.comment ?? '';
  return sql;
}

export function alterTable(e: Engine, db: string, table: string, ops: Op[], preview: boolean) {
  if (e.isView(db, table)) throw new DemoError(409, 'ddl.view');
  if (!ops?.length) throw invalid('nothing to change');
  const shape = currentShape(e, db, table);
  const sources: Record<string, string> = Object.fromEntries(shape.columns.map((c) => [c.name, c.name]));
  const clauses: string[] = [];
  let rebuild = false;
  const meta = e.meta(db, table);
  const place = (cols: ColumnDef[], c: ColumnDef, p?: Op['position']) => {
    if (p?.first) cols.unshift(c);
    else if (p?.after) {
      const i = cols.findIndex((x) => x.name === p.after);
      if (i < 0) throw new DemoError(422, 'db.error', `Unknown column '${p.after}' in '${table}'`, 1054);
      cols.splice(i + 1, 0, c);
    } else cols.push(c);
  };
  const pos = (p?: Op['position']) => (p?.first ? ' FIRST' : p?.after ? ` AFTER ${q(p.after)}` : '');
  for (const op of ops) {
    switch (op.op) {
      case 'add_column': {
        if (!op.column) throw invalid('add_column needs a column');
        clauses.push(`ADD COLUMN ${mysqlColumn(op.column)}${pos(op.position)}`);
        if (shape.columns.some((c) => c.name === op.column!.name)) throw new DemoError(422, 'db.error', `Duplicate column name '${op.column.name}'`, 1060);
        place(shape.columns, op.column, op.position);
        rebuild = true;
        break;
      }
      case 'change_column': {
        if (!op.column) throw invalid('change_column needs a column');
        checkName('column', op.name);
        clauses.push(`CHANGE COLUMN ${q(op.name!)} ${mysqlColumn(op.column)}${pos(op.position)}`);
        const i = shape.columns.findIndex((c) => c.name === op.name);
        if (i < 0) throw new DemoError(422, 'db.error', `Unknown column '${op.name}' in '${table}'`, 1054);
        const [old] = shape.columns.splice(i, 1);
        if (op.position?.first || op.position?.after) place(shape.columns, op.column, op.position);
        else shape.columns.splice(i, 0, op.column);
        if (old.name !== op.column.name) {
          sources[op.column.name] = sources[old.name];
          delete sources[old.name];
          shape.primary = shape.primary.map((n) => (n === old.name ? op.column!.name : n));
          for (const ix of shape.indexes) ix.columns = ix.columns.map((n) => (n === old.name ? op.column!.name : n));
        }
        rebuild = true;
        break;
      }
      case 'drop_column': {
        checkName('column', op.name);
        clauses.push(`DROP COLUMN ${q(op.name!)}`);
        if (!shape.columns.some((c) => c.name === op.name)) throw new DemoError(422, 'db.error', `Can't DROP '${op.name}'; check that column/key exists`, 1091);
        if (shape.columns.length === 1) throw new DemoError(422, 'db.error', "You can't delete all columns with ALTER TABLE; use DROP TABLE instead", 1090);
        shape.columns = shape.columns.filter((c) => c.name !== op.name);
        delete sources[op.name!];
        shape.primary = shape.primary.filter((n) => n !== op.name);
        shape.indexes = shape.indexes.map((ix) => ({ ...ix, columns: ix.columns.filter((n) => n !== op.name) })).filter((ix) => ix.columns.length);
        rebuild = true;
        break;
      }
      case 'add_index': {
        if (!op.index) throw invalid('add_index needs an index');
        clauses.push('ADD ' + indexSQL(op.index));
        const cols = op.index.columns.map((c) => c.column);
        if (op.index.kind === 'primary') shape.primary = cols;
        else shape.indexes.push({ name: op.index.name || `${table}_${cols.join('_')}`, unique: op.index.kind === 'unique', columns: cols });
        rebuild = true;
        break;
      }
      case 'drop_index': {
        if (op.name === 'PRIMARY') {
          clauses.push('DROP PRIMARY KEY');
          shape.primary = [];
        } else {
          checkName('index', op.name);
          clauses.push(`DROP INDEX ${q(op.name!)}`);
          if (!shape.indexes.some((i) => i.name === op.name)) throw new DemoError(422, 'db.error', `Can't DROP '${op.name}'; check that column/key exists`, 1091);
          shape.indexes = shape.indexes.filter((i) => i.name !== op.name);
        }
        rebuild = true;
        break;
      }
      case 'add_foreign_key': {
        if (!op.foreignKey) throw invalid('add_foreign_key needs a foreign key');
        clauses.push('ADD ' + fkSQL(db, op.foreignKey));
        if (op.foreignKey.refDatabase && op.foreignKey.refDatabase !== db) throw new DemoError(422, 'db.error', 'Foreign keys to other databases are not available in the demo', 1215);
        shape.fks.push({ name: op.foreignKey.name || `${table}_ibfk_${shape.fks.length + 1}`, columns: op.foreignKey.columns, refTable: op.foreignKey.refTable, refColumns: op.foreignKey.refColumns });
        rebuild = true;
        break;
      }
      case 'drop_foreign_key': {
        checkName('constraint', op.name);
        clauses.push(`DROP FOREIGN KEY ${q(op.name!)}`);
        shape.fks = shape.fks.filter((f) => f.name !== op.name);
        rebuild = true;
        break;
      }
      case 'options': {
        const o = op.options ?? {};
        const parts = [
          o.engine ? `ENGINE=${o.engine}` : '',
          o.collation ? (o.convert ? `CONVERT TO CHARACTER SET ${o.collation.split('_')[0]} COLLATE ${o.collation}` : `DEFAULT CHARSET=${o.collation.split('_')[0]} COLLATE=${o.collation}`) : '',
          o.comment !== undefined ? `COMMENT=${quoteValue(o.comment)}` : '',
        ].filter(Boolean);
        if (!parts.length) throw invalid('nothing to change');
        clauses.push(parts.join(', '));
        if (!preview) {
          if (o.engine) meta.engine = o.engine;
          if (o.collation) meta.collation = o.collation;
          if (o.comment !== undefined) meta.comment = o.comment;
        }
        break;
      }
      default:
        throw invalid(`unknown op "${op.op}"`);
    }
  }
  const sql = `ALTER TABLE ${q(db)}.${q(table)}\n  ${clauses.join(',\n  ')}`;
  if (preview || !rebuild) {
    if (!preview) e.dirty.add(db);
    return sql;
  }
  for (const c of shape.columns) normType(c.type);
  const keep = { ...meta };
  build(e, db, table, shape, { table, columns: sources });
  Object.assign(meta, { engine: keep.engine, collation: keep.collation, comment: keep.comment });
  return sql;
}

export function renameTable(e: Engine, db: string, table: string, toDB: string, to: string, preview: boolean) {
  checkName('table', to);
  toDB ||= db;
  const sql = `RENAME TABLE ${q(db)}.${q(table)} TO ${q(toDB)}.${q(to)}`;
  if (preview) return sql;
  if (toDB !== db) return moveAcross(e, db, table, toDB, to, true, true) && sql;
  e.run(db, `ALTER TABLE ${sq(table)} RENAME TO ${sq(to)}`);
  const d = e.get(db);
  d.meta[to] = d.meta[table];
  delete d.meta[table];
  return sql;
}

export function copyTable(e: Engine, db: string, table: string, toDB: string, to: string, data: boolean, preview: boolean) {
  checkName('table', to);
  if (e.isView(db, table)) throw new DemoError(409, 'ddl.view');
  toDB ||= db;
  const cols = e.columns(db, table).map((c) => q(c.name)).join(', ');
  const stmts = [`CREATE TABLE ${q(toDB)}.${q(to)} LIKE ${q(db)}.${q(table)}`];
  if (data) stmts.push(`INSERT INTO ${q(toDB)}.${q(to)} (${cols}) SELECT ${cols} FROM ${q(db)}.${q(table)}`);
  const sql = stmts.join(';\n') + (stmts.length > 1 ? ';' : '');
  if (preview) return sql;
  moveAcross(e, db, table, toDB, to, data, false);
  return sql;
}

// moveAcross copies a table into a database of the same or another name, and drops the source when moving
function moveAcross(e: Engine, db: string, table: string, toDB: string, to: string, data: boolean, drop: boolean) {
  if (e.tableNames(toDB).includes(to)) throw new DemoError(422, 'db.error', `Table '${to}' already exists`, 1050);
  const shape = currentShape(e, db, table);
  const srcMeta = e.meta(db, table);
  shape.indexes = shape.indexes.map((ix) => ({ ...ix, name: ix.name === table ? to : ix.name.replace(table, to) }));
  build(e, toDB, to, shape);
  Object.assign(e.meta(toDB, to), { engine: srcMeta.engine, collation: srcMeta.collation, comment: srcMeta.comment });
  if (data) {
    const r = e.exec(db, `SELECT * FROM ${sq(table)}`);
    for (const row of r.values) e.run(toDB, `INSERT INTO ${sq(to)} (${r.columns.map(sq).join(', ')}) VALUES (${row.map(() => '?').join(', ')})`, row);
  }
  if (drop) {
    e.run(db, `DROP TABLE ${sq(table)}`);
    delete e.get(db).meta[table];
  }
  return true;
}

export function truncateTable(e: Engine, db: string, table: string, preview: boolean) {
  if (e.isView(db, table)) throw new DemoError(409, 'ddl.view');
  const sql = `TRUNCATE TABLE ${q(db)}.${q(table)}`;
  if (preview) return sql;
  e.run(db, `DELETE FROM ${sq(table)}`);
  if (e.exec(db, "SELECT 1 FROM sqlite_master WHERE name = 'sqlite_sequence'").values.length) e.run(db, 'DELETE FROM sqlite_sequence WHERE name = ?', [table]);
  return sql;
}

export function dropTable(e: Engine, db: string, table: string, preview: boolean) {
  const view = e.isView(db, table);
  const sql = `DROP ${view ? 'VIEW' : 'TABLE'} ${q(db)}.${q(table)}`;
  if (preview) return sql;
  e.run(db, `DROP ${view ? 'VIEW' : 'TABLE'} ${sq(table)}`);
  delete e.get(db).meta[table];
  return sql;
}
