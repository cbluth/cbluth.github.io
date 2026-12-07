<script lang="ts">
  // The Files tab as an editor: folders on the left, the picked file on the right, text
  // files editable in place (Ctrl/Cmd+S saves, only over the version that was opened).
  import { SvelteSet } from 'svelte/reactivity';
  import Button from '../../components/Button.svelte';
  import { api } from '../../lib/api';
  import { size } from '../../lib/format';
  import type { FileMeta } from '../../lib/types';
  import { editable, parents, pinnedBy, tree, type Folder } from './paths';
  import { errorText, type Say } from './status';

  let {
    files,
    folders,
    say,
    refresh,
    pin,
    pinFolder,
    rename,
    remove,
  }: {
    files: FileMeta[];
    folders: string[]; // pinned
    say: Say;
    refresh: () => Promise<void>;
    pin: (f: FileMeta, pinned: boolean) => Promise<void>;
    pinFolder: (folder: string, pinned: boolean) => Promise<void>;
    rename: (f: FileMeta, to: string) => Promise<string | null>; // the new path
    remove: (f: FileMeta) => Promise<boolean>;
  } = $props();

  const root = $derived(tree(files, folders)); // pinned folders show even when empty
  const open = new SvelteSet<string>(); // folders shown open
  let picked = $state(''); // a file's path, or a folder's (ending in /)
  const file = $derived(files.find((f) => f.path === picked));
  const folder = $derived(picked.endsWith('/') ? picked : picked.replace(/[^/]*$/, '') || '/');

  // the picked file's contents: text to edit, or a URL to show
  let loaded = $state(''); // path@sha of what's in text/original
  let text = $state('');
  let original = $state('');
  let media = $state('');
  let saving = $state(false);
  let renaming = $state<string | null>(null);
  const dirty = $derived(!!file && loaded === `${file.path}@${file.sha256}` && text !== original);

  const isPrivate = (p: string) => p.startsWith('/private/');
  const kind = (f: FileMeta) =>
    editable(f) ? 'text' : (/^(image|audio|video)\//.exec(f.type)?.[1] ?? (f.type === 'application/pdf' ? 'pdf' : ''));

  $effect(() => {
    const f = file;
    media = '';
    if (!f) return;
    const k = kind(f);
    const key = `${f.path}@${f.sha256}`;
    if (k === 'text' && loaded === key) return;
    if (k !== 'text' && k && !isPrivate(f.path)) {
      media = `${f.path}?v=${f.sha256.slice(0, 12)}`; // past any cached older copy
      return;
    }
    if (!k) return;
    const ctl = new AbortController();
    let url = '';
    api.files.blob(f.path, ctl.signal).then(
      async (b) => {
        if (k === 'text') {
          text = original = await b.text();
          loaded = key;
        } else media = url = URL.createObjectURL(b);
      },
      (e) => {
        if (!ctl.signal.aborted) say(`${f.path}: ` + errorText(e));
      },
    );
    return () => {
      ctl.abort();
      if (url) URL.revokeObjectURL(url);
    };
  });

  /** Pick a file or folder, after asking about unsaved edits. */
  function go(p: string) {
    if (p === picked) return;
    if (dirty && !confirm(`Discard your changes to ${picked}?`)) return;
    picked = p;
    renaming = null;
    loaded = '';
    for (const d of parents(p.endsWith('/') ? p + '_' : p)) open.add(d);
  }

  /** A folder's first click picks it (and opens it); later ones open and close it. */
  function toggle(d: Folder<FileMeta>) {
    if (picked !== d.path) go(d.path);
    else if (open.has(d.path)) open.delete(d.path);
    else open.add(d.path);
  }

  async function save() {
    const f = file;
    if (!f || !dirty || saving) return;
    saving = true;
    try {
      const m = await api.files.put(f.path, new Blob([text], { type: f.type }), { sha: f.sha256 });
      original = text;
      loaded = `${m.path}@${m.sha256}`;
      say(`Saved ${f.path}.`);
      await refresh();
    } catch (e) {
      say('Save failed: ' + errorText(e));
    }
    saving = false;
  }

  async function newFile() {
    const name = prompt(`New file in ${folder}`)?.trim().replace(/^\/+/, '');
    if (!name) return;
    const p = folder + name;
    try {
      await api.files.put(p, new Blob([]), 'new');
      await refresh();
      go(p);
    } catch (e) {
      say('New file: ' + errorText(e));
    }
  }

  async function doRename(f: FileMeta) {
    const to = renaming ?? '';
    renaming = null;
    const p = await rename(f, to);
    if (p) {
      picked = p;
      loaded = '';
    }
  }

  async function doRemove(f: FileMeta) {
    if (await remove(f)) picked = folder;
  }

  function keys(e: KeyboardEvent) {
    if ((e.ctrlKey || e.metaKey) && e.key === 's' && file && kind(file) === 'text') {
      e.preventDefault();
      save();
    }
  }

  function download(f: FileMeta) {
    api.files.blob(f.path).then(
      (b) => {
        const a = document.createElement('a');
        a.href = URL.createObjectURL(b);
        a.download = f.path.split('/').pop() ?? 'file';
        a.click();
        setTimeout(() => URL.revokeObjectURL(a.href), 1000);
      },
      (e) => say('Download: ' + errorText(e)),
    );
  }

  const count = (d: Folder<FileMeta>): FileMeta[] => [...d.files, ...d.folders.flatMap(count)];
  const find = (d: Folder<FileMeta>, p: string): Folder<FileMeta> | undefined =>
    d.path === p ? d : d.folders.map((s) => find(s, p)).find(Boolean);
</script>

<svelte:window onkeydown={keys} />

<div class="explorer">
  <nav aria-label="Files">
    <div class="bar">
      <button type="button" class="row" class:on={picked === '/'} onclick={() => go('/')}>/</button>
      <Button small onclick={newFile} title="New file in {folder}">New file</Button>
    </div>
    <ul>{@render items(root)}</ul>
  </nav>

  <section aria-live="polite">
    {#if file}
      {@const k = kind(file)}
      <header>
        {#if renaming !== null}
          <input
            class="field"
            aria-label="New path for {file.path} (ending in / keeps the name)"
            bind:value={renaming}
            onkeydown={(e) => {
              if (e.key === 'Enter') doRename(file);
              if (e.key === 'Escape') renaming = null;
            }}
          />
          <Button small onclick={() => doRename(file)}>Save</Button>
          <Button small onclick={() => (renaming = null)}>Cancel</Button>
        {:else}
          <h3>
            {#if isPrivate(file.path)}{file.path}{:else}<a href={file.path} target="_blank">{file.path}</a>{/if}
            {#if dirty}<span class="muted" title="Unsaved changes">●</span>{/if}
          </h3>
          <div class="actions">
            {#if k === 'text'}
              <Button small onclick={save} disabled={!dirty || saving}>{saving ? 'Saving…' : 'Save'}</Button>
            {/if}
            <Button small onclick={() => download(file)}>Download</Button>
            <Button small onclick={() => (renaming = file.path)}>Rename</Button>
            <Button small onclick={() => doRemove(file)}>Delete</Button>
          </div>
        {/if}
      </header>
      <p class="meta muted">
        {file.type} · {size(file.size)} · {new Date(file.uploaded).toLocaleString()} ·
        <code>{file.sha256.slice(0, 12)}</code>
        {#if !isPrivate(file.path)}
          · {@render pinBox(file.path, !!file.pinned, (on) => pin(file, on))}
        {/if}
      </p>

      {#if k === 'text'}
        {#if loaded === `${file.path}@${file.sha256}` || dirty}
          <textarea
            class="code"
            bind:value={text}
            spellcheck="false"
            autocapitalize="off"
            aria-label="Contents of {file.path}"
          ></textarea>
        {:else}
          <p class="muted">Loading…</p>
        {/if}
      {:else if !media && k}
        <p class="muted">Loading…</p>
      {:else if k === 'image'}
        <img src={media} alt={file.path} />
      {:else if k === 'audio'}
        <audio controls src={media}></audio>
      {:else if k === 'video'}
        <!-- svelte-ignore a11y_media_has_caption -->
        <video controls src={media}></video>
      {:else if k === 'pdf'}
        <iframe src={media} title={file.path}></iframe>
      {:else}
        <p class="muted">No preview for {file.type}.</p>
      {/if}
    {:else}
      {@const d = find(root, folder)}
      {@const all = d ? count(d) : []}
      <h3>{folder}</h3>
      <p class="meta muted">
        {all.length} file{all.length === 1 ? '' : 's'}, {size(all.reduce((a, f) => a + f.size, 0))}
        {#if folder !== '/' && !isPrivate(folder)}
          · {@render pinBox(folder, folders.includes(folder), (on) => pinFolder(folder, on))}
        {/if}
      </p>
      {#if folders.includes(folder)}
        <p class="muted">Its files, now and later, stay in the overlay: make pull and prune leave them.</p>
      {/if}
      {#if !picked}<p class="muted">Pick a file to see or edit it.</p>{/if}
    {/if}
  </section>
</div>

<!-- pinned, by itself or by a folder above it (then it can't be unpinned here) -->
{#snippet pinBox(p: string, own: boolean, set: (on: boolean) => void)}
  {@const by = pinnedBy(p, folders)}
  <label title={by ? `Pinned by ${by}` : 'Stays in the overlay: never synced to git'}>
    <input type="checkbox" checked={own || !!by} disabled={!!by} onchange={(e) => set(e.currentTarget.checked)} />
    pinned{by ? ` by ${by}` : ''}
  </label>
{/snippet}

{#snippet pinTag(p: string, own: boolean)}
  {@const by = pinnedBy(p, folders)}
  {#if own}
    <span class="tag" title="Pinned: stays in the overlay">pin</span>
  {:else if by}
    <span class="tag by" title="Pinned by {by}">pin</span>
  {/if}
{/snippet}

{#snippet items(d: Folder<FileMeta>)}
  {#each d.folders as sub (sub.path)}
    <li>
      <button
        type="button"
        class="row"
        class:on={picked === sub.path}
        aria-expanded={open.has(sub.path)}
        onclick={() => toggle(sub)}
      >
        <span class="caret" aria-hidden="true">{open.has(sub.path) ? '▾' : '▸'}</span>{sub.name}/
        {@render pinTag(sub.path, folders.includes(sub.path))}
      </button>
      {#if open.has(sub.path)}<ul>{@render items(sub)}</ul>{/if}
    </li>
  {/each}
  {#each d.files as f (f.path)}
    <li>
      <button
        type="button"
        class="row file"
        class:on={picked === f.path}
        aria-current={picked === f.path ? 'true' : undefined}
        onclick={() => go(f.path)}
      >
        <span class="name">{f.path.split('/').pop()}</span>
        {@render pinTag(f.path, !!f.pinned)}
      </button>
    </li>
  {/each}
{/snippet}

<style>
  .explorer {
    display: grid;
    grid-template-columns: minmax(12rem, 18rem) minmax(0, 1fr);
    gap: 1rem;
    border: 1px solid var(--bg2);
    border-radius: var(--radius);
    min-height: 24rem;
  }
  nav {
    border-right: 1px solid var(--bg2);
    padding: 0.5rem 0;
    overflow: auto;
    max-height: 70vh;
    font-size: 0.9rem;
  }
  .bar {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 0 0.5rem 0.4rem;
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  ul ul {
    padding-left: 0.9rem;
  }
  .row {
    display: flex;
    align-items: center;
    gap: 0.3rem;
    width: 100%;
    font: inherit;
    color: var(--fg);
    background: none;
    border: 0;
    border-radius: var(--radius);
    padding: 0.15rem 0.5rem;
    text-align: left;
    cursor: pointer;
  }
  .bar .row {
    width: auto;
  }
  .row:hover {
    background: var(--bg2);
  }
  .row.on {
    background: var(--bg2);
    color: var(--accent);
  }
  .caret {
    width: 0.8rem;
    color: var(--muted);
  }
  .file {
    padding-left: 1.6rem;
  }
  .name {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .tag {
    margin-left: auto;
    font-size: 0.7rem;
    color: var(--muted);
    border: 1px solid var(--muted);
    border-radius: var(--radius);
    padding: 0 0.25rem;
  }
  .tag.by {
    border-style: dashed;
  }
  section {
    padding: 0.75rem 1rem 0.75rem 0;
    min-width: 0;
    display: flex;
    flex-direction: column;
  }
  header {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
  }
  h3 {
    margin: 0;
    font-size: 1rem;
    overflow-wrap: anywhere;
    flex: 1 1 12rem;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.35rem;
  }
  .meta {
    font-size: 0.8rem;
    margin: 0.4rem 0 0.75rem;
  }
  .code {
    flex: 1;
    min-height: 20rem;
    width: 100%;
    box-sizing: border-box;
    font: 0.85rem/1.5 var(--mono);
    color: var(--fg);
    background: var(--bg);
    border: 1px solid var(--bg2);
    border-radius: var(--radius);
    padding: 0.6rem;
    resize: vertical;
    tab-size: 2;
  }
  img,
  video {
    max-width: 100%;
    max-height: 60vh;
    object-fit: contain;
    align-self: flex-start;
  }
  audio {
    width: 100%;
  }
  iframe {
    width: 100%;
    height: 60vh;
    border: 1px solid var(--bg2);
  }
  @media (max-width: 40rem) {
    .explorer {
      grid-template-columns: minmax(0, 1fr);
    }
    nav {
      border-right: 0;
      border-bottom: 1px solid var(--bg2);
      max-height: 40vh;
    }
    section {
      padding: 0 0.75rem 0.75rem;
    }
  }
</style>
