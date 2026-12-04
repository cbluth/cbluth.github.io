<script lang="ts">
  // #!/music: the Music Player app. Plays the site's tracks and files opened from this
  // device. Signed in, Upload puts files in /private/music/ (never served); the server
  // converts them to HLS for everyone. Keys: Space play/pause, ←/→ seek, N/P next/previous.
  import Button from '../components/Button.svelte';
  import View from '../components/View.svelte';
  import { api } from '../lib/api';
  import { onPages } from '../lib/blog';
  import { clock, isAudio, SOURCES, type Track } from '../lib/music';
  import { player } from '../lib/player.svelte';
  import { href } from '../lib/router.svelte';
  import { errorText } from './admin/status';
  import Controls from './music/Controls.svelte';
  import Icon from './music/Icon.svelte';
  import Tile from './music/Tile.svelte';
  import TrackEditor from './music/TrackEditor.svelte';

  // app: the /music/ app on its own (MusicApp.svelte): no link back to the site
  let { app = false }: { app?: boolean } = $props();

  player.load();

  let q = $state('');
  let message = $state('');
  let admin = $state(false);
  let dragging = $state(false);
  let editing = $state(''); // the id of the track being edited
  let opener = $state<HTMLInputElement>();
  let uploader = $state<HTMLInputElement>();
  let lastVolume = 1;

  $effect(() => {
    if (onPages()) return;
    api.whoami().then(
      () => (admin = true),
      () => (admin = false),
    );
  });

  const t = $derived(player.current);
  const shown = $derived.by(() => {
    const words = q.toLowerCase().split(/\s+/).filter(Boolean);
    return player.tracks
      .map((track, i) => ({ track, i }))
      .filter(({ track }) => {
        const text = [track.title, track.artist, track.album].join(' ').toLowerCase();
        return words.every((w) => text.includes(w));
      });
  });

  function open(files: FileList | null | undefined) {
    const n = player.addLocal(files ?? []);
    message = n ? `Added ${n} file${n === 1 ? '' : 's'} from this device (not uploaded).` : 'No audio files there.';
  }

  async function upload(files: FileList | null | undefined) {
    const list = [...(files ?? [])].filter(isAudio);
    if (!list.length) return;
    let done = 0;
    try {
      for (const f of list) {
        message = `Uploading ${f.name} (${done + 1} of ${list.length})…`;
        await api.files.put(SOURCES + f.name, f, 'new');
        done++;
      }
      message = `Uploaded ${done}; converting (about a minute a track)…`;
    } catch (e) {
      message = `Uploaded ${done} of ${list.length}; then: ${errorText(e)}`;
    }
    if (done) converting(player.tracks.filter((t) => !t.local).length + done);
  }

  // check every 10s for up to 5 minutes until the new tracks show
  async function converting(want: number) {
    for (let i = 0; i < 30; i++) {
      await new Promise((r) => setTimeout(r, 10_000));
      await player.load(true);
      const have = player.tracks.filter((t) => !t.local).length;
      if (have >= want) {
        message = 'Converted: ready to play.';
        return;
      }
    }
    message = 'Still converting; reload later. (A file that fails shows in the server log.)';
  }

  function drop(e: DragEvent) {
    e.preventDefault();
    dragging = false;
    open(e.dataTransfer?.files);
  }

  function keys(e: KeyboardEvent) {
    const el = e.target as HTMLElement | null;
    if (e.ctrlKey || e.metaKey || e.altKey || el?.closest('input, textarea, select, button, a')) return;
    const k = e.key.toLowerCase();
    if (k === ' ') player.toggle();
    else if (k === 'arrowleft') player.seek(player.time - 5);
    else if (k === 'arrowright') player.seek(player.time + 5);
    else if (k === 'n') player.next();
    else if (k === 'p') player.prev();
    else return;
    e.preventDefault();
  }

  function mute() {
    if (player.volume > 0) {
      lastVolume = player.volume;
      player.setVolume(0);
    } else player.setVolume(lastVolume || 1);
  }

  const sub = (x: Track) => [x.artist, x.album].filter(Boolean).join(' · ');
</script>

