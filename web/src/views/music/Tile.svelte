<script lang="ts">
  // A track's picture: its cover, else a colored tile (hue from its album, else its title) with a note.
  import { hue } from '../../lib/format';
  import type { Track } from '../../lib/music';

  let { track, size = '3rem' }: { track?: Track; size?: string } = $props();
</script>

{#if track?.cover}
  <img class="tile" src={track.cover} alt="" style:--size={size} />
{:else}
  <span class="tile" style:--h={hue(track?.album ?? track?.title ?? '')} style:--size={size} aria-hidden="true">♪</span>
{/if}

<style>
  .tile {
    flex: none;
    display: grid;
    place-items: center;
    width: var(--size);
    height: var(--size);
    border-radius: calc(var(--size) / 6);
    font-size: calc(var(--size) * 0.45);
    color: rgb(255 255 255 / 0.9);
    background: linear-gradient(135deg, hsl(var(--h) 55% 45%), hsl(calc(var(--h) + 50) 60% 28%));
  }
  img.tile {
    object-fit: cover;
    background: var(--bg2);
  }
</style>
