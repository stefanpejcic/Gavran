<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { applyDDL } from './lib/ddl';
  import { i18n } from './lib/locale.svelte';
  import Modal from './Modal.svelte';

  let { db, mode, onclose, ondone }: { db: string; mode: 'copy' | 'rename'; onclose: () => void; ondone: (name: string) => void } = $props();

  const t = $derived(i18n.t);
  // svelte-ignore state_referenced_locally
  let name = $state(mode === 'copy' ? `${db}_copy` : db);
  let data = $state(true);
  let error = $state<unknown>(null);

  async function save() {
    error = null;
    const target = name.trim();
    try {
      const ran = await applyDDL(
        `/api/databases/${encodeURIComponent(db)}/copy`,
        { name: target, data: mode === 'rename' || data, rename: mode === 'rename' },
        {
          title: mode === 'rename' ? t('db.rename_title', { name: db }) : t('db.copy_title', { name: db }),
          text: mode === 'rename' ? t('db.rename_text') : undefined,
          confirm: mode === 'rename' ? t('structure.rename') : t('structure.copy'),
          danger: mode === 'rename',
        },
        mode === 'rename' ? t('db.renamed', { name: target }) : t('db.copied', { name: target }),
      );
      if (ran !== null) ondone(target);
    } catch (e) {
      error = e;
    }
  }
</script>

<Modal
  title={mode === 'rename' ? t('db.rename_title', { name: db }) : t('db.copy_title', { name: db })}
  submit={mode === 'rename' ? t('structure.rename') : t('structure.copy')}
  onsubmit={save}
  {onclose}
  {error}
  testid="db-copy-form"
>
  <label class="form-field">
    <span>{t('structure.new_name')}</span>
    <!-- svelte-ignore a11y_autofocus -->
    <input class="input" bind:value={name} required maxlength="64" autofocus data-testid="db-copy-name" />
  </label>
  {#if mode === 'copy'}
    <label class="form-check"><input type="checkbox" bind:checked={data} data-testid="db-copy-data" /> {t('structure.copy_data')}</label>
  {/if}
  <p class="muted">{t('db.copy_note')}</p>
</Modal>
