<script lang="ts">
  // Edit a site track (signed in): names and credit (saved to its meta.json, nothing is
  // re-encoded), its cover (resized to a 512px JPEG), or delete it with its original.
  import Button from '../../components/Button.svelte';
  import { api } from '../../lib/api';
  import type { FileMeta } from '../../lib/types';
  import type { Track } from '../../lib/music';
  import { errorText } from '../admin/status';
  import Tile from './Tile.svelte';

  let { track, onChange, onClose }: { track: Track; onChange: () => Promise<void>; onClose: () => void } = $props();

  // svelte-ignore state_referenced_locally (the form starts from the track; it's remounted per track)
  let form = $state({ title: track.title, artist: track.artist ?? '', album: track.album ?? '', credit: track.credit ?? '' });
  let busy = $state(false);
  let message = $state('');
  let picker = $state<HTMLInputElement>();

  const coverPath = $derived(`/music/${track.id}/cover.jpg`);

  async function fileMeta(path: string): Promise<FileMeta | undefined> {
    return (await api.files.list()).find((f) => f.path === path);
  }

  async function act(what: string, f: () => Promise<unknown>) {
    busy = true;
    message = what + '…';
    try {
      await f();
      await onChange();
      message = 'Saved.';
    } catch (e) {
      message = errorText(e);
    } finally {
      busy = false;
    }
  }

  const save = () => act('Saving', () => api.music.edit(track.id, form));

  /** The image, at most 512px, as a JPEG. */
  async function jpeg(file: File): Promise<Blob> {
    const img = await createImageBitmap(file);
    const k = Math.min(1, 512 / Math.max(img.width, img.height));
    const c = document.createElement('canvas');
    c.width = Math.round(img.width * k);
    c.height = Math.round(img.height * k);
    c.getContext('2d')!.drawImage(img, 0, 0, c.width, c.height);
    return new Promise((ok, fail) => c.toBlob((b) => (b ? ok(b) : fail(new Error("Couldn't read the image"))), 'image/jpeg', 0.85));
  }

  const setCover = (file: File | undefined) =>
    file &&
    act('Uploading the cover', async () => {
      const old = await fileMeta(coverPath);
      await api.files.put(coverPath, await jpeg(file), old ? { sha: old.sha256 } : 'new');
      await api.music.edit(track.id, { cover: true });
    });

  const removeCover = () => act('Removing the cover', () => api.music.edit(track.id, { cover: false }));

  async function remove() {
    if (!confirm(`Delete "${track.title}" and its original from the site?`)) return;
    await act('Deleting', async () => {
      const src = track.source && (await fileMeta(track.source));
      if (!src) throw new Error(`The original (${track.source}) is gone already.`);
      await api.files.remove(src.path, src.sha256);
    });
    if (message === 'Saved.') onClose();
  }
</script>

<form
  class="editor"
  onsubmit={(e) => {
    e.preventDefault();
    save();
  }}
>
  <div class="cover">
    <Tile {track} size="6rem" />
    <Button small type="button" disabled={busy} onclick={() => picker?.click()}>Change cover</Button>
    {#if track.cover}<Button small type="button" disabled={busy} onclick={removeCover}>Remove</Button>{/if}
    <input
      bind:this={picker}
      type="file"
      accept="image/*"
      hidden
      onchange={(e) => {
        setCover(e.currentTarget.files?.[0]);
        e.currentTarget.value = '';
      }}
    />
  </div>
  <div class="fields">
    <label>Title <input bind:value={form.title} placeholder="from the file name" /></label>
    <label>Artist <input bind:value={form.artist} /></label>
    <label>Album <input bind:value={form.album} placeholder="from the folder" /></label>
    <label>Credit <input bind:value={form.credit} placeholder="e.g. Artist, CC BY 4.0, source URL" /></label>
    <p class="muted file">Original: {track.source?.replace('/private/music/', '')} (private)</p>
    <div class="actions">
      <Button type="submit" disabled={busy}>Save</Button>
      <Button type="button" onclick={onClose}>Close</Button>
      <Button type="button" disabled={busy} onclick={remove}>Delete track</Button>
      {#if message}<span class="muted" role="status">{message}</span>{/if}
    </div>
  </div>
</form>

<style>
  .editor {
    display: flex;
    flex-wrap: wrap;
    gap: 1rem 1.25rem;
    padding: 1rem;
    margin: 0.25rem 0 0.75rem;
    border: 1px dashed var(--muted);
    border-radius: 10px;
  }
  .cover {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 0.4rem;
  }
  .fields {
    flex: 1 1 16rem;
    display: grid;
    gap: 0.5rem;
  }
  label {
    display: grid;
    gap: 0.2rem;
    font-size: 0.85rem;
    color: var(--muted);
  }
  input {
    font: inherit;
    font-size: 0.95rem;
    color: var(--fg);
    background: var(--bg2);
    border: 1px solid var(--bg2);
    border-radius: 8px;
    padding: 0.4rem 0.6rem;
  }
  input:focus {
    outline: none;
    border-color: var(--accent);
  }
  .file {
    margin: 0;
    font-size: 0.8rem;
    overflow-wrap: anywhere;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
  }
</style>
