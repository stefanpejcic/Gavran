// SPDX-License-Identifier: GPL-3.0-or-later

// A notice shows the outcome of the last action, with the SQL it ran so users can learn and copy it.
export interface Notice {
  kind: 'success' | 'error';
  text: string;
  sql?: string;
}

const state = $state<{ current: Notice | null }>({ current: null });

export const notice = {
  get current() {
    return state.current;
  },
  show(n: Notice) {
    state.current = n;
  },
  clear() {
    state.current = null;
  },
};
