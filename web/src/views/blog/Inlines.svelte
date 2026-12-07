<script lang="ts">
  import type { Inline } from '../../lib/markdown/markdown';
  import Inlines from './Inlines.svelte';

  let { nodes }: { nodes: Inline[] } = $props();
</script>

{#each nodes as n, i (i)}
  {#if n.t === 'text'}{n.text}{:else if n.t === 'code'}<code>{n.text}</code>{:else if n.t === 'strong'}<strong
      ><Inlines nodes={n.children} /></strong
    >{:else if n.t === 'em'}<em><Inlines nodes={n.children} /></em>{:else if n.t === 'link'}<a href={n.href}
      ><Inlines nodes={n.children} /></a
    >{:else}<img src={n.src} alt={n.alt} loading="lazy" />{/if}
{/each}
