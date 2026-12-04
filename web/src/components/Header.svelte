<script lang="ts">
  import { href, router, section, type Route } from '../lib/router.svelte';
  import ThemeToggle from './ThemeToggle.svelte';

  // admin isn't listed: it's reached only by its address
  const links: { label: string; route: Route }[] = [
    // { label: 'Home', route: { view: 'home' } },
    { label: 'About', route: { view: 'about' } },
    { label: 'Blog', route: { view: 'blog' } },
    { label: 'Apps', route: { view: 'apps' } },
  ];
  const current = $derived(section(router.route));
</script>

<header>
  <a class="brand" href={href({ view: 'home' })}>Cobin.io</a>
  <nav aria-label="Sections">
    {#each links as { label, route } (label)}
      <a href={href(route)} aria-current={current === route.view ? 'page' : undefined}>{label}</a>
    {/each}
    <ThemeToggle />
  </nav>
</header>

<style>
  header {
    position: sticky;
    top: 0;
    z-index: 1;
    display: flex;
    align-items: center;
    flex-wrap: wrap; /* very large text: the links go under the name rather than off the side */
    justify-content: space-between;
    gap: 0.25rem 1rem;
    padding: 0.6rem clamp(0.75rem, 4vw, 1.5rem);
    background: var(--bg2);
    transition: background-color 0.4s;
  }
  .brand {
    font-weight: 700;
    font-size: 1.2rem;
    color: var(--fg);
    text-decoration: none;
    transition: transform 0.2s;
  }
  .brand:hover {
    transform: scale(1.08);
  }
  nav {
    display: flex;
    align-items: center;
    gap: clamp(0.6rem, 3vw, 1.1rem);
  }
  nav a {
    color: var(--fg);
    text-decoration: none;
    font-size: 0.95rem;
  }
  nav a:hover {
    color: var(--accent);
  }
  nav a[aria-current='page'] {
    text-decoration: underline;
    text-underline-offset: 0.3em;
  }
  @media print {
    header {
      display: none;
    }
  }
</style>
