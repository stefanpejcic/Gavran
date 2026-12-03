// SPDX-License-Identifier: GPL-3.0-or-later

export interface TriggerInfo {
  name: string;
  table: string;
  timing: string;
  event: string;
  statement: string;
  definer?: string;
}

export interface EventInfo {
  name: string;
  definer: string;
  at: string;
  every: string;
  unit: string;
  starts: string;
  ends: string;
  preserve: boolean;
  enabled: boolean;
  comment: string;
  body: string;
  lastExecuted: string;
}

export const EVENT_UNITS = ['MINUTE', 'HOUR', 'DAY', 'WEEK', 'MONTH', 'QUARTER', 'YEAR', 'SECOND'];

// toLocalInput turns the server's 2030-01-02 03:04:05 into what a datetime-local input takes
export function toLocalInput(v: string): string {
  return v ? v.slice(0, 16).replace(' ', 'T') : '';
}

// fromLocalInput turns a datetime-local value back into the server's format
export function fromLocalInput(v: string): string {
  if (!v) return '';
  const s = v.replace('T', ' ');
  return s.length === 16 ? s + ':00' : s.slice(0, 19);
}
