<script lang="ts" generics="T extends string">
  // A row of tabs (ARIA tablist); the parent shows the panel for `selected`.
  let { tabs, selected = $bindable() }: { tabs: { id: T; label: string }[]; selected: T } = $props();
</script>

<div role="tablist" aria-label="Admin">
  {#each tabs as tab (tab.id)}
    <button
      type="button"
      role="tab"
      aria-selected={selected === tab.id}
      aria-controls="panel-{tab.id}"
      onclick={() => (selected = tab.id)}>{tab.label}</button
    >
  {/each}
</div>

<style>
  div {
    display: flex;
    gap: 0.25rem;
    margin: 1.5rem 0 1rem;
    border-bottom: 1px solid var(--bg2);
    overflow-x: auto;
    scrollbar-width: none;
  }
  button {
    font: inherit;
    color: var(--muted);
    background: none;
    border: 0;
    border-bottom: 2px solid transparent;
    padding: 0.35rem 0.8rem;
    margin-bottom: -1px;
    cursor: pointer;
  }
  @media (max-width: 30rem) {
    button {
      padding: 0.35rem 0.55rem;
    }
  }
  button:hover {
    color: var(--fg);
  }
  button[aria-selected='true'] {
    color: var(--accent);
    border-bottom-color: var(--accent);
  }
</style>
