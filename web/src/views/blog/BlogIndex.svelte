<script lang="ts">
  import Button from '../../components/Button.svelte';
  import View from '../../components/View.svelte';
  import { api } from '../../lib/api';
  import {
    allTags,
    deletePost,
    deployedPosts,
    filterPosts,
    loadDoc,
    loadPosts,
    onPages,
    postFiles,
    setListed,
    SORTS,
    type Filter,
  } from '../../lib/blog';
  import { href } from '../../lib/router.svelte';
  import type { FileMeta, Post } from '../../lib/types';
  import { errorText } from '../admin/status';
  import Markdown from './Markdown.svelte';
  import PostCard from './PostCard.svelte';

  // blog/Readme.md is the intro; its own # heading replaces the "Blog" label
  const intro = loadDoc('Readme.md').catch(() => null);

  let posts = $state<Post[] | null>(null);
  let failed = $state(false);
  let message = $state('');
  const load = () =>
    loadPosts().then(
      (list) => (posts = list),
      () => (failed = true),
    );
  load();

  // signed in (the file list needs it): the uploaded files and the repo's posts, for the
  // admin buttons; null for everyone else
  let admin = $state<{ files: FileMeta[]; deployed: Set<string> } | null>(null);
  async function loadAdmin() {
    if (onPages()) return;
    try {
      const [files, deployed] = await Promise.all([api.files.list(), deployedPosts()]);
      admin = { files, deployed: new Set(deployed.map((p) => p.slug)) };
    } catch {
      admin = null;
    }
  }
  loadAdmin();

  let busy = $state(false);
  async function act(what: () => Promise<string | void>) {
    busy = true;
    try {
      const done = await what();
      if (done) {
        message = done;
        await Promise.all([load(), loadAdmin()]);
      }
    } catch (e) {
      message = 'Failed: ' + errorText(e);
    } finally {
      busy = false;
    }
  }

  const toggle = (post: Post) =>
    act(async () => {
      await setListed(post.slug, !!post.draft);
      return post.draft ? `Listed “${post.title}”.` : `Unlisted “${post.title}”: only its link finds it.`;
    });

  const remove = (post: Post) =>
    act(async () => {
      if (!admin) return;
      const deployed = admin.deployed.has(post.slug);
      if (!(await deletePost(post.slug, admin.files, deployed))) return;
      return deployed ? `Deleted the uploaded copy of “${post.title}”.` : `Deleted “${post.title}”.`;
    });

  const filter = $state<Filter>({ q: '', tag: '', sort: 'newest' });
  const tags = $derived(allTags(posts ?? []));
  const shown = $derived(filterPosts(posts ?? [], filter));
  const filtered = $derived(filter.q.trim() !== '' || filter.tag !== '');
  // the newest listed post gets the big card, unless the list is filtered or re-sorted
  const featured = $derived(!filtered && filter.sort === 'newest' ? shown.findIndex((p) => !p.draft) : -1);

  const pick = (t: string) => (filter.tag = filter.tag === t ? '' : t);
  const reset = () => Object.assign(filter, { q: '', tag: '', sort: 'newest' });
</script>

