// SPDX-License-Identifier: GPL-3.0-or-later

import { parseRoute, routePath, type Route } from './route';

const state = $state<{ route: Route }>({ route: parseRoute(location.pathname) });

addEventListener('popstate', () => {
  state.route = parseRoute(location.pathname);
});

export const router = {
  get route(): Route {
    return state.route;
  },
  go(r: Route, replace = false) {
    const path = routePath(r);
    if (path !== location.pathname) {
      if (replace) history.replaceState(null, '', path);
      else history.pushState(null, '', path);
    }
    state.route = r;
  },
};
