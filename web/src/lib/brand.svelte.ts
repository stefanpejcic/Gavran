// SPDX-License-Identifier: GPL-3.0-or-later

import { apiURL } from './route';
const state = $state({ name: 'Gavran', logo: false, logoDark: false });

// The page colours an accent is read on, the same as --color-bg in premium.css.
const LIGHT = '#f7f7f5';
const DARK = '#161616';

const channels = (hex: string) => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16));

// WCAG relative luminance
function luminance(hex: string): number {
  const [r, g, b] = channels(hex).map((v) => {
    const c = v / 255;
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

export function contrast(a: string, b: string): number {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
}

// Picks black or white text so buttons stay readable on any accent.
export function textOn(hex: string): string {
  return luminance(hex) > 0.179 ? '#0d0d0d' : '#ffffff';
}

// Moves a colour towards black or white only as far as it takes to stand out from the background.
export function readable(hex: string, bg: string, min: number): string {
  const to = luminance(bg) > 0.179 ? 0 : 255;
  for (let step = 0; step <= 20; step++) {
    const mixed = '#' + channels(hex).map((c) => Math.round(c + ((to - c) * step) / 20).toString(16).padStart(2, '0')).join('');
    if (contrast(mixed, bg) >= min) return mixed;
  }
  return to ? '#ffffff' : '#000000';
}

// premium.css reads these in place of its own colours: one set for light surfaces, one for dark ones
function apply(accent: string) {
  const root = document.documentElement.style;
  for (const [name, bg] of [['light', LIGHT], ['dark', DARK]]) {
    const shown = readable(accent, bg, 3);
    root.setProperty(`--brand-${name}`, shown);
    root.setProperty(`--brand-${name}-text`, textOn(shown));
    root.setProperty(`--brand-${name}-link`, readable(accent, bg, 4.5));
  }
}

export const brand = {
  get name() {
    return state.name;
  },
  get logo() {
    return state.logo;
  },
  get logoDark() {
    return state.logoDark;
  },
  async load() {
    try {
      const res = await fetch(apiURL('/api/brand'));
      if (!res.ok) return;
      const b = (await res.json()) as { name: string; accent: string; logo: boolean; logoDark: boolean };
      state.name = b.name || 'Gavran';
      state.logo = b.logo;
      state.logoDark = b.logoDark;
      if (state.name !== 'Gavran') document.title = state.name;
      if (b.accent) apply(b.accent);
    } catch {
      // the default brand is fine when the request fails
    }
  },
};
