<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // A database server seen from above, each lit bay is a database.
  let { lit = 0, on = true }: { lit?: number; on?: boolean } = $props();

  const uid = $props.id();
  const TOP = '0.866 0.5 -0.866 0.5 0';

  interface Block {
    x: number;
    y: number;
    w: number;
    d: number;
    from: number;
    to: number;
    kind?: string;
  }

  // the three visible sides of a block standing on the board
  function sides(b: Block) {
    const at = (x: number, y: number) => `${((x - y) * 0.866).toFixed(2)} ${((x + y) * 0.5 - b.to).toFixed(2)}`;
    return {
      top: `matrix(${TOP} ${-b.to})`,
      front: `matrix(0.866 0.5 0 1 ${at(b.x, b.y + b.d)})`,
      side: `matrix(0.866 -0.5 0 1 ${at(b.x + b.w, b.y + b.d)})`,
    };
  }

  const cards: Block[] = [0, 1, 2, 3, 4, 5].map((i) => ({ x: 270 + i * 12, y: 36, w: 4, d: 132, from: 40, to: 62 }));

  interface Disk {
    x: number;
    y: number;
    r: number;
    levels: number;
    thick: number;
  }

  // round stacks standing on the board, drawn from the lowest disk up
  function stack(d: Disk) {
    const cx = (d.x - d.y) * 0.866;
    const cy = (d.x + d.y) * 0.5;
    const rx = d.r * 1.2247;
    const ry = d.r * 0.7071;
    return Array.from({ length: d.levels }, (_, i) => {
      const low = cy - 40 - i * (d.thick + 5);
      const high = low - d.thick;
      return {
        cx,
        cy: high,
        rx,
        ry,
        body: `M${cx - rx} ${high}V${low}A${rx} ${ry} 0 0 0 ${cx + rx} ${low}V${high}A${rx} ${ry} 0 0 1 ${cx - rx} ${high}Z`,
        rim: `M${cx - rx} ${low + 1}A${rx} ${ry} 0 0 0 ${cx + rx} ${low + 1}`,
      };
    });
  }
  const main = stack({ x: 184, y: 108, r: 50, levels: 3, thick: 17 });
  const small = [stack({ x: 60, y: 58, r: 29, levels: 2, thick: 13 }), stack({ x: 62, y: 148, r: 25, levels: 1, thick: 13 })];
  const vents = Array.from({ length: 26 }, (_, i) => 24 + i * 12.4);
  const grille = Array.from({ length: 9 }, (_, i) => 190 + i * 10);
  // the disks are not all as full
  const fill = (i: number) => 14 + ((i * 7) % 5) * 4;
  const holes = Array.from({ length: 8 }, (_, i) => 12 + i * 32);
</script>

