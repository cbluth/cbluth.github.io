<script lang="ts">
  import Footer from './components/Footer.svelte';
  import Header from './components/Header.svelte';
  import PagesBanner from './components/PagesBanner.svelte';
  import { onPages } from './lib/blog';
  import * as device from './lib/device';
  import { router, section } from './lib/router.svelte';
  import About from './views/About.svelte';
  import Apps from './views/Apps.svelte';
  import Music from './views/Music.svelte';
  import MiniPlayer from './views/music/MiniPlayer.svelte';
  import Home from './views/Home.svelte';
  import Admin from './views/admin/Admin.svelte';
  import BlogIndex from './views/blog/BlogIndex.svelte';
  import PostView from './views/blog/PostView.svelte';
  import Write from './views/blog/Write.svelte';

  $effect(() => router.start());
  // a remembered browser whose session ran out: signed in again (so its visits aren't counted)
  $effect(() => {
    if (!onPages()) device.resume();
  });

  const current = $derived(section(router.route));

  const titles: Record<string, string> = { about: 'About', apps: 'Apps', blog: 'Blog', admin: 'Admin' };
  const title = $derived(titles[current] ? `${titles[current]} · Cobin.io` : 'Cobin.io');

  // a new view starts at the top (the skip link's #main isn't a route change)
  $effect(() => {
    void router.route;
    window.scrollTo(0, 0);
  });
</script>

<svelte:head>
  <!-- a post and an app set their own title -->
  {#if router.route.view !== 'post' && router.route.view !== 'music'}<title>{title}</title>{/if}
</svelte:head>

<a class="skip" href="#main">Skip to content</a>
<PagesBanner />
<Header />
<main id="main">
  {#if current === 'home' || current === 'about'}
    <Home active={current === 'home'} />
    <About active={current === 'about'} />
  {:else if router.route.view === 'post'}
    <PostView slug={router.route.slug} />
  {:else if router.route.view === 'write'}
    <Write edit={router.route.edit} />
  {:else if router.route.view === 'music'}
    <Music />
  {:else if current === 'apps'}
    <Apps />
  {:else if current === 'blog'}
    <BlogIndex />
  {:else}
    {@const r = router.route.view === 'admin' ? router.route : null}
    <Admin tab={r?.tab} pair={r?.pair} claim={r?.claim} approve={r?.approve} />
  {/if}
</main>
<Footer />
{#if router.route.view !== 'music'}<MiniPlayer />{/if}

<style>
  main {
    flex: 1;
  }
  .skip {
    position: absolute;
    left: -999px;
  }
  .skip:focus {
    left: 1rem;
    top: 1rem;
    z-index: 2;
    background: var(--bg2);
    padding: 0.5rem 1rem;
  }
  @media print {
    .skip {
      display: none;
    }
  }
</style>
