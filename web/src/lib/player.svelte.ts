// The music player: one <audio> for the whole page, so music keeps playing while you browse
// the other views (the mini player in the footer controls it there). It remembers the
// track, position, volume, shuffle and repeat, and talks to the phone's lock screen and
// media keys (Media Session). Site tracks are HLS: played natively (Safari, iOS) or with
// hls.js, loaded only when needed.

import { api } from './api';
import { onPages } from './blog';
import { analytics } from './analytics';
import { describe, isAudio, shuffled, siteTrack, step, type Repeat, type SiteTrack, type Track } from './music';
import type Hls from 'hls.js/light';

const HLS_TYPE = 'application/vnd.apple.mpegurl';
let hlsModule: Promise<typeof Hls> | undefined;
const loadHls = () => (hlsModule ??= import('hls.js/light').then((m) => m.default));

const KEY = 'music';

/** The tracks copied to GitHub Pages (make music-pull): where there's no API, or it's down. */
async function copied(): Promise<SiteTrack[]> {
  const r = await fetch('/music/index.json', { cache: 'no-cache' });
  if (!r.ok) throw new Error(`/music/index.json: ${r.status}`);
  return ((await r.json()) as { tracks?: SiteTrack[] }).tracks ?? [];
}

interface Saved {
  id?: string;
  time?: number;
  volume?: number;
  shuffle?: boolean;
  repeat?: Repeat;
}

function saved(): Saved {
  try {
    return JSON.parse(localStorage.getItem(KEY) ?? '{}') as Saved;
  } catch {
    return {};
  }
}

class Player {
  tracks = $state<Track[]>([]);
  index = $state(-1);
  playing = $state(false);
  time = $state(0);
  duration = $state(NaN);
  volume = $state(1);
  shuffle = $state(false);
  repeat = $state<Repeat>('off');
  status = $state<'idle' | 'loading' | 'ready' | 'offline'>('idle');
  error = $state('');

  current = $derived(this.tracks[this.index]);

  #audio: HTMLAudioElement | null = null;
  #hls: Hls | null = null;
  #loaded = ''; // the id of the track in the <audio>
  #order: number[] = []; // play order: the list, or shuffled
  #lastSave = 0;

  /** The track list from the site (once; again with force), keeping this device's files. */
  async load(force = false): Promise<void> {
    if (this.status === 'loading' || (this.status === 'ready' && !force)) return;
    this.status = 'loading';
    try {
      const site = onPages() ? await copied() : await api.music.tracks().catch(copied);
      const local = this.tracks.filter((t) => t.local);
      const id = this.current?.id;
      this.tracks = [...site.map(siteTrack), ...local];
      this.index = id ? this.tracks.findIndex((t) => t.id === id) : -1;
      if (this.index >= 0) this.#session(); // its names or cover may have changed
      this.status = 'ready';
      if (site.length && !new Audio().canPlayType(HLS_TYPE)) loadHls().catch(() => {}); // ready for the first play
      this.#reorder();
      if (this.index < 0) this.#restore();
    } catch {
      this.status = 'offline';
    }
  }

  /** Add files from this device (played from memory, not uploaded); returns how many. */
  addLocal(files: Iterable<File>): number {
    const add = [...files].filter(isAudio).map((f): Track => ({
      id: `local:${f.name}:${f.size}:${f.lastModified}`,
      url: URL.createObjectURL(f),
      local: true,
      ...describe(f.name),
    }));
    const known = new Set(this.tracks.map((t) => t.id));
    const fresh = add.filter((t) => !known.has(t.id));
    this.tracks = [...this.tracks, ...fresh];
    this.#reorder();
    return fresh.length;
  }

