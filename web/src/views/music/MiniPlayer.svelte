<script lang="ts">
  // Pinned to the bottom of the other views while there's a track: what's playing (a link
  // to the player), previous, play/pause, next, and a thin progress line.
  import { href } from '../../lib/router.svelte';
  import { player } from '../../lib/player.svelte';
  import Controls from './Controls.svelte';
  import Tile from './Tile.svelte';

  const t = $derived(player.current);
  const done = $derived(player.duration > 0 ? Math.min(1, player.time / player.duration) : 0);
</script>

{#if t}
  <div class="mini" role="region" aria-label="Music player">
    <span class="line" style:--done={done}></span>
    <a class="what" href={href({ view: 'music' })} title="Open the player">
      <Tile track={t} size="2.4rem" />
      <span class="names">
        <b>{t.title}</b>
        {#if t.artist || t.album}<span class="muted">{t.artist ?? t.album}</span>{/if}
      </span>
    </a>
    <Controls compact />
  </div>
{/if}

<style>
  .mini {
    position: sticky;
    bottom: 0;
    z-index: 1;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.75rem;
    padding: 0.5rem 1rem;
    background: var(--bg2);
    box-shadow: 0 -4px 16px rgb(0 0 0 / 0.15);
  }
  .line {
    position: absolute;
    top: 0;
    left: 0;
    height: 2px;
    width: calc(var(--done) * 100%);
    background: var(--accent);
  }
  .what {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    min-width: 0;
    color: var(--fg);
    text-decoration: none;
  }
  .names {
    display: flex;
    flex-direction: column;
    min-width: 0;
    font-size: 0.9rem;
    line-height: 1.3;
  }
  .names > * {
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }
  .names .muted {
    font-size: 0.8rem;
  }
  @media print {
    .mini {
      display: none;
    }
  }
</style>
