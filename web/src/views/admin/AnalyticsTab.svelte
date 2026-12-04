<script lang="ts">
  // What visitors did (pkg/analytics): totals, views per day, top lists, and a heat map.
  import Button from '../../components/Button.svelte';
  import { api } from '../../lib/api';
  import type { AnalyticsSummary, Count } from '../../lib/types';
  import DayChart from './DayChart.svelte';
  import HeatMap from './HeatMap.svelte';
  import { errorText, type Say } from './status';

  let { say }: { say: Say } = $props();

  const RANGES = [7, 30, 90];
  let days = $state(30);
  let sum = $state<AnalyticsSummary | null>(null);
  let titles = $state<Record<string, string>>({});

  const iso = (d: Date) => d.toISOString().slice(0, 10);
  const from = $derived(iso(new Date(Date.now() - (days - 1) * 864e5)));

  async function refresh() {
    try {
      sum = await api.analytics.summary(from);
    } catch (e) {
      say('Analytics: ' + errorText(e));
    }
  }
  $effect(() => {
    refresh();
  });
  $effect(() => {
    api.music.tracks().then(
      (ts) => (titles = Object.fromEntries(ts.map((t) => [t.id, t.title || t.name]))),
      () => {},
    );
  });

  /** Seconds as 45s or 2m 05s. */
  function secs(s: number): string {
    const n = Math.round(s);
    return n < 60 ? `${n}s` : `${Math.floor(n / 60)}m ${String(n % 60).padStart(2, '0')}s`;
  }

  const regions = new Intl.DisplayNames(['en'], { type: 'region' });
  const languages = new Intl.DisplayNames(['en'], { type: 'language' });
  /** A name for a code (NL, en), or the code; ? is Unknown. */
  function named(names: Intl.DisplayNames, code: string): string {
    if (code === '?') return 'Unknown';
    try {
      return names.of(code) ?? code;
    } catch {
      return code;
    }
  }
  /** NL as its flag: the two regional indicator letters. */
  const flag = (code: string) =>
    /^[A-Z]{2}$/.test(code) ? String.fromCodePoint(...[...code].map((c) => 0x1f1a5 + c.charCodeAt(0))) + ' ' : '';
  const country = (c: string) => flag(c) + named(regions, c);
  const language = (c: string) => named(languages, c);
  const unknown = (c: string) => (c === '?' ? 'Unknown' : c);

  const music = $derived.by(() => {
    if (!sum) return [];
    const skips = new Map(sum.skips.map((c) => [c.key, c.n]));
    const keys = [...new Set([...sum.plays.map((c) => c.key), ...skips.keys()])];
    const plays = new Map(sum.plays.map((c) => [c.key, c.n]));
    return keys.map((k) => ({
      key: k,
      name: k === 'local' ? 'Files from devices' : (titles[k] ?? k),
      plays: plays.get(k) ?? 0,
      skips: skips.get(k) ?? 0,
    }));
  });

  const pages = $derived((sum?.pages ?? []).map((c) => c.key).filter((p) => !p.startsWith('/#!/admin')));
</script>

