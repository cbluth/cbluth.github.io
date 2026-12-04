<script lang="ts">
  import type { Snippet } from 'svelte';
  import { href } from '../../lib/router.svelte';
  import type { Post } from '../../lib/types';
  import Cover from './Cover.svelte';
  import PostMeta from './PostMeta.svelte';

  // tools: buttons over the card's corner (the blog list's admin actions)
  let {
    post,
    featured = false,
    tools,
  }: { post: Post; featured?: boolean; tools?: Snippet<[Post]> } = $props();
</script>

<li class:featured class:unlisted={post.draft}>
  <a class="card" href={href({ view: 'post', slug: post.slug })}>
    <Cover {post} />
    <div class="body">
      {#if post.draft}<span class="badge">Unlisted</span>{/if}
      <PostMeta {post} />
      <h3>{post.title}</h3>
      {#if post.summary}<p>{post.summary}</p>{/if}
    </div>
  </a>
  {#if tools}<div class="tools">{@render tools(post)}</div>{/if}
</li>

<style>
  li {
    position: relative;
  }
  .unlisted .card {
    border-style: dashed;
    opacity: 0.6;
  }
  .unlisted .card:hover {
    opacity: 1;
  }
  .badge {
    display: inline-block;
    margin-bottom: 0.35rem;
    font-size: 0.75rem;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.08em;
    color: var(--accent);
  }
  .tools {
    position: absolute;
    top: 0.6rem;
    right: 0.6rem;
    display: flex;
    gap: 0.3rem;
  }
  .card {
    --tag-bg: var(--bg);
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
  .body {
    padding: 1rem 1.2rem 1.2rem;
  }
  .body :global(.meta) {
    margin-bottom: 0.35rem;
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
  .featured {
    grid-column: 1 / -1;
  }
  .featured h3 {
    font-size: 1.6rem;
  }
  @media (min-width: 44rem) {
    .featured .card {
      flex-direction: row;
    }
    .featured .card > :global(.cover) {
      flex: 0 0 55%;
      aspect-ratio: auto;
      min-height: 16rem;
    }
    .featured .body {
      align-self: center;
      padding: 1.5rem 1.75rem;
    }
  }
</style>
