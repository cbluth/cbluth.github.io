// Music: tracks from the site (/api/music: uploads under /private/music/, converted to HLS)
// and from this device (files opened in the player, never uploaded). Without tags, names
// come from the file: a folder is the album, "Artist - Title.mp3" splits, "01 " goes.

export interface Track {
  id: string; // the site track's id, or local:… for a file from this device
  url: string; // an HLS playlist (site), or a blob: URL (device)
  title: string;
  artist?: string;
  album?: string;
  cover?: string;
  credit?: string;
  source?: string; // a site track's original, under SOURCES
  local?: boolean;
}

/** A track as /api/music lists it. */
export interface SiteTrack {
  id: string;
  name: string; // the original's path under /private/music/
  title?: string;
  artist?: string;
  album?: string;
  credit?: string;
  duration?: number;
  url: string;
  cover?: string;
}

/** Where admin uploads go: never served; the server converts them. */
export const SOURCES = '/private/music/';

export const AUDIO = /\.(mp3|m4a|aac|ogg|oga|opus|flac|wav|weba|webm|aiff?|wma)$/i;
export const isAudio = (f: File): boolean => f.type.startsWith('audio/') || AUDIO.test(f.name);

/** A track's names from its file name and (for site files) its folder. */
export function describe(name: string, folder = ''): Pick<Track, 'title' | 'artist' | 'album'> {
  let title = name
    .replace(/\.[^.]+$/, '')
    .replace(/_/g, ' ')
    .replace(/^\d{1,3}[\s.-]+(?=\S)/, '')
    .trim();
  let artist: string | undefined;
  const dash = title.indexOf(' - ');
  if (dash > 0) {
    artist = title.slice(0, dash).trim();
    title = title.slice(dash + 3).trim();
  }
  const album = folder.replace(/\/+$/, '').split('/').filter(Boolean).join(' / ') || undefined;
  return { title: title || name, artist, album };
}

/** A track from /api/music: its tags, else names from its file. */
export function siteTrack(t: SiteTrack): Track {
  const cut = t.name.lastIndexOf('/');
  const guess = describe(t.name.slice(cut + 1), cut < 0 ? '' : t.name.slice(0, cut));
  return {
    id: t.id,
    url: t.url,
    title: t.title || guess.title,
    artist: t.artist || (t.title ? undefined : guess.artist),
    album: t.album || guess.album,
    cover: t.cover,
    credit: t.credit,
    source: SOURCES + t.name,
  };
}

/** Seconds as m:ss (or h:mm:ss); "–:––" when unknown. */
export function clock(s: number): string {
  if (!Number.isFinite(s) || s < 0) return '–:––';
  const t = Math.floor(s);
  const h = Math.floor(t / 3600);
  const m = Math.floor((t % 3600) / 60);
  const sec = String(t % 60).padStart(2, '0');
  return h ? `${h}:${String(m).padStart(2, '0')}:${sec}` : `${m}:${sec}`;
}

/** 0..n-1 in a random order, starting with first (if given). */
export function shuffled(n: number, first?: number, random = Math.random): number[] {
  const a = [...Array(n).keys()];
  for (let i = n - 1; i > 0; i--) {
    const j = Math.floor(random() * (i + 1));
    [a[i], a[j]] = [a[j]!, a[i]!];
  }
  if (first !== undefined && first >= 0 && first < n) {
    a.splice(a.indexOf(first), 1);
    a.unshift(first);
  }
  return a;
}

export type Repeat = 'off' | 'all' | 'one';

/** The track after (step 1) or before (step -1) `at` in `order`, or -1 past either end. */
export function step(order: number[], at: number, dir: 1 | -1, repeat: Repeat): number {
  if (!order.length) return -1;
  const i = order.indexOf(at);
  let k = i + dir;
  if (i < 0) k = 0;
  if (k >= order.length) k = repeat === 'all' ? 0 : -1;
  if (k < 0) k = repeat === 'all' ? order.length - 1 : -1;
  return k < 0 ? -1 : order[k]!;
}
