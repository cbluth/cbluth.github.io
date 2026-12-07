<script lang="ts">
  // For a signed-in browser: this page's analytics over the last 30 days, likely bots left out
  // (pkg/analytics: Page). Nothing at all for visitors: it asks only once whoami says yes.
  import { api } from '../lib/api';
  import { pageOf } from '../lib/analytics';
  import { onPages } from '../lib/blog';
  import { signedIn } from '../lib/device';
  import { href, router } from '../lib/router.svelte';
  import type { PageStats } from '../lib/types';

  const DAYS = 30;
  let me = $state(false);
  let stats = $state<PageStats | null>(null);

  $effect(() => {
    if (!onPages()) signedIn().then((ok) => (me = ok));
  });

  $effect(() => {
    void router.route;
    if (!me) return;
    const page = pageOf(location.pathname, location.hash);
    if (page === '/#!/admin') return void (stats = null);
    const from = new Date(Date.now() - (DAYS - 1) * 864e5).toISOString().slice(0, 10);
    const ctl = new AbortController();
    api.analytics.page(page, from, undefined, ctl.signal).then(
      (s) => (stats = s),
      () => (stats = null), // a key without analytics rights: show nothing
    );
    return () => ctl.abort();
  });

  const secs = (s: number) => {
    const n = Math.round(s);
    return n < 60 ? `${n}s` : `${Math.floor(n / 60)}m ${String(n % 60).padStart(2, '0')}s`;
  };
  const top = $derived(Math.max(1, ...(stats?.days ?? []).map((d) => d.views)));
  const few = (cs: { key: string; n: number }[]) => cs.slice(0, 5);
</script>

{#if stats}
  <aside class="stats" aria-label="This page's analytics">
    <div class="line">
      <a href={href({ view: 'admin', tab: 'analytics' })} title="Analytics">{stats.page}</a>
      <span class="muted">last {DAYS} days:</span>
      <b>{stats.views}</b>
      {stats.views === 1 ? 'view' : 'views'} ·
      <b>{stats.visitors}</b>
      {stats.visitors === 1 ? 'visitor' : 'visitors'}
      {#if stats.readings}
        · <b>{secs(stats.seconds)}</b> read · <b>{Math.round(stats.depth)}%</b> scrolled
      {/if}
    </div>
    <svg class="spark" viewBox="0 0 {stats.days.length} 20" preserveAspectRatio="none" aria-hidden="true">
      {#each stats.days as d, i (d.date)}
        <rect x={i + 0.15} y={20 - (20 * d.views) / top} width="0.7" height={(20 * d.views) / top}>
          <title>{d.date}: {d.views} views, {d.visitors} visitors</title>
        </rect>
      {/each}
    </svg>
    {#if stats.referrers.length || stats.clicks.length}
      <div class="line small">
        {#if stats.referrers.length}
          <span class="muted">From</span>
          {#each few(stats.referrers) as c, i (c.key)}{i ? ', ' : ' '}{c.key} ({c.n}){/each}
        {/if}
        {#if stats.referrers.length && stats.clicks.length}·{/if}
        {#if stats.clicks.length}
          <span class="muted">Clicked</span>
          {#each few(stats.clicks) as c, i (c.key)}{i ? ', ' : ' '}{c.key} ({c.n}){/each}
        {/if}
      </div>
    {/if}
  </aside>
{/if}

<style>
  .stats {
    margin: 0 auto 1.25rem;
    padding: 0.6rem 0.9rem;
    max-width: 40rem;
    background: var(--bg2);
    border-radius: var(--radius);
    font-size: 0.85rem;
    color: var(--fg);
    text-align: left;
  }
  .line {
    overflow-wrap: anywhere;
  }
  .line a {
    font-family: var(--mono);
    color: var(--accent);
  }
  .small {
    font-size: 0.8rem;
    margin-top: 0.35rem;
  }
  .spark {
    display: block;
    width: 100%;
    height: 1.5rem;
    margin-top: 0.4rem;
  }
  .spark rect {
    fill: color-mix(in srgb, var(--accent) 60%, transparent);
  }
</style>
