<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { applyDDL } from './lib/ddl';
  import { i18n } from './lib/locale.svelte';
  import { EVENT_UNITS, fromLocalInput, toLocalInput, type EventInfo } from './lib/triggers';
  import Modal from './Modal.svelte';
  import SqlField from './SqlField.svelte';

  let { db, existing = null, onclose, onsaved }: { db: string; existing?: EventInfo | null; onclose: () => void; onsaved: () => void } = $props();

  const t = $derived(i18n.t);
  const BODY_HINT = 'DELETE FROM …';
  // svelte-ignore state_referenced_locally
  const e0 = existing;
  let name = $state(e0?.name ?? '');
  let repeat = $state(e0 ? !!e0.every : true);
  let at = $state(toLocalInput(e0?.at ?? ''));
  let every = $state(e0?.every || '1');
  let unit = $state(e0?.unit || 'DAY');
  let starts = $state(toLocalInput(e0?.starts ?? ''));
  let ends = $state(toLocalInput(e0?.ends ?? ''));
  let preserve = $state(e0?.preserve ?? true);
  let enabled = $state(e0?.enabled ?? true);
  let comment = $state(e0?.comment ?? '');
  let body = $state(e0?.body ?? '');
  let error = $state<unknown>(null);

  async function save() {
    error = null;
    const def = repeat
      ? { every: String(every), unit, starts: fromLocalInput(starts), ends: fromLocalInput(ends), at: '' }
      : { at: fromLocalInput(at), every: '', unit: '', starts: '', ends: '' };
    const payload = { name: name.trim(), ...def, preserve, enabled, comment, body };
    try {
      const base = `/api/databases/${encodeURIComponent(db)}/events`;
      const path = existing ? `${base}/${encodeURIComponent(existing.name)}` : base;
      const title = existing ? t('event.edit_title', { name: existing.name }) : t('event.create_title');
      const ran = await applyDDL(path, payload, { title, confirm: t('structure.apply') }, existing ? t('event.saved') : t('event.created', { name: payload.name }));
      if (ran !== null) onsaved();
    } catch (e) {
      error = e;
    }
  }
</script>

<Modal title={existing ? t('event.edit_title', { name: existing.name }) : t('event.create_title')} submit={t('structure.apply')} onsubmit={save} {onclose} {error} wide testid="event-form">
  <label class="form-field">
    <span>{t('structure.name')}</span>
    <!-- svelte-ignore a11y_autofocus -->
    <input class="input" bind:value={name} required maxlength="64" autofocus data-testid="event-name" />
  </label>
  <fieldset class="schedule">
    <legend>{t('event.schedule')}</legend>
    <label class="form-check"><input type="radio" bind:group={repeat} value={true} data-testid="event-repeat" /> {t('event.repeat')}</label>
    <label class="form-check"><input type="radio" bind:group={repeat} value={false} data-testid="event-once" /> {t('event.once')}</label>
    {#if repeat}
      <div class="row">
        <label class="form-field">
          <span>{t('event.every')}</span>
          <input class="input" type="number" min="1" bind:value={every} required data-testid="event-every" />
        </label>
        <label class="form-field">
          <span>{t('event.unit')}</span>
          <select class="input" bind:value={unit} data-testid="event-unit">
            {#each EVENT_UNITS as u (u)}<option value={u}>{t(`event.unit_${u.toLowerCase()}`)}</option>{/each}
          </select>
        </label>
        <label class="form-field">
          <span>{t('event.starts')}</span>
          <input class="input" type="datetime-local" bind:value={starts} data-testid="event-starts" />
        </label>
        <label class="form-field">
          <span>{t('event.ends')}</span>
          <input class="input" type="datetime-local" bind:value={ends} data-testid="event-ends" />
        </label>
      </div>
    {:else}
      <label class="form-field">
        <span>{t('event.at')}</span>
        <input class="input" type="datetime-local" bind:value={at} required data-testid="event-at" />
      </label>
    {/if}
    <p class="muted hint">{t('event.server_time')}</p>
  </fieldset>
  <div class="form-field">
    <span>{t('event.body')}</span>
    <SqlField bind:value={body} {db} label={t('event.body')} placeholder={BODY_HINT} testid="event-body" onsubmit={save} />
  </div>
  <label class="form-field">
    <span>{t('structure.comment')}</span>
    <input class="input" bind:value={comment} maxlength="64" data-testid="event-comment" />
  </label>
  <label class="form-check"><input type="checkbox" bind:checked={enabled} data-testid="event-enabled" /> {t('event.enabled')}</label>
  <label class="form-check"><input type="checkbox" bind:checked={preserve} data-testid="event-preserve" /> {t('event.preserve')}</label>
</Modal>

<style>
  .schedule {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    margin: 0;
    padding: 0.75rem;
    border: 1px solid var(--color-border);
    border-radius: var(--radius);
  }
  .row {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(9rem, 1fr));
    gap: 0.75rem;
  }
  .hint {
    margin: 0;
    font-size: 0.85rem;
  }
</style>
