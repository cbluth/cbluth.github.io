<script lang="ts">
  // A page's clicks drawn over the page itself: it loads in a frame at the layout's width,
  // full height, scaled to fit, with the clicks (pkg/analytics: Heat) shaded on a canvas.
  // The frame is this site, signed in, so its own visit isn't counted.
  import { api } from '../../lib/api';
  import type { Heat, Layout } from '../../lib/types';
  import { errorText, type Say } from './status';

  let {
    pages,
    layouts,
    from,
    to,
    bots = false,
    say,
  }: { pages: string[]; layouts: string[]; from: string; to: string; bots?: boolean; say: Say } = $props();

  const WIDTHS: Record<Layout, number> = { phone: 390, tablet: 820, desktop: 1280 };
  const MAX_HEIGHT = 20000;
  const RADIUS = 22;

  let page = $state('');
  let layout = $state<Layout>('phone');
  let picked = false; // the layout, by hand
  let heat = $state<Heat | null>(null);
  let box = $state(0); // the space we have, px
  let height = $state(800); // the page's height at that width
  let frame = $state<HTMLIFrameElement>();
  let canvas = $state<HTMLCanvasElement>();

  const width = $derived(WIDTHS[layout]);
  const scale = $derived(box ? Math.min(1, box / width) : 1);

  $effect(() => {
    if (!page && pages.length) page = pages[0]!;
  });
  $effect(() => {
    const top = layouts.find((l): l is Layout => l in WIDTHS);
    if (!picked && top) layout = top; // the most used one
  });

  $effect(() => {
    if (!page) return;
    const ctl = new AbortController();
    api.analytics.heat(page, layout, from, to, ctl.signal, bots).then(
      (h) => (heat = h),
      (e) => {
        if (!ctl.signal.aborted) say('Heat map: ' + errorText(e));
      },
    );
    return () => ctl.abort();
  });

  // follow the framed page's height as it loads and lays out
  function watch() {
    const doc = frame?.contentDocument?.documentElement;
    if (!doc) return;
    const fit = () => (height = Math.min(MAX_HEIGHT, Math.max(400, doc.scrollHeight)));
    fit();
    new ResizeObserver(fit).observe(doc);
  }

  $effect(() => {
    const c = canvas;
    const h = heat;
    if (!c || !h) return;
    c.width = width;
    c.height = height;
    const g = c.getContext('2d');
    if (!g) return;
    g.clearRect(0, 0, width, height);
    const accent = getComputedStyle(c).getPropertyValue('--accent').trim() || '#2f5bd3';
    const top = Math.max(1, ...h.points.map((p) => p.n));
    for (const p of h.points) {
      const x = p.x * width;
      const grad = g.createRadialGradient(x, p.y, 0, x, p.y, RADIUS);
      const a = 0.25 + 0.6 * (p.n / top);
      grad.addColorStop(0, withAlpha(accent, a));
      grad.addColorStop(1, withAlpha(accent, 0));
      g.fillStyle = grad;
      g.fillRect(x - RADIUS, p.y - RADIUS, RADIUS * 2, RADIUS * 2);
    }
  });

  /** A #rrggbb (or #rgb) color at alpha a, as rgba() for the canvas. */
  function withAlpha(color: string, a: number): string {
    let h = color.replace('#', '');
    if (h.length === 3) h = [...h].map((c) => c + c).join('');
    const n = /^[0-9a-f]{6}$/i.test(h) ? parseInt(h, 16) : 0x2f5bd3;
    return `rgba(${n >> 16}, ${(n >> 8) & 255}, ${n & 255}, ${a.toFixed(2)})`;
  }
</script>

{#if !pages.length}
  <p class="muted">No pages viewed yet.</p>
{:else}
  <div class="toolbar">
    <select class="field" bind:value={page} aria-label="Page">
      {#each pages as p (p)}<option value={p}>{p}</option>{/each}
    </select>
    <select class="field narrow" bind:value={layout} onchange={() => (picked = true)} aria-label="Layout">
      {#each Object.keys(WIDTHS) as l (l)}<option value={l}>{l}</option>{/each}
    </select>
    <span class="muted">{heat?.clicks ?? 0} clicks</span>
  </div>
  {#if heat && !heat.clicks}
    <p class="muted">No clicks on {page} at {layout} width yet. Your own aren't counted while you're signed in.</p>
  {/if}

  <!-- the space we have; the frame inside is the layout's width, scaled down to fit it -->
  <div class="room" bind:clientWidth={box}>
    <div class="fit" style:width="{width * scale}px" style:height="{height * scale}px">
      <div class="stage" style:width="{width}px" style:height="{height}px" style:scale>
        {#key page + layout}
          <iframe bind:this={frame} src={page} title="{page} at {layout} width" tabindex="-1" onload={watch}
          ></iframe>
        {/key}
        <canvas bind:this={canvas} aria-hidden="true"></canvas>
      </div>
    </div>
  </div>

  {#if heat?.targets.length}
    <table class="table">
      <thead><tr><th>Clicked</th><th>Clicks</th></tr></thead>
      <tbody>
        {#each heat.targets as t (t.key)}
          <tr><td class:muted={!t.key}>{t.key || 'no link or button'}</td><td data-label="Clicks">{t.n}</td></tr>
        {/each}
      </tbody>
    </table>
  {/if}
{/if}

<style>
  .narrow {
    flex: 0 0 auto;
  }
  .room {
    margin-bottom: 1rem;
  }
  .fit {
    position: relative;
    overflow: hidden;
    margin: 0 auto;
    box-sizing: content-box;
    outline: 1px solid var(--bg2);
    border-radius: var(--radius);
  }
  .stage {
    position: absolute;
    top: 0;
    left: 0;
    transform-origin: 0 0;
  }
  iframe,
  canvas {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    border: 0;
  }
  iframe {
    pointer-events: none;
    background: var(--bg);
  }
  canvas {
    pointer-events: none;
  }
</style>
