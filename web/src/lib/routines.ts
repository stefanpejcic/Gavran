// SPDX-License-Identifier: GPL-3.0-or-later

import { quoteIdent } from './sql';

export interface RoutineParam {
  mode: string;
  name: string;
  type: string;
}

export interface RoutineDef {
  type: 'PROCEDURE' | 'FUNCTION';
  name: string;
  params: RoutineParam[];
  returns: string;
  body: string;
  deterministic: boolean;
  dataAccess: string;
  security: string;
  comment: string;
}

export interface RoutineInfo extends Omit<RoutineDef, 'body' | 'params'> {
  definer: string;
  created: string;
  modified: string;
  body?: string;
  params?: RoutineParam[];
}

export const DATA_ACCESS = ['CONTAINS SQL', 'NO SQL', 'READS SQL DATA', 'MODIFIES SQL DATA'];

export function routinePath(db: string, type: string, name: string): string {
  return `/api/databases/${encodeURIComponent(db)}/routines/${type.toLowerCase()}/${encodeURIComponent(name)}`;
}

// callTemplate writes the statement that runs a routine, with NULL where values go and
// user variables for what a procedure hands back, so it can be run as soon as the values are in.
export function callTemplate(db: string, r: Pick<RoutineDef, 'type' | 'name' | 'params'>): string {
  const target = `${quoteIdent(db)}.${quoteIdent(r.name)}`;
  const vars = (p: RoutineParam) => '@' + p.name.replace(/[^\w$]/g, '_');
  if (r.type === 'FUNCTION') {
    return `SELECT ${target}(${r.params.map((p) => `NULL /* ${p.name} ${p.type} */`).join(', ')}) AS ${quoteIdent(r.name)};`;
  }
  const out: string[] = [];
  for (const p of r.params) if (p.mode === 'INOUT') out.push(`SET ${vars(p)} = NULL; -- ${p.name} ${p.type}`);
  const args = r.params.map((p) => (p.mode === 'OUT' || p.mode === 'INOUT' ? vars(p) : `NULL /* ${p.name} ${p.type} */`));
  out.push(`CALL ${target}(${args.join(', ')});`);
  const back = r.params.filter((p) => p.mode === 'OUT' || p.mode === 'INOUT');
  if (back.length) out.push(`SELECT ${back.map((p) => `${vars(p)} AS ${quoteIdent(p.name)}`).join(', ')};`);
  return out.join('\n');
}
