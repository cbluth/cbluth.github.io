<script lang="ts">
  // Shuffle, previous, play/pause, next, repeat (compact: only the middle three).
  import { player } from '../../lib/player.svelte';
  import Icon from './Icon.svelte';

  let { compact = false }: { compact?: boolean } = $props();
  const repeatLabel = $derived(
    player.repeat === 'one' ? 'Repeat: this track' : player.repeat === 'all' ? 'Repeat: all' : 'Repeat: off',
  );
</script>

<div class="controls" class:compact>
  {#if !compact}
    <button type="button" title="Shuffle" aria-pressed={player.shuffle} onclick={() => player.toggleShuffle()}>
      <Icon name="shuffle" size={20} />
    </button>
  {/if}
  <button type="button" title="Previous" onclick={() => player.prev()}><Icon name="prev" /></button>
  <button type="button" class="main" title={player.playing ? 'Pause' : 'Play'} onclick={() => player.toggle()}>
    <Icon name={player.playing ? 'pause' : 'play'} size={compact ? 22 : 30} />
  </button>
  <button type="button" title="Next" onclick={() => player.next()}><Icon name="next" /></button>
  {#if !compact}
    <button
      type="button"
      title={repeatLabel}
      aria-pressed={player.repeat !== 'off'}
      onclick={() => player.cycleRepeat()}
    >
      <Icon name={player.repeat === 'one' ? 'repeatOne' : 'repeat'} size={20} />
    </button>
  {/if}
</div>

<style>
  .controls {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 0.5rem;
  }
  button {
    display: grid;
    place-items: center;
    color: var(--fg);
    background: none;
    border: 0;
    border-radius: 999px;
    padding: 0.4rem;
    cursor: pointer;
  }
  button:hover {
    color: var(--accent);
  }
  button[aria-pressed='false'] {
    color: var(--muted);
  }
  button[aria-pressed='true'] {
    color: var(--accent);
  }
  .main {
    color: var(--bg);
    background: var(--fg);
    padding: 0.7rem;
  }
  .main:hover {
    color: var(--bg);
    background: var(--accent);
  }
  .compact {
    gap: 0.15rem;
  }
  .compact .main {
    padding: 0.45rem;
  }
</style>
