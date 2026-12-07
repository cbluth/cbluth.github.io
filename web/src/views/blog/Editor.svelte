<script lang="ts">
  // Write a post: fields for the front matter, a Markdown body with a preview, and Publish,
  // which uploads /blog/SLUG.md (and a cover image) to the site. The draft is kept in this
  // browser as you type. Published posts live on the site; copy them into blog/ in the repo
  // (Download) to keep them in the deployed blog too. At #!/blog/new it's a new post; at
  // #!/blog/edit/SLUG, that published post. The address follows what's being written.
  import { untrack } from 'svelte';
  import Button from '../../components/Button.svelte';
  import { api, fetchText } from '../../lib/api';
  import { BLOG, validSlug } from '../../lib/blog';
  import { compose, decompose, emptyDraft, now, slugify, tagList, type Draft } from '../../lib/compose';
  import { parse } from '../../lib/markdown/markdown';
  import { href, router } from '../../lib/router.svelte';
  import type { Post } from '../../lib/types';
  import MarkdownEditor from '../admin/MarkdownEditor.svelte';
  import { errorText, type Say } from '../admin/status';
  import Markdown from './Markdown.svelte';
  import PostMeta from './PostMeta.svelte';

  let { say, edit }: { say: Say; edit?: string } = $props();

  const KEY = 'site-draft';
  // the published post being edited: its slug, and the version uploaded (none if it's only in the repo)
  type Editing = { slug: string; sha?: string } | null;

  function restore(): { draft: Draft; editing: Editing } {
    try {
      const saved = localStorage.getItem(KEY);
      if (saved) {
        const s = JSON.parse(saved) as Partial<Draft> & { editing?: Editing };
        const { editing = null, ...draft } = s;
        return { draft: { ...emptyDraft(), ...draft }, editing };
      }
    } catch {
      // nothing saved, or unreadable: start fresh
    }
    return { draft: emptyDraft(), editing: null };
  }

  const restored = restore();
  const saved = restored.draft;
  let draft = $state<Draft>(saved);
  let editing = $state<Editing>(restored.editing);
  // the slug follows the title until it's edited by hand
  let slugTouched = $state(saved.slug !== '' && saved.slug !== slugify(saved.title));
  let cover = $state<FileList | undefined>();
  let mode = $state<'edit' | 'preview'>('edit');
  let published = $state<string | null>(null);
  let busy = $state(false);

  $effect(() => {
    if (!slugTouched) draft.slug = slugify(draft.title);
  });

  $effect(() => {
    try {
      localStorage.setItem(KEY, JSON.stringify({ ...draft, editing }));
    } catch {
      // storage full or blocked: the draft just isn't kept
    }
  });

  const coverFile = $derived(cover?.[0]);
  const coverName = $derived.by(() => {
    if (!coverFile || !draft.slug) return '';
    const ext = coverFile.name.match(/\.[a-z0-9]+$/i)?.[0]?.toLowerCase() ?? '';
    return `${draft.slug}-cover${ext}`;
  });

  // a local preview of the picked cover, released when it changes
  let coverURL = $state<string | undefined>();
  $effect(() => {
    if (!coverFile) return;
    const url = URL.createObjectURL(coverFile);
    coverURL = url;
    return () => {
      URL.revokeObjectURL(url);
      coverURL = undefined;
    };
  });

  const file = $derived(compose({ ...draft, image: coverName || draft.image }));
  const doc = $derived(parse(file, { base: BLOG }));
  const words = $derived(draft.body.trim().split(/\s+/).filter(Boolean).length);
  const preview = $derived<Post>({
    slug: draft.slug,
    title: draft.title || 'Untitled',
    date: draft.date,
    summary: draft.summary,
    tags: tagList(draft.tags),
    minutes: Math.max(1, Math.round(words / 200)),
  });
  const problem = $derived(
    !draft.title.trim()
      ? 'Give it a title.'
      : !validSlug(draft.slug)
        ? 'The slug may only have letters, digits, dots, dashes and underscores.'
        : !draft.body.trim()
          ? 'Write something.'
          : /^\d{4}-\d{2}-\d{2}( \d{2}:\d{2}(:\d{2})?)?$/.test(draft.date)
            ? ''
            : 'Pick a date.',
  );

  /** Puts the address in step with what's being written: #!/blog/edit/SLUG or #!/blog/new. */
  function follow() {
    const route = editing ? { view: 'write' as const, edit: editing.slug } : { view: 'write' as const };
    if (location.pathname + location.hash !== href(route)) router.go(href(route), true);
  }

  // #!/blog/edit/SLUG: open that post, unless the draft here already is it (a reload keeps
  // unsaved edits); #!/blog/new: a new post, where a draft of one carries on and an open
  // post is put away (asking first if it has changes)
  $effect(() => {
    const slug = edit;
    untrack(() => {
      if (slug && editing?.slug !== slug) open(slug).then(follow);
      else if (!slug && editing) {
        clear();
        follow();
      }
    });
  });

  async function open(slug: string) {
    try {
      const path = `${BLOG}${slug}.md`;
      const [src, files] = await Promise.all([fetchText(path), api.files.list()]);
      if (src === null) return say(`There's no post ${path}.`);
      const unsaved = draft.body.trim() !== '' && compose(draft) !== src;
      if (unsaved && !confirm(`Open ${slug}? The draft you have here will be replaced.`)) return;
      draft = decompose(src, slug);
      slugTouched = true;
      cover = undefined;
      published = null;
      mode = 'edit';
      editing = { slug, sha: files.find((f) => f.path === path)?.sha256 };
      say(`Editing ${slug}.`);
    } catch (e) {
      say('Could not open the post: ' + errorText(e));
    }
  }

  // the body alone, for the editor's side-by-side preview
  const bodyBlocks = $derived(parse(draft.body, { base: BLOG }).blocks);

  /** An image pasted or dropped into the post: uploaded as /blog/SLUG-xxxx.ext. */
  async function uploadImage(f: File): Promise<string> {
    if (!validSlug(draft.slug)) throw new Error('Give the post a title first: its images are named after it.');
    const ext = f.name.match(/\.[a-z0-9]+$/i)?.[0]?.toLowerCase() ?? '.' + (f.type.split('/')[1] ?? 'png');
    const name = `${draft.slug}-${Date.now().toString(36)}${ext}`;
    await api.files.put(BLOG + name, f, 'new');
    return name;
  }

  /** Upload one file: a new path, or (after asking) a new version of an existing one. The
   * post being edited is replaced without asking, if it hasn't changed since it was opened. */
  async function upload(path: string, body: Blob, existing: Map<string, string>): Promise<boolean> {
    const sha = existing.get(path);
    const ours = editing && path === `${BLOG}${editing.slug}.md` && sha === editing.sha;
    if (sha && !ours && !confirm(`${path} exists. Replace it?`)) return false;
    const meta = await api.files.put(path, body, sha ? { sha } : 'new');
    if (path === `${BLOG}${draft.slug}.md`) editing = { slug: draft.slug, sha: meta.sha256 };
    return true;
  }

  async function publish() {
    if (problem) return say(problem);
    busy = true;
    try {
      const existing = new Map((await api.files.list()).map((f) => [f.path, f.sha256]));
      if (coverFile && coverName) {
        if (!(await upload(BLOG + coverName, coverFile, existing))) return;
        draft.image = coverName;
        cover = undefined;
      }
      const path = `${BLOG}${draft.slug}.md`;
      if (!(await upload(path, new Blob([file], { type: 'text/markdown' }), existing))) return;
      published = draft.slug;
      follow();
      say(`Published ${path}${draft.draft ? ' (as a draft: unlisted)' : ''}.`);
    } catch (e) {
      say('Publish failed: ' + errorText(e));
    } finally {
      busy = false;
    }
  }

  function download() {
    const url = URL.createObjectURL(new Blob([file], { type: 'text/markdown' }));
    const a = document.createElement('a');
    a.href = url;
    a.download = `${draft.slug || 'post'}.md`;
    a.click();
    URL.revokeObjectURL(url);
  }

  function clear() {
    const blank = !draft.title.trim() && !draft.body.trim();
    if (!blank && !confirm('Start a new post? This draft will be cleared.')) return;
    draft = emptyDraft();
    editing = null;
    slugTouched = false;
    cover = undefined;
    published = null;
    mode = 'edit';
    follow();
  }
