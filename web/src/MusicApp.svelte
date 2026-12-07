<script lang="ts">
  // /music/: the Music Player as its own app (music-main.ts), with none of the site around it.
  import PagesBanner from './components/PagesBanner.svelte';
  import Music from './views/Music.svelte';
</script>

<PagesBanner />
<main id="main"><Music app /></main>
