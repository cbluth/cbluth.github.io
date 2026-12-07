<script lang="ts">
  // Overlay files. Every change names the version it saw (?if=sha, or ?new), so a stale
  // list can't overwrite or delete a newer file: the server answers 409/412 instead.
  import Button from '../../components/Button.svelte';
  import { api } from '../../lib/api';
  import { size } from '../../lib/format';
  import { href, router } from '../../lib/router.svelte';
  import type { FileMeta } from '../../lib/types';
  import FileExplorer from './FileExplorer.svelte';
  import UploadForm from './UploadForm.svelte';
  import { pinnedBy, renamePath } from './paths';
  import { errorText, type Say } from './status';

  // a post's slug (/blog/SLUG.md, but not the blog's Readme), for its Edit button
  const postSlug = (path: string) => path.match(/^\/blog\/([\w.-]+)\.md$/)?.[1]?.replace(/^readme$/i, '');

  let { say }: { say: Say } = $props();

  let files = $state<FileMeta[] | null>(null);
  let folders = $state<string[]>([]); // pinned: their files stay in the overlay
  let renaming = $state<{ path: string; to: string } | null>(null);

  // the list, or the explorer (folders and an editor); remembered in this browser
  const VIEW = 'admin.files.view';
  let view = $state<'list' | 'explorer'>(localStorage.getItem(VIEW) === 'explorer' ? 'explorer' : 'list');
  const show = (v: typeof view) => localStorage.setItem(VIEW, (view = v));

  async function refresh() {
    try {
      ({ files, folders } = await api.files.index());
    } catch (e) {
      say('Files: ' + errorText(e));
    }
  }
  $effect(() => {
    refresh();
  });

  /** The new path, or null when nothing moved. */
  async function rename(f: FileMeta, input: string): Promise<string | null> {
    renaming = null;
    const to = renamePath(f.path, input);
    if (!to) return null;
    let done = false;
    try {
      await api.files.move(f.path, to, f.sha256);
      say(`Renamed ${f.path} to ${to}.`);
      done = true;
    } catch (e) {
      say('Rename failed: ' + errorText(e));
    }
    await refresh();
    return done ? to : null;
  }

  // a pinned file stays in the overlay: make pull leaves it out of git, make prune keeps it
  async function pin(f: FileMeta, pinned: boolean): Promise<void> {
    try {
      await api.files.pin(f.path, pinned, f.sha256);
      say(pinned ? `Pinned ${f.path}: it stays in the overlay.` : `Unpinned ${f.path}: the next sync takes it.`);
    } catch (e) {
      say('Pin failed: ' + errorText(e));
    }
    await refresh();
  }

  async function pinFolder(folder: string, pinned: boolean): Promise<void> {
    try {
      folders = (await api.files.pinFolder(folder, pinned)).pinned_folders;
      say(
        pinned
          ? `Pinned ${folder}: its files, now and later, stay in the overlay.`
          : `Unpinned ${folder}: the next sync takes its files.`,
      );
    } catch (e) {
      say('Pin failed: ' + errorText(e));
    }
  }

  /** Whether it was deleted. */
  async function remove(f: FileMeta): Promise<boolean> {
    if (!confirm(`Delete ${f.path}?`)) return false;
    let done = false;
    try {
      await api.files.remove(f.path, f.sha256);
      say(`Deleted ${f.path}.`);
      done = true;
    } catch (e) {
      say('Delete failed: ' + errorText(e));
    }
    await refresh();
    return done;
  }

  function keys(e: KeyboardEvent, f: FileMeta) {
    if (e.key === 'Enter' && renaming) rename(f, renaming.to);
    if (e.key === 'Escape') renaming = null;
  }

  // focus the rename field when it appears
  const focus = (el: HTMLInputElement) => {
    el.focus();
    el.select();
  };
</script>

<UploadForm files={files ?? []} onUploaded={refresh} {say} />

<div class="toolbar" role="group" aria-label="View">
  <Button small aria-pressed={view === 'list'} onclick={() => show('list')}>List</Button>
  <Button small aria-pressed={view === 'explorer'} onclick={() => show('explorer')}>Explorer</Button>
</div>

{#if view === 'explorer'}
  {#if files}
    <FileExplorer {files} {folders} {say} {refresh} {pin} {pinFolder} {rename} {remove} />
  {:else}
    <p class="muted">Loading...</p>
  {/if}
{:else}
  <table class="table">
    <thead>
      <tr>
        <th>Path</th><th>Size</th><th>Type</th><th>Uploaded</th>
        <th title="Stays in the overlay: never synced to git">Pinned</th><th></th>
      </tr>
    </thead>
    <tbody>
      {#each files ?? [] as f (f.path)}
        <tr>
          {#if renaming?.path === f.path}
            <td colspan="5">
              <input
                class="field"
                aria-label="New path for {f.path} (ending in / keeps the name)"
                bind:value={renaming.to}
                onkeydown={(e) => keys(e, f)}
                {@attach focus}
              />
            </td>
            <td>
              <Button small onclick={() => renaming && rename(f, renaming.to)}>Save</Button>
              <Button small onclick={() => (renaming = null)}>Cancel</Button>
            </td>
          {:else}
            <td><a href={f.path} target="_blank">{f.path}</a></td>
            <td data-label="Size">{size(f.size)}</td>
            <td data-label="Type">{f.type}</td>
            <td data-label="Uploaded">{new Date(f.uploaded).toLocaleString()}</td>
            <td data-label="Pinned">
              {#if f.path.startsWith('/private/')}
                <span class="muted" title="Private files are never synced">private</span>
              {:else if pinnedBy(f.path, folders)}
                <input
                  type="checkbox"
                  checked
                  disabled
                  aria-label="{f.path} is pinned by its folder"
                  title="Pinned by its folder, {pinnedBy(f.path, folders)} (the Explorer unpins it)"
                />
              {:else}
                <input
                  type="checkbox"
                  checked={!!f.pinned}
                  onchange={(e) => pin(f, e.currentTarget.checked)}
                  aria-label="Pin {f.path} to the overlay (never synced to git)"
                  title="Stays in the overlay: never synced to git"
                />
              {/if}
            </td>
            <td>
              {#if postSlug(f.path)}
                <Button small onclick={() => router.go(href({ view: 'write', edit: postSlug(f.path)! }))}
                  >Edit</Button
                >
              {/if}
              <Button small onclick={() => (renaming = { path: f.path, to: f.path })}>Rename</Button>
              <Button small onclick={() => remove(f)}>Delete</Button>
            </td>
          {/if}
        </tr>
      {:else}
        <tr><td colspan="6" class="muted">{files ? 'none' : 'Loading...'}</td></tr>
      {/each}
    </tbody>
  </table>
{/if}

