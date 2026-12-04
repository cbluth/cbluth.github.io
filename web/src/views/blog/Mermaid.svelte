<script lang="ts">
  // A ```mermaid block drawn as a diagram, following the site's theme. Strict security: no
  // scripts or HTML from the text. On an error, the source shows instead, with the error.
  import mermaid from 'mermaid';
  import { theme } from '../../lib/theme.svelte';

  let { text }: { text: string } = $props();

  let svg = $state('');
  let error = $state('');

  const DARK = new Set(['dark', 'midnight']);
  let seq = 0;

  $effect(() => {
    const src = text;
    const look = DARK.has(theme.current) ? 'dark' : theme.current === 'solarized' ? 'neutral' : 'default';
    let stale = false;
    mermaid.initialize({ startOnLoad: false, securityLevel: 'strict', theme: look, fontFamily: 'inherit' });
    mermaid
      .render(`mermaid-${Date.now()}-${seq++}`, src)
      .then(({ svg: out }) => {
        if (!stale) [svg, error] = [out, ''];
      })
      .catch((e: unknown) => {
        if (!stale) [svg, error] = ['', e instanceof Error ? e.message : String(e)];
      });
    return () => {
      stale = true;
    };
  });
</script>

{#if svg}
  <!-- mermaid's own SVG, rendered with securityLevel "strict" (sanitized) -->
  <figure class="mermaid">{@html svg}</figure>
{:else}
  <pre class="source"><code>{text}</code></pre>
  {#if error}<p class="error">Diagram error: {error}</p>{/if}
{/if}

<style>
  .mermaid {
    margin: 0 0 1.15rem;
    padding: 1rem;
    overflow-x: auto;
    text-align: center;
    background: var(--bg2);
    border-radius: 10px;
  }
  .mermaid :global(svg) {
    max-width: 100%;
    height: auto;
  }
  .source {
    margin: 0 0 0.5rem;
    padding: 1rem 1.15rem;
    overflow-x: auto;
    background: var(--bg2);
    border-radius: 10px;
    opacity: 0.6;
  }
  .error {
    margin: 0 0 1.15rem;
    font-size: 0.85rem;
    color: var(--muted);
  }
</style>
