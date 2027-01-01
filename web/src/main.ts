// SPDX-License-Identifier: GPL-3.0-or-later

import { mount } from 'svelte';
import '@fontsource-variable/geist';
import './theme/tokens.css';
import './theme/premium.css';
import './app.css';
import App from './App.svelte';
import { ready } from './lib/locale.svelte';

// the demo build answers the API from a service worker, which has to be in place before the first request
const api = import.meta.env.MODE === 'demo' ? import('./demo/client').then((m) => m.startDemo()) : Promise.resolve(true);

// the language chunk is small and loads in parallel with the rest of the page
void Promise.all([ready, api]).then(([, ok]) => ok && mount(App, { target: document.getElementById('app')! }));
