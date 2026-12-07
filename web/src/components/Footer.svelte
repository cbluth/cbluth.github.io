<script lang="ts">
  import { href, router } from '../lib/router.svelte';
  import PageStats from './PageStats.svelte';

  const year = new Date().getFullYear();
  // on the about page, the heart is a quiet way into admin (which isn't in the nav)
  const secret = $derived(router.route.view === 'about');
</script>

<footer>
  <PageStats />
  Built with {#if secret}<a href={href({ view: 'admin' })} title="Admin">♥</a>{:else}♥{/if}
  in Amsterdam, NL · © {year}
</footer>

<style>
  footer {
    width: 100%;
    max-width: var(--width);
    margin: 0 auto;
    padding: 2rem 1.5rem 3rem;
    text-align: center;
    color: var(--muted);
    font-size: 0.9rem;
    border-top: 1px solid var(--bg2);
  }
  /* looks like the plain heart until hovered */
  a {
    color: inherit;
    text-decoration: none;
  }
  a:hover {
    color: var(--accent);
  }
</style>
