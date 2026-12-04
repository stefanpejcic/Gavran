<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { api, ApiError } from './lib/api';
  import { dialog } from './lib/dialog.svelte';
  import { i18n } from './lib/locale.svelte';
  import { notice } from './lib/notice.svelte';
  import { tablePath, type Column } from './lib/table';
  import Modal from './Modal.svelte';

  let {
    db,
    table,
    columns,
    onclose,
    ondone,
    schema,
  }: { db: string; table: string; columns: Column[]; onclose: () => void; ondone: () => void; schema?: string } = $props();

  const t = $derived(i18n.t);
  const texts = $derived(columns.filter((c) => ['text', 'json', 'enum', 'set'].includes(c.kind) && !c.generated));
  // svelte-ignore state_referenced_locally
  let column = $state(texts[0]?.name ?? '');
  let find = $state('');
  let replace = $state('');
  let error = $state<unknown>(null);

  async function save() {
    error = null;
    const body = { column, find, replace };
    const path = `${tablePath(db, table, schema)}/replace`;
    try {
      const preview = await api<{ sql: string; rows: number }>('POST', path, { ...body, preview: true });
      if (preview.rows === 0) {
        error = new ApiError('replace.nothing', 200);
        return;
      }
      const ok = await dialog.confirm({ title: t('replace.confirm', { count: preview.rows }), sql: preview.sql, confirm: t('replace.run'), danger: true });
      if (!ok) return;
      const res = await api<{ sql: string; rows: number }>('POST', path, body);
      notice.show({ kind: 'success', text: t('replace.done', { count: res.rows }), sql: res.sql });
      ondone();
    } catch (e) {
      error = e;
    }
  }
</script>

<Modal title={t('replace.title')} submit={t('replace.run')} onsubmit={save} {onclose} {error} testid="replace-form">
  <label class="form-field">
    <span>{t('replace.column')}</span>
    <select class="input" bind:value={column} required data-testid="replace-column">
      {#each texts as c (c.name)}<option value={c.name}>{c.name}</option>{/each}
    </select>
  </label>
  <label class="form-field">
    <span>{t('replace.find')}</span>
    <!-- svelte-ignore a11y_autofocus -->
    <input class="input" bind:value={find} required autofocus data-testid="replace-find" />
  </label>
  <label class="form-field">
    <span>{t('replace.with')}</span>
    <input class="input" bind:value={replace} data-testid="replace-with" />
  </label>
  <p class="muted">{t('replace.note')}</p>
</Modal>
