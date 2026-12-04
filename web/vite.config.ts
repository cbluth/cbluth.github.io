import { execFile } from 'node:child_process';
import { existsSync } from 'node:fs';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import { promisify } from 'node:util';
import { svelte } from '@sveltejs/vite-plugin-svelte';
import type { Plugin } from 'vite';
import { defineConfig } from 'vitest/config';

const repo = path.resolve(import.meta.dirname, '..');
const page = (p: string) => path.resolve(import.meta.dirname, p);

// The API (and uploaded files) come from a dev Go server (make dev starts one; self-signed
// cert). Never the compose site on :8080, which is production.
const target = process.env.DEV_API ?? 'https://localhost:8081';
const api = { target, secure: false, changeOrigin: true };
// converted tracks (/music/<id>/…) come from the API server; /music/ itself is the app here
// /blog/ and /blog/<slug>/ are the blog page here (as the build and the server make them);
// the blog's files (/blog/x.md, images, …) come from the API server
const blogFiles = {
  ...api,
  bypass: (req: { url?: string }) =>
    /^\/blog\/([^/.]+\/?)?(\?.*)?$|^\/blog\/[^/]+\/(\?.*)?$/.test(req.url ?? '') ? '/blog/index.html' : undefined,
};
const tracks = {
  ...api,
  bypass: (req: { url?: string }) => (/^\/music\/[0-9a-f]{16}\//.test(req.url ?? '') ? undefined : req.url),
};

const types: Record<string, string> = {
  '.md': 'text/markdown; charset=utf-8',
  '.json': 'application/json',
  '.svg': 'image/svg+xml',
  '.png': 'image/png',
  '.jpg': 'image/jpeg',
  '.jpeg': 'image/jpeg',
  '.webp': 'image/webp',
  '.gif': 'image/gif',
};

/**
 * In dev, /blog/ is the repo's blog/ folder, as make dist deploys it: its files, and
 * index.json from `site blog-index` (the same code the build uses). Anything else under
 * /blog/ (posts uploaded to the dev API) goes on to the proxy.
 */
function blogFolder(): Plugin {
  const run = promisify(execFile);
  const index = () => {
    const bin = path.join(repo, 'bin/porch'); // make dev builds it
    return existsSync(bin)
      ? run(bin, ['blog-index', 'blog'], { cwd: repo })
      : run('go', ['run', './cmd/porch', 'blog-index', 'blog'], { cwd: repo });
  };
  return {
    name: 'blog-folder',
    configureServer(server) {
      server.middlewares.use('/blog', async (req, res, next) => {
        const name = decodeURIComponent((req.url ?? '/').split('?')[0] ?? '').replace(/^\/+/, '');
        try {
          let body: string | Buffer;
          if (name === 'index.json') body = (await index()).stdout;
          else if (/^[\w.-]+$/.test(name)) body = await readFile(path.join(repo, 'blog', name));
          else return next();
          res.setHeader('Content-Type', types[path.extname(name).toLowerCase()] ?? 'application/octet-stream');
          res.setHeader('Cache-Control', 'no-cache');
          res.end(body);
        } catch {
          next();
        }
      });
    },
  };
}

export default defineConfig({
  plugins: [svelte(), blogFolder()],
  build: {
    outDir: '../dist',
    emptyOutDir: true,
    // /: the site; /blog/: the same app, for the blog's own addresses; /music/: the player alone
    rollupOptions: {
      input: { main: page('index.html'), blog: page('blog/index.html'), music: page('music/index.html') },
    },
  },
  server: { port: 5173, strictPort: true, proxy: { '/api': api, '/blog/': blogFiles, '/music/': tracks } },
  preview: { port: 4173, proxy: { '/api': api } },
  test: { include: ['src/**/*.test.ts'] },
});
