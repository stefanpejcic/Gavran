<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { i18n } from './lib/locale.svelte';
  import { notice } from './lib/notice.svelte';
  import { router } from './lib/router.svelte';
  import { href } from './lib/route';
  import { session } from './lib/session.svelte';
  import { errorMessage } from './lib/errors';
  import { api } from './lib/api';
  import { type Diagram, type Point, HEAD, ROW, edges, extent, layout, loadPositions, savePositions, toSVG } from './lib/diagram';

  let { db }: { db: string } = $props();

  const t = $derived(i18n.t);
  const server = $derived(session.info?.server ?? '');
  let diagram = $state<Diagram | null>(null);
  let saved = $state<Record<string, Point>>({});
  const boxes = $derived(diagram ? layout(diagram, saved) : {});
  const lines = $derived(diagram ? edges(diagram, boxes) : []);
  const size = $derived(extent(boxes));
  let drag: { name: string; x: number; y: number; px: number; py: number } | null = null;

  $effect(() => {
    saved = loadPositions(server, db);
    api<Diagram>('GET', `/api/databases/${encodeURIComponent(db)}/diagram`)
      .then((d) => (diagram = d))
      .catch((err) => notice.show({ kind: 'error', text: errorMessage(t, err) }));
  });

  function move(name: string, x: number, y: number) {
    saved = { ...saved, [name]: { x: Math.max(0, Math.round(x)), y: Math.max(0, Math.round(y)) } };
  }

  function down(e: PointerEvent, name: string) {
    if (e.button !== 0) return;
    const b = boxes[name];
    drag = { name, x: b.x, y: b.y, px: e.clientX, py: e.clientY };
    (e.currentTarget as Element).setPointerCapture(e.pointerId);
    e.preventDefault();
  }

  function pointermove(e: PointerEvent) {
    if (drag) move(drag.name, drag.x + e.clientX - drag.px, drag.y + e.clientY - drag.py);
  }

  function up() {
    if (!drag) return;
    drag = null;
    savePositions(server, db, saved);
  }

  function key(e: KeyboardEvent, name: string) {
    const step = e.shiftKey ? 50 : 10;
    const d = { ArrowLeft: [-step, 0], ArrowRight: [step, 0], ArrowUp: [0, -step], ArrowDown: [0, step] }[e.key];
    if (!d) return;
    e.preventDefault();
    move(name, boxes[name].x + d[0], boxes[name].y + d[1]);
    savePositions(server, db, saved);
  }

  function reset() {
    saved = {};
    savePositions(server, db, {});
  }

  function exportSVG() {
    if (!diagram) return;
    const css = getComputedStyle(document.documentElement);
    const v = (n: string) => css.getPropertyValue(n).trim();
    const svg = toSVG(diagram, boxes, {
      bg: v('--color-bg'),
      surface: v('--color-surface-raised'),
      border: v('--color-border'),
      text: v('--color-text'),
      muted: v('--color-text-muted'),
      accent: v('--color-accent'),
    });
    const url = URL.createObjectURL(new Blob([svg], { type: 'image/svg+xml' }));
    const a = document.createElement('a');
    a.href = url;
    a.download = `${db}.svg`;
    a.click();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  }

  function open(e: MouseEvent, table: string) {
    e.preventDefault();
    router.go({ db, table });
  }
</script>

