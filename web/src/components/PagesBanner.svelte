<script lang="ts">
  // On the GitHub Pages copy, when cobin.io is up: a bar suggesting it (same path and route).
  // The Go button fills over 8s, then goes; hovering or focusing the bar pauses it, and with
  // reduced motion there's no countdown. "Stay here" hides the bar for 30 days.
  import { onPages } from '../lib/blog';
  import { router } from '../lib/router.svelte';

  const KEY = 'stay-on-pages';
  const DAYS = 30;
  const SITE = 'https://cobin.io';

  let show = $state(false);
  let paused = $state(false);

  function stayed(): boolean {
    try {
      return Date.now() - Number(localStorage.getItem(KEY) ?? 0) < DAYS * 864e5;
    } catch {
      return false;
    }
  }

  $effect(() => {
    if (!onPages() || stayed()) return;
    const ctl = new AbortController();
    const timer = setTimeout(() => ctl.abort(), 2000);
    fetch(SITE + '/api/health', { cache: 'no-store', signal: ctl.signal })
      .then((r) => (r.ok ? r.json() : null))
      .then((h: { status?: string } | null) => (show = h?.status === 'ok'))
      .catch(() => {})
      .finally(() => clearTimeout(timer));
    return () => ctl.abort();
  });

  const go = () => location.replace(SITE + location.pathname + location.search + location.hash);

  function stay() {
    show = false;
    try {
      localStorage.setItem(KEY, String(Date.now()));
    } catch {
      // asked again next visit
    }
  }

  const what = $derived(
    router.route.view === 'music' || location.pathname.startsWith('/music/') // the /music/ app
      ? 'cobin.io has the newest music.'
      : 'cobin.io has music, newer posts and more.',
  );
</script>

{#if show}
  <div
    class="banner"
    class:paused
    role="region"
    aria-label="Full site"
    onpointerenter={() => (paused = true)}
    onpointerleave={() => (paused = false)}
    onfocusin={() => (paused = true)}
    onfocusout={() => (paused = false)}
  >
    <span class="text">You're on the static copy. {what}</span>
    <span class="buttons">
      <button type="button" class="go" onclick={go}>
        <span class="fill" onanimationend={go}></span>
        <span class="label">Go to cobin.io →</span>
      </button>
      <button type="button" class="stay" onclick={stay}>Stay here</button>
    </span>
  </div>
{/if}

<style>
  .banner {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: center;
    gap: 0.5rem 1rem;
    padding: 0.5rem 1rem;
    font-size: 0.9rem;
    background: var(--bg2);
    border-bottom: 1px solid var(--muted);
  }
  .buttons {
    display: flex;
    gap: 0.5rem;
  }
  button {
    font: inherit;
    font-size: 0.85rem;
    color: var(--fg);
    border-radius: var(--radius);
    padding: 0.3rem 0.8rem;
    cursor: pointer;
  }
  .go {
    position: relative;
    overflow: hidden;
    font-weight: 600;
    background: var(--bg);
    border: 1px solid var(--accent);
  }
  .fill {
    position: absolute;
    inset: 0;
    transform-origin: left;
    background: linear-gradient(90deg, transparent, color-mix(in srgb, var(--accent) 35%, transparent));
    animation: fill 8s linear forwards;
  }
  .paused .fill {
    animation-play-state: paused;
  }
  .label {
    position: relative;
  }
  .stay {
    background: none;
    border: 1px solid transparent;
  }
  .stay:hover,
  .go:hover {
    border-color: var(--accent);
    color: var(--accent);
  }
  @keyframes fill {
    from {
      transform: scaleX(0);
    }
    to {
      transform: scaleX(1);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .fill {
      animation: none; /* no countdown: never ends, never goes */
    }
  }
  @media print {
    .banner {
      display: none;
    }
  }
</style>
