<script lang="ts">
  import View from '../../components/View.svelte';
  import { loadDoc, loadPosts, validSlug } from '../../lib/blog';
  import { images, safeURL, type Block } from '../../lib/markdown/markdown';
  import { href } from '../../lib/router.svelte';
  import type { Post } from '../../lib/types';
  import Comments from './Comments.svelte';
  import Markdown from './Markdown.svelte';
  import PostAdmin from './PostAdmin.svelte';
  import PostMeta from './PostMeta.svelte';

  let { slug }: { slug: string } = $props();

  interface Loaded {
    title: string;
    post?: Post;
    body: Block[];
    cover?: string;
  }

  async function load(slug: string): Promise<Loaded | null> {
    const [doc, posts] = await Promise.all([
      validSlug(slug) ? loadDoc(slug + '.md') : null,
      loadPosts().catch(() => []),
    ]);
    if (!doc) return null;
    const post = posts.find((p) => p.slug === slug);
    // the first # heading is shown as the title, above the date and cover
    const first = doc.blocks.findIndex((b) => b.t === 'heading' && b.level === 1);
    return {
      title: doc.title ?? post?.title ?? slug,
      post,
      body: first < 0 ? doc.blocks : doc.blocks.filter((_, i) => i !== first),
      cover: post?.image && !images(doc).includes(post.image) ? post.image : undefined,
    };
  }

  // undefined: loading; null: no such post
  let loaded = $state<Loaded | null | undefined>(undefined);
  let failed = $state(false);
  let version = $state(0); // bumped when the admin bar changes the post
  let showing = ''; // the slug on screen: a new one shows Loading, a reload of it doesn't

  $effect(() => {
    void version;
    if (slug !== showing) loaded = undefined;
    showing = slug;
    let current = true;
    failed = false;
    load(slug).then(
      (v) => current && (loaded = v),
      () => current && (failed = true),
    );
    return () => (current = false); // a newer slug's load wins
  });

  const title = $derived(loaded ? loaded.title : loaded === null ? 'Not found' : 'Blog');
  const back = href({ view: 'blog' });
</script>

<svelte:head><title>{title} · Cobin.io</title></svelte:head>

<View id="blog">
  <p><a class="muted" href={back}>← All posts</a></p>
  <PostAdmin {slug} onChange={() => version++} />
  {#if failed}
    <p class="muted">The blog is unreachable.</p>
  {:else if loaded === undefined}
    <p class="muted">Loading...</p>
  {:else if loaded}
    <article>
      <h1>{loaded.title}</h1>
      {#if loaded.post}<div class="meta"><PostMeta post={loaded.post} /></div>{/if}
      {#if loaded.cover}<img class="cover" src={safeURL(loaded.cover)} alt={loaded.post?.image_alt ?? ''} />{/if}
      <Markdown blocks={loaded.body} />
    </article>
    <Comments {slug} />
    <p class="end"><a href={back}>← All posts</a></p>
  {:else}
    <p class="muted">No such post.</p>
  {/if}
</View>

<style>
  h1 {
    font-size: clamp(1.9rem, 5vw, 2.5rem);
    letter-spacing: -0.02em;
    margin-bottom: 0.5rem;
  }
  .meta {
    margin-bottom: 1.5rem;
  }
  .cover {
    display: block;
    width: 100%;
    max-height: 24rem;
    object-fit: cover;
    border-radius: 12px;
    margin: 0 0 2rem;
  }
  .end {
    margin-top: 3rem;
    padding-top: 1rem;
    border-top: 1px solid var(--bg2);
  }
</style>
