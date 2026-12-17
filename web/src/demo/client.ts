// SPDX-License-Identifier: GPL-3.0-or-later

import { mount } from 'svelte';
import DemoBanner from './DemoBanner.svelte';
import './demo.css';
import { i18n, ready } from '../lib/locale.svelte';
import { withBase } from '../lib/route';

const RELOADED = 'gavran-demo-reloaded';

function controlled(ms: number): Promise<boolean> {
  const sw = navigator.serviceWorker;
  if (sw.controller) return Promise.resolve(true);
  return new Promise((resolve) => {
    sw.addEventListener('controllerchange', () => resolve(true), { once: true });
    setTimeout(() => resolve(!!sw.controller), ms);
  });
}

async function install(): Promise<boolean> {
  if (!window.isSecureContext || !('serviceWorker' in navigator)) return false;
  // the worker serves the folder the demo is published in; the app's /api requests reach it from there too
  const reg = await navigator.serviceWorker.register(withBase('/demo-sw.js'), { scope: withBase('/') });
  const waiting = controlled(8000);
  // after a hard reload the worker is active but not in charge of this page
  if (!navigator.serviceWorker.controller && reg.active) reg.active.postMessage('claim');
  if (await waiting) return true;
  // one plain reload hands the page to the worker; more would loop
  if (!sessionStorage.getItem(RELOADED)) {
    sessionStorage.setItem(RELOADED, '1');
    location.reload();
    await new Promise(() => {});
  }
  return false;
}

// startDemo installs the fake API and tells whether the app can start
export async function startDemo(): Promise<boolean> {
  let ok = false;
  try {
    ok = await install();
  } catch (e) {
    console.error(e);
  }
  if (!ok) {
    await ready;
    const box = document.createElement('p');
    box.className = 'demo-unsupported';
    box.setAttribute('role', 'alert');
    box.textContent = i18n.t('demo.unsupported');
    document.getElementById('app')!.replaceChildren(box);
    return false;
  }
  sessionStorage.removeItem(RELOADED);
  document.addEventListener('click', saveDownloads, true);
  const host = document.createElement('div');
  document.body.append(host);
  mount(DemoBanner, { target: host });
  return true;
}

export async function resetDemo(): Promise<void> {
  await fetch('/api/demo/reset', { method: 'POST' });
  location.assign(withBase('/'));
}

// Chrome sends downloads past the service worker, so links to API files are fetched here and saved from memory
function saveDownloads(e: MouseEvent) {
  const a = (e.target as Element | null)?.closest?.('a[download]') as HTMLAnchorElement | null;
  if (!a || a.dataset.demoSaved || new URL(a.href).pathname.indexOf('/api/') !== 0) return;
  e.preventDefault();
  e.stopPropagation();
  void (async () => {
    const res = await fetch(a.href, { credentials: 'same-origin' });
    const name = /filename="?([^";]+)"?/.exec(res.headers.get('Content-Disposition') ?? '')?.[1] ?? 'download';
    const url = URL.createObjectURL(await res.blob());
    const link = document.createElement('a');
    link.href = url;
    link.download = name;
    link.dataset.demoSaved = '1';
    document.body.append(link);
    link.click();
    link.remove();
    setTimeout(() => URL.revokeObjectURL(url), 10_000);
  })();
}
