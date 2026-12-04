<script lang="ts">
  import { ICONS, theme } from '../lib/theme.svelte';
</script>

<button type="button" aria-label="Change theme" title="Change theme" onclick={() => theme.cycle()}>
  {ICONS[theme.current]}
</button>

<style>
  button {
    font-size: 1.35rem;
    line-height: 1;
    padding: 0.35rem;
    background: none;
    border: 0;
    cursor: pointer;
    transition: transform 0.4s;
  }
  button:hover {
    transform: scale(1.15);
  }
  button:active {
    transform: rotate(180deg);
  }
</style>
