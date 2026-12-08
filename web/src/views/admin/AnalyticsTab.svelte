<script lang="ts">
  // What visitors did (pkg/analytics): totals, views per day, top lists, and a heat map; and
  // the request log: errors, and requests that look like attacks (probes).
  import Button from '../../components/Button.svelte';
  import RangePicker from '../../components/RangePicker.svelte';
  import { api } from '../../lib/api';
  import { dateTime } from '../../lib/format';
  import type { AnalyticsSummary, Count, FindBy, LoggedRequest, RequestBy, RequestSummary } from '../../lib/types';
  import DayChart from './DayChart.svelte';
  import HeatMap from './HeatMap.svelte';
  import { country, flag, language, unknown } from './names';
  import Profiles from './Profiles.svelte';
  import RequestProfiles from './RequestProfiles.svelte';
  import { errorText, type Say } from './status';

  let { say }: { say: Say } = $props();

  let from = $state('');
  let to = $state('');
  let sum = $state<AnalyticsSummary | null>(null);
  let view = $state<'visitors' | 'requests'>('visitors');
  let bots = $state(false); // likely bots counted too
  let reqs = $state<RequestSummary | null>(null);
  let kindFilter = $state<string>(''); // the recent list: one kind, or all
  let titles = $state<Record<string, string>>({});
  let open = $state<{ by: FindBy | RequestBy; key: string; title: string } | null>(null); // whose profiles show


  async function refresh() {
    if (!from) return; // the picker sets it
    try {
      if (view === 'visitors') sum = await api.analytics.summary(from, to, undefined, bots);
      else reqs = await api.analytics.requests(from, to);
    } catch (e) {
      say('Analytics: ' + errorText(e));
    }
  }
  $effect(() => {
    void view;
    void bots;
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

  const KINDS: Record<string, string> = {
    probe: 'Probes',
    trap: 'Traps',
    robots: 'Read robots.txt',
    not_found: 'Not found',
    error: 'Server errors',
    auth: 'Refused (401/403)',
    limited: 'Rate limited',
    bad: 'Bad requests',
  };
  const kind = (k: string) => KINDS[k] ?? k;
  const count = (k: string) => reqs?.kinds.find((c) => c.key === k)?.n ?? 0;
  const recent = $derived((reqs?.recent ?? []).filter((r) => !kindFilter || r.kind === kindFilter));
  const who = (r: LoggedRequest) => r.ip ?? r.client;

  /** Show the visitors behind key in by, or hide them if they show. */
  function show(by: FindBy | RequestBy, key: string, title: string) {
    open = open?.by === by && open.key === key ? null : { by, key, title };
  }
  $effect(() => {
    void from;
    void to;
    void view;
    open = null;
  });

  const pages = $derived((sum?.pages ?? []).map((c) => c.key).filter((p) => !p.startsWith('/#!/admin')));
</script>

{#snippet list(
  title: string,
  rows: Count[],
  empty = 'none yet',
  label: (key: string) => string = (k) => k,
  by?: FindBy | RequestBy,
)}
  {@const top = rows[0]?.n ?? 1}
  <section>
    <h3>{title}</h3>
    {#if rows.length}
      <ol class="counts">
        {#each rows.slice(0, 10) as c (c.key)}
          <li class:on={by && open?.by === by && open.key === c.key}>
            <span class="bar" style:width="{(100 * c.n) / top}%"></span>
            {#if by}
              <button class="key" title="Who: {c.key}" onclick={() => show(by, c.key, `${title}: ${label(c.key) || '(unknown)'}`)}
                >{label(c.key) || '(unknown)'}</button
              >
            {:else}
              <span class="key" title={c.key}>{label(c.key) || '(unknown)'}</span>
            {/if}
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
  <RangePicker bind:from bind:to />
  <span role="group" aria-label="View" class="range">
    <Button small onclick={() => (view = 'visitors')} aria-pressed={view === 'visitors'}>Visitors</Button>
    <Button small onclick={() => (view = 'requests')} aria-pressed={view === 'requests'}>Requests</Button>
  </span>
  {#if view === 'visitors'}
    <Button
      small
      onclick={() => (bots = !bots)}
      aria-pressed={bots}
      title="Likely bots: no Accept-Language, clicks on nothing, or bursts of new visitors seconds apart"
      >Bots {bots ? 'shown' : 'hidden'}</Button
    >
  {/if}
  <Button onclick={refresh}>Refresh</Button>
</div>

{#if view === 'requests'}
  {#if !reqs}
    <p class="muted">Loading...</p>
  {:else}
    <div class="tiles">
      <div><span class="big">{reqs.total}</span> logged</div>
      <button class="tile warn" onclick={() => show('kind', 'probe', kind('probe'))}><span class="big">{count('probe')}</span> probes</button>
      <button class="tile warn" onclick={() => show('kind', 'trap', kind('trap'))}><span class="big">{count('trap')}</span> trap hits</button>
      <button class="tile" onclick={() => show('kind', 'robots', kind('robots'))}><span class="big">{count('robots')}</span> robots.txt reads</button>
      <button class="tile" onclick={() => show('kind', 'not_found', kind('not_found'))}><span class="big">{count('not_found')}</span> not found</button>
      <button class="tile" onclick={() => show('kind', 'error', kind('error'))}><span class="big">{count('error')}</span> server errors</button>
      <button class="tile" onclick={() => show('kind', 'auth', kind('auth'))}><span class="big">{count('auth')}</span> refused</button>
      <div><span class="big">{reqs.clients}</span> clients</div>
    </div>
    {#if reqs.dropped}
      <p class="muted">Today's log is full: {reqs.dropped} more weren't kept.</p>
    {/if}

    <DayChart
      from={reqs.from}
      to={reqs.to}
      names={['Probes', 'Requests']}
      days={(reqs.days ?? []).map((d) => ({ date: d.date, views: d.total, visitors: d.probes }))}
    />

    {#if open}
      <RequestProfiles
        {...open}
        by={open.by as RequestBy}
        {from}
        to={reqs.to}
        {say}
        onclose={() => (open = null)}
        onclient={(c) => show('client', c, 'Client ' + c)}
      />
    {/if}

    <div class="grid">
      {@render list('Kinds', reqs.kinds, 'nothing logged', kind, 'kind')}
      {@render list('Probed paths', reqs.probes, 'no probes', undefined, 'probe')}
      {@render list('Probing addresses', reqs.ips, 'no probes', unknown, 'ip')}
      {@render list('Trap paths', reqs.traps ?? [], 'none: set them in Settings', undefined, 'trap')}
      {@render list('Trapped user agents', reqs.trappers ?? [], 'none', undefined, 'trapper')}
      {@render list('Read robots.txt', reqs.robots ?? [], 'none', undefined, 'robots')}
      {@render list('Not found and errors', reqs.paths, 'none', undefined, 'path')}
      {@render list('Statuses', reqs.statuses, 'none', undefined, 'status')}
      {@render list('Countries', reqs.countries, 'none', country, 'country')}
      {@render list('User agents', reqs.agents, 'none', unknown, 'agent')}
    </div>

    <section>
      <h3>
        Recent
        <select class="filter" bind:value={kindFilter} aria-label="Show">
          <option value="">all</option>
          {#each reqs.kinds as c (c.key)}<option value={c.key}>{kind(c.key)} ({c.n})</option>{/each}
        </select>
      </h3>
      <table class="table requests">
        <thead><tr><th>When</th><th>Status</th><th>Request</th><th>From</th></tr></thead>
        <tbody>
          {#each recent.slice(0, 100) as r, i (i)}
            <tr class:probe={r.kind === 'probe' || r.kind === 'trap'}>
              <td data-label="When">{dateTime(r.at)}</td>
              <td data-label="Status" title={kind(r.kind)}>{r.status}</td>
              <td data-label="Request" class="path" title={r.agent ?? ''}><span class="muted">{r.method}</span> {r.path}</td>
              <td data-label="From" title={r.ip ? 'IP address (kept for probes and traps)' : 'client (changes daily)'}
                >{r.c ? flag(r.c) : ''}<button class="who" onclick={() => show('client', r.client, 'Client ' + who(r))}
                  ><code>{who(r)}</code></button
                ></td
              >
            </tr>
          {:else}
            <tr><td colspan="4" class="muted">nothing logged</td></tr>
          {/each}
        </tbody>
      </table>
    </section>
  {/if}
{:else if !sum}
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
  {#if sum.bots}
    <p class="muted">{sum.bots} likely {sum.bots === 1 ? 'bot' : 'bots'} {bots ? 'counted (marked in visitor cards)' : 'left out'}.</p>
  {/if}

  <DayChart from={sum.from} to={sum.to} days={sum.days ?? []} />

  <div class="grid">
    {@render list('Pages', sum.pages, undefined, undefined, 'page')}
    {@render list('Referrers', sum.referrers, 'no other sites yet', undefined, 'referrer')}
    {@render list('Clicks', sum.clicks, undefined, undefined, 'click')}
    {@render list('Countries', sum.countries ?? [], 'none yet', country, 'country')}
    {@render list('Browsers', sum.browsers ?? [], 'none yet', unknown, 'browser')}
    {@render list('Systems', sum.systems ?? [], 'none yet', unknown, 'os')}
    {@render list('Languages', sum.languages ?? [], 'none yet', language, 'lang')}
    {@render list('Layouts', sum.layouts, undefined, undefined, 'layout')}
    {@render list('Sites', sum.sites, undefined, undefined, 'site')}
    {#if sum.events.length}{@render list('Events', sum.events, undefined, undefined, 'event')}{/if}
  </div>

  {#if open}
    <Profiles {...open} by={open.by as FindBy} {from} to={sum.to} {titles} {bots} {say} onclose={() => (open = null)} />
  {/if}

  <section>
    <h3>Reading</h3>
    <table class="table">
      <thead><tr><th>Page</th><th>Visits</th><th>Average time</th><th>Scrolled</th></tr></thead>
      <tbody>
        {#each sum.reading ?? [] as r (r.page)}
          <tr>
            <td><button class="link" onclick={() => show('page', r.page, `Pages: ${r.page}`)}>{r.page}</button></td>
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
            <td data-label="Plays">
              {#if m.plays}<button class="link" onclick={() => show('play', m.key, `Plays: ${m.name}`)}>{m.plays}</button
                >{:else}0{/if}
            </td>
            <td data-label="Skips">
              {#if m.skips}<button class="link" onclick={() => show('skip', m.key, `Skips: ${m.name}`)}>{m.skips}</button
                >{:else}0{/if}
            </td>
          </tr>
        {:else}
          <tr><td colspan="3" class="muted">no plays yet</td></tr>
        {/each}
      </tbody>
    </table>
  </section>

  <section>
    <h3>Heat map</h3>
    <HeatMap {pages} layouts={sum.layouts.map((c) => c.key)} from={sum.from} to={sum.to} {bots} {say} />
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
  .tiles div,
  .tiles .tile {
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
  .tiles .tile {
    font: inherit;
    font-size: 0.85rem;
    text-align: left;
    border: 1px solid transparent;
    cursor: pointer;
  }
  .tiles .tile:hover {
    border-color: color-mix(in srgb, var(--accent) 50%, transparent);
  }
  button.who {
    font: inherit;
    background: none;
    border: 0;
    padding: 0;
    color: inherit;
    cursor: pointer;
  }
  button.who:hover code {
    text-decoration: underline dotted;
  }
  .tiles .warn .big {
    color: var(--accent);
  }
  .filter {
    font: inherit;
    font-size: 0.8rem;
    text-transform: none;
    letter-spacing: 0;
    margin-left: 0.5rem;
    color: var(--fg);
    background: var(--bg2);
    border: 1px solid var(--bg2);
    border-radius: 6px;
  }
  .requests .path {
    font-family: var(--mono);
    font-size: 0.85rem;
    overflow-wrap: anywhere;
  }
  .requests code {
    font-size: 0.8rem;
  }
  .requests tr.probe td:first-child {
    box-shadow: inset 3px 0 0 var(--accent);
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
  button.key,
  button.link {
    font: inherit;
    color: inherit;
    background: none;
    border: 0;
    padding: 0;
    text-align: left;
    cursor: pointer;
  }
  button.key:hover,
  button.key:focus-visible,
  button.link:hover,
  button.link:focus-visible {
    color: var(--accent);
    text-decoration: underline;
  }
  .counts li.on {
    outline: 1px solid var(--accent);
    border-radius: 4px;
  }
  .n {
    position: relative;
    font-variant-numeric: tabular-nums;
    color: var(--muted);
  }
</style>