{#snippet tools(post: Post)}
  <a class="btn" href={href({ view: 'write', edit: post.slug })}>Edit</a>
  <Button small disabled={busy} onclick={() => toggle(post)}>{post.draft ? 'List' : 'Unlist'}</Button>
  {#if admin && postFiles(post.slug, admin.files).file}
    <Button small disabled={busy} onclick={() => remove(post)}>Delete</Button>
  {/if}
{/snippet}

<View id="blog" wide>
  {#await intro}
    <h2>Blog</h2>
  {:then doc}
    {#if !doc?.title}<h2>Blog</h2>{/if}
    {#if doc}<div class="intro"><Markdown blocks={doc.blocks} lead /></div>{/if}
  {/await}

  {#if admin}
    <div class="admin-bar">
      <a class="btn" href={href({ view: 'write' })}>+ New post</a>
      <a class="muted" href={href({ view: 'admin' })}>Admin</a>
    </div>
  {/if}

  {#if failed}
    <p class="muted">The blog is unreachable.</p>
  {:else if !posts}
    <p class="muted">Loading...</p>
  {:else if !posts.length}
    <p class="empty muted">Nothing here yet. Check back soon.</p>
  {:else}
    <div class="controls">
      <input type="search" placeholder="Search posts" aria-label="Search posts" bind:value={filter.q} />
      <select aria-label="Sort" bind:value={filter.sort}>
        {#each Object.entries(SORTS) as [key, label] (key)}<option value={key}>{label}</option>{/each}
      </select>
    </div>
    {#if tags.length}
      <div class="tags" role="group" aria-label="Tags">
        {#each tags as t (t)}
          <button type="button" aria-pressed={filter.tag === t} onclick={() => pick(t)}>#{t}</button>
        {/each}
      </div>
    {/if}

    {#if message}<p class="count muted" role="status">{message}</p>{/if}
    {#if filtered}
      <p class="count muted">
        {shown.length} of {posts.length} posts · <button type="button" class="link" onclick={reset}>Show all</button>
      </p>
    {/if}

    {#if shown.length}
      <ul>
        {#each shown as post, i (post.slug)}<PostCard
            {post}
            featured={i === featured}
            tools={admin ? tools : undefined}
          />{/each}
      </ul>
    {:else}
      <p class="empty muted">No posts match.</p>
    {/if}
  {/if}
</View>

<style>
  .intro {
    margin-bottom: 2rem;
  }
  .admin-bar {
    display: flex;
    align-items: center;
    gap: 1rem;
    margin-bottom: 1rem;
    font-size: 0.9rem;
  }
  .btn {
    font-size: 0.8rem;
    color: var(--fg);
    background: var(--bg2);
    border: 1px solid var(--muted);
    border-radius: var(--radius);
    padding: 0.15rem 0.5rem;
    text-decoration: none;
  }
  .admin-bar .btn {
    font-size: 0.9rem;
    padding: 0.35rem 0.9rem;
    border-color: var(--accent);
  }
  .btn:hover {
    border-color: var(--accent);
    color: var(--accent);
  }
  .controls {
    display: flex;
    gap: 0.6rem;
    margin-bottom: 0.8rem;
  }
  input,
  select {
    font: inherit;
    font-size: 0.95rem;
    color: var(--fg);
    background: var(--bg2);
    border: 1px solid var(--bg2);
    border-radius: 8px;
    padding: 0.45rem 0.7rem;
  }
  input {
    flex: 1;
    min-width: 0;
  }
  input:focus,
  select:focus {
    outline: none;
    border-color: var(--accent);
  }
  .tags {
    display: flex;
    flex-wrap: wrap;
    gap: 0.4rem;
    margin-bottom: 1.25rem;
  }
  .tags button {
    font: inherit;
    font-size: 0.85rem;
    color: var(--muted);
    background: none;
    border: 1px solid var(--bg2);
    border-radius: 999px;
    padding: 0.15rem 0.7rem;
    cursor: pointer;
  }
  .tags button:hover,
  .tags button[aria-pressed='true'] {
    color: var(--accent);
    border-color: var(--accent);
  }
  .count {
    font-size: 0.9rem;
    margin: 0 0 1rem;
  }
  .link {
    font: inherit;
    color: var(--accent);
    background: none;
    border: 0;
    padding: 0;
    cursor: pointer;
  }
  ul {
    list-style: none;
    padding: 0;
    margin: 0;
    display: grid;
    gap: 1.25rem;
    grid-template-columns: repeat(auto-fill, minmax(min(17rem, 100%), 1fr));
  }
  .empty {
    padding: 2rem 0;
    text-align: center;
  }
</style>
