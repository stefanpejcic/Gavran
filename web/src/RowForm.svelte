<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { nav } from './lib/nav.svelte';
  import { api } from './lib/api';
  import { i18n } from './lib/locale.svelte';
  import { notice } from './lib/notice.svelte';
  import { errorMessage } from './lib/errors';
  import { editText, isBinary, isTruncated, type Cell } from './lib/cells';
  import { apiURL } from './lib/route';
  import { enumValues, fkTargets, tablePath, type Change, type Column, type Structure } from './lib/table';
  import FkPicker from './FkPicker.svelte';

  let {
    db,
    table,
    structure,
    mode,
    row,
    rowKey,
    onclose,
    onsaved,
    schema,
  }: {
    db: string;
    table: string;
    schema?: string;
    structure: Structure;
    mode: 'insert' | 'edit' | 'duplicate';
    row?: Cell[];
    rowKey?: Cell[];
    onclose: () => void;
    onsaved: () => void;
  } = $props();

  interface Field {
    column: Column;
    value: string;
    isNull: boolean;
    // leave the column out, so the server default or auto increment applies
    useDefault: boolean;
    original: string | null;
    // a binary or cut value the form cannot show whole; untouched it is not sent
    partial: boolean;
  }

  const t = $derived(i18n.t);
  let el = $state<HTMLDialogElement>();
  const fks = $derived(fkTargets(structure, db, nav.postgres));
  let busy = $state(false);
  let error = $state<unknown>(null);
  // svelte-ignore state_referenced_locally
  let fields = $state<Field[]>(
    structure.columns
      .filter((c) => !c.generated)
      .map((c) => {
        const i = structure.columns.indexOf(c);
        const cell = row ? row[i] : null;
        const fromRow = mode !== 'insert' && row !== undefined;
        const original = fromRow ? editText(cell) : null;
        const partial = fromRow && (isBinary(cell) || isTruncated(cell));
        const skipOnCopy = mode === 'duplicate' && (c.autoIncrement || isBinary(cell));
        return {
          column: c,
          value: fromRow && !skipOnCopy ? (original ?? '') : '',
          isNull: fromRow && !skipOnCopy ? cell === null : mode === 'insert' && c.nullable && c.default === null && !c.autoIncrement,
          useDefault: mode === 'insert' ? c.autoIncrement || c.default !== null : skipOnCopy,
          original,
          partial: partial && !skipOnCopy,
        };
      }),
  );

  // the form needs whole values, so load what the grid only previews
  // svelte-ignore state_referenced_locally
  if (row && rowKey && mode !== 'insert') {
    for (const f of fields) {
      const i = structure.columns.indexOf(f.column);
      const cell = row[i];
      if (isTruncated(cell)) {
        const url = `${tablePath(db, table, schema)}/rows/value?column=${encodeURIComponent(f.column.name)}&key=${encodeURIComponent(JSON.stringify(rowKey))}`;
        void fetch(apiURL(url), { credentials: 'same-origin' })
          .then((r) => (r.ok ? r.text() : Promise.reject(new Error(String(r.status)))))
          .then((full) => {
            f.value = full;
            f.original = full;
            f.partial = false;
          })
          .catch((e) => (error = e));
      }
    }
  }

  $effect(() => {
    if (el && !el.open) el.showModal();
  });

  function title(): string {
    if (mode === 'edit') return t('rows.edit_title');
    if (mode === 'duplicate') return t('rows.duplicate_title');
    return t('rows.insert_title');
  }

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    const values: Record<string, string | null> = {};
    for (const f of fields) {
      if (f.useDefault) continue;
      const v = f.isNull ? null : f.value;
      if (mode === 'edit') {
        if (f.partial && !f.isNull && f.value === f.original) continue;
        if (v === f.original) continue;
      }
      if (f.column.kind === 'binary' && v === '' && mode !== 'edit') continue;
      values[f.column.name] = v;
    }
    if (mode === 'edit' && Object.keys(values).length === 0) {
      onclose();
      return;
    }
    busy = true;
    error = null;
    try {
      const base = tablePath(db, table, schema);
      const res =
        mode === 'edit'
          ? await api<Change>('POST', `${base}/rows/update`, { key: rowKey, values })
          : await api<Change>('POST', `${base}/rows`, { values });
      notice.show({ kind: 'success', text: t('rows.affected', { count: res.affected }), sql: res.sql });
      onsaved();
    } catch (err) {
      error = err;
    } finally {
      busy = false;
    }
  }

  function multiline(c: Column): boolean {
    return ['text', 'mediumtext', 'longtext', 'tinytext', 'json'].includes(c.dataType.toLowerCase());
  }

  function toggleSet(f: Field, option: string, on: boolean) {
    const parts = f.value ? f.value.split(',') : [];
    const next = on ? [...new Set([...parts, option])] : parts.filter((p) => p !== option);
    const order = enumValues(f.column.type);
    f.value = next.sort((a, b) => order.indexOf(a) - order.indexOf(b)).join(',');
  }