</script>

{#if published}
  <p class="done">
    Published: <a href={href({ view: 'post', slug: published })}>/blog/{published}/</a>. To keep it in the repo
    as well, Download it into <code>blog/</code>.
  </p>
{/if}

{#if editing}
  <p class="muted">
    Editing <a href={href({ view: 'post', slug: editing.slug })}>{editing.slug}</a>{#if !editing.sha}: it's in the
      repo, so Publish uploads a copy that replaces it here{/if}.
  </p>
{/if}

<div class="modes" role="group" aria-label="Mode">
  <Button small aria-pressed={mode === 'edit'} onclick={() => (mode = 'edit')}>Edit</Button>
  <Button small aria-pressed={mode === 'preview'} onclick={() => (mode = 'preview')}>Preview</Button>
</div>

{#if mode === 'edit'}
  <div class="form">
    <label class="wide">
      Title
      <input class="field" bind:value={draft.title} placeholder="Hello, world" />
    </label>
    <label>
      Slug <span class="muted">(/blog/{draft.slug || '…'}/)</span>
      <input class="field" bind:value={draft.slug} oninput={() => (slugTouched = true)} />
    </label>
    <label>
      Date
      <!-- to the second; a date without a time (from the front matter) shows as midnight -->
      <span class="row">
      <input
        class="field"
        type="datetime-local"
        step="1"
        bind:value={() => (draft.date.length === 10 ? draft.date + 'T00:00:00' : draft.date.replace(' ', 'T')),
        (v) => (draft.date = (v.length === 16 ? v + ':00' : v).replace('T', ' '))}
      />
      <Button small onclick={() => (draft.date = now())}>Now</Button>
      </span>
    </label>
    <label class="wide">
      Summary <span class="muted">(optional; default: the first paragraph)</span>
      <input class="field" bind:value={draft.summary} />
    </label>
    <label class="wide">
      Tags <span class="muted">(comma-separated)</span>
      <input class="field" bind:value={draft.tags} placeholder="linux, homelab" />
    </label>
    <label>
      Cover image <span class="muted">(optional)</span>
      <input type="file" accept="image/*" bind:files={cover} />
      {#if !coverFile && draft.image}<span class="muted">now: {draft.image}</span>{/if}
    </label>
    <label>
      Cover description
      <input class="field" bind:value={draft.imageAlt} placeholder="What the picture shows" />
    </label>
    <div class="wide post">
      <span>Post <span class="muted">(Markdown; {words} words)</span></span>
      <MarkdownEditor
        bind:value={draft.body}
        label="Post, in Markdown"
        placeholder="Write here. ## for sections, ```go for code. Paste or drop images."
        onImage={uploadImage}
        onError={say}
      >
        {#snippet preview()}<Markdown blocks={bodyBlocks} />{/snippet}
      </MarkdownEditor>
    </div>
    <label class="check wide">
      <input type="checkbox" bind:checked={draft.draft} /> Draft: publish it unlisted (readable only by its link)
    </label>
  </div>
{:else}
  <div class="preview">
    {#if coverURL}<img class="cover" src={coverURL} alt={draft.imageAlt} />{/if}
    <h1>{preview.title}</h1>
    <PostMeta post={preview} />
    <Markdown blocks={doc.blocks.filter((b) => !(b.t === 'heading' && b.level === 1))} />
  </div>
{/if}

<div class="toolbar actions">
  <Button onclick={publish} disabled={busy}>{busy ? 'Publishing...' : 'Publish'}</Button>
  <Button onclick={download}>Download .md</Button>
  <Button onclick={clear}>New post</Button>
  {#if problem}<span class="muted">{problem}</span>{/if}
</div>

<style>
  .modes {
    display: flex;
    gap: 0.35rem;
    margin-bottom: 1rem;
  }
  .modes :global([aria-pressed='true']) {
    border-color: var(--accent);
    color: var(--accent);
  }
  .form {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 0.9rem 1rem;
  }
  label {
    display: flex;
    flex-direction: column;
    gap: 0.3rem;
    font-size: 0.9rem;
  }
  .row {
    display: flex;
    gap: 0.4rem;
  }
  .row .field {
    flex: 1;
    min-width: 0;
  }
  .wide {
    grid-column: 1 / -1;
  }
  .check {
    flex-direction: row;
    align-items: center;
    gap: 0.5rem;
  }
  .post {
    display: flex;
    flex-direction: column;
    gap: 0.3rem;
    font-size: 0.9rem;
  }
  input[type='file'] {
    color: var(--muted);
    max-width: 100%;
  }
  .preview {
    border: 1px solid var(--bg2);
    border-radius: 12px;
    padding: 1.5rem;
  }
  .preview h1 {
    font-size: clamp(1.9rem, 5vw, 2.5rem);
    letter-spacing: -0.02em;
    margin-bottom: 0.5rem;
  }
  .preview :global(.meta) {
    margin-bottom: 1.5rem;
  }
  .cover {
    display: block;
    width: 100%;
    max-height: 18rem;
    object-fit: cover;
    border-radius: 10px;
    margin-bottom: 1.5rem;
  }
  .actions {
    margin-top: 1rem;
  }
  .done {
    padding: 0.6rem 0.9rem;
    border-left: 3px solid var(--accent);
    background: color-mix(in srgb, var(--accent) 8%, transparent);
  }
  code {
    font-family: var(--mono);
  }
  @media (max-width: 34rem) {
    .form {
      grid-template-columns: 1fr;
    }
  }
</style>
