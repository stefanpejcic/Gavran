<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import DbArt from './DbArt.svelte';

  let { title, note = '', lit = 3, children }: { title: string; note?: string; lit?: number; children?: Snippet } = $props();
</script>

<header class="head on-dark">
  <div class="drawing"><DbArt {lit} /></div>
  <div class="words">
    <h1>{title}</h1>
    {#if note}<p>{note}</p>{/if}
  </div>
  {#if children}<div class="tools">{@render children()}</div>{/if}
</header>

<style>
  .head {
    position: relative;
    isolation: isolate;
    display: flex;
    flex: none;
    flex-direction: column;
    justify-content: flex-end;
    gap: 1rem;
    min-block-size: 11.5rem;
    padding: 1.75rem 2rem;
    overflow: hidden;
    background: var(--stage);
    border-radius: var(--radius-lg);
    box-shadow:
      inset 0 0 0 1px rgb(255 255 255 / 0.06),
      0 24px 48px -30px rgb(0 0 0 / 0.55);
  }
  .drawing {
    position: absolute;
    z-index: -1;
    inset-block: -1rem;
    inset-inline-end: 1rem;
    inline-size: 20rem;
  }
  .drawing :global(.art) {
    inline-size: 100%;
    block-size: 100%;
  }
  h1 {
    margin: 0;
    font-size: 2.75rem;
    line-height: 1.1;
    font-weight: 600;
    letter-spacing: -0.045em;
    color: #fafafa;
    overflow-wrap: anywhere;
  }
  .words {
    max-inline-size: calc(100% - 20rem);
  }
  p {
    margin: 0.5rem 0 0;
    color: #b3b3b3;
  }
  .tools {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2);
  }
  @media (max-width: 48rem), (max-height: 42rem) {
    .head {
      min-block-size: 0;
      padding: 1.5rem;
    }
    .drawing {
      inset-inline-end: -3rem;
      inline-size: 14rem;
      mask: linear-gradient(to left, #000 40%, transparent);
    }
    h1 {
      font-size: 2.1rem;
    }
    .words {
      max-inline-size: calc(100% - 7rem);
    }
  }
</style>
