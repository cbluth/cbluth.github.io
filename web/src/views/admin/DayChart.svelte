<script lang="ts">
  // Visitors and views per day, as bars (every day in the range, empty ones too): visitors in
  // front of views, on one scale; hover a day for its numbers, or open the table.
  import { day } from '../../lib/format';

  let {
    from,
    to,
    days,
    names = ['Visitors', 'Views'],
  }: {
    from: string;
    to: string;
    days: { date: string; views: number; visitors: number }[];
    names?: [front: string, back: string]; // what visitors (in front) and views count
  } = $props();
  const [front, back] = $derived(names);

  const H = 128; // plot height, px
  const GAP = 2; // between bars
  let W = $state(600); // plot width, px

  const rows = $derived.by(() => {
    const by = new Map(days.map((d) => [d.date, d]));
    const out: { date: string; views: number; visitors: number }[] = [];
    for (let t = Date.parse(from + 'T00:00:00Z'); t <= Date.parse(to + 'T00:00:00Z'); t += 864e5) {
      const date = new Date(t).toISOString().slice(0, 10);
      out.push(by.get(date) ?? { date, views: 0, visitors: 0 });
    }
    return out;
  });
  const top = $derived(Math.max(1, ...rows.map((r) => r.views)));
  const STEP = $derived(W / Math.max(1, rows.length)); // per day
  let hover = $state(-1);

  /** A bar from the baseline up to y, its top corners rounded. */
  function bar(x: number, h: number): string {
    const w = Math.max(1, STEP - GAP);
    const r = Math.min(4, h, w / 2);
    const y = H - h;
    return `M${x},${H}V${y + r}Q${x},${y} ${x + r},${y}H${x + w - r}Q${x + w},${y} ${x + w},${y + r}V${H}Z`;
  }
</script>

<figure>
  <figcaption>
    Per day
    <span class="key"><i class="sw visitors"></i>{front}</span>
    <span class="key"><i class="sw views"></i>{back}</span>
  </figcaption>
  <div class="plot" bind:clientWidth={W}>
    <svg width={W} height={H} viewBox="0 0 {W} {H}" role="img" aria-label="{front} and {back.toLowerCase()} per day, {from} to {to}">
      <line class="grid" x1="0" x2={W} y1="0.5" y2="0.5" />
      {#each rows as r, i (r.date)}
        {#if r.views}
          <path class="bar views" class:on={hover === i} d={bar(i * STEP + GAP / 2, (r.views / top) * H)} />
          <path class="bar" class:on={hover === i} d={bar(i * STEP + GAP / 2, (r.visitors / top) * H)} />
        {/if}
        <rect
          class="hit"
          x={i * STEP}
          y="0"
          width={STEP}
          height={H}
          role="presentation"
          onpointerenter={() => (hover = i)}
          onpointerleave={() => (hover = -1)}
        />
      {/each}
      <line class="base" x1="0" x2={W} y1={H - 0.5} y2={H - 0.5} />
    </svg>
    <span class="max">{top}</span>
    {#if hover >= 0}
      {@const r = rows[hover]!}
      <div
        class="tip"
        style:left="{((hover + 0.5) / rows.length) * 100}%"
        style:translate={hover < rows.length / 4 ? '-1rem' : hover > (rows.length * 3) / 4 ? 'calc(-100% + 1rem)' : '-50%'}
      >
        <strong>{day(r.date)}</strong><br />{r.visitors} {front.toLowerCase()} · {r.views} {back.toLowerCase()}
      </div>
    {/if}
  </div>
  <div class="axis"><span>{day(from)}</span><span>{day(to)}</span></div>
  <details>
    <summary>As a table</summary>
    <table class="table">
      <thead><tr><th>Day</th><th>{front}</th><th>{back}</th></tr></thead>
      <tbody>
        {#each rows.filter((r) => r.views).reverse() as r (r.date)}
          <tr><td>{day(r.date)}</td><td data-label={front}>{r.visitors}</td><td data-label={back}>{r.views}</td></tr>
        {:else}
          <tr><td colspan="3" class="muted">none yet</td></tr>
        {/each}
      </tbody>
    </table>
  </details>
</figure>

<style>
  figure {
    margin: 0 0 1rem;
  }
  figcaption {
    font-size: 0.8rem;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.08em;
    color: var(--muted);
    margin-bottom: 0.5rem;
  }
  .plot {
    position: relative;
  }
  svg {
    display: block;
  }
  .bar {
    fill: var(--accent);
    opacity: 0.85;
  }
  .bar.on {
    opacity: 1;
  }
  .bar.views {
    opacity: 0.35;
  }
  .bar.views.on {
    opacity: 0.5;
  }
  .key {
    margin-left: 1rem;
    text-transform: none;
    letter-spacing: 0;
    font-weight: 400;
  }
  .sw {
    display: inline-block;
    width: 0.7rem;
    height: 0.7rem;
    border-radius: 2px;
    margin-right: 0.35rem;
    vertical-align: -0.05rem;
    background: var(--accent);
  }
  .sw.views {
    opacity: 0.35;
  }
  .hit {
    fill: transparent;
  }
  .grid {
    stroke: var(--bg2);
  }
  .base {
    stroke: var(--muted);
  }
  .max {
    position: absolute;
    top: -0.1rem;
    left: 0;
    font-size: 0.75rem;
    color: var(--muted);
    background: var(--bg);
    padding-right: 0.25rem;
  }
  .axis {
    display: flex;
    justify-content: space-between;
    font-size: 0.75rem;
    color: var(--muted);
    margin-top: 0.25rem;
  }
  .tip {
    position: absolute;
    bottom: calc(100% + 0.25rem);
    background: var(--bg2);
    color: var(--fg);
    border: 1px solid var(--muted);
    border-radius: var(--radius);
    padding: 0.3rem 0.55rem;
    font-size: 0.8rem;
    white-space: nowrap;
    pointer-events: none;
    z-index: 1;
  }
  details {
    margin-top: 0.5rem;
    font-size: 0.9rem;
  }
  summary {
    cursor: pointer;
    color: var(--muted);
  }
</style>
