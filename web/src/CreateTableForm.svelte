<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { i18n } from './lib/locale.svelte';
  import { meta } from './lib/meta.svelte';
  import { nav } from './lib/nav.svelte';
  import { applyDDL, describeColumn, emptyColumn, type ColumnDef, type Position } from './lib/ddl';
  import { loadSchemas } from './lib/schemas';
  import Modal from './Modal.svelte';
  import ColumnForm from './ColumnForm.svelte';

  let { db, onclose, oncreated }: { db: string; onclose: () => void; oncreated: (name: string, schema?: string) => void } = $props();

  const t = $derived(i18n.t);
  let name = $state('');
  const pg = nav.postgres;
  let columns = $state<ColumnDef[]>([{ ...emptyColumn(pg), name: 'id', type: pg ? 'integer' : 'int unsigned', nullable: false, autoIncrement: true }]);
  // a PostgreSQL table goes into one of the database's schemas
  let schema = $state('public');
  let schemas = $state<string[]>(['public']);
  $effect(() => {
    if (pg) void loadSchemas(db).then((l) => (schemas = l));
  });
  let primary = $state<string[]>(['id']);
  let engine = $state('');
  let collation = $state('');
  let comment = $state('');
  let editing = $state<number | null>(null);
  let error = $state<unknown>(null);

  if (!pg) {
    void meta.loadEngines().catch(() => {});
    void meta.loadCollations().catch(() => {});
  }

  async function saveColumn(c: ColumnDef, p: Position) {
    const idx = editing === -1 ? null : editing;
    const old = idx === null ? null : columns[idx].name;
    const list = columns.filter((_, i) => i !== idx);
    const at = p.first ? 0 : p.after ? list.findIndex((x) => x.name === p.after) + 1 : idx ?? list.length;
    list.splice(at, 0, c);
    columns = list;
    if (old && old !== c.name) primary = primary.map((n) => (n === old ? c.name : n));
    editing = null;
  }

  function remove(i: number) {
    primary = primary.filter((n) => n !== columns[i].name);
    columns = columns.filter((_, j) => j !== i);
  }

  function togglePrimary(n: string, on: boolean) {
    primary = on ? [...primary, n] : primary.filter((x) => x !== n);
  }

  async function submit() {
    error = null;
    const ordered = columns.map((c) => c.name).filter((n) => primary.includes(n));
    try {
      const ran = await applyDDL(
        `/api/databases/${encodeURIComponent(db)}${pg ? `/schemas/${encodeURIComponent(schema)}` : ''}/tables`,
        {
          name: name.trim(),
          columns,
          indexes: ordered.length ? [{ name: '', kind: 'primary', columns: ordered.map((column) => ({ column, length: 0 })) }] : [],
          options: { engine, collation, comment: comment ? comment : undefined },
        },
        { title: t('structure.create_table'), confirm: t('structure.create_table') },
        t('structure.created', { name: name.trim() }),
      );
      if (ran !== null) oncreated(name.trim(), pg ? schema : undefined);
    } catch (e) {
      error = e;
    }
  }
</script>

<Modal title={t('structure.create_table')} submit={t('structure.create_table')} onsubmit={submit} {onclose} {error} wide testid="create-table">
  <label class="form-field">
    <span>{t('structure.name')}</span>
    <!-- svelte-ignore a11y_autofocus -->
    <input class="input" bind:value={name} required maxlength="64" autofocus data-testid="create-table-name" />
  </label>
  <div>
    <table class="list cols">
      <thead><tr><th>{t('structure.name')}</th><th>{t('structure.type')}</th><th>{t('structure.primary')}</th><th></th></tr></thead>
      <tbody>
        {#each columns as c, i (c.name + i)}
          <tr data-testid="create-table-column">
            <td class="name">{c.name}</td>
            <td class="mono">{describeColumn(c)}</td>
            <td><input type="checkbox" checked={primary.includes(c.name)} onchange={(e) => togglePrimary(c.name, e.currentTarget.checked)} aria-label={t('structure.primary')} /></td>
            <td class="acts">
              <button class="btn" type="button" onclick={() => (editing = i)}>{t('structure.edit')}</button>
              <button class="btn" type="button" disabled={columns.length === 1} onclick={() => remove(i)}>{t('structure.remove')}</button>
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
    <button class="btn add" type="button" onclick={() => (editing = -1)} data-testid="create-table-add-column">{t('structure.add_column')}</button>
  </div>
  {#if pg}
    <label class="form-field">
      <span>{t('structure.schema')}</span>
      <select class="input" bind:value={schema} data-testid="create-table-schema">
        {#each schemas as s (s)}<option value={s}>{s}</option>{/each}
      </select>
    </label>
  {:else}
  <div class="form-row">
    <label class="form-field">
      <span>{t('table.engine')}</span>
      <select class="input" bind:value={engine}>
        <option value="">{t('structure.server_default')}</option>
        {#each meta.engines as e (e)}<option value={e}>{e}</option>{/each}
      </select>
    </label>
    <label class="form-field">
      <span>{t('table.collation')}</span>
      <select class="input" bind:value={collation}>
        <option value="">{t('structure.server_default')}</option>
        {#each meta.collations as c (c.name)}<option value={c.name}>{c.name}</option>{/each}
      </select>
    </label>
  </div>
  {/if}
  <label class="form-field">
    <span>{t('structure.comment')}</span>
    <input class="input" bind:value={comment} maxlength="2048" />
  </label>
</Modal>

{#if editing !== null}
  <ColumnForm
    title={editing === -1 ? t('structure.add_column') : t('structure.edit_column', { name: columns[editing].name })}
    initial={editing === -1 ? emptyColumn(pg) : columns[editing]}
    others={columns.filter((_, i) => i !== editing).map((c) => c.name)}
    position={editing === -1 ? undefined : {}}
    onsave={saveColumn}
    onclose={() => (editing = null)}
  />
{/if}

<style>
  .cols {
    inline-size: 100%;
  }
  .name {
    font-weight: 600;
  }
  .mono {
    font-family: var(--font-mono);
    font-size: 0.8rem;
  }
  .acts {
    white-space: nowrap;
    text-align: end;
  }
  .acts .btn,
  .add {
    padding: 0.15rem 0.5rem;
    font-size: 0.85rem;
  }
  .add {
    margin-block-start: var(--space-2);
  }
</style>
