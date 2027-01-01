<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import SettingsPanels from './SettingsPanels.svelte';
  import ServerInfo from './ServerInfo.svelte';
  import ServerHero from './ServerHero.svelte';
</script>

<section class="home" data-testid="home-view">
  <div class="wide"><ServerHero /></div>
  <div class="col"><SettingsPanels /></div>
  <div class="col"><ServerInfo /></div>
</section>

<style>
  .home {
    display: grid;
    grid-template-columns: minmax(16rem, 24rem) minmax(0, 1fr);
    gap: var(--space-3);
    align-items: start;
  }
  .col {
    min-inline-size: 0;
  }
  .wide {
    grid-column: 1 / -1;
    min-inline-size: 0;
  }
  @media (max-width: 62rem) {
    .home {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
