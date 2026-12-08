<script lang="ts">
  // A date range: the last N days, or any from–to. from and to are YYYY-MM-DD (UTC, as analytics
  // keeps days).
  let { from = $bindable(), to = $bindable(), days = 30 }: { from: string; to: string; days?: number } = $props();

  const PRESETS = [1, 7, 30, 90, 365];
  const iso = (d: Date) => d.toISOString().slice(0, 10);
  const today = () => iso(new Date());
  const ago = (n: number) => iso(new Date(Date.now() - (n - 1) * 864e5));

  // svelte-ignore state_referenced_locally
  let pick = $state(String(days)); // a preset's days, or 'custom'
  $effect.pre(() => {
    if (pick !== 'custom') [from, to] = [ago(+pick), today()];
  });

  // keep from ≤ to
  const setFrom = (v: string) => v && ([from, to] = [v, v > to ? v : to]);
  const setTo = (v: string) => v && ([from, to] = [v < from ? v : from, v]);
</script>

<span class="range">
  <select bind:value={pick} aria-label="Range">
    {#each PRESETS as n (n)}
      <option value={String(n)}>{n === 1 ? 'Today' : n === 365 ? 'Last year' : `Last ${n} days`}</option>
    {/each}
    <option value="custom">Dates…</option>
  </select>
  {#if pick === 'custom'}
    <input type="date" aria-label="From" value={from} max={today()} onchange={(e) => setFrom(e.currentTarget.value)} />
    –
    <input type="date" aria-label="To" value={to} max={today()} onchange={(e) => setTo(e.currentTarget.value)} />
  {/if}
</span>

<style>
  .range {
    display: inline-flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.3rem;
  }
  select,
  input {
    font: inherit;
    font-size: 0.85em;
    color: var(--fg);
    background: var(--bg2);
    border: 1px solid var(--muted);
    border-radius: var(--radius);
    padding: 0.1rem 0.35rem;
  }
</style>
