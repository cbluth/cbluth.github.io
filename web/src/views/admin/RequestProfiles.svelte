<script lang="ts">
  // The clients behind one count of the request log (GET /api/analytics/requests/find): one card
  // per client and day, who it was and every request it made that day, the matching ones marked.
  import Button from '../../components/Button.svelte';
  import { api } from '../../lib/api';
  import { dateTime } from '../../lib/format';
  import type { FoundRequests, RequestBy, Requester } from '../../lib/types';
  import { country, flag } from './names';
  import { errorText, type Say } from './status';

  let {
    by,
    key,
    title,
    from,
    to,
    say,
    onclose,
    onclient,
  }: {
    by: RequestBy;
    key: string;
    title: string;
    from: string;
    to: string;
    say: Say;
    onclose: () => void;
    onclient: (client: string) => void; // show everything one client did
  } = $props();

  let found = $state<FoundRequests | null>(null);
  let panel = $state<HTMLElement>();

  $effect(() => {
    const ctl = new AbortController();
    found = null;
    api.analytics.findRequests(by, key, from, to, ctl.signal).then(
      (f) => (found = f),
      (e) => {
        if (!ctl.signal.aborted) say('Requests: ' + errorText(e));
      },
    );
    panel?.scrollIntoView({ behavior: 'smooth', block: 'start' });
    return () => ctl.abort();
  });

  const clock = (at: number) =>
    new Date(at * 1000).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit' });

  function who(p: Requester): string[] {
    return [
      p.c ? `${flag(p.c)} ${country(p.c)}` : 'Unknown country',
      p.views ? `viewed ${p.views} ${p.views === 1 ? 'page' : 'pages'}` : 'no page views',
    ];
  }
</script>

<section class="profiles" bind:this={panel}>
  <header>
    <h3>{title}</h3>
    <Button small onclick={onclose} aria-label="Close">Close</Button>
  </header>
  {#if !found}
    <p class="muted">Loading...</p>
  {:else if !found.requesters.length}
    <p class="muted">No one in these days.</p>
  {:else}
    <p class="muted">
      {found.requests}
      {found.requests === 1 ? 'request' : 'requests'} by {found.clients}
      {found.clients === 1 ? 'client' : 'clients'} (an address and browser, new each day){found.clients >
      found.requesters.length
        ? `; the newest ${found.requesters.length}`
        : ''}
    </p>
    <ol class="cards">
      {#each found.requesters as p, i (i)}
        <li>
          <div class="who">
            <strong>{dateTime(p.at)}</strong>
            {#if p.matches > 1}<span class="times">×{p.matches}</span>{/if}
            {#if by !== 'client'}
              <button class="client" title="Everything this client did that day" onclick={() => onclient(p.client)}
                ><code>{p.ip ?? p.client}</code></button
              >
            {:else}
              <code>{p.ip ?? p.client}</code>
            {/if}
            {#each who(p) as w (w)}<span>{w}</span>{/each}
          </div>
          {#if p.agent}<div class="agent">{p.agent}</div>{/if}
          <ol class="trail">
            {#each p.trail as r, j (j)}
              <li class:match={p.match[j]}>
                <time>{clock(r.at)}</time>
                <span class="status" class:bad={r.kind === 'probe' || r.kind === 'trap'}>{r.status}</span>
                <span><span class="muted">{r.method}</span> <code>{r.path}</code></span>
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
    grid-template-columns: repeat(auto-fill, minmax(min(22rem, 100%), 1fr));
    gap: 0.75rem;
  }
  .cards > li {
    background: var(--bg2);
    border-radius: var(--radius);
    padding: 0.6rem 0.8rem;
    font-size: 0.85rem;
    min-width: 0;
  }
  .who {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 0.25rem 0.75rem;
  }
  .who span {
    color: var(--muted);
  }
  .who .times {
    color: var(--accent);
    font-weight: 600;
  }
  .client {
    font: inherit;
    background: none;
    border: 0;
    padding: 0;
    color: var(--accent);
    cursor: pointer;
    text-decoration: underline dotted;
  }
  .agent {
    color: var(--muted);
    font-size: 0.75rem;
    margin: 0.2rem 0 0.4rem;
    overflow-wrap: anywhere;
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
  time,
  .status {
    color: var(--muted);
    font-variant-numeric: tabular-nums;
    flex: none;
  }
  .status.bad {
    color: var(--accent);
  }
  code {
    font-size: 0.8rem;
  }
</style>
