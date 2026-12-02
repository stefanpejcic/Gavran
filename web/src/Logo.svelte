<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  // static mark, no props
</script>

<svg class="logo" viewBox="0 0 32 32" aria-hidden="true">
  <rect width="32" height="32" rx="8" class="bg" />
  <path d="M7 21c3-1 5-4 6-8 1-3 4-5 7-5 2 0 4 1 5 3l3 1-3 2c0 5-4 9-9 9H9l-2 2v-4z" class="fg" />
  <circle cx="20.5" cy="11.5" r="1.3" class="bg" />
</svg>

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
</style>
