<script lang="ts">
  // The site cache: upstream pages kept in memory (pkg/proxy/cache.go).
  import Button from '../../components/Button.svelte';
  import { api } from '../../lib/api';
  import { size, timeLeft } from '../../lib/format';
  import type { CacheEntry, CacheStats } from '../../lib/types';
  import { errorText, type Say } from './status';

  let { say }: { say: Say } = $props();

  let stats = $state<CacheStats | null>(null);

  async function refresh() {
    try {
      stats = await api.cache.stats();
    } catch (e) {
      say('Cache: ' + errorText(e));
    }
  }
  $effect(() => {
    refresh();
  });

  const summary = $derived.by(() => {
    if (!stats) return 'Loading...';
    if (!stats.enabled) return 'The cache is off (cache.ttl is 0, or there is no upstream).';
    const total = stats.hits + stats.misses;
    const rate = total ? `${Math.round((100 * stats.hits) / total)}% hits (${stats.hits} of ${total})` : 'no requests yet';
    return `${stats.entries.length} pages, ${size(stats.bytes)} of ${size(stats.max_bytes)}, TTL ${stats.ttl}, ${rate}`;
  });

  async function purge(e?: CacheEntry) {
    if (!e && !confirm('Empty the whole cache?')) return;
    const path = e?.path.split('?')[0];
    try {
      const n = await api.cache.purge(path);
      say(path ? `Purged ${path}.` : `Cache purged: ${n} entries.`);
    } catch (err) {
      say('Purge failed: ' + errorText(err));
    }
    refresh();
  }
</script>

<p class="muted">{summary}</p>
<div class="toolbar">
  <Button onclick={() => purge()}>Purge all</Button>
  <Button onclick={refresh}>Refresh</Button>
</div>

{#if stats?.enabled}
  <table class="table">
    <thead><tr><th>Path</th><th>Status</th><th>Size</th><th>Hits</th><th>Expires in</th><th></th></tr></thead>
    <tbody>
      {#each stats.entries as e (e.path)}
        <tr>
          <td>
            <a
              href={e.path}
              target="_blank"
              title="{e.type} · {e.encodings.join(', ')} · cached {new Date(e.stored).toLocaleTimeString()}"
              >{e.path}</a
            >
          </td>
          <td data-label="Status">{e.status}</td>
          <td data-label="Size">{size(e.size)}</td>
          <td data-label="Hits">{e.hits}</td>
          <td data-label="Expires in">{timeLeft(e.expires)}</td>
          <td><Button small onclick={() => purge(e)}>Purge</Button></td>
        </tr>
      {:else}
        <tr><td colspan="6" class="muted">empty</td></tr>
      {/each}
    </tbody>
  </table>
{/if}

