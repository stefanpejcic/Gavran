<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { i18n } from './lib/locale.svelte';
  import { meta } from './lib/meta.svelte';
  import { nav } from './lib/nav.svelte';
  import { PG_TYPE_SUGGESTIONS, takesCollation, takesOnUpdate, TYPE_SUGGESTIONS, type ColumnDef, type Position } from './lib/ddl';
  import Modal from './Modal.svelte';

  let {
    title,
    initial,
    others = [],
    position: initialPosition,
    showPosition = true,
    onsave,
    onclose,
  }: {
    title: string;
    initial: ColumnDef;
    // the other columns, in order, for placing this one
    others?: string[];
    position?: Position;
    showPosition?: boolean;
    onsave: (c: ColumnDef, p: Position) => Promise<void>;
    onclose: () => void;
  } = $props();

  const t = $derived(i18n.t);
  // a value no column name can have
  const FIRST = '\u0000first';
  // svelte-ignore state_referenced_locally
  let c = $state<ColumnDef>(structuredClone($state.snapshot(initial)));
  // svelte-ignore state_referenced_locally
  let defaultKind = $state<string>(initial.default?.kind ?? 'none');
  // svelte-ignore state_referenced_locally
  let defaultValue = $state(initial.default?.value ?? '');
  // svelte-ignore state_referenced_locally
  let isGenerated = $state(!!initial.generated);
  // svelte-ignore state_referenced_locally
  let place = $state(initialPosition?.first ? FIRST : (initialPosition?.after ?? ''));
  let error = $state<unknown>(null);

  // PostgreSQL has no column order, no ON UPDATE and only stored generated columns; collations stay as they are
  const pg = $derived(nav.postgres);
  const suggestions = $derived(pg ? PG_TYPE_SUGGESTIONS : TYPE_SUGGESTIONS);
  if (!nav.postgres) void meta.loadCollations().catch(() => {});

  async function save() {
    error = null;
    const out: ColumnDef = {
      ...c,
      name: c.name.trim(),
      type: c.type.trim(),
      default: isGenerated || defaultKind === 'none' ? null : { kind: defaultKind as 'null' | 'value' | 'expression', value: defaultValue },
      generated: isGenerated ? { expression: c.generated?.expression ?? '', stored: pg || (c.generated?.stored ?? false) } : null,
      collation: pg || takesCollation(c.type) ? c.collation : '',
      onUpdateNow: !pg && takesOnUpdate(c.type) && c.onUpdateNow,
      autoIncrement: !isGenerated && c.autoIncrement,
    };
    const pos: Position = place === FIRST ? { first: true } : place ? { after: place } : {};
    try {
      await onsave(out, pos);
    } catch (e) {
      error = e;
    }
  }

  function toggleGenerated() {
    if (isGenerated && !c.generated) c.generated = { expression: '', stored: false };
  }
</script>

<Modal {title} submit={t('rows.save')} onsubmit={save} {onclose} {error} testid="column-form">
  <div class="form-row">
    <label class="form-field">
      <span>{t('structure.name')}</span>
      <!-- svelte-ignore a11y_autofocus -->
      <input class="input" bind:value={c.name} required maxlength="64" autofocus data-testid="column-name" />
    </label>
    <label class="form-field">
      <span>{t('structure.type')}</span>
      <input class="input" bind:value={c.type} required list="type-suggestions" spellcheck="false" data-testid="column-type" />
      <datalist id="type-suggestions">
        {#each suggestions as s (s)}<option value={s}></option>{/each}
      </datalist>
    </label>
  </div>
  <div class="form-row">
    <label class="form-check"><input type="checkbox" bind:checked={c.nullable} data-testid="column-nullable" /> {t('structure.nullable')}</label>
    <label class="form-check">
      <input type="checkbox" bind:checked={c.autoIncrement} disabled={isGenerated} data-testid="column-ai" />
      {pg ? t('structure.identity') : t('structure.auto_increment')}
    </label>
    <label class="form-check">
      <input type="checkbox" bind:checked={isGenerated} onchange={toggleGenerated} data-testid="column-generated" />
      {t('structure.generated')}
    </label>
  </div>
  {#if isGenerated && c.generated}
    <div class="form-row">
      <label class="form-field">
        <span>{t('structure.expression')}</span>
        <input class="input mono" bind:value={c.generated.expression} required spellcheck="false" data-testid="column-expression" />
      </label>
      {#if !pg}<label class="form-check"><input type="checkbox" bind:checked={c.generated.stored} /> {t('structure.stored')}</label>{/if}
    </div>
  {:else}
    <div class="form-row">
      <label class="form-field">
        <span>{t('structure.default')}</span>
        <select class="input" bind:value={defaultKind} data-testid="column-default-kind">
          <option value="none">{t('structure.default_none')}</option>
          <option value="null">{t('cell.null')}</option>
          <option value="value">{t('structure.default_value')}</option>
          <option value="expression">{t('structure.default_expression')}</option>
        </select>
      </label>
      {#if defaultKind === 'value' || defaultKind === 'expression'}
        <label class="form-field">
          <span>{defaultKind === 'value' ? t('structure.default_value') : t('structure.default_expression')}</span>
          <input
            class="input"
            class:mono={defaultKind === 'expression'}
            bind:value={defaultValue}
            placeholder={defaultKind === 'expression' ? 'CURRENT_TIMESTAMP' : ''}
            data-testid="column-default-value"
          />
        </label>
      {/if}
    </div>
    {#if !pg && takesOnUpdate(c.type)}
      <label class="form-check"><input type="checkbox" bind:checked={c.onUpdateNow} /> {t('structure.on_update_now')}</label>
    {/if}
  {/if}
  {#if !pg && takesCollation(c.type)}
    <label class="form-field">
      <span>{t('structure.collation')}</span>
      <select class="input" bind:value={c.collation} data-testid="column-collation">
        <option value="">{t('structure.collation_table')}</option>
        {#each meta.collations as co (co.name)}<option value={co.name}>{co.name}</option>{/each}
      </select>
    </label>
  {/if}
  <label class="form-field">
    <span>{t('structure.comment')}</span>
    <input class="input" bind:value={c.comment} maxlength="1024" data-testid="column-comment" />
  </label>
  {#if showPosition && !pg}
    <label class="form-field">
      <span>{t('structure.position')}</span>
      <select class="input" bind:value={place} data-testid="column-position">
        <option value="">{initialPosition ? t('structure.position_keep') : t('structure.position_last')}</option>
        <option value={FIRST}>{t('structure.position_first')}</option>
        {#each others as o (o)}<option value={o}>{t('structure.position_after', { column: o })}</option>{/each}
      </select>
    </label>
  {/if}
</Modal>

<style>
  .mono {
    font-family: var(--font-mono);
  }
</style>