<svelte:head><title>{t && player.playing ? `▶ ${t.title}` : 'Music Player'} · Cobin.io</title></svelte:head>
<svelte:window onkeydown={keys} />

<View id="music" wide>
  <div
    class="app"
    class:dragging
    role="region"
    aria-label="Music player"
    ondragover={(e) => {
      if (e.dataTransfer?.types.includes('Files')) {
        e.preventDefault();
        dragging = true;
      }
    }}
    ondragleave={(e) => e.currentTarget === e.target && (dragging = false)}
    ondrop={drop}
  >
    {#if !app}<p><a class="muted" href={href({ view: 'apps' })}>← All apps</a></p>{/if}
    <h2>Music</h2>

    <section class="now">
      <Tile track={t} size="clamp(5rem, 22vw, 8rem)" />
      <div class="info">
        <div class="names">
          <b>{t?.title ?? 'Nothing playing'}</b>
          <span class="muted">{t ? sub(t) || (t.local ? 'From this device' : '') : 'Pick a track below.'}</span>
          {#if t?.credit}<small class="muted credit">{t.credit}</small>{/if}
        </div>
        <div class="seek">
          <span>{clock(player.time)}</span>
          <input
            type="range"
            min="0"
            max={Number.isFinite(player.duration) ? player.duration : 0}
            step="0.1"
            value={player.time}
            disabled={!t}
            aria-label="Position"
            oninput={(e) => player.seek(Number(e.currentTarget.value))}
          />
          <span>{clock(player.duration)}</span>
        </div>
        <div class="row">
          <Controls />
          <div class="volume">
            <button type="button" title={player.volume ? 'Mute' : 'Unmute'} onclick={mute}>
              <Icon name={player.volume ? 'volume' : 'mute'} size={20} />
            </button>
            <input
              type="range"
              min="0"
              max="1"
              step="0.01"
              value={player.volume}
              aria-label="Volume"
              oninput={(e) => player.setVolume(Number(e.currentTarget.value))}
            />
          </div>
        </div>
        {#if player.error}<p class="error">{player.error}</p>{/if}
      </div>
    </section>

    <div class="toolbar">
      <input type="search" placeholder="Search tracks" aria-label="Search tracks" bind:value={q} />
      <Button onclick={() => opener?.click()} title="Play files from this device (they stay on it)">Open files</Button>
      <input bind:this={opener} type="file" accept="audio/*" multiple hidden onchange={(e) => open(e.currentTarget.files)} />
      {#if admin}
        <Button onclick={() => uploader?.click()} title="Upload to the site: converted for streaming, the original stays private">Upload</Button>
        <input
          bind:this={uploader}
          type="file"
          accept="audio/*"
          multiple
          hidden
          onchange={(e) => upload(e.currentTarget.files)}
        />
      {/if}
    </div>
    {#if message}<p class="muted msg" role="status">{message}</p>{/if}

    {#if player.status === 'loading' && !player.tracks.length}
      <p class="muted">Loading...</p>
    {:else if !player.tracks.length}
      <p class="empty muted">
        {player.status === 'offline' ? "The site's music is unreachable." : 'No music here yet.'}
        Open files from this device, or drop them here, to play them.
      </p>
    {:else if !shown.length}
      <p class="empty muted">No tracks match.</p>
    {:else}
      <ol>
        {#each shown as { track, i } (track.id)}
          <li>
            <button type="button" class="row" class:current={i === player.index} onclick={() => player.play(i)}>
              <span class="n">
                {#if i === player.index && player.playing}<Icon name="volume" size={16} />{:else}{i + 1}{/if}
              </span>
              <span class="names">
                <span class="title">{track.title}</span>
                {#if sub(track)}<span class="muted">{sub(track)}</span>{/if}
              </span>
              {#if track.local}<span class="badge">This device</span>{/if}
            </button>
            {#if admin && !track.local}
              <button
                type="button"
                class="edit"
                aria-expanded={editing === track.id}
                title="Edit this track"
                onclick={() => (editing = editing === track.id ? '' : track.id)}>Edit</button
              >
            {/if}
          </li>
          {#if editing === track.id}
            <li>
              <TrackEditor {track} onChange={() => player.load(true)} onClose={() => (editing = '')} />
            </li>
          {/if}
        {/each}
      </ol>
      <p class="muted keys">Keys: Space play/pause · ←/→ seek · N/P next/previous</p>
    {/if}
    {#if dragging}<div class="drop">Drop audio files to play them</div>{/if}
  </div>
</View>

<style>
  .app {
    position: relative;
  }
  .now {
    display: flex;
    gap: 1.25rem;
    align-items: center;
    padding: 1.25rem;
    margin-bottom: 1.5rem;
    border: 1px solid var(--bg2);
    border-radius: 14px;
  }
  .info {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 0.6rem;
  }
  .names {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }
  .names > * {
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }
  .now .names b {
    font-size: 1.3rem;
  }
  .seek {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    font: 0.8rem var(--mono);
    color: var(--muted);
  }
  input[type='range'] {
    flex: 1;
    min-width: 0;
    accent-color: var(--accent);
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem 1rem;
  }
  .volume {
    display: flex;
    align-items: center;
    gap: 0.3rem;
    width: 10rem;
  }
  .volume button {
    color: var(--fg);
    background: none;
    border: 0;
    padding: 0.3rem;
    cursor: pointer;
  }
  .volume button:hover {
    color: var(--accent);
  }
  .error {
    margin: 0;
    color: var(--accent);
    font-size: 0.9rem;
  }
  .toolbar {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
    margin-bottom: 0.75rem;
  }
  .toolbar input[type='search'] {
    flex: 1 1 12rem;
    font: inherit;
    font-size: 0.95rem;
    color: var(--fg);
    background: var(--bg2);
    border: 1px solid var(--bg2);
    border-radius: 8px;
    padding: 0.45rem 0.7rem;
  }
  .toolbar input[type='search']:focus {
    outline: none;
    border-color: var(--accent);
  }
  .msg {
    font-size: 0.9rem;
  }
  ol {
    list-style: none;
    padding: 0;
    margin: 0;
  }
  li {
    display: flex;
    align-items: stretch;
    border-bottom: 1px solid var(--bg2);
  }
  li:has(:global(.editor)) {
    display: block;
    border: 0;
  }
  li .row {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: 0.9rem;
    width: 100%;
    padding: 0.55rem 0.6rem;
    font: inherit;
    text-align: left;
    color: var(--fg);
    background: none;
    border: 0;
    cursor: pointer;
  }
  li button:hover {
    background: var(--bg2);
  }
  .edit {
    flex: none;
    font: inherit;
    font-size: 0.8rem;
    color: var(--muted);
    background: none;
    border: 0;
    padding: 0 0.75rem;
    cursor: pointer;
  }
  .edit:hover,
  .edit[aria-expanded='true'] {
    color: var(--accent);
  }
  .credit {
    font-size: 0.75rem;
  }
  li button.current .title {
    color: var(--accent);
    font-weight: 600;
  }
  .n {
    flex: none;
    width: 1.6rem;
    display: grid;
    place-items: center;
    font: 0.8rem var(--mono);
    color: var(--muted);
  }
  .current .n {
    color: var(--accent);
  }
  li .names .muted {
    font-size: 0.85rem;
  }
  .badge {
    margin-left: auto;
    flex: none;
    font-size: 0.7rem;
    text-transform: uppercase;
    letter-spacing: 0.08em;
    color: var(--muted);
  }
  .empty {
    padding: 2rem 0;
    text-align: center;
  }
  .keys {
    margin-top: 1rem;
    font-size: 0.8rem;
  }
  .drop {
    position: absolute;
    inset: 0;
    display: grid;
    place-items: center;
    font-weight: 600;
    color: var(--accent);
    background: color-mix(in srgb, var(--bg) 85%, transparent);
    border: 2px dashed var(--accent);
    border-radius: 14px;
    pointer-events: none;
  }
  @media (max-width: 34rem) {
    .now {
      flex-direction: column;
      align-items: stretch;
      text-align: center;
    }
    .now :global(.tile) {
      align-self: center;
    }
    .volume {
      width: 100%;
    }
  }
</style>