</script>

<dialog
  bind:this={el}
  class="modal wide"
  aria-labelledby="row-form-title"
  oncancel={(e) => (e.preventDefault(), onclose())}
  data-testid="row-form"
>
  <form onsubmit={submit}>
    <h2 id="row-form-title">{title()}</h2>
    <div class="fields">
      {#each fields as f (f.column.name)}
        <div class="field">
          <label for="f-{f.column.name}">
            <span class="name">{f.column.name}</span>
            <span class="type">{f.column.type}</span>
          </label>
          <div class="control">
            {#if f.column.kind === 'enum'}
              <select id="f-{f.column.name}" class="input" bind:value={f.value} disabled={f.isNull || f.useDefault} data-testid="field-{f.column.name}">
                <option value=""></option>
                {#each enumValues(f.column.type) as o (o)}<option value={o}>{o}</option>{/each}
              </select>
            {:else if f.column.kind === 'set'}
              <div class="set" id="f-{f.column.name}">
                {#each enumValues(f.column.type) as o (o)}
                  <label class="opt">
                    <input
                      type="checkbox"
                      checked={f.value.split(',').includes(o)}
                      disabled={f.isNull || f.useDefault}
                      onchange={(e) => toggleSet(f, o, e.currentTarget.checked)}
                    />
                    {o}
                  </label>
                {/each}
              </div>
            {:else if fks.has(f.column.name)}
              <FkPicker
                {db}
                {table}
                {schema}
                column={f.column.name}
                bind:value={f.value}
                disabled={f.useDefault}
                placeholder={f.isNull ? t('cell.null') : ''}
                oninput={() => (f.isNull = false)}
              />
            {:else if multiline(f.column)}
              <textarea id="f-{f.column.name}" class="input" rows="3" bind:value={f.value} disabled={f.useDefault} oninput={() => (f.isNull = false)} placeholder={f.isNull ? t('cell.null') : ''} data-testid="field-{f.column.name}"></textarea>
            {:else}
              <input
                id="f-{f.column.name}"
                class="input"
                bind:value={f.value}
                disabled={f.useDefault}
                oninput={() => (f.isNull = false)}
                placeholder={f.isNull ? t('cell.null') : f.column.kind === 'binary' ? t('rows.hex_placeholder') : f.column.kind === 'spatial' ? 'POINT(0 0)' : ''}
                data-testid="field-{f.column.name}"
              />
            {/if}
            <div class="flags">
              {#if f.column.nullable}
                <label><input type="checkbox" bind:checked={f.isNull} disabled={f.useDefault} data-testid="null-{f.column.name}" /> {t('cell.null')}</label>
              {/if}
              {#if mode !== 'edit' && (f.column.autoIncrement || f.column.default !== null)}
                <label title={f.column.default !== null ? f.column.default : ''}>
                  <input type="checkbox" bind:checked={f.useDefault} data-testid="default-{f.column.name}" />
                  {f.column.autoIncrement ? t('rows.auto') : t('rows.default')}
                </label>
              {/if}
            </div>
          </div>
        </div>
      {/each}
    </div>
    {#if error}
      <p class="error" role="alert" data-testid="row-form-error">{errorMessage(t, error)}</p>
    {/if}
    <div class="modal-buttons">
      <button class="btn" type="button" onclick={onclose}>{t('dialog.cancel')}</button>
      <button class="btn btn-primary" type="submit" disabled={busy} data-testid="row-form-save">{t('rows.save')}</button>
    </div>
  </form>
</dialog>

<style>
  .wide {
    inline-size: min(44rem, calc(100% - 2rem));
  }
  .fields {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    max-block-size: 60dvh;
    overflow-y: auto;
    padding-inline-end: var(--space-1);
  }
  .field {
    display: grid;
    grid-template-columns: 12rem 1fr;
    gap: var(--space-2);
    align-items: start;
  }
  .field > label {
    display: flex;
    flex-direction: column;
    padding-block-start: 0.4rem;
    overflow: hidden;
  }
  .name {
    overflow: hidden;
    font-weight: 600;
    text-overflow: ellipsis;
  }
  .type {
    font-size: 0.8rem;
    color: var(--color-text-muted);
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .control {
    display: flex;
    flex-direction: column;
    gap: 0.2rem;
  }
  .flags {
    display: flex;
    gap: var(--space-3);
    font-size: 0.85rem;
    color: var(--color-text-muted);
  }
  .set {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2);
    padding-block: 0.3rem;
  }
  .error {
    margin-block: var(--space-3) 0;
    color: var(--color-danger);
  }
  @media (max-width: 40rem) {
    .field {
      grid-template-columns: 1fr;
    }
  }
</style>
