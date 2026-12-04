<script lang="ts">
  // The admin landing page: a line on each part of the site, each a link to its tab (the
  // blog's, to the blog, where posts are written).
  import { api } from '../../lib/api';
  import { size } from '../../lib/format';
  import { href, type AdminTab } from '../../lib/router.svelte';

  type Id = AdminTab | 'blog';
  type Tile = { tab: Id; title: string; big: string; rest: string };

  const iso = (d: Date) => d.toISOString().slice(0, 10);
  const week = iso(new Date(Date.now() - 6 * 864e5));
  const today = iso(new Date());

  let server = $state('');
  let tiles = $state<Partial<Record<Id, Tile>>>({});
  const set = (t: Tile) => (tiles[t.tab] = t);
  const plural = (n: number, one: string) => `${n} ${one}${n === 1 ? '' : 's'}`;

  $effect(() => {
    const ctl = new AbortController();
    const signal = ctl.signal;
    const ignore = () => {};

    api.analytics.summary(week, undefined, signal).then((s) => {
      const now = s.days?.find((d) => d.date === today);
      set({
        tab: 'analytics',
        title: 'Analytics',
        big: plural(s.views, 'view'),
        rest: `${plural(s.visitors, 'visitor')} in 7 days · ${now?.views ?? 0} today`,
      });
    }, ignore);

    Promise.all([api.blog.posts(signal), api.blog.drafts(signal)]).then(([p, d]) => {
      set({ tab: 'blog', title: 'Blog', big: plural(p.posts.length, 'post'), rest: plural(d.length, 'draft') });
    }, ignore);

    api.files.list(signal).then((fs) => {
      const bytes = fs.reduce((a, f) => a + f.size, 0);
      set({ tab: 'files', title: 'Files', big: plural(fs.length, 'file'), rest: size(bytes) });
    }, ignore);

    api.sessions.list(signal).then((ss) => {
      set({ tab: 'sessions', title: 'Sessions', big: `${ss.length} signed in`, rest: 'browsers and phones' });
    }, ignore);

    api.cache.stats(signal).then((c) => {
      if (!c.enabled) return set({ tab: 'cache', title: 'Cache', big: 'off', rest: '' });
      const asked = c.hits + c.misses;
      set({
        tab: 'cache',
        title: 'Cache',
        big: plural(c.entries.length, 'page'),
        rest: `${size(c.bytes)} · ${asked ? Math.round((100 * c.hits) / asked) : 0}% from cache`,
      });
    }, ignore);

    api.health(signal).then((h) => (server = `Server ${h.version}, up ${h.uptime}`), ignore);

    return () => ctl.abort();
  });

  const ORDER: Id[] = ['analytics', 'blog', 'files', 'sessions', 'cache'];
</script>

<div class="tiles">
  {#each ORDER as id (id)}
    {@const t = tiles[id]}
    <a href={id === 'blog' ? href({ view: 'blog' }) : href({ view: 'admin', tab: id })}>
      <span class="title">{t?.title ?? id[0]!.toUpperCase() + id.slice(1)}</span>
      <span class="big">{t?.big ?? '…'}</span>
      <span class="rest">{t?.rest ?? ''}</span>
    </a>
  {/each}
</div>

<p class="actions">
  <a href={href({ view: 'write' })}>New post</a>
  <a href={href({ view: 'blog' })}>The blog</a>
  <a href={href({ view: 'music' })}>Music</a>
</p>

{#if server}<p class="muted small">{server}</p>{/if}

<style>
  .tiles {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(12rem, 100%), 1fr));
    gap: 0.75rem;
    margin-bottom: 1.25rem;
  }
  .tiles a {
    display: flex;
    flex-direction: column;
    gap: 0.1rem;
    background: var(--bg2);
    border: 1px solid transparent;
    border-radius: var(--radius);
    padding: 0.7rem 0.9rem;
    color: var(--muted);
    text-decoration: none;
    font-size: 0.85rem;
  }
  .tiles a:hover,
  .tiles a:focus-visible {
    border-color: var(--accent);
  }
  .title {
    font-size: 0.75rem;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.08em;
  }
  .big {
    color: var(--fg);
    font-size: 1.4rem;
    font-weight: 600;
    line-height: 1.25;
    font-variant-numeric: tabular-nums;
  }
  .rest {
    min-height: 1.2em;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem 1.25rem;
  }
  .small {
    font-size: 0.85rem;
  }
</style>