  play(i = this.index): void {
    const t = this.tracks[i];
    if (!t) return;
    const a = this.#el();
    this.error = '';
    const fresh = this.#loaded !== t.id;
    if (fresh) {
      analytics.track('play', t.local ? 'local' : t.id); // not a device file's name
      this.index = i;
      this.time = 0;
      this.duration = NaN;
    }
    this.#session();
    const start = () =>
      a.play().catch((e: unknown) => {
        if (e instanceof DOMException && e.name === 'AbortError') return; // a newer play() won
        this.error = "Couldn't play this track.";
      });
    if (!fresh) start();
    else
      this.#attach(t).then(
        () => {
          if (this.current?.id === t.id) start();
        },
        () => (this.error = "Couldn't load the player."),
      );
  }

  /** Put t in the <audio>: a file's URL, or an HLS playlist (natively, else with hls.js). */
  async #attach(t: Track, at = 0): Promise<void> {
    const a = this.#el();
    this.#loaded = t.id;
    this.#hls?.destroy();
    this.#hls = null;
    if (!t.url.endsWith('.m3u8') || a.canPlayType(HLS_TYPE)) {
      a.src = t.url;
      if (at) a.addEventListener('loadedmetadata', () => this.seek(at), { once: true });
      return;
    }
    const H = await loadHls();
    if (this.#loaded !== t.id) return; // another track since
    if (!H.isSupported()) throw new Error('no MSE');
    const hls = new H({ startPosition: at || -1, maxBufferLength: 30 });
    hls.on(H.Events.ERROR, (_e, d) => {
      if (d.fatal) this.error = "Couldn't load this track.";
    });
    hls.attachMedia(a);
    hls.loadSource(t.url);
    this.#hls = hls;
  }

  pause(): void {
    this.#audio?.pause();
  }

  toggle(): void {
    if (this.playing) this.pause();
    else this.play(this.index < 0 ? (this.#order[0] ?? 0) : this.index);
  }

  next(): void {
    const t = this.current;
    if (this.playing && t) analytics.track('skip', t.local ? 'local' : t.id);
    const n = step(this.#order, this.index, 1, this.repeat === 'off' ? 'off' : 'all');
    if (n >= 0) this.play(n);
  }

  /** Back to the start of the track, or (in its first 3s) the one before. */
  prev(): void {
    if (this.time > 3) return this.seek(0);
    const n = step(this.#order, this.index, -1, this.repeat === 'off' ? 'off' : 'all');
    if (n >= 0) this.play(n);
    else this.seek(0);
  }

  seek(t: number): void {
    const a = this.#audio;
    if (!a || !Number.isFinite(t)) return;
    a.currentTime = Math.max(0, Math.min(t, Number.isFinite(a.duration) ? a.duration : t));
    this.time = a.currentTime;
  }

  setVolume(v: number): void {
    this.volume = Math.max(0, Math.min(1, v));
    if (this.#audio) this.#audio.volume = this.volume;
    this.#save();
  }

  toggleShuffle(): void {
    this.shuffle = !this.shuffle;
    this.#reorder();
    this.#save();
  }

  cycleRepeat(): void {
    this.repeat = this.repeat === 'off' ? 'all' : this.repeat === 'all' ? 'one' : 'off';
    this.#save();
  }

  #reorder(): void {
    const n = this.tracks.length;
    this.#order = this.shuffle ? shuffled(n, this.index >= 0 ? this.index : undefined) : [...Array(n).keys()];
  }

  /** The last track (paused, at its position) and settings, from the last visit. */
  #restore(): void {
    const s = saved();
    this.volume = s.volume ?? 1;
    this.shuffle = s.shuffle ?? false;
    this.repeat = s.repeat ?? 'off';
    this.#reorder();
    const i = s.id ? this.tracks.findIndex((t) => t.id === s.id) : -1;
    if (i < 0) return;
    this.index = i;
    this.#el().preload = 'metadata';
    this.#attach(this.tracks[i]!, s.time ?? 0).catch(() => {});
    this.#session();
  }

  #save(force = false): void {
    const now = Date.now();
    if (!force && now - this.#lastSave < 5000) return;
    this.#lastSave = now;
    const t = this.current;
    const s: Saved = {
      id: t && !t.local ? t.id : undefined, // a device file is gone after a reload
      time: t && !t.local ? Math.floor(this.time) : undefined,
      volume: this.volume,
      shuffle: this.shuffle,
      repeat: this.repeat,
    };
    try {
      localStorage.setItem(KEY, JSON.stringify(s));
    } catch {
      // not remembered
    }
  }

  #el(): HTMLAudioElement {
    if (this.#audio) return this.#audio;
    const a = new Audio();
    a.volume = this.volume;
    a.addEventListener('play', () => {
      this.playing = true;
      this.#state();
    });
    a.addEventListener('pause', () => {
      this.playing = false;
      this.#save(true);
      this.#state();
    });
    a.addEventListener('timeupdate', () => {
      this.time = a.currentTime;
      this.#save();
    });
    a.addEventListener('durationchange', () => {
      this.duration = a.duration;
      this.#position();
    });
    a.addEventListener('ended', () => {
      if (this.repeat === 'one') return this.play();
      const n = step(this.#order, this.index, 1, this.repeat);
      if (n >= 0) this.play(n);
    });
    a.addEventListener('error', () => {
      if (a.src && !this.#hls) this.error = "Couldn't load this track.";
    });
    this.#audio = a;
    this.#handlers();
    return a;
  }

  // the lock screen and media keys
  #handlers(): void {
    if (!('mediaSession' in navigator)) return;
    const ms = navigator.mediaSession;
    const on = (action: MediaSessionAction, f: MediaSessionActionHandler) => {
      try {
        ms.setActionHandler(action, f);
      } catch {
        // not supported here
      }
    };
    on('play', () => this.play());
    on('pause', () => this.pause());
    on('previoustrack', () => this.prev());
    on('nexttrack', () => this.next());
    on('seekbackward', (d) => this.seek(this.time - (d.seekOffset ?? 10)));
    on('seekforward', (d) => this.seek(this.time + (d.seekOffset ?? 10)));
    on('seekto', (d) => d.seekTime !== undefined && this.seek(d.seekTime));
  }

  #session(): void {
    const t = this.current;
    if (!t || !('mediaSession' in navigator) || typeof MediaMetadata === 'undefined') return;
    navigator.mediaSession.metadata = new MediaMetadata({
      title: t.title,
      artist: t.artist ?? '',
      album: t.album ?? '',
      artwork: t.cover
        ? [{ src: t.cover, type: 'image/jpeg' }]
        : [{ src: '/icons/icon-512.png', sizes: '512x512', type: 'image/png' }],
    });
  }

  #state(): void {
    if ('mediaSession' in navigator) navigator.mediaSession.playbackState = this.playing ? 'playing' : 'paused';
  }

  #position(): void {
    const a = this.#audio;
    if (!a || !('mediaSession' in navigator) || !Number.isFinite(a.duration)) return;
    try {
      navigator.mediaSession.setPositionState({
        duration: a.duration,
        position: Math.min(a.currentTime, a.duration),
        playbackRate: a.playbackRate,
      });
    } catch {
      // not supported here
    }
  }
}

export const player = new Player();
