<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { i18n } from './lib/locale.svelte';
  import { nav } from './lib/nav.svelte';
  import { notice } from './lib/notice.svelte';
  import { router } from './lib/router.svelte';
  import { errorMessage } from './lib/errors';
  import { tablePath, type Structure } from './lib/table';
  import { applyDDL, emptyColumn, type ColumnDef, type ForeignKeyDef, type IndexDef, type Position } from './lib/ddl';
  import ColumnForm from './ColumnForm.svelte';
  import IndexForm from './IndexForm.svelte';
  import ForeignKeyForm from './ForeignKeyForm.svelte';
  import TableOptionsForm from './TableOptionsForm.svelte';
  import MoveTableForm from './MoveTableForm.svelte';
  import ViewForm from './ViewForm.svelte';
  import TriggerList from './TriggerList.svelte';
  import PartitionsPanel from './PartitionsPanel.svelte';

  // part picks the tab this view fills: the columns and keys, the table operations, or the triggers
  let {
    db,
    table,
    structure,
    onchanged,
    part = 'structure',
    schema,
  }: { db: string; table: string; structure: Structure; onchanged: () => void; part?: 'structure' | 'operations' | 'triggers'; schema?: string } = $props();

  const t = $derived(i18n.t);
  const base = $derived(tablePath(db, table, schema));
  const names = $derived(structure.columns.map((c) => c.name));
  const editable = $derived(!structure.view && !!structure.definitions);
  // what the table options line shows: a PostgreSQL table has no engine or table collation
  const optionsLine = $derived(
    !structure.options ? '' : nav.postgres ? structure.options.comment : [structure.options.engine, structure.options.collation, structure.options.comment].filter(Boolean).join(' · '),
  );

  type Form =
    | { kind: 'add-column' }
    | { kind: 'edit-column'; index: number }
    | { kind: 'index' }
    | { kind: 'fk' }
    | { kind: 'options' }
    | { kind: 'rename' }
    | { kind: 'copy' }
    | { kind: 'view' };
  let form = $state<Form | null>(null);

  async function alter(ops: unknown[], title: string, opts: { danger?: boolean } = {}) {
    const ran = await applyDDL(`${base}/alter`, { ops }, { title, confirm: t('structure.apply'), danger: opts.danger }, t('structure.changed'));
    if (ran !== null) {
      form = null;
      onchanged();
    }
  }

  // actions without a form report failures as a notice
  async function act(fn: () => Promise<void>) {
    try {
      await fn();
    } catch (e) {
      notice.show({ kind: 'error', text: errorMessage(t, e) });
    }
  }

  function saveColumn(index: number | null) {
    return async (c: ColumnDef, position: Position) => {
      if (index === null) await alter([{ op: 'add_column', column: c, position }], t('structure.add_column'));
      else await alter([{ op: 'change_column', name: names[index], column: c, position }], t('structure.edit_column', { name: names[index] }));
    };
  }

  function move(index: number, dir: -1 | 1) {
    const def = structure.definitions![index];
    const target = index + dir;
    if (target < 0 || target >= names.length) return;
    // moving down means after the next column; moving up means after the one two above, or first
    const position: Position = dir === 1 ? { after: names[target] } : target === 0 ? { first: true } : { after: names[target - 1] };
    void act(() => alter([{ op: 'change_column', name: names[index], column: def, position }], t('structure.move_column', { name: names[index] })));
  }

  function dropColumn(name: string) {
    void act(() => alter([{ op: 'drop_column', name }], t('structure.drop_column', { name }), { danger: true }));
  }

  function dropIndex(name: string) {
    void act(() => alter([{ op: 'drop_index', name }], t('structure.drop_index', { name }), { danger: true }));
  }

  function dropForeignKey(name: string) {
    void act(() => alter([{ op: 'drop_foreign_key', name }], t('structure.drop_foreign_key', { name }), { danger: true }));
  }

  async function saveIndex(ix: IndexDef) {
    await alter([{ op: 'add_index', index: ix }], t('structure.add_index'));
  }

  async function saveForeignKey(fk: ForeignKeyDef) {
    await alter([{ op: 'add_foreign_key', foreignKey: fk }], t('structure.add_foreign_key'));
  }

  async function saveOptions(o: Record<string, unknown>) {
    await alter([{ op: 'options', options: o }], t('structure.options'));
  }

  async function saveMove(mode: 'rename' | 'copy', r: { database: string; name: string; data: boolean; schema?: string }) {
    const ran = await applyDDL(
      `${base}/${mode}`,
      r,
      { title: mode === 'copy' ? t('structure.copy_title', { name: table }) : t('structure.rename_title', { name: table }), confirm: t('structure.apply') },
      mode === 'copy' ? t('structure.copied') : t('structure.renamed'),
    );
    if (ran === null) return;
    form = null;
    void nav.loadTables(db);
    if (r.database !== db) void nav.loadTables(r.database);
    router.go(r.schema ? { db: r.database, table: r.name, schema: r.schema } : { db: r.database, table: r.name });
  }

  function truncate() {
    void act(async () => {
      const ran = await applyDDL(`${base}/truncate`, {}, { title: t('structure.truncate_title', { name: table }), confirm: t('structure.truncate'), danger: true }, t('structure.truncated'));
      if (ran !== null) onchanged();
    });
  }

  function drop() {
    void act(async () => {
      const ran = await applyDDL(
        `${base}/drop`,
        {},
        { title: t(structure.view ? 'structure.drop_view_title' : 'structure.drop_table_title', { name: table }), confirm: t('structure.drop'), danger: true },
        t('structure.dropped', { name: table }),
      );
      if (ran === null) return;
      void nav.loadTables(db);
      router.go({ db });
    });
  }