{#snippet block(b: Block, kind: string)}
  {@const s = sides(b)}
  <g class={kind}>
    <g transform={s.front}><rect width={b.w} height={b.to - b.from} class="f2" /></g>
    <g transform={s.side}><rect width={b.d} height={b.to - b.from} class="f3" /></g>
    <g transform={s.top}><rect x={b.x} y={b.y} width={b.w} height={b.d} class="f1" /></g>
  </g>
{/snippet}

<svg class="art" class:on viewBox="-275 -78 602 480" fill="none" aria-hidden="true">
  <defs>
    <linearGradient id="{uid}-tp" x2="1" y2="1"><stop stop-color="#3a3a3a" /><stop offset="1" stop-color="#1c1c1c" /></linearGradient>
    <linearGradient id="{uid}-fr" x2="0" y2="1"><stop stop-color="#2a2a2a" /><stop offset="1" stop-color="#141414" /></linearGradient>
    <linearGradient id="{uid}-sd"><stop stop-color="#101010" /><stop offset="1" stop-color="#1b1b1b" /></linearGradient>
    <radialGradient id="{uid}-gl"><stop class="gl" stop-opacity=".5" /><stop class="gl" offset="1" stop-opacity="0" /></radialGradient>
    <radialGradient id="{uid}-sh"><stop stop-color="#000" stop-opacity=".9" /><stop offset="1" stop-color="#000" stop-opacity="0" /></radialGradient>
    <clipPath id="{uid}-in"><path transform="matrix({TOP} -66)" d="M12 12h336v196h-336z" /></clipPath>
    <!-- what stands in the box may rise over the far edges, never over the near ones -->
    <clipPath id="{uid}-over"><path d="M-169.74 44 121.24 212 290.98 114V34L0-134-169.74-36Z" /></clipPath>
  </defs>
  <ellipse cx="26" cy="306" rx="330" ry="120" fill="url(#{uid}-sh)" />

  <g transform="matrix(0.866 -0.5 0 1 51.96 264)">
    <rect width="300" height="66" fill="url(#{uid}-sd)" /><path d="M0 .5H300" class="edge" />
    {#each grille as x (x)}<path d="M{x} 22v26" class="slot" />{/each}
    <path d="M16 52h120" class="slot" />
  </g>

  <g transform="matrix({TOP} -66)">
    <rect width="360" height="300" rx="5" fill="url(#{uid}-tp)" />
    <rect x=".5" y=".5" width="359" height="299" rx="5" class="edge" />
  </g>

  <g clip-path="url(#{uid}-in)">
    <g transform="matrix({TOP} -66)"><rect x="12" y="12" width="336" height="196" class="pit" /></g>
    <g transform="matrix(0.866 0.5 0 1 0 -54)"><rect width="336" height="26" class="wall1" /></g>
    <g transform="matrix(0.866 -0.5 0 1 -169.74 44)"><rect width="196" height="26" class="wall2" /></g>
    <g transform="matrix({TOP} -40)">
      <rect x="12" y="12" width="336" height="196" class="board" />
      <path class="tr" d="M100 40h14M100 60h12M92 142h20v-20M180 158v50M196 158v50M212 158v50M150 12v36M176 12v36M202 12v36M246 84h16M246 100h16M246 116h16" />
      <circle cx="180" cy="104" r="130" fill="url(#{uid}-gl)" class="glow" />
    </g>
  </g>
  <g clip-path="url(#{uid}-over)">
    {#each small as st, n (n)}
      {#each st as d, i (i)}
        <g class="disk"><path d={d.body} class="wall" /><ellipse cx={d.cx} cy={d.cy} rx={d.rx} ry={d.ry} class="lid" /></g>
      {/each}
    {/each}
    {#each main as d, i (i)}
      <g class="disk big">
        <path d={d.rim} class="ring" />
        <path d={d.body} class="wall" />
        <ellipse cx={d.cx} cy={d.cy} rx={d.rx} ry={d.ry} class="lid" />
        {#if i === main.length - 1}
          <ellipse cx={d.cx} cy={d.cy} rx={d.rx * 0.62} ry={d.ry * 0.62} class="ring" />
          <ellipse cx={d.cx} cy={d.cy} rx={d.rx * 0.2} ry={d.ry * 0.2} class="hub" />
        {/if}
      </g>
    {/each}
    {#each cards as c, i (c.x)}
      {@render block(c, i % 2 === 0 ? 'letter is-on' : 'letter')}
    {/each}
  </g>

  <g transform="matrix({TOP} -66)">
    <path d="M12 12h336v196h-336z" class="rim" />
    {#each vents as x (x)}<path d="M{x} 226v52" class="slot" />{/each}
    <path d="M0 299.5H360" class="edge2" />
  </g>

  <g transform="matrix(0.866 0.5 0 1 -259.8 84)">
    <rect width="360" height="66" fill="url(#{uid}-fr)" /><path d="M0 .5H360M359.5 0V66" class="edge2" />
    {#each holes as x, i (x)}
      <g transform="translate({x} 8)" class="hole" class:is-on={i < lit}>
        <rect width="28" height="50" rx="3" class="bay" /><rect x="4" y="12" width="20" height="34" rx="1.5" class="well" />
        <g class="post"><rect x="4" y={46 - fill(i)} width="20" height={fill(i)} rx="1" /><path d="M4 21h20M4 29h20M4 37h20" /></g>
        <circle cx="6.5" cy="6.5" r="1.7" class="led" /><path d="M12 6.5h11" class="grip" />
      </g>
    {/each}
    <path d="M276 30h42" class="mouth" /><path d="M276 42h42M276 48h42" class="grip" />
    <circle cx="336" cy="20" r="9" class="halo" /><circle cx="336" cy="20" r="4.5" class="state" />
    <path d="M330 40h12M330 46h12M330 52h12" class="grip" />
  </g>
</svg>

<style>
  .art {
    display: block;
    overflow: visible;
  }
  .gl {
    stop-color: var(--color-accent);
  }
  .edge {
    stroke: rgb(255 255 255 / 0.14);
  }
  .edge2 {
    stroke: rgb(255 255 255 / 0.32);
  }
  .rim {
    stroke: rgb(255 255 255 / 0.16);
  }
  .slot {
    stroke: #050505;
    stroke-width: 3;
    stroke-linecap: round;
  }
  .mouth {
    stroke: #050505;
    stroke-width: 6;
    stroke-linecap: round;
  }
  .pit {
    fill: #060606;
  }
  .wall1 {
    fill: #1f1f1f;
  }
  .wall2 {
    fill: #151515;
  }
  .board {
    fill: #0b0e0d;
  }
  .tr {
    stroke: #2f4a41;
    stroke-width: 1.2;
  }
  .f1 {
    fill: #2b2b2b;
    stroke: rgb(255 255 255 / 0.12);
    stroke-width: 0.7;
  }
  .f2 {
    fill: #1c1c1c;
  }
  .f3 {
    fill: #121212;
  }
  .wall {
    fill: #1d1d1d;
    stroke: rgb(255 255 255 / 0.1);
    stroke-width: 0.7;
  }
  .lid {
    fill: #2e2e2e;
    stroke: rgb(255 255 255 / 0.18);
    stroke-width: 0.8;
  }
  .big .wall {
    fill: #191c1b;
  }
  .big .lid {
    fill: #1e2522;
    stroke: rgb(255 255 255 / 0.3);
  }
  .hub {
    fill: #0c0f0e;
  }
  .ring {
    stroke: #4a4a4a;
    stroke-width: 3.5;
    stroke-linecap: round;
    transition: stroke 0.5s;
  }
  .glow {
    opacity: 0;
    transition: opacity 0.8s;
  }
  .letter .f1 {
    fill: #4a4a4a;
    stroke: none;
  }
  .letter .f2 {
    fill: #303030;
  }
  .letter .f3 {
    fill: #1b1b1b;
  }
  .bay {
    fill: #1b1b1b;
    stroke: rgb(255 255 255 / 0.1);
  }
  .well {
    fill: #090909;
  }
  .post {
    opacity: 0;
    transition: opacity 0.5s;
  }
  .post rect {
    fill: var(--color-accent);
  }
  .post path {
    stroke: #0b2018;
    stroke-width: 1.5;
  }
  .led {
    fill: #333;
  }
  .grip {
    stroke: #444;
    stroke-width: 1.4;
    stroke-linecap: round;
  }
  .state,
  .halo {
    fill: #4a4a4a;
    transition: fill 0.4s;
  }
  .halo {
    opacity: 0.25;
  }
  .on .state,
  .on .halo,
  .hole.is-on .led {
    fill: var(--color-accent);
  }
  .on .ring {
    stroke: var(--color-accent);
  }
  .on .glow,
  .hole.is-on .post {
    opacity: 1;
  }
  .on .letter.is-on .f1 {
    fill: var(--color-accent);
  }
  @media (prefers-reduced-motion: no-preference) {
    .on .halo {
      animation: breathe 3.2s ease-in-out infinite;
    }
  }
  @keyframes breathe {
    50% {
      opacity: 0.08;
    }
  }
</style>