{#snippet list(title: string, rows: Count[], empty = 'none yet', label: (key: string) => string = (k) => k)}
  {@const top = rows[0]?.n ?? 1}
  <section>
    <h3>{title}</h3>
    {#if rows.length}
      <ol class="counts">
        {#each rows.slice(0, 10) as c (c.key)}
          <li>
            <span class="bar" style:width="{(100 * c.n) / top}%"></span>
            <span class="key" title={c.key}>{label(c.key) || '(unknown)'}</span>
            <span class="n">{c.n}</span>
          </li>
        {/each}
      </ol>
    {:else}
      <p class="muted">{empty}</p>
    {/if}
  </section>
{/snippet}

<div class="toolbar">
  <span role="group" aria-label="Range" class="range">
    {#each RANGES as r (r)}
      <Button small onclick={() => (days = r)} aria-pressed={days === r}>{r} days</Button>
    {/each}
  </span>
  <Button onclick={refresh}>Refresh</Button>
</div>

{#if !sum}
  <p class="muted">Loading...</p>
{:else}
  <div class="tiles">
    <div><span class="big">{sum.visitors}</span> visitors</div>
    <div><span class="big">{sum.visits}</span> visits</div>
    <div><span class="big">{sum.views}</span> views</div>
    <div>
      <span class="big">{sum.visits ? Math.round((100 * sum.bounces) / sum.visits) : 0}%</span> bounce rate
    </div>
    <div><span class="big">{secs(sum.visit_time)}</span> per visit</div>
  </div>

  <DayChart from={sum.from} to={sum.to} days={sum.days ?? []} />

  <div class="grid">
    {@render list('Pages', sum.pages)}
    {@render list('Referrers', sum.referrers, 'no other sites yet')}
    {@render list('Clicks', sum.clicks)}
    {@render list('Countries', sum.countries ?? [], 'none yet', country)}
    {@render list('Browsers', sum.browsers ?? [], 'none yet', unknown)}
    {@render list('Systems', sum.systems ?? [], 'none yet', unknown)}
    {@render list('Languages', sum.languages ?? [], 'none yet', language)}
    {@render list('Layouts', sum.layouts)}
    {@render list('Sites', sum.sites)}
    {#if sum.events.length}{@render list('Events', sum.events)}{/if}
  </div>

  <section>
    <h3>Reading</h3>
    <table class="table">
      <thead><tr><th>Page</th><th>Visits</th><th>Average time</th><th>Scrolled</th></tr></thead>
      <tbody>
        {#each sum.reading ?? [] as r (r.page)}
          <tr>
            <td>{r.page}</td>
            <td data-label="Visits">{r.visits}</td>
            <td data-label="Average time">{secs(r.seconds)}</td>
            <td data-label="Scrolled">{Math.round(r.depth)}%</td>
          </tr>
        {:else}
          <tr><td colspan="4" class="muted">none yet</td></tr>
        {/each}
      </tbody>
    </table>
  </section>

  <section>
    <h3>Music</h3>
    <table class="table">
      <thead><tr><th>Track</th><th>Plays</th><th>Skips</th></tr></thead>
      <tbody>
        {#each music as m (m.key)}
          <tr>
            <td>{m.name}</td>
            <td data-label="Plays">{m.plays}</td>
            <td data-label="Skips">{m.skips}</td>
          </tr>
        {:else}
          <tr><td colspan="3" class="muted">no plays yet</td></tr>
        {/each}
      </tbody>
    </table>
  </section>

  <section>
    <h3>Heat map</h3>
    <HeatMap {pages} layouts={sum.layouts.map((c) => c.key)} from={sum.from} to={sum.to} {say} />
  </section>
{/if}

<style>
  .range {
    display: inline-flex;
    gap: 0.25rem;
  }
  .tiles {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(8rem, 100%), 1fr));
    gap: 0.75rem;
    margin-bottom: 1.25rem;
  }
  .tiles div {
    background: var(--bg2);
    border-radius: var(--radius);
    padding: 0.6rem 0.8rem;
    color: var(--muted);
    font-size: 0.85rem;
  }
  .big {
    display: block;
    color: var(--fg);
    font-size: 1.6rem;
    font-weight: 600;
    line-height: 1.2;
    font-variant-numeric: tabular-nums;
  }
  .grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(17rem, 100%), 1fr));
    gap: 0 1.5rem;
  }
  section {
    margin: 1.25rem 0;
  }
  h3 {
    font-size: 0.8rem;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.08em;
    color: var(--muted);
    margin: 0 0 0.5rem;
  }
  .counts {
    list-style: none;
    margin: 0;
    padding: 0;
    font-size: 0.9rem;
  }
  .counts li {
    position: relative;
    display: flex;
    justify-content: space-between;
    gap: 1rem;
    padding: 0.2rem 0.4rem;
  }
  .bar {
    position: absolute;
    inset: 2px auto 2px 0;
    background: color-mix(in srgb, var(--accent) 18%, transparent);
    border-radius: 0 4px 4px 0;
  }
  .key {
    position: relative;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .n {
    position: relative;
    font-variant-numeric: tabular-nums;
    color: var(--muted);
  }
</style>