</script>

<div class="structure" data-testid="structure-view">
  {#if part === 'operations'}
    <div class="operations" data-testid="table-operations">
      {#if editable}
        <section class="panel">
          <h2>{t('ops.table_options')}</h2>
          {#if structure.options}
            <p class="muted">{optionsLine}</p>
          {/if}
          <button class="btn" type="button" onclick={() => (form = { kind: 'options' })} data-testid="table-options">{t('structure.options')}</button>
        </section>
      {/if}
      <section class="panel">
        <h2>{t('ops.move_table')}</h2>
        <button class="btn" type="button" onclick={() => (form = { kind: 'rename' })} data-testid="table-rename">{t('structure.rename')}</button>
      </section>
      {#if editable}
        <section class="panel">
          <h2>{t('ops.copy_table')}</h2>
          <button class="btn" type="button" onclick={() => (form = { kind: 'copy' })} data-testid="table-copy">{t('structure.copy')}</button>
        </section>
      {/if}
      <section class="panel">
        <h2>{t('ops.remove_table')}</h2>
        <div class="row">
          {#if editable}
            <button class="btn" type="button" onclick={truncate} data-testid="table-truncate">{t('structure.truncate')}</button>
          {/if}
          <button class="btn btn-danger-outline" type="button" onclick={drop} data-testid="table-drop">{t('structure.drop')}</button>
        </div>
      </section>
    </div>
  {:else if part === 'triggers'}
    {#if structure.view}
      <p class="muted">{t('ops.view_no_triggers')}</p>
    {:else}
      <TriggerList {db} {table} {onchanged} />
    {/if}
  {:else}
  <div class="actions-bar">
    {#if structure.view && structure.kind !== 'm'}
      <button class="btn" type="button" onclick={() => (form = { kind: 'view' })} data-testid="view-edit">{t('view.edit')}</button>
    {/if}
    {#if structure.options}
      <span class="muted opts">{optionsLine}</span>
    {/if}
  </div>

  <div class="section-head">
    <h2>{t('structure.columns')}</h2>
    {#if editable}
      <button class="btn" type="button" onclick={() => (form = { kind: 'add-column' })} data-testid="column-add">{t('structure.add_column')}</button>
    {/if}
  </div>
  <div class="wrap">
    <table class="list">
      <thead>
        <tr>
          <th>{t('structure.name')}</th>
          <th>{t('structure.type')}</th>
          <th>{t('structure.null')}</th>
          <th>{t('structure.default')}</th>
          <th>{t('structure.extra')}</th>
          <th>{t('structure.collation')}</th>
          <th>{t('structure.comment')}</th>
          {#if editable}<th></th>{/if}
        </tr>
      </thead>
      <tbody>
        {#each structure.columns as c, i (c.name)}
          <tr data-testid="structure-column">
            <td class="name">{c.name}{#if structure.key?.includes(c.name)}<span class="badge">{t('rows.key_badge')}</span>{/if}</td>
            <td class="mono">{c.type}</td>
            <td>{c.nullable ? t('structure.yes') : t('structure.no')}</td>
            <td class="mono">{#if c.default === null}<span class="muted">{c.nullable ? 'NULL' : ''}</span>{:else}{c.default}{/if}</td>
            <td class="mono">{c.generated && c.expression ? `${c.extra} (${c.expression})` : c.extra}</td>
            <td class="muted">{c.collation}</td>
            <td>{c.comment}</td>
            {#if editable}
              <td class="row-actions">
                <button type="button" title={t('structure.edit')} aria-label={t('structure.edit_column', { name: c.name })} onclick={() => (form = { kind: 'edit-column', index: i })} data-testid="column-edit">
                  <svg class="icon" viewBox="0 0 16 16" aria-hidden="true"><path d="M11 2.5l2.5 2.5L6 12.5H3.5V10z" /></svg>
                </button>
                {#if !nav.postgres}
                <button type="button" title={t('structure.move_up')} aria-label={t('structure.move_up')} disabled={i === 0} onclick={() => move(i, -1)} data-testid="column-up">
                  <svg class="icon" viewBox="0 0 16 16" aria-hidden="true"><path d="M4 10l4-4 4 4" /></svg>
                </button>
                <button type="button" title={t('structure.move_down')} aria-label={t('structure.move_down')} disabled={i === names.length - 1} onclick={() => move(i, 1)} data-testid="column-down">
                  <svg class="icon" viewBox="0 0 16 16" aria-hidden="true"><path d="M4 6l4 4 4-4" /></svg>
                </button>
                {/if}
                <button type="button" title={t('structure.drop')} aria-label={t('structure.drop_column', { name: c.name })} disabled={names.length === 1} onclick={() => dropColumn(c.name)} data-testid="column-drop">
                  <svg class="icon" viewBox="0 0 16 16" aria-hidden="true"><path d="M3 4.5h10M6.5 4.5V3h3v1.5M4.5 4.5l.5 9h6l.5-9" /></svg>
                </button>
              </td>
            {/if}
          </tr>
        {/each}
      </tbody>
    </table>
  </div>

  <div class="section-head">
    <h2>{t('structure.indexes')}</h2>
    {#if editable}<button class="btn" type="button" onclick={() => (form = { kind: 'index' })} data-testid="index-add">{t('structure.add_index')}</button>{/if}
  </div>
  {#if structure.indexes.length}
    <div class="wrap">
      <table class="list">
        <thead><tr><th>{t('structure.name')}</th><th>{t('structure.columns')}</th><th>{t('structure.kind')}</th>{#if editable}<th></th>{/if}</tr></thead>
        <tbody>
          {#each structure.indexes as ix (ix.name)}
            <tr data-testid="structure-index">
              <td class="name">{ix.name}</td>
              <td class="mono">{ix.columns.join(', ')}</td>
              <td>{ix.primary ? t('structure.primary') : ix.unique ? t('structure.unique') : ix.type}</td>
              {#if editable}
                <td class="row-actions">
                  <button type="button" title={t('structure.drop')} aria-label={t('structure.drop_index', { name: ix.name })} onclick={() => dropIndex(ix.name)} data-testid="index-drop">
                    <svg class="icon" viewBox="0 0 16 16" aria-hidden="true"><path d="M3 4.5h10M6.5 4.5V3h3v1.5M4.5 4.5l.5 9h6l.5-9" /></svg>
                  </button>
                </td>
              {/if}
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {:else}
    <p class="muted">{t('structure.none')}</p>
  {/if}

  <div class="section-head">
    <h2>{t('structure.foreign_keys')}</h2>
    {#if editable}<button class="btn" type="button" onclick={() => (form = { kind: 'fk' })} data-testid="fk-add">{t('structure.add_foreign_key')}</button>{/if}
  </div>
  {#if structure.foreignKeys.length}
    <div class="wrap">
      <table class="list">
        <thead><tr><th>{t('structure.name')}</th><th>{t('structure.columns')}</th><th>{t('structure.references')}</th>{#if editable}<th></th>{/if}</tr></thead>
        <tbody>
          {#each structure.foreignKeys as fk (fk.name)}
            <tr data-testid="structure-fk">
              <td class="name">{fk.name}</td>
              <td class="mono">{fk.columns.join(', ')}</td>
              <td class="mono">{fk.refSchema}.{fk.refTable} ({fk.refColumns.join(', ')})</td>
              {#if editable}
                <td class="row-actions">
                  <button type="button" title={t('structure.drop')} aria-label={t('structure.drop_foreign_key', { name: fk.name })} onclick={() => dropForeignKey(fk.name)} data-testid="fk-drop">
                    <svg class="icon" viewBox="0 0 16 16" aria-hidden="true"><path d="M3 4.5h10M6.5 4.5V3h3v1.5M4.5 4.5l.5 9h6l.5-9" /></svg>
                  </button>
                </td>
              {/if}
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {:else}
    <p class="muted">{t('structure.none')}</p>
  {/if}

  {#if !structure.view && !nav.postgres}
    <PartitionsPanel {db} {table} columns={names} {editable} />
  {/if}
  {/if}
</div>

{#if form?.kind === 'add-column'}
  <ColumnForm title={t('structure.add_column')} initial={emptyColumn(nav.postgres)} others={names} onsave={saveColumn(null)} onclose={() => (form = null)} />
{:else if form?.kind === 'edit-column' && structure.definitions}
  <ColumnForm
    title={t('structure.edit_column', { name: names[form.index] })}
    initial={structure.definitions[form.index]}
    others={names.filter((_, i) => form?.kind === 'edit-column' && i !== form.index)}
    position={{}}
    onsave={saveColumn(form.index)}
    onclose={() => (form = null)}
  />
{:else if form?.kind === 'index'}
  <IndexForm columns={names} hasPrimary={structure.indexes.some((i) => i.primary)} onsave={saveIndex} onclose={() => (form = null)} />
{:else if form?.kind === 'fk'}
  <ForeignKeyForm {db} columns={names} onsave={saveForeignKey} onclose={() => (form = null)} />
{:else if form?.kind === 'options' && structure.options}
  <TableOptionsForm initial={structure.options} onsave={saveOptions} onclose={() => (form = null)} />
{:else if form?.kind === 'rename' || form?.kind === 'copy'}
  {@const mode = form.kind}
  <MoveTableForm {mode} {db} {table} {schema} onsave={(r) => saveMove(mode, r)} onclose={() => (form = null)} />
{:else if form?.kind === 'view'}
  <ViewForm {db} view={table} {schema} onclose={() => (form = null)} onsaved={() => ((form = null), onchanged())} />
{/if}

<style>
  .structure h2 {
    margin-block: var(--space-4) var(--space-2);
    font-size: 1rem;
  }
  .section-head {
    display: flex;
    gap: var(--space-3);
    align-items: center;
    justify-content: space-between;
    margin-block: var(--space-4) var(--space-2);
  }
  .section-head h2 {
    margin: 0;
  }
  .operations {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(16rem, 1fr));
    gap: var(--space-3);
  }
  .panel {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: var(--space-2);
    padding: 1.35rem 1.5rem;
    background: var(--color-surface-raised);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-soft);
  }
  .operations h2 {
    margin: 0;
    font-size: 1rem;
  }
  .panel p {
    margin: 0;
  }
  .row {
    display: flex;
    gap: var(--space-2);
  }
  .actions-bar {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2);
    align-items: center;
  }
  .opts {
    margin-inline-start: auto;
    font-size: 0.85rem;
  }
  .wrap {
    overflow-x: auto;
    background: var(--color-surface-raised);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-soft);
  }
  .name {
    font-weight: 600;
  }
  .mono {
    font-family: var(--font-mono);
    font-size: 0.85rem;
  }
  .badge {
    margin-inline-start: 0.4rem;
    padding-inline: 0.3rem;
    font-size: 0.7rem;
    color: var(--color-link);
    background: color-mix(in srgb, var(--color-accent) 12%, transparent);
    border-radius: 0.25rem;
  }
  .row-actions {
    white-space: nowrap;
    text-align: end;
  }
  .row-actions button {
    padding: 0.15rem;
    color: var(--color-text-muted);
    background: none;
    border: none;
    border-radius: 0.25rem;
    cursor: pointer;
  }
  .row-actions button:hover:not(:disabled) {
    color: var(--color-text);
    background: var(--color-hover);
  }
  .row-actions button:disabled {
    opacity: 0.35;
    cursor: default;
  }
</style>
