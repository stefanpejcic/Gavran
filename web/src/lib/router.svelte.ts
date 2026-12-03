// SPDX-License-Identifier: GPL-3.0-or-later

import { href, parseRoute, stripBase, type Route } from './route';

const state = $state<{ route: Route }>({ route: parseRoute(stripBase(location.pathname), location.search) });

addEventListener('popstate', () => {
  state.route = parseRoute(stripBase(location.pathname), location.search);
});

export const router = {
  get route(): Route {
    return state.route;
  },
  go(r: Route, replace = false) {
    const path = href(r);
    if (path !== location.pathname + location.search) {
      if (replace) history.replaceState(null, '', path);
      else history.pushState(null, '', path);
    }
    state.route = r;
  },
};
