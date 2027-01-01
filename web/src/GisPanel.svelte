<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { i18n } from './lib/locale.svelte';
  import { isBinary, isTruncated, type Cell } from './lib/cells';
  import { bounds, gisSVG, parseWKT, pathOf, projector, spatialColumns, type Shape } from './lib/wkt';

  let { columns, rows }: { columns: { name: string }[]; rows: Cell[][] } = $props();

  const t = $derived(i18n.t);
  const HEIGHT = 360;
  const PAD = 16;
  let width = $state(640);
  const spatial = $derived(spatialColumns(columns, rows));
  // svelte-ignore state_referenced_locally
  let column = $state(spatial[0] ?? 0);
  // the first other column labels each shape, usually the key
  // svelte-ignore state_referenced_locally
  let label = $state(columns.findIndex((_, i) => !spatial.includes(i)));
  let hover = $state<{ x: number; y: number; text: string } | null>(null);

  const text = (c: Cell): string => (c === null ? 'NULL' : typeof c === 'string' ? c : isBinary(c) ? `0x${c.hex}` : isTruncated(c) ? c.text : '');
  const items = $derived(
    rows
      .map((r) => ({ shapes: typeof r[column] === 'string' ? (parseWKT(r[column] as string) ?? []) : [], label: label >= 0 ? text(r[label]) : '' }))
      .filter((it) => it.shapes.length > 0),
  );
  const box = $derived(bounds(items.flatMap((i) => i.shapes)));
  // areas at the bottom and points on top, so nothing hides a point from the pointer
  const LAYER = { polygon: 0, line: 1, point: 2 };
  const drawn = $derived(items.flatMap((it) => it.shapes.map((s) => ({ s, label: it.label }))).sort((a, b) => LAYER[a.s.type] - LAYER[b.s.type]));
  const project = $derived(box ? projector(box, width, HEIGHT, PAD) : null);

  function point(s: Shape) {
    return s.type === 'point' && project ? project(s.at) : [0, 0];
  }

  function show(e: MouseEvent, text: string) {
    const r = (e.currentTarget as SVGElement).ownerSVGElement!.getBoundingClientRect();
    hover = { x: e.clientX - r.left, y: e.clientY - r.top, text };
  }

  function exportSVG() {
    const css = getComputedStyle(document.documentElement);
    const v = (n: string) => css.getPropertyValue(n).trim();
    const svg = gisSVG(items, width, HEIGHT, { fill: v('--color-series-1'), stroke: v('--color-series-1'), text: v('--color-text'), background: v('--color-bg') });
    const url = URL.createObjectURL(new Blob([svg], { type: 'image/svg+xml' }));
    const a = document.createElement('a');
    a.href = url;
    a.download = `${columns[column]?.name ?? 'map'}.svg`;
    a.click();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  }
</script>

<div class="gis" data-testid="gis">
  <div class="controls">
    <label>
      <span>{t('gis.column')}</span>
      <select class="input" bind:value={column} data-testid="gis-column">
        {#each spatial as i (i)}<option value={i}>{columns[i].name}</option>{/each}
      </select>
    </label>
    <label>
      <span>{t('gis.label')}</span>
      <select class="input" bind:value={label} data-testid="gis-label">
        <option value={-1}>–</option>
        {#each columns as c, i (i)}{#if i !== column}<option value={i}>{c.name}</option>{/if}{/each}
      </select>
    </label>
    <span class="muted">{t('gis.count', { count: items.length })}</span>
    <span class="spacer"></span>
    <button class="btn btn-small" type="button" onclick={exportSVG} disabled={!items.length} data-testid="gis-export">{t('chart.export')}</button>
  </div>
  <div class="canvas" bind:clientWidth={width}>
    {#if project}
      <svg width={width} height={HEIGHT} viewBox="0 0 {width} {HEIGHT}" role="img" aria-label={t('gis.picture', { count: items.length })} data-testid="gis-svg" onmouseleave={() => (hover = null)}>
        {#each drawn as { s, label: text }, i (i)}
          {#if s.type === 'point'}
            {@const [x, y] = point(s)}
            <!-- a wider invisible ring makes small points easy to hover -->
            <circle class="hit" cx={x} cy={y} r="10" role="presentation" onmousemove={(e) => show(e, text)} />
            <circle class="point" cx={x} cy={y} r="5" data-testid="gis-point" />
          {:else}
            <path class={s.type} d={pathOf(s, project)} role="presentation" onmousemove={(e) => show(e, text)} data-testid="gis-path" />
          {/if}
        {/each}
      </svg>
      {#if hover && hover.text}
        <div class="tip" style:inset-inline-start="{Math.min(hover.x + 12, width - 200)}px" style:inset-block-start="{hover.y + 12}px" data-testid="gis-tooltip">{hover.text}</div>
      {/if}
    {:else}
      <p class="muted">{t('gis.empty')}</p>
    {/if}
  </div>
  <p class="muted note">{t('gis.note')}</p>
</div>

<style>
  .gis {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    margin-block-end: var(--space-3);
    padding: var(--space-3);
    background: var(--color-surface-raised);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-soft);
  }
  .controls {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2) var(--space-3);
    align-items: end;
  }
  .controls label {
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
    font-size: 0.85rem;
    color: var(--color-text-muted);
  }
  .spacer {
    flex: 1;
  }
  .canvas {
    position: relative;
  }
  svg {
    display: block;
  }
  .point {
    fill: var(--color-series-1);
    stroke: var(--color-surface-raised);
    stroke-width: 2;
    pointer-events: none;
  }
  .hit {
    fill: transparent;
  }
  path {
    stroke: var(--color-series-1);
    stroke-width: 2;
    stroke-linejoin: round;
    stroke-linecap: round;
  }
  .line {
    fill: none;
  }
  .polygon {
    fill: color-mix(in srgb, var(--color-series-1) 25%, transparent);
    fill-rule: evenodd;
  }
  path:hover {
    stroke-width: 3;
  }
  .tip {
    position: absolute;
    max-inline-size: 200px;
    padding: var(--space-1) var(--space-2);
    overflow: hidden;
    font-size: 0.85rem;
    text-overflow: ellipsis;
    white-space: nowrap;
    background: var(--color-surface-raised);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-soft);
    pointer-events: none;
  }
  .muted {
    margin: 0;
    color: var(--color-text-muted);
  }
  .note {
    font-size: 0.85rem;
  }
</style>
