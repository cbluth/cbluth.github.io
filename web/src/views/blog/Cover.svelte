<script lang="ts">
  // A post's picture: its image, or a colored tile with its initial (hue from the slug).
  import { hue } from '../../lib/format';
  import { safeURL } from '../../lib/markdown/markdown';
  import type { Post } from '../../lib/types';

  let { post }: { post: Post } = $props();
</script>

{#if post.image}
  <span class="cover"><img src={safeURL(post.image)} alt={post.image_alt ?? ''} loading="lazy" /></span>
{:else}
  <span class="cover blank" style:--h={hue(post.slug)} aria-hidden="true">{[...post.title][0] ?? '·'}</span>
{/if}

<style>
  .cover {
    display: block;
    aspect-ratio: 16 / 9;
    overflow: hidden;
    background: var(--bg2);
  }
  img {
    width: 100%;
    height: 100%;
    object-fit: cover;
    display: block;
    transition: transform 0.4s;
  }
  :global(a:hover) > .cover img {
    transform: scale(1.04);
  }
  .blank {
    display: grid;
    place-items: center;
    font-size: 3rem;
    font-weight: 700;
    color: rgb(255 255 255 / 0.9);
    background: linear-gradient(135deg, hsl(var(--h) 55% 45%), hsl(calc(var(--h) + 50) 60% 28%));
  }
</style>
