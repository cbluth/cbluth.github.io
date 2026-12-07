<script lang="ts">
  // One page of the site. Inactive views aren't rendered, except that home and about
  // both stay in the page (hidden on screen) so printing shows both, as it always has.
  import type { Snippet } from 'svelte';

  interface Props {
    id: string;
    /** false: in the page for print only */
    active?: boolean;
    /** the landing view: centered, its own spacing, no rule above */
    hero?: boolean;
    wide?: boolean;
    children: Snippet;
  }
  let { id, active = true, hero = false, wide = false, children }: Props = $props();
</script>

<section {id} class="view" class:hero class:wide class:print-only={!active}>
  {@render children()}
</section>

<style>
  .view {
    max-width: var(--width);
    margin: 0 auto;
    padding: 2.25rem clamp(1rem, 5vw, 1.5rem);
    width: 100%;
    border-top: 1px solid var(--bg2);
    animation: view-in 0.25s ease-out;
  }
  .wide {
    max-width: var(--width-wide);
  }
  /* paragraphs in a view; :where keeps it weaker than any component's own (e.g. post text) */
  :where(.view) :global(p) {
    margin: 0 0 0.75rem;
  }
  .hero {
    border-top: 0;
    text-align: center;
    padding: 2.5rem clamp(1rem, 5vw, 1.5rem) 3rem;
  }
  .print-only {
    display: none;
  }
  @keyframes view-in {
    from {
      opacity: 0;
      transform: translateY(6px);
    }
  }
  @media print {
    .print-only {
      display: block;
    }
    .view {
      break-inside: avoid;
      animation: none;
    }
    .hero {
      padding: 0 0 1rem;
    }
  }
</style>
