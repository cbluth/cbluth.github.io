<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { HTMLButtonAttributes } from 'svelte/elements';

  let {
    small = false,
    type = 'button',
    children,
    ...rest
  }: HTMLButtonAttributes & { small?: boolean; children: Snippet } = $props();
</script>

<button {type} class:small {...rest}>{@render children()}</button>

<style>
  button {
    font: inherit;
    color: var(--fg);
    background: var(--bg2);
    border: 1px solid var(--muted);
    border-radius: var(--radius);
    padding: 0.35rem 0.9rem;
    cursor: pointer;
  }
  button[aria-pressed='true'] {
    border-color: var(--accent);
    color: var(--accent);
  }
  button:hover:not(:disabled) {
    border-color: var(--accent);
    color: var(--accent);
  }
  button:disabled {
    opacity: 0.5;
    cursor: default;
  }
  .small {
    font-size: 0.8rem;
    padding: 0.15rem 0.5rem;
  }
</style>
