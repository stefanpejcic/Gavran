// SPDX-License-Identifier: GPL-3.0-or-later

import { parseRoute, routePath, type Route } from './route';

const state = $state<{ route: Route }>({ route: parseRoute(location.pathname, location.search) });

addEventListener('popstate', () => {
  state.route = parseRoute(location.pathname, location.search);
});

export const router = {
  get route(): Route {
    return state.route;
  },
  go(r: Route, replace = false) {
    const path = routePath(r);
    if (path !== location.pathname + location.search) {
      if (replace) history.replaceState(null, '', path);
      else history.pushState(null, '', path);
    }
    state.route = r;
  },
};
