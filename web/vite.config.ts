// SPDX-License-Identifier: GPL-3.0-or-later

import { readFileSync, readdirSync, statSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { brotliCompressSync, constants, gzipSync } from 'node:zlib';
import { defineConfig } from 'vitest/config';
import { svelte } from '@sveltejs/vite-plugin-svelte';

const outDir = '../internal/ui/dist';

// `--mode demo` builds the static demo app and `--mode demo-sw` the service worker that answers its API
export default defineConfig(({ mode }) => (mode === 'demo' ? demo : mode === 'demo-sw' ? demoWorker : app));

// DEMO_BASE publishes the demo under a folder, such as /Gavran/demo/ on GitHub Pages
const demo = defineConfig({
  base: process.env.DEMO_BASE ?? '/',
  plugins: [svelte()],
  build: { outDir: 'dist-demo', emptyOutDir: true, assetsInlineLimit: 0 },
});

// one classic script with everything inlined, since a service worker cannot share the app's chunks
const demoWorker = defineConfig({
  plugins: [svelte()],
  build: {
    outDir: 'dist-demo',
    emptyOutDir: false,
    copyPublicDir: false,
    lib: { entry: 'src/demo/sw.ts', formats: ['iife'], name: 'demo', fileName: () => 'demo-sw.js' },
  },
});

// relative links, so the server can root them at whatever path a panel serves Gavran under
const app = defineConfig({
  base: './',
  plugins: [
    svelte(),
    {
      name: 'keep-gitkeep',
      // go:embed needs the directory to exist even before the first build.
      closeBundle() {
        writeFileSync(`${outDir}/.gitkeep`, '');
      },
    },
    {
      name: 'precompress',
      // The server sends these to browsers that accept them, so compression costs nothing per request.
      closeBundle() {
        const walk = (dir: string): string[] =>
          readdirSync(dir).flatMap((f) => {
            const p = join(dir, f);
            return statSync(p).isDirectory() ? walk(p) : [p];
          });
        for (const file of walk(outDir)) {
          if (!/\.(js|css|svg|html|json)$/.test(file)) continue;
          const data = readFileSync(file);
          if (data.length < 1024) continue;
          writeFileSync(`${file}.gz`, gzipSync(data, { level: 9 }));
          writeFileSync(`${file}.br`, brotliCompressSync(data, { params: { [constants.BROTLI_PARAM_QUALITY]: 11 } }));
        }
      },
    },
  ],
  build: {
    outDir,
    emptyOutDir: true,
    assetsInlineLimit: 0,
  },
  server: {
    proxy: { '/api': 'http://localhost:8080', '/healthz': 'http://localhost:8080' },
  },
  test: {
    include: ['src/**/*.test.ts', 'scripts/**/*.test.mjs'],
  },
});
