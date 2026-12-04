<script lang="ts">
  // A parsed Markdown document (lib/markdown), with the blog's prose styles.
  import type { Block as BlockT } from '../../lib/markdown/markdown';
  import Block from './Block.svelte';

  let { blocks, lead = false }: { blocks: BlockT[]; lead?: boolean } = $props();
</script>

<div class="prose" class:lead>
  {#each blocks as block, i (i)}<Block {block} />{/each}
</div>

<style>
  .prose {
    overflow-wrap: break-word;
    font-size: 1.075rem;
    line-height: 1.75;
  }
  .prose :global(:is(p, ul, ol, blockquote)) {
    margin: 0 0 1.15rem;
  }
  .prose :global(h1) {
    font-size: clamp(1.9rem, 5vw, 2.5rem);
    letter-spacing: -0.02em;
  }
  .prose :global(:is(h2, h3, h4, h5, h6)) {
    color: var(--fg);
    text-transform: none;
    letter-spacing: -0.01em;
    line-height: 1.3;
    font-weight: 650;
  }
  .prose :global(h2) {
    margin: 2.5rem 0 0.9rem;
    padding-bottom: 0.35rem;
    font-size: 1.45rem;
    border-bottom: 1px solid var(--bg2);
  }
  .prose :global(h3) {
    margin: 2rem 0 0.6rem;
    font-size: 1.2rem;
  }
  .prose :global(:is(h4, h5, h6)) {
    margin: 1.5rem 0 0.5rem;
    font-size: 1rem;
  }
  .prose :global(strong) {
    font-weight: 650;
    color: var(--fg);
  }
  .prose :global(a) {
    text-decoration-thickness: 1px;
  }
  .prose :global(a:hover) {
    text-decoration-thickness: 2px;
  }
  .prose :global(:is(ul, ol)) {
    padding-left: 1.4rem;
  }
  .prose :global(li) {
    margin: 0.3rem 0;
    padding-left: 0.25rem;
  }
  .prose :global(li::marker) {
    color: var(--accent);
  }
  .prose :global(ol li::marker) {
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }
  .prose :global(:not(pre) > code) {
    font: 0.88em/1.5 var(--mono);
    background: var(--bg2);
    padding: 0.12em 0.4em;
    border-radius: 5px;
  }
  .prose :global(blockquote) {
    padding: 0.75rem 1.1rem;
    border-left: 4px solid var(--accent);
    border-radius: 0 8px 8px 0;
    background: color-mix(in srgb, var(--accent) 8%, transparent);
    font-style: italic;
  }
  .prose :global(blockquote > :last-child) {
    margin-bottom: 0;
  }
  .prose :global(hr) {
    border: 0;
    height: 1px;
    background: var(--bg2);
    margin: 2.5rem auto;
    width: 40%;
  }
  .prose :global(img) {
    display: block;
    max-width: 100%;
    height: auto;
    margin: 1.5rem auto;
    border-radius: 10px;
    box-shadow: 0 6px 20px rgb(0 0 0 / 0.15);
  }
  /* the blog intro: its first paragraph reads as a lead */
  .lead :global(h1 + p) {
    font-size: 1.15rem;
    color: var(--muted);
  }
</style>
