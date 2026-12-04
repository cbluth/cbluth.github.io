<script lang="ts">
  // A comment's ⋯ menu, for a signed-in admin: copy its link or text, delete it, or see every comment.
  import { api } from '../../lib/api';
  import type { Comment } from '../../lib/comments';
  import { href } from '../../lib/router.svelte';
  import { errorText } from '../admin/status';

  let {
    comment,
    link,
    onDeleted,
    say,
  }: { comment: Comment; link: string; onDeleted: () => void; say: (m: string) => void } = $props();

  let open = $state(false);
  let root: HTMLElement;

  async function copy(text: string) {
    open = false;
    try {
      await navigator.clipboard.writeText(text);
      say('Copied.');
    } catch {
      say("Couldn't copy.");
    }
  }

  async function remove() {
    open = false;
    if (!confirm(`Delete ${comment.name}'s comment?`)) return;
    try {
      await api.comments.remove(comment);
      onDeleted();
    } catch (e) {
      say('Delete failed: ' + errorText(e));
    }
  }
</script>

<svelte:window
  onclick={(e) => open && !root.contains(e.target as Node) && (open = false)}
  onkeydown={(e) => open && e.key === 'Escape' && (open = false)}
/>

<span class="menu" bind:this={root}>
  <button class="dots" aria-label="Comment actions" aria-haspopup="menu" aria-expanded={open} onclick={() => (open = !open)}>⋯</button>
  {#if open}
    <span class="items" role="menu">
      <button role="menuitem" onclick={() => copy(link)}>Copy link</button>
      <button role="menuitem" onclick={() => copy(comment.body)}>Copy text</button>
      <button role="menuitem" class="danger" onclick={remove}>Delete</button>
      <a role="menuitem" href={href({ view: 'admin', tab: 'comments' })}>All comments</a>
    </span>
  {/if}
</span>

<style>
  .menu {
    position: relative;
    margin-left: auto;
  }
  .dots {
    font: inherit;
    line-height: 1;
    color: var(--muted);
    background: none;
    border: 1px solid transparent;
    border-radius: var(--radius);
    padding: 0.1rem 0.45rem;
    cursor: pointer;
  }
  .dots:hover,
  .dots[aria-expanded='true'] {
    color: var(--fg);
    border-color: var(--bg2);
  }
  .items {
    position: absolute;
    right: 0;
    top: calc(100% + 0.25rem);
    z-index: 10;
    display: grid;
    min-width: 9rem;
    padding: 0.25rem;
    background: var(--bg);
    border: 1px solid var(--bg2);
    border-radius: var(--radius);
    box-shadow: 0 4px 16px rgb(0 0 0 / 0.15);
  }
  .items > * {
    font: inherit;
    font-size: 0.9rem;
    text-align: left;
    color: var(--fg);
    background: none;
    border: 0;
    border-radius: calc(var(--radius) - 2px);
    padding: 0.4rem 0.6rem;
    cursor: pointer;
    text-decoration: none;
  }
  .items > *:hover,
  .items > *:focus-visible {
    background: var(--bg2);
    outline: none;
  }
  .danger {
    color: var(--accent);
  }
</style>
