<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { api } from './lib/api';
  import { applyDDL } from './lib/ddl';
  import { errorMessage } from './lib/errors';
  import { i18n } from './lib/locale.svelte';
  import { notice } from './lib/notice.svelte';
  import type { EventInfo } from './lib/triggers';
  import EventForm from './EventForm.svelte';

  let { db }: { db: string } = $props();

  const t = $derived(i18n.t);
  let list = $state<EventInfo[] | null>(null);
  let scheduler = $state('');
  let failed = $state<unknown>(null);
  let form = $state<{ existing: EventInfo | null } | null>(null);
  const base = $derived(`/api/databases/${encodeURIComponent(db)}/events`);

  onMount(() => void load());

  async function load() {
    try {
      const res = await api<{ scheduler: string; events: EventInfo[] }>('GET', base);
      list = res.events;
      scheduler = res.scheduler;
      failed = null;
    } catch (e) {
      failed = e;
    }
  }

  function schedule(e: EventInfo): string {
    if (!e.every) return t('event.at_time', { time: e.at });
    return t('event.every_time', { n: e.every, unit: t(`event.unit_${e.unit.toLowerCase()}`) });
  }

  async function drop(e: EventInfo) {
    try {
      const ran = await applyDDL(
        `${base}/${encodeURIComponent(e.name)}/drop`,
        {},
        { title: t('event.drop_title', { name: e.name }), confirm: t('structure.drop'), danger: true },
        t('structure.dropped', { name: e.name }),
      );
      if (ran !== null) void load();
    } catch (err) {
      notice.show({ kind: 'error', text: errorMessage(t, err) });
    }
  }
</script>

<section class="objects" data-testid="events">
  <div class="section-head">
    <h2>{t('event.title')}</h2>
    <button class="btn" type="button" onclick={() => (form = { existing: null })} data-testid="event-create">{t('event.create')}</button>
  </div>
  {#if scheduler && scheduler !== 'ON' && list?.length}
    <p class="warn" data-testid="event-scheduler-off">{t('event.scheduler_off')}</p>
  {/if}
  {#if failed}
    <p class="muted">{errorMessage(t, failed)}</p>
  {:else if list && list.length === 0}
    <p class="muted" data-testid="events-empty">{t('event.none')}</p>
  {:else if list}
    <div class="scroll">
      <table class="list" data-testid="events-table">
        <thead>
          <tr>
            <th>{t('table.name')}</th>
            <th>{t('event.schedule')}</th>
            <th>{t('event.state')}</th>
            <th>{t('event.last_run')}</th>
            <th aria-label={t('routine.actions')}></th>
          </tr>
        </thead>
        <tbody>
          {#each list as e (e.name)}
            <tr data-testid="event-row">
              <td>{e.name}{#if e.comment}<span class="muted"> · {e.comment}</span>{/if}</td>
              <td>{schedule(e)}</td>
              <td>{e.enabled ? t('event.on') : t('event.off')}</td>
              <td>{e.lastExecuted || t('event.never')}</td>
              <td class="actions">
                <button class="btn" type="button" onclick={() => (form = { existing: e })} data-testid="event-edit">{t('structure.edit')}</button>
                <button class="btn btn-danger-outline" type="button" onclick={() => drop(e)} data-testid="event-drop">{t('structure.drop')}</button>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
</section>

{#if form}
  <EventForm
    {db}
    existing={form.existing}
    onclose={() => (form = null)}
    onsaved={() => {
      form = null;
      void load();
    }}
  />
{/if}

<style>
  .objects {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    margin-block-start: var(--space-4);
  }
  .section-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-2);
  }
  h2 {
    margin: 0;
    font-size: 1.1rem;
  }
  .warn {
    margin: 0;
    padding: var(--space-2) var(--space-3);
    background: var(--color-hover);
    border-inline-start: 3px solid var(--color-danger);
    border-radius: var(--radius);
  }
  .scroll {
    overflow: auto;
    background: var(--color-surface-raised);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-soft);
  }
  .actions {
    display: flex;
    gap: var(--space-1);
    justify-content: flex-end;
    white-space: nowrap;
  }
</style>
