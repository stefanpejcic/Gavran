<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { apiURL } from './lib/route';
  import { brand } from './lib/brand.svelte';
</script>

{#if brand.logo}
  <img class="brand" class:plate={!brand.logoDark} class:on-light={brand.logoDark} src={apiURL('/brand/logo')} alt={brand.name} draggable="false" />
  {#if brand.logoDark}
    <img class="brand on-dark-only" src={apiURL('/brand/logo-dark')} alt={brand.name} draggable="false" />
  {/if}
{:else}
  <svg class="logo" viewBox="0 0 32 32" aria-hidden="true">
    <rect width="32" height="32" rx="8" class="bg" />
    <path d="M7 21c3-1 5-4 6-8 1-3 4-5 7-5 2 0 4 1 5 3l3 1-3 2c0 5-4 9-9 9H9l-2 2v-4z" class="fg" />
    <circle cx="20.5" cy="11.5" r="1.3" class="bg" />
  </svg>
{/if}

<style>
  .logo {
    inline-size: 1.75rem;
    block-size: 1.75rem;
  }
  .bg {
    fill: var(--color-logo-bg);
  }
  .fg {
    fill: var(--color-logo-fg);
  }
  .brand {
    display: block;
    flex: none;
    block-size: 2.1rem;
    max-inline-size: 16rem;
    object-fit: contain;
  }
  /* without a dark version the logo gets a light plate on dark surfaces, so dark lettering stays readable */
  .plate {
    box-sizing: content-box;
    padding: var(--logo-plate-pad);
    background: var(--logo-plate);
    border-radius: 8px;
  }
  .on-light {
    display: var(--logo-on-light);
  }
  .on-dark-only {
    display: var(--logo-on-dark);
  }
</style>
