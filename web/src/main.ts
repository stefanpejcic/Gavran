// SPDX-License-Identifier: GPL-3.0-or-later

import { mount } from 'svelte';
import '@fontsource-variable/inter';
import './theme/tokens.css';
import './app.css';
import App from './App.svelte';
import { ready } from './lib/locale.svelte';

// the language chunk is small and loads in parallel with the rest of the page
void ready.then(() => mount(App, { target: document.getElementById('app')! }));
