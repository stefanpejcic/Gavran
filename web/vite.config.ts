// SPDX-License-Identifier: GPL-3.0-or-later

import { execFileSync } from 'node:child_process';
import { mkdtempSync, readFileSync, readdirSync, rmSync, statSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { basename, join } from 'node:path';
import { brotliCompressSync, constants, gzipSync } from 'node:zlib';
import type { Plugin } from 'vite';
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

// The PostgreSQL half of the demo: Gavran's Go API built for the browser, and PostgreSQL itself from PGlite. They are
// gzipped here because static hosts do not compress every file type.
const postgresDemo = (): Plugin => ({
  name: 'postgres-demo',
  resolveId: (id) => (id === 'virtual:wasm-exec' ? join(execFileSync('go', ['env', 'GOROOT'], { encoding: 'utf8' }).trim(), 'lib/wasm/wasm_exec.js') : undefined),
  // PGlite names its files next to its module; the worker passes them in, so they must not be inlined as well
  transform: (code, id) => (id.includes('@electric-sql/pglite') ? { code: code.replace(/new URL\((["'`])[^"'`]*\1,\s*import\.meta\.url\)/g, "new URL('about:blank')").replaceAll('import.meta.url', "''"), map: null } : undefined),
  closeBundle() {
    const tmp = mkdtempSync(join(tmpdir(), 'gavran-demo-'));
    const api = join(tmp, 'gavran.wasm');
    execFileSync('go', ['build', '-trimpath', '-ldflags', '-s -w', '-o', api, './cmd/gavran-demo'], { cwd: '..', stdio: 'inherit', env: { ...process.env, GOOS: 'js', GOARCH: 'wasm' } });
    const pglite = 'node_modules/@electric-sql/pglite/dist';
    for (const file of [api, ...['pglite.wasm', 'initdb.wasm', 'pglite.data'].map((f) => join(pglite, f))]) {
      writeFileSync(join('dist-demo', `${basename(file)}.gz`), gzipSync(readFileSync(file), { level: 9 }));
    }
    rmSync(tmp, { recursive: true });
  },
});

// one classic script with everything inlined, since a service worker cannot share the app's chunks
const demoWorker = defineConfig({
  plugins: [svelte(), postgresDemo()],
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
