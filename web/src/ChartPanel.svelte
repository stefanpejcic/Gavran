<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { i18n } from './lib/locale.svelte';
  import type { Cell } from './lib/cells';
  import { type ChartKind, type ChartSpec, MAX_SERIES, barPath, chartData, chartSVG, formatTick, geometry, numericColumns, shorten } from './lib/chart';

  let { columns, rows, spec: initial }: { columns: { name: string; type: string }[]; rows: Cell[][]; spec: ChartSpec } = $props();

  const t = $derived(i18n.t);
  const HEIGHT = 320;
  const KINDS: ChartKind[] = ['bar', 'line'];
  // svelte-ignore state_referenced_locally
  let spec = $state<ChartSpec>({ ...initial, ys: [...initial.ys] });
  let width = $state(640);
  let hover = $state<number | null>(null);
  const nums = $derived(numericColumns(columns, rows));
  const data = $derived(chartData(columns, rows, spec));
  const legend = $derived(data.series.length > 1);
  const g = $derived(geometry(data, spec.kind, Math.max(320, width), HEIGHT));
  const fmt = (v: number | null) => (v === null ? 'NULL' : formatTick(v, i18n.locale));

  function setX(i: number) {
    spec = { ...spec, x: i, ys: spec.ys.filter((y) => y !== i) };
  }

  function toggleY(i: number, on: boolean) {
    spec = { ...spec, ys: on ? [...spec.ys, i].sort((a, b) => a - b) : spec.ys.filter((y) => y !== i) };
  }

  function key(e: KeyboardEvent) {
    const n = data.labels.length;
    if (!n) return;
    if (e.key === 'ArrowRight') hover = hover === null ? 0 : Math.min(n - 1, hover + 1);
    else if (e.key === 'ArrowLeft') hover = hover === null ? n - 1 : Math.max(0, hover - 1);
    else if (e.key === 'Escape') hover = null;
    else return;
    e.preventDefault();
  }

  function exportSVG() {
    const css = getComputedStyle(document.documentElement);
    const v = (n: string) => css.getPropertyValue(n).trim();
    const svg = chartSVG(
      data,
      spec.kind,
      Math.max(320, width),
      HEIGHT + (legend ? 24 : 0),
      { bg: v('--color-bg'), text: v('--color-text'), muted: v('--color-text-muted'), grid: v('--color-border'), series: Array.from({ length: MAX_SERIES }, (_, i) => v(`--color-series-${i + 1}`)) },
      i18n.locale,
    );
    const url = URL.createObjectURL(new Blob([svg], { type: 'image/svg+xml' }));
    const a = document.createElement('a');
    a.href = url;
    a.download = 'chart.svg';
    a.click();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  }
</script>

