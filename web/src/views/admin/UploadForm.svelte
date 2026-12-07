<script lang="ts">
  import Button from '../../components/Button.svelte';
  import { api } from '../../lib/api';
  import { size } from '../../lib/format';
  import type { FileMeta } from '../../lib/types';
  import { uploadPath } from './paths';
  import { errorText, type Say } from './status';

  // files: the list as shown, so an upload over an existing path replaces exactly that version
  let { files, onUploaded, say }: { files: FileMeta[]; onUploaded: () => void; say: Say } = $props();

  let picked = $state<FileList | undefined>();
  let target = $state('');
  let form: HTMLFormElement;

  async function upload(e: SubmitEvent) {
    e.preventDefault();
    const file = picked?.[0];
    if (!file) return;
    const path = uploadPath(file.name, target);
    const old = files.find((f) => f.path === path);
    if (old && !confirm(`${path} exists (${size(old.size)}). Replace it?`)) return;
    say(`Uploading ${path}...`);
    try {
      await api.files.put(path, file, old ? { sha: old.sha256 } : 'new');
      say(`${old ? 'Replaced' : 'Uploaded'} ${path} (${size(file.size)}).`);
      form.reset();
      picked = undefined;
      target = '';
    } catch (err) {
      say('Upload failed: ' + errorText(err));
    }
    onUploaded();
  }
</script>

<form class="toolbar" bind:this={form} onsubmit={upload}>
  <input type="file" required bind:files={picked} />
  <input
    class="field"
    type="text"
    placeholder="/path (default: /file name; ending in / is a folder)"
    aria-label="Path"
    bind:value={target}
  />
  <Button type="submit">Upload</Button>
</form>

<style>
  input[type='file'] {
    color: var(--muted);
    max-width: 100%;
  }
</style>
