<script lang="ts">
  import type { Component } from 'svelte';
  import GitHub from './icons/GitHub.svelte';
  import LinkedIn from './icons/LinkedIn.svelte';

  const profiles: { name: string; url: string; icon: Component }[] = [
    { name: 'GitHub', url: 'https://github.com/cbluth', icon: GitHub },
    { name: 'LinkedIn', url: 'https://www.linkedin.com/in/cbluth/', icon: LinkedIn },
  ];
</script>

<nav aria-label="Profiles">
  {#each profiles as { name, url, icon: Icon } (url)}
    <a href={url} rel="me noopener" target="_blank" title={name} aria-label={name}><Icon /></a>
  {/each}
</nav>

<style>
  nav {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 0.5rem clamp(0.75rem, 4vw, 1.25rem);
  }
  a {
    color: var(--fg);
    display: block;
    padding: 0.35rem;
    transition:
      transform 0.2s,
      color 0.2s;
  }
  a:hover {
    color: var(--accent);
    transform: scale(1.15);
  }
  a :global(svg) {
    width: 1.6rem;
    height: 1.6rem;
    display: block;
  }
</style>
