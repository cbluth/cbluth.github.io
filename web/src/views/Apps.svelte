<script lang="ts">
  // The apps, as cards like the blog's: a picture (or a colored tile), then the name and a line.
  import View from '../components/View.svelte';
  import { APPS, type App } from '../lib/apps';
  import { hue } from '../lib/format';
  import { safeURL } from '../lib/markdown/markdown';

  let { apps = APPS }: { apps?: App[] } = $props();
  const external = (url: string) => /^https?:\/\//.test(url);
</script>

<View id="apps" wide>
  <h2>Apps</h2>
  {#if apps.length}
    <ul>
      {#each apps as app (app.url)}
        <li>
          <a
            class="card"
            href={safeURL(app.url)}
            target={external(app.url) ? '_blank' : undefined}
            rel={external(app.url) ? 'noopener' : undefined}
          >
            {#if app.image}
              <span class="cover"><img src={safeURL(app.image)} alt="" loading="lazy" /></span>
            {:else}
              <span class="cover tile" style:--h={hue(app.name)} aria-hidden="true">
                {app.icon ?? [...app.name][0]}
              </span>
            {/if}
            <span class="body">
              {#if app.tags?.length}
                <span class="tags">{#each app.tags as t (t)}<span>#{t}</span>{/each}</span>
              {/if}
              <h3>{app.name}</h3>
              <p>{app.description}</p>
            </span>
          </a>
        </li>
      {/each}
    </ul>
  {:else}
    <p class="empty muted">Nothing here yet. Check back soon.</p>
  {/if}
</View>

<style>
  ul {
    list-style: none;
    padding: 0;
    margin: 0;
    display: grid;
    gap: 1.25rem;
    grid-template-columns: repeat(auto-fill, minmax(min(17rem, 100%), 1fr));
  }
  .card {
    display: flex;
    flex-direction: column;
    height: 100%;
    overflow: hidden;
    border: 1px solid var(--bg2);
    border-radius: 14px;
    color: var(--fg);
    text-decoration: none;
    transition:
      border-color 0.2s,
      background-color 0.2s,
      transform 0.2s,
      box-shadow 0.2s;
  }
  .card:hover {
    border-color: var(--accent);
    background: var(--bg2);
    transform: translateY(-3px);
    box-shadow: 0 10px 24px rgb(0 0 0 / 0.18);
  }
  .cover {
    display: block;
    aspect-ratio: 16 / 9;
    overflow: hidden;
    background: var(--bg2);
  }
  .cover img {
    width: 100%;
    height: 100%;
    object-fit: cover;
    display: block;
    transition: transform 0.4s;
  }
  .card:hover .cover img {
    transform: scale(1.04);
  }
  .tile {
    display: grid;
    place-items: center;
    font-size: 3.5rem;
    font-weight: 700;
    color: rgb(255 255 255 / 0.9);
    background: linear-gradient(135deg, hsl(var(--h) 55% 45%), hsl(calc(var(--h) + 50) 60% 28%));
  }
  .body {
    display: block;
    padding: 1rem 1.2rem 1.2rem;
  }
  .tags {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
    margin-bottom: 0.35rem;
    font-size: 0.85rem;
    color: var(--muted);
  }
  h3 {
    margin: 0;
    font-size: 1.2rem;
    font-weight: 650;
    line-height: 1.3;
  }
  .card:hover h3 {
    color: var(--accent);
  }
  p {
    margin: 0.4rem 0 0;
    color: var(--muted);
  }
  .empty {
    padding: 2rem 0;
    text-align: center;
  }
</style>
