// SPDX-License-Identifier: GPL-3.0-or-later

import { mount } from 'svelte';
import '@fontsource-variable/geist';
import './theme/tokens.css';
import './theme/premium.css';
import './app.css';
import App from './App.svelte';
import { brand } from './lib/brand.svelte';
import { ready } from './lib/locale.svelte';

// the demo build answers the API from a service worker, which has to be in place before the first request
const api = import.meta.env.MODE === 'demo' ? import('./demo/client').then((m) => m.startDemo()) : Promise.resolve(true);

const branded = api.then((ok) => (ok ? brand.load() : undefined));

// the language chunk and the brand are small and load in parallel; waiting for them keeps the page from changing its name or colours
void Promise.all([ready, api, branded]).then(([, ok]) => ok && mount(App, { target: document.getElementById('app')! }));
