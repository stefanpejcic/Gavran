<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { i18n } from './lib/locale.svelte';
  import { type Box, type Diagram, HEAD, ROW, boxSize, edgePath, rowY } from './lib/diagram';
  import { type QbeSpec, removeTable, toggleColumn } from './lib/qbe';

  let { diagram, spec = $bindable() }: { diagram: Diagram; spec: QbeSpec } = $props();

  const t = $derived(i18n.t);
  // room on each row for the tick on the left and the join handle on the right
  const EXTRA = 34;
  const JOIN_KINDS = [
    ['INNER', 'INNER JOIN'],
    ['LEFT', 'LEFT JOIN'],
  ];
  const byName = $derived(new Map(diagram.tables.map((x) => [x.name, x])));
  const placed = $derived(spec.tables.filter((n) => byName.has(n)));
  // the table last touched is drawn on top; the query keeps its own table order
  let front = $state<string[]>([]);
  const drawOrder = $derived([...placed].sort((a, b) => front.indexOf(a) - front.indexOf(b)));
  const boxes = $derived.by(() => {
    const out: Record<string, Box> = {};
    for (const n of placed) {
      const s = boxSize(byName.get(n)!);
      const p = spec.positions[n] ?? { x: 20, y: 20 };
      out[n] = { x: p.x, y: p.y, w: s.w + EXTRA, h: s.h };
    }
    return out;
  });
  const size = $derived.by(() => {
    let w = 640;
    let h = 240;
    for (const b of Object.values(boxes)) {
      w = Math.max(w, b.x + b.w + 40);
      h = Math.max(h, b.y + b.h + 30);
    }
    return { w, h };
  });
  const picked = $derived(new Set(spec.columns.filter((c) => c.table).map((c) => `${c.table}.${c.column}`)));
  const row = (table: string, column: string) => Math.max(0, byName.get(table)?.columns.findIndex((c) => c.name === column) ?? 0);
  // foreign keys join tables on their own, unless a join is drawn between the same two
  const drawnPairs = $derived(new Set(spec.joins.flatMap((j) => [`${j.from.table}\u0000${j.to.table}`, `${j.to.table}\u0000${j.from.table}`])));
  const fkLines = $derived(
    diagram.foreignKeys
      .filter((fk) => boxes[fk.table] && boxes[fk.refTable] && fk.table !== fk.refTable && !drawnPairs.has(`${fk.table}\u0000${fk.refTable}`))
      .map((fk) => ({ key: fk.table + '\u0000' + fk.name, d: edgePath(boxes[fk.table], row(fk.table, fk.columns[0]), boxes[fk.refTable], row(fk.refTable, fk.refColumns[0])) })),
  );
  const joinLines = $derived(
    spec.joins
      .filter((j) => boxes[j.from.table] && boxes[j.to.table])
      .map((j) => edgePath(boxes[j.from.table], row(j.from.table, j.from.column), boxes[j.to.table], row(j.to.table, j.to.column))),
  );

  let svg = $state<SVGSVGElement>();
  let moving: { name: string; x: number; y: number; px: number; py: number } | null = null;
  let linking = $state<{ table: string; column: string; x1: number; y1: number; x2: number; y2: number } | null>(null);

  let canvasWidth = $state(800);

  // a new table goes right of the last row of tables, or starts a new row when the canvas is full
  function place(name: string, at?: { x: number; y: number }) {
    if (spec.tables.includes(name)) return;
    if (!at) {
      const all = Object.values(boxes);
      const top = all.length ? Math.max(...all.map((b) => b.y)) : 20;
      const last = all.filter((b) => b.y === top);
      let x = 20;
      for (const b of last) x = Math.max(x, b.x + b.w + 40);
      const w = boxSize(byName.get(name)!).w + EXTRA;
      at = x + w <= canvasWidth || !all.length ? { x, y: top } : { x: 20, y: Math.max(...all.map((b) => b.y + b.h)) + 40 };
    }
    spec.positions[name] = at;
    spec.tables = [...spec.tables, name];
  }

  function local(e: { clientX: number; clientY: number }) {
    const r = svg!.getBoundingClientRect();
    return { x: e.clientX - r.left, y: e.clientY - r.top };
  }

  function grab(e: PointerEvent, name: string) {
    if (e.button !== 0) return;
    const b = boxes[name];
    front = [...front.filter((n) => n !== name), name];
    moving = { name, x: b.x, y: b.y, px: e.clientX, py: e.clientY };
    (e.currentTarget as Element).setPointerCapture(e.pointerId);
    e.preventDefault();
  }

  function startLink(e: PointerEvent, table: string, column: string) {
    if (e.button !== 0) return;
    e.stopPropagation();
    e.preventDefault();
    const b = boxes[table];
    const y = rowY(b, row(table, column));
    linking = { table, column, x1: b.x + b.w - 9, y1: y, x2: b.x + b.w - 9, y2: y };
    (e.currentTarget as Element).setPointerCapture(e.pointerId);
  }

  function pointermove(e: PointerEvent) {
    if (moving) {
      spec.positions[moving.name] = { x: Math.max(0, Math.round(moving.x + e.clientX - moving.px)), y: Math.max(0, Math.round(moving.y + e.clientY - moving.py)) };
    } else if (linking) {
      const p = local(e);
      linking = { ...linking, x2: p.x, y2: p.y };
    }
  }

  function pointerup(e: PointerEvent) {
    moving = null;
    if (!linking) return;
    const target = document.elementFromPoint(e.clientX, e.clientY)?.closest<SVGElement>('[data-col]');
    const [table, column] = target ? (JSON.parse(target.dataset.key!) as [string, string]) : ['', ''];
    if (table && table !== linking.table) {
      spec.joins = [...spec.joins, { from: { table: linking.table, column: linking.column }, to: { table, column }, kind: 'INNER' }];
    }
    linking = null;
  }

  function nudge(e: KeyboardEvent, name: string) {
    const step = e.shiftKey ? 50 : 10;
    const d = { ArrowLeft: [-step, 0], ArrowRight: [step, 0], ArrowUp: [0, -step], ArrowDown: [0, step] }[e.key];
    if (!d) return;
    e.preventDefault();
    const b = boxes[name];
    spec.positions[name] = { x: Math.max(0, b.x + d[0]), y: Math.max(0, b.y + d[1]) };
  }

  function toggleKey(e: KeyboardEvent, table: string, column: string) {
    if (e.key !== 'Enter' && e.key !== ' ') return;
    e.preventDefault();
    toggleColumn(spec, table, column);
  }

  function drop(e: DragEvent) {
    const name = e.dataTransfer?.getData('application/x-gavran-table');
    if (!name || !byName.has(name)) return;
    e.preventDefault();
    const p = local(e);
    place(name, { x: Math.max(0, Math.round(p.x - 40)), y: Math.max(0, Math.round(p.y - 10)) });
  }