<div class="chart" data-testid="chart-panel">
  <div class="controls">
    <label>
      <span>{t('chart.kind')}</span>
      <select class="input" bind:value={spec.kind} data-testid="chart-kind">
        {#each KINDS as k (k)}<option value={k}>{t(`chart.kind_${k}`)}</option>{/each}
      </select>
    </label>
    <label>
      <span>{t('chart.labels')}</span>
      <select class="input" value={spec.x} onchange={(e) => setX(Number(e.currentTarget.value))} data-testid="chart-x">
        {#each columns as c, i (i)}<option value={i}>{c.name}</option>{/each}
      </select>
    </label>
    <fieldset>
      <legend>{t('chart.values')}</legend>
      {#each nums.filter((i) => i !== spec.x) as i (i)}
        <label class="check">
          <input
            type="checkbox"
            checked={spec.ys.includes(i)}
            disabled={!spec.ys.includes(i) && spec.ys.length >= MAX_SERIES}
            onchange={(e) => toggleY(i, e.currentTarget.checked)}
            data-testid="chart-y-{columns[i].name}"
          />
          {columns[i].name}
        </label>
      {/each}
    </fieldset>
    <button class="btn" type="button" disabled={!data.series.length} onclick={exportSVG} data-testid="chart-export">{t('chart.export')}</button>
  </div>

  {#if !data.series.length}
    <p class="muted">{t('chart.pick_values')}</p>
  {:else}
    {#if legend}
      <ul class="legend" data-testid="chart-legend">
        {#each data.series as s, i (s.name + i)}<li><span class="swatch s{i + 1}"></span>{s.name}</li>{/each}
      </ul>
    {/if}
    <div class="plot" bind:clientWidth={width}>
      <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
      <svg
        width={Math.max(320, width)}
        height={HEIGHT}
        role="application"
        aria-label={t('chart.aria', { values: data.series.map((s) => s.name).join(', '), labels: columns[spec.x].name })}
        tabindex="0"
        onkeydown={key}
        onpointerleave={() => (hover = null)}
        data-testid="chart-svg"
      >
        {#each g.ticks as tick (tick)}
          <line class="grid" class:zero={tick === 0} x1={g.plot.left} x2={g.plot.right} y1={g.y(tick)} y2={g.y(tick)} />
          <text class="axis" x={g.plot.left - 6} y={g.y(tick) + 4} text-anchor="end">{formatTick(tick, i18n.locale)}</text>
        {/each}
        {#each g.shown as i (i)}
          <text class="axis" x={g.xs[i]} y={g.plot.bottom + 16} text-anchor="middle">{shorten(data.labels[i])}</text>
        {/each}
        {#if hover !== null}
          <line class="crosshair" x1={g.xs[hover]} x2={g.xs[hover]} y1={g.plot.top} y2={g.plot.bottom} />
        {/if}
        {#each g.bars as b (b.series + ':' + b.index)}
          {#if b.h > 0}<path class="bar s{b.series + 1}" class:dim={hover !== null && hover !== b.index} d={barPath(b)} data-testid="chart-bar" />{/if}
        {/each}
        {#each g.lines as l (l.series)}
          <path class="line s{l.series + 1}" d={l.d} data-testid="chart-line" />
        {/each}
        {#if hover !== null && spec.kind === 'line'}
          {#each data.series as s, si (si)}
            {#if s.values[hover] !== null}<circle class="dot s{si + 1}" cx={g.xs[hover]} cy={g.y(s.values[hover]!)} r="4" />{/if}
          {/each}
        {/if}
        {#each g.xs as cx, i (i)}
          <rect class="hit" x={cx - g.band / 2} y={g.plot.top} width={g.band} height={g.plot.bottom - g.plot.top} onpointerenter={() => (hover = i)} role="presentation" />
        {/each}
      </svg>
      {#if hover !== null}
        <div class="tip" style:inset-inline-start="{Math.min(g.xs[hover] + 12, Math.max(320, width) - 200)}px" data-testid="chart-tooltip">
          <strong>{data.labels[hover]}</strong>
          {#each data.series as s, si (si)}
            <span><i class="swatch s{si + 1}"></i>{s.name}: <b>{fmt(s.values[hover])}</b></span>
          {/each}
        </div>
      {/if}
    </div>
    {#if data.dropped}<p class="muted">{t('chart.dropped', { count: data.dropped })}</p>{/if}
  {/if}
</div>

<style>
  .chart {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    padding: var(--space-2) var(--space-3);
  }
  .controls {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    gap: var(--space-3);
  }
  .controls label:not(.check) {
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
    font-size: 0.85rem;
  }
  fieldset {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-1) var(--space-3);
    border: 0;
    padding: 0;
    margin: 0;
    font-size: 0.85rem;
  }
  fieldset legend {
    padding: 0;
    margin-block-end: var(--space-1);
  }
  .check {
    display: inline-flex;
    align-items: center;
    gap: var(--space-1);
  }
  .legend {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-1) var(--space-3);
    list-style: none;
    margin: 0;
    padding: 0;
    font-size: 0.85rem;
  }
  .legend li {
    display: inline-flex;
    align-items: center;
    gap: var(--space-1);
  }
  .swatch {
    display: inline-block;
    inline-size: 10px;
    block-size: 10px;
    border-radius: 2px;
    background: var(--c);
  }
  .plot {
    position: relative;
  }
  svg {
    display: block;
    font-size: 11px;
  }
  svg:focus-visible {
    outline: 2px solid var(--color-focus);
    outline-offset: 2px;
  }
  .grid {
    stroke: var(--color-border);
    stroke-dasharray: 2 3;
  }
  .grid.zero {
    stroke-dasharray: none;
    stroke: var(--color-text-muted);
  }
  .axis {
    fill: var(--color-text-muted);
  }
  .crosshair {
    stroke: var(--color-text-muted);
    stroke-dasharray: 3 3;
  }
  .bar {
    fill: var(--c);
  }
  .bar.dim {
    opacity: 0.45;
  }
  .line {
    fill: none;
    stroke: var(--c);
    stroke-width: 2;
    stroke-linejoin: round;
    stroke-linecap: round;
  }
  .dot {
    fill: var(--c);
    stroke: var(--color-bg);
    stroke-width: 2;
  }
  .hit {
    fill: transparent;
  }
  .tip {
    position: absolute;
    inset-block-start: var(--space-2);
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-inline-size: 140px;
    max-inline-size: 240px;
    padding: var(--space-2);
    background: var(--color-surface-raised);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-soft);
    box-shadow: var(--shadow);
    font-size: 0.8rem;
    pointer-events: none;
    overflow-wrap: anywhere;
  }
  .tip span {
    display: flex;
    align-items: center;
    gap: var(--space-1);
  }
  .s1 { --c: var(--color-series-1); }
  .s2 { --c: var(--color-series-2); }
  .s3 { --c: var(--color-series-3); }
  .s4 { --c: var(--color-series-4); }
  .s5 { --c: var(--color-series-5); }
  .s6 { --c: var(--color-series-6); }
  .s7 { --c: var(--color-series-7); }
  .s8 { --c: var(--color-series-8); }
</style>