<section class="view" data-testid="designer-view">
  <div class="head">
    <div>
      <h1 class="page-title">{t('designer.title', { name: db })}</h1>
      <p class="muted">{t('designer.hint')}</p>
    </div>
    <div class="head-actions">
      <button class="btn" type="button" onclick={() => router.go({ db })}>{t('designer.back')}</button>
      <button class="btn" type="button" onclick={reset} data-testid="designer-reset">{t('designer.reset')}</button>
      <button class="btn btn-primary" type="button" disabled={!diagram} onclick={exportSVG} data-testid="designer-export">{t('designer.export')}</button>
    </div>
  </div>

  {#if diagram && !diagram.tables.length}
    <p class="muted">{t('db.no_tables')}</p>
  {:else if diagram}
    <div class="canvas">
      <svg
        width={size.w}
        height={size.h}
        role="img"
        aria-label={t('designer.title', { name: db })}
        data-testid="designer-canvas"
        onpointermove={pointermove}
        onpointerup={up}
        onpointercancel={up}
      >
        {#each lines as l (l.fk.table + '\u0000' + l.fk.name)}
          <path class="link" d={l.path} data-testid="designer-link"><title>{l.fk.name}: {l.fk.table} → {l.fk.refTable}</title></path>
        {/each}
        {#each diagram.tables as tb (tb.name)}
          {@const b = boxes[tb.name]}
          <g
            class="box"
            class:view-box={tb.view}
            transform="translate({b.x} {b.y})"
            data-table={tb.name}
            data-testid="designer-table"
            role="button"
            aria-label={t('designer.move', { name: tb.name })}
            tabindex="0"
            onkeydown={(e) => key(e, tb.name)}
          >
            <rect class="frame" width={b.w} height={b.h} rx="6" />
            <!-- svelte-ignore a11y_no_static_element_interactions -->
            <g class="grip" onpointerdown={(e) => down(e, tb.name)} data-testid="designer-table-head">
              <rect class="bar" width={b.w} height={HEAD} rx="6" />
              <text class="name" x="10" y={HEAD / 2 + 4}>{tb.name}</text>
            </g>
            <a
              href={href({ db, table: tb.name })}
              onclick={(e) => open(e, tb.name)}
              data-testid="designer-table-open"
              aria-label={t('designer.open', { name: tb.name })}
            >
              <rect class="open" x={b.w - 26} y="5" width="20" height="20" rx="4" />
              <path class="open-icon" d="M{b.w - 20} {19} l8 -8 m-5 0 h5 v5" />
            </a>
            <line class="rule" x1="0" y1={HEAD} x2={b.w} y2={HEAD} />
            {#each tb.columns as c, i (c.name)}
              <text class="col" class:pk={c.key === 'PRI'} x="10" y={HEAD + i * ROW + ROW / 2 + 4}>{c.name}</text>
              <text class="type" x={b.w - 10} y={HEAD + i * ROW + ROW / 2 + 4} text-anchor="end">{c.type}{c.nullable ? '?' : ''}</text>
            {/each}
          </g>
        {/each}
      </svg>
    </div>
  {/if}
</section>

<style>
  .view {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
    min-block-size: 0;
  }
  .head {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    align-items: flex-start;
    gap: var(--space-3);
  }
  .head-actions {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2);
  }
  .canvas {
    overflow: auto;
    max-block-size: calc(100vh - var(--header-height) - 9rem);
    background: var(--color-bg);
    border: 1px solid var(--color-border);
    border-radius: var(--radius);
  }
  svg {
    display: block;
    font-family: var(--font-mono);
    font-size: 12px;
  }
  .link {
    fill: none;
    stroke: var(--color-accent);
    stroke-width: 1.5;
  }
  .frame {
    fill: var(--color-surface-raised);
    stroke: var(--color-border);
  }
  .view-box .frame {
    stroke-dasharray: 4 3;
  }
  .box:focus-visible {
    outline: none;
  }
  .box:focus-visible .frame {
    stroke: var(--color-focus);
    stroke-width: 2;
  }
  .grip {
    cursor: grab;
    touch-action: none;
  }
  .bar {
    fill: var(--color-surface);
  }
  .name {
    fill: var(--color-text);
    font-weight: 600;
    user-select: none;
  }
  .open {
    fill: transparent;
  }
  a:hover .open,
  a:focus-visible .open {
    fill: var(--color-hover);
  }
  .open-icon {
    fill: none;
    stroke: var(--color-link);
    stroke-width: 1.5;
  }
  .rule {
    stroke: var(--color-border);
  }
  .col {
    fill: var(--color-text);
  }
  .col.pk {
    font-weight: 700;
  }
  .type {
    fill: var(--color-text-muted);
  }
</style>
