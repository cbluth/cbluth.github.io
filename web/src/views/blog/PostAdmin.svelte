<script lang="ts">
  // On a post, for a signed-in admin: Edit, List/Unlist, Delete, and the Markdown source.
  // Shows nothing to anyone else (and nothing on GitHub Pages, which has no API).
  import Button from '../../components/Button.svelte';
  import { api, fetchText } from '../../lib/api';
  import { BLOG, deletePost, deployedPosts, onPages, postFiles, setListed } from '../../lib/blog';
  import { decompose } from '../../lib/compose';
  import { href, router } from '../../lib/router.svelte';
  import type { FileMeta } from '../../lib/types';
  import { errorText } from '../admin/status';

  let { slug, onChange }: { slug: string; onChange: () => void } = $props();

  interface State {
    src: string;
    file?: FileMeta; // the uploaded copy, if any
    files: FileMeta[]; // all uploaded files
    deployed: boolean; // in the repo's blog/ too
  }

  let st = $state<State | null>(null);
  let busy = $state(false);
  let message = $state('');

  const path = $derived(`${BLOG}${slug}.md`);
  const hidden = $derived(st ? decompose(st.src, slug).draft : false);

  async function refresh() {
    if (onPages()) return;
    try {
      await api.whoami();
    } catch {
      st = null; // not signed in
      return;
    }
    const [files, deployed, src] = await Promise.all([api.files.list(), deployedPosts(), fetchText(path)]);
    st = {
      src: src ?? '',
      file: postFiles(slug, files).file,
      files,
      deployed: deployed.some((p) => p.slug === slug),
    };
  }

  $effect(() => {
    void slug;
    message = '';
    refresh().catch((e) => (message = errorText(e)));
  });

  async function act(what: () => Promise<string | void>) {
    busy = true;
    try {
      message = (await what()) ?? '';
    } catch (e) {
      message = 'Failed: ' + errorText(e);
    } finally {
      busy = false;
    }
  }

  // List/Unlist: flip `draft` in the front matter (uploading a copy if it's only in the repo)
  const toggle = () =>
    act(async () => {
      const listed = hidden;
      await setListed(slug, listed);
      await refresh();
      onChange();
      return listed ? 'Listed on the blog.' : 'Unlisted: only its link finds it.';
    });

  const remove = () =>
    act(async () => {
      if (!st || !(await deletePost(slug, st.files, st.deployed))) return;
      if (!st.deployed) {
        router.go(href({ view: 'blog' }));
        return;
      }
      await refresh();
      onChange();
      return "Deleted the uploaded copy; this is the repo's version.";
    });
</script>

{#if st}
  <div class="bar" role="group" aria-label="Admin">
    <a class="btn" href={href({ view: 'write', edit: slug })}>Edit</a>
    <Button small disabled={busy} onclick={toggle}>{hidden ? 'List' : 'Unlist'}</Button>
    {#if st.file}<Button small disabled={busy} onclick={remove}>Delete</Button>{/if}
    <a class="btn" href={path} target="_blank">Markdown</a>
    <span class="muted">
      {#if hidden}Unlisted ·{/if}
      {st.file ? (st.deployed ? 'uploaded, over the repo copy' : 'uploaded') : 'in the repo only'}
    </span>
    {#if message}<span class="msg" role="status">{message}</span>{/if}
  </div>
{/if}

<style>
  .bar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.4rem 0.5rem;
    padding: 0.5rem 0.75rem;
    margin-bottom: 1.5rem;
    border: 1px dashed var(--accent);
    border-radius: 10px;
    font-size: 0.85rem;
  }
  .btn {
    color: var(--fg);
    background: var(--bg2);
    border: 1px solid var(--muted);
    border-radius: var(--radius);
    padding: 0.15rem 0.5rem;
    font-size: 0.8rem;
    text-decoration: none;
  }
  .btn:hover {
    border-color: var(--accent);
    color: var(--accent);
  }
  .msg {
    flex-basis: 100%;
  }
</style>
