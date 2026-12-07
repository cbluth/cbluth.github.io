<script lang="ts">
  import type { Block } from '../../lib/markdown/markdown';
  import Block_ from './Block.svelte';
  import Code from './Code.svelte';
  import Mermaid from './Mermaid.svelte';
  import Inlines from './Inlines.svelte';

  let { block }: { block: Block } = $props();
</script>

{#if block.t === 'heading'}
  <svelte:element this={`h${block.level}`}><Inlines nodes={block.children} /></svelte:element>
{:else if block.t === 'para'}
  <p><Inlines nodes={block.children} /></p>
{:else if block.t === 'list'}
  <svelte:element this={block.ordered ? 'ol' : 'ul'}>
    {#each block.items as item, i (i)}<li><Inlines nodes={item} /></li>{/each}
  </svelte:element>
{:else if block.t === 'quote'}
  <blockquote>
    {#each block.children as b, i (i)}<Block_ block={b} />{/each}
  </blockquote>
{:else if block.t === 'code'}
  {#if block.lang?.toLowerCase() === 'mermaid'}
    <Mermaid text={block.text} />
  {:else}
    <Code text={block.text} lang={block.lang} />
  {/if}
{:else}
  <hr />
{/if}
