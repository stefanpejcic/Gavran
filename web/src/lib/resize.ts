// SPDX-License-Identifier: GPL-3.0-or-later

// The sidebar width lives in localStorage only; the server never sees it.
const KEY = 'gavran.sidebar';

export const SIDEBAR_LIMITS = [180, 560] as const;

export function clampSidebar(px: number): number {
  return Math.round(Math.min(SIDEBAR_LIMITS[1], Math.max(SIDEBAR_LIMITS[0], px)));
}

export function loadSidebar(): number | null {
  try {
    const v = Number(localStorage.getItem(KEY));
    return v > 0 ? clampSidebar(v) : null;
  } catch {
    // blocked storage falls back to the default width
    return null;
  }
}

export function saveSidebar(px: number | null) {
  try {
    if (px === null) localStorage.removeItem(KEY);
    else localStorage.setItem(KEY, String(px));
  } catch {
    // storage may be disabled; resizing still works for this page view
  }
}

// applySidebar sets the width the layout grid reads, or goes back to the theme's default
export function applySidebar(px: number | null) {
  if (px === null) document.documentElement.style.removeProperty('--sidebar-width');
  else document.documentElement.style.setProperty('--sidebar-width', `${px}px`);
}
