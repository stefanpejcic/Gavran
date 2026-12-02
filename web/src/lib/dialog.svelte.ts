// SPDX-License-Identifier: GPL-3.0-or-later

export interface Ask {
  title: string;
  text?: string;
  // the exact statement a destructive action will run
  sql?: string;
  confirm: string;
  danger?: boolean;
}

interface Pending extends Ask {
  resolve: (ok: boolean) => void;
}

const state = $state<{ current: Pending | null }>({ current: null });

export const dialog = {
  get current() {
    return state.current;
  },
  confirm(ask: Ask): Promise<boolean> {
    state.current?.resolve(false);
    return new Promise((resolve) => (state.current = { ...ask, resolve }));
  },
  answer(ok: boolean) {
    const c = state.current;
    state.current = null;
    c?.resolve(ok);
  },
};
