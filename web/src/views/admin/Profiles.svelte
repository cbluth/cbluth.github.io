<script lang="ts">
  // The visitors behind one count in Analytics (GET /api/analytics/find): one card per visitor
  // and day, who they were and what they did that day, the matching steps marked.
  import Button from '../../components/Button.svelte';
  import { api } from '../../lib/api';
  import { dateTime } from '../../lib/format';
  import type { FindBy, Found, Profile } from '../../lib/types';
  import { country, language } from './names';
  import { errorText, type Say } from './status';

  let {
    by,
    key,
    title,
    from,
    to,
    titles,
    bots = false,
    say,
    onclose,
  }: {
    by: FindBy;
    key: string;
    title: string;
    from: string;
    to: string;
    titles: Record<string, string>; // track ids
    bots?: boolean; // likely bots too
    say: Say;
    onclose: () => void;
  } = $props();

  let found = $state<Found | null>(null);
  let panel = $state<HTMLElement>();

  $effect(() => {
    const ctl = new AbortController();
    found = null;
    api.analytics.find(by, key, from, to, ctl.signal, bots).then(
      (f) => (found = f),
      (e) => {
        if (!ctl.signal.aborted) say('Visitors: ' + errorText(e));
      },
    );
    panel?.scrollIntoView({ behavior: 'smooth', block: 'start' });
    return () => ctl.abort();
  });

  const clock = (at: number) => new Date(at * 1000).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
  const secs = (s: number) => (s < 60 ? `${Math.round(s)}s` : `${Math.floor(s / 60)}m ${Math.round(s % 60)}s`);
  const track = (k = '') => (k === 'local' ? 'a file from the device' : (titles[k] ?? k));

  /** Who: the facts the first view gave, in a line. */
  function who(p: Profile): string[] {
    return [
      p.c ? country(p.c) : 'Unknown country',
      [p.b, p.os].filter(Boolean).join(' on ') || 'unknown browser',
      p.vw ?? '',
      p.l ? language(p.l) : '',
      p.r ? 'from ' + p.r : '',
      p.site ?? '',
    ].filter(Boolean);
  }
</script>

<section class="profiles" bind:this={panel}>
  <header>
    <h3>{title}</h3>
    <Button small onclick={onclose} aria-label="Close">Close</Button>
  </header>
  {#if !found}
    <p class="muted">Loading...</p>
  {:else if !found.profiles.length}
    <p class="muted">No one in these days.</p>
  {:else}
    <p class="muted">
      {found.events}
      {found.events === 1 ? 'time' : 'times'} by {found.visitors}
      {found.visitors === 1 ? 'visitor' : 'visitors'} (a visitor is new each day){found.visitors > found.profiles.length
        ? `; the newest ${found.profiles.length}`
        : ''}
    </p>
    <ol class="cards">
      {#each found.profiles as p, i (i)}
        <li>
          <div class="who">
            <strong>{dateTime(p.at)}</strong>
            {#if p.bot}<span class="bot" title="Likely a bot">bot: {p.bot}</span>{/if}
            {#if p.matches > 1}<span class="times">×{p.matches}</span>{/if}
            {#each who(p) as w (w)}<span>{w}</span>{/each}
          </div>
          <ol class="trail">
            {#each p.trail as s, j (j)}
              <li class:match={s.match}>
                <time>{clock(s.at)}</time>
                {#if s.t === 'view'}
                  <span>viewed <code>{s.p}</code>{#if s.v}<span class="muted"> · {secs(s.v)}</span>{/if}</span>
                {:else if s.t === 'click'}
                  <span>clicked <b>{s.k || 'nothing'}</b> <span class="muted">on {s.p}</span></span>
                {:else if s.t === 'play' || s.t === 'skip'}
                  <span>{s.t === 'play' ? 'played' : 'skipped'} <b>{track(s.k)}</b></span>
                {:else}
                  <span>{s.t}{#if s.k} <b>{s.k}</b>{/if} <span class="muted">on {s.p}</span></span>
                {/if}
              </li>
            {/each}
          </ol>
        </li>
      {/each}
    </ol>
  {/if}
</section>

<style>
  .profiles {
    margin: 1.25rem 0;
    padding: 0.8rem 1rem;
    border: 1px solid color-mix(in srgb, var(--accent) 40%, transparent);
    border-radius: var(--radius);
    scroll-margin-top: 4rem;
  }
  header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 1rem;
  }
  h3 {
    font-size: 0.95rem;
    margin: 0;
    overflow-wrap: anywhere;
  }
  .cards {
    list-style: none;
    margin: 0.75rem 0 0;
    padding: 0;
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(20rem, 100%), 1fr));
    gap: 0.75rem;
  }
  .cards > li {
    background: var(--bg2);
    border-radius: var(--radius);
    padding: 0.6rem 0.8rem;
    font-size: 0.85rem;
  }
  .who {
    display: flex;
    flex-wrap: wrap;
    gap: 0.25rem 0.75rem;
    margin-bottom: 0.4rem;
  }
  .who span {
    color: var(--muted);
  }
  .who .bot {
    color: var(--accent);
    border: 1px solid currentColor;
    border-radius: 4px;
    padding: 0 0.3rem;
    font-size: 0.75rem;
  }
  .who .times {
    color: var(--accent);
    font-weight: 600;
  }
  .trail {
    list-style: none;
    margin: 0;
    padding: 0 0 0 0.6rem;
    border-left: 2px solid color-mix(in srgb, var(--muted) 30%, transparent);
    max-height: 16rem;
    overflow-y: auto;
  }
  .trail li {
    display: flex;
    gap: 0.6rem;
    padding: 0.1rem 0.3rem;
    border-radius: 4px;
    overflow-wrap: anywhere;
  }
  .trail li.match {
    background: color-mix(in srgb, var(--accent) 18%, transparent);
  }
  time {
    color: var(--muted);
    font-variant-numeric: tabular-nums;
    flex: none;
  }
  code {
    font-size: 0.8rem;
  }
</style>