</script>

<div class="visual" data-testid="qbe-visual">
  <ul class="tables" aria-label={t('qbe.tables')}>
    {#each diagram.tables as tb (tb.name)}
      <li>
        <button
          class="table-btn"
          type="button"
          draggable="true"
          disabled={spec.tables.includes(tb.name)}
          ondragstart={(e) => e.dataTransfer?.setData('application/x-gavran-table', tb.name)}
          onclick={() => place(tb.name)}
          title={t('qbe.add_table', { name: tb.name })}
          data-testid="qbe-visual-add-{tb.name}">{tb.name}</button
        >
      </li>
    {/each}
  </ul>
  <div class="canvas" role="region" aria-label={t('qbe.canvas')} bind:clientWidth={canvasWidth} ondragover={(e) => e.preventDefault()} ondrop={drop}>
    {#if !placed.length}
      <p class="empty">{t('qbe.canvas_hint')}</p>
    {/if}
    <svg bind:this={svg} width={size.w} height={size.h} data-testid="qbe-canvas" onpointermove={pointermove} onpointerup={pointerup} onpointercancel={pointerup} role="presentation">
      {#each fkLines as l (l.key)}
        <path class="fk" d={l.d} />
      {/each}
      {#each joinLines as d, i (i)}
        <path class="join" d={d} />
      {/each}
      {#each drawOrder as name (name)}
        {@const tb = byName.get(name)!}
        {@const b = boxes[name]}
        <g transform="translate({b.x} {b.y})" data-testid="qbe-visual-table">
          <rect class="frame" width={b.w} height={b.h} rx="6" />
          <g
            class="grip"
            role="button"
            tabindex="0"
            aria-label={t('designer.move', { name })}
            onpointerdown={(e) => grab(e, name)}
            onkeydown={(e) => nudge(e, name)}
            data-testid="qbe-visual-head"
          >
            <rect class="bar" width={b.w} height={HEAD} rx="6" />
            <text class="name" x="10" y={HEAD / 2 + 4}>{name}</text>
          </g>
          <g
            class="remove"
            role="button"
            tabindex="0"
            aria-label={t('qbe.remove_table', { name })}
            onclick={() => removeTable(spec, name)}
            onkeydown={(e) => (e.key === 'Enter' || e.key === ' ') && (e.preventDefault(), removeTable(spec, name))}
            data-testid="qbe-visual-remove-{name}"
          >
            <rect x={b.w - 26} y="5" width="20" height="20" rx="4" />
            <path d="M{b.w - 20} 11 l8 8 m0 -8 l-8 8" />
          </g>
          {#each tb.columns as c, i (c.name)}
            {@const on = picked.has(`${name}.${c.name}`)}
            <g
              class="row"
              class:on
              role="checkbox"
              tabindex="0"
              aria-checked={on}
              aria-label={`${name}.${c.name}`}
              data-col="{name}.{c.name}"
              data-key={JSON.stringify([name, c.name])}
              onclick={() => toggleColumn(spec, name, c.name)}
              onkeydown={(e) => toggleKey(e, name, c.name)}
            >
              <rect class="hit" x="1" y={HEAD + i * ROW} width={b.w - 20} height={ROW} />
              <text class="tick" x="10" y={HEAD + i * ROW + ROW / 2 + 4}>{on ? '✓' : ''}</text>
              <text class="col" class:pk={c.key === 'PRI'} x="24" y={HEAD + i * ROW + ROW / 2 + 4}>{c.name}</text>
              <text class="type" x={b.w - 22} y={HEAD + i * ROW + ROW / 2 + 4} text-anchor="end">{c.type}</text>
            </g>
            <circle
              class="handle"
              cx={b.w - 9}
              cy={HEAD + i * ROW + ROW / 2}
              r="5"
              role="presentation"
              data-handle="{name}.{c.name}"
              onpointerdown={(e) => startLink(e, name, c.name)}
            ><title>{t('qbe.drag_to_join')}</title></circle>
          {/each}
        </g>
      {/each}
      {#if linking}
        <line class="pending" x1={linking.x1} y1={linking.y1} x2={linking.x2} y2={linking.y2} />
      {/if}
    </svg>
  </div>
</div>

{#if spec.joins.length}
  <div class="joins">
    <span>{t('qbe.joins')}</span>
    {#each spec.joins as j, i (i)}
      <div class="join-row" data-testid="qbe-join">
        <code>{j.from.table}.{j.from.column}</code>
        <select class="input" bind:value={j.kind} aria-label={t('qbe.join_kind')} data-testid="qbe-join-kind-{i}">
          {#each JOIN_KINDS as [k, label] (k)}<option value={k}>{label}</option>{/each}
        </select>
        <code>{j.to.table}.{j.to.column}</code>
        <button class="btn btn-small" type="button" onclick={() => (spec.joins = spec.joins.filter((_, k) => k !== i))} data-testid="qbe-join-remove-{i}">{t('qbe.remove')}</button>
      </div>
    {/each}
  </div>
{/if}

<style>
  .visual {
    display: flex;
    gap: var(--space-2);
    min-inline-size: 0;
  }
  .tables {
    flex: none;
    display: flex;
    flex-direction: column;
    gap: 2px;
    inline-size: 11rem;
    max-block-size: 22rem;
    margin: 0;
    padding: var(--space-1);
    overflow-y: auto;
    list-style: none;
    background: var(--color-surface-raised);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-soft);
  }
  .table-btn {
    inline-size: 100%;
    padding: 0.25rem 0.5rem;
    overflow: hidden;
    color: var(--color-text);
    text-align: start;
    text-overflow: ellipsis;
    white-space: nowrap;
    background: none;
    border: 0;
    border-radius: var(--radius);
    font: inherit;
    cursor: grab;
  }
  .table-btn:hover:not(:disabled) {
    background: var(--color-hover);
  }
  .table-btn:disabled {
    color: var(--color-text-muted);
    cursor: default;
  }
  .canvas {
    position: relative;
    flex: 1;
    min-inline-size: 0;
    max-block-size: 30rem;
    overflow: auto;
    background: var(--color-bg);
    border: 1px solid var(--color-border);
    border-radius: var(--radius);
  }
  .empty {
    position: absolute;
    inset-block-start: 40%;
    inline-size: 100%;
    margin: 0;
    color: var(--color-text-muted);
    text-align: center;
    pointer-events: none;
  }
  svg {
    display: block;
    font-family: var(--font-mono);
    font-size: 12px;
  }
  .fk {
    fill: none;
    stroke: var(--color-text-muted);
    stroke-width: 1.5;
    stroke-dasharray: 5 4;
  }
  .join,
  .pending {
    fill: none;
    stroke: var(--color-accent);
    stroke-width: 2;
  }
  .pending {
    stroke-dasharray: 4 3;
    pointer-events: none;
  }
  .frame {
    fill: var(--color-surface-raised);
    stroke: var(--color-border);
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
  .remove {
    cursor: pointer;
  }
  .remove rect {
    fill: transparent;
  }
  .remove:hover rect,
  .remove:focus-visible rect {
    fill: var(--color-hover);
  }
  .remove path {
    fill: none;
    stroke: var(--color-text-muted);
    stroke-width: 1.5;
  }
  .row {
    cursor: pointer;
  }
  .hit {
    fill: transparent;
  }
  .row:hover .hit,
  .row:focus-visible .hit {
    fill: var(--color-hover);
  }
  .row.on .hit {
    fill: color-mix(in srgb, var(--color-accent) 12%, transparent);
  }
  .grip:focus,
  .row:focus,
  .remove:focus {
    outline: none;
  }
  .grip:focus-visible .bar {
    fill: var(--color-hover);
  }
  .tick {
    fill: var(--color-accent);
    font-weight: 700;
  }
  .col {
    fill: var(--color-text);
    user-select: none;
  }
  .col.pk {
    font-weight: 700;
  }
  .type {
    fill: var(--color-text-muted);
    user-select: none;
  }
  .handle {
    fill: var(--color-surface-raised);
    stroke: var(--color-accent);
    stroke-width: 1.5;
    cursor: crosshair;
    touch-action: none;
  }
  .handle:hover {
    fill: var(--color-accent);
  }
  .joins {
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
  }
  .join-row {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2);
    align-items: center;
  }
  .join-row .input {
    inline-size: auto;
  }
</style>
