// The site's API (pkg/api), as the browser uses it: signed-in requests carry the session
// cookie plus the X-Site-Browser header, which the server requires on cookie requests.

import type {
  AnalyticsSummary,
  CacheStats,
  Device,
  FileMeta,
  FindBy,
  Found,
  FoundRequests,
  Health,
  Heat,
  Layout,
  LoginInfo,
  LoginStart,
  PairStart,
  PageStats,
  PairStatus,
  RequestBy,
  RequestSummary,
  Post,
  Session,
  Settings,
  SettingsView,
  WhoAmI,
} from './types';
import type { Comment } from './comments';
import type { SiteTrack } from './music';

export class ApiError extends Error {
  constructor(
    readonly status: number,
    message: string,
  ) {
    super(message);
    this.name = 'ApiError';
  }
}

interface Options {
  json?: unknown;
  body?: BodyInit;
  type?: string; // Content-Type for body
  signal?: AbortSignal;
}

/** One request to /api + path; resolves with the response whatever its status. */
export function request(method: string, path: string, opts: Options = {}): Promise<Response> {
  const headers: Record<string, string> = { 'X-Site-Browser': '1' };
  let body = opts.body;
  if (opts.json !== undefined) {
    headers['Content-Type'] = 'application/json';
    body = JSON.stringify(opts.json);
  } else if (opts.type) {
    headers['Content-Type'] = opts.type;
  }
  return fetch('/api' + path, {
    method,
    headers,
    body,
    credentials: 'same-origin',
    cache: 'no-store',
    signal: opts.signal,
  });
}

/** The server's {"error": ...} message, or the status. */
async function errorOf(r: Response): Promise<string> {
  try {
    const e: unknown = await r.json();
    if (e && typeof e === 'object' && 'error' in e && typeof e.error === 'string') return e.error;
  } catch {
    // not JSON
  }
  return `${r.status} ${r.statusText}`.trim();
}

/** A request whose 2xx JSON body is returned; anything else throws ApiError. */
async function call<T>(method: string, path: string, opts?: Options): Promise<T> {
  const r = await request(method, path, opts);
  if (!r.ok) throw new ApiError(r.status, await errorOf(r));
  return (await r.json()) as T;
}

/** /files/<path>?<query>, each path segment escaped. */
export function fileURL(path: string, query?: Record<string, string>): string {
  const p = '/files' + path.split('/').map(encodeURIComponent).join('/');
  const q = query ? new URLSearchParams(query).toString() : '';
  return q ? `${p}?${q}` : p;
}

/** The condition for a change: only if the file is still this version, or only if it's new. */
export type Version = { sha: string } | 'new';
const cond = (v: Version): Record<string, string> => (v === 'new' ? { new: '' } : { if: v.sha });

function range(from?: string, to?: string, more: Record<string, string> = {}): string {
  return new URLSearchParams({ ...more, ...(from && { from }), ...(to && { to }) }).toString();
}

/** The query that keeps likely bots in analytics. */
const withBots = (bots: boolean): Record<string, string> => (bots ? { bots: '1' } : {});

export type PollResult = 'pending' | 'ok' | 'expired';

export const api = {
  health: (signal?: AbortSignal) => call<Health>('GET', '/health', { signal }),
  whoami: (signal?: AbortSignal) => call<WhoAmI>('GET', '/whoami', { signal }),

  login: {
    /** A sign-in; with pair, the one a QR code (pair.start, elsewhere) asks for. */
    start: (pair?: string) => call<LoginStart>('POST', '/login', pair ? { json: { pair } } : undefined),
    async poll(id: string, poll: string, signal?: AbortSignal): Promise<PollResult> {
      const r = await request('POST', '/login/poll', { json: { id, poll }, signal });
      if (r.status === 202) return 'pending';
      if (r.ok) return 'ok';
      if (r.status === 404) return 'expired';
      throw new ApiError(r.status, await errorOf(r));
    },
    /** Who's asking to sign in with code, and approving it (from a signed-in browser). */
    info: (code: string, signal?: AbortSignal) =>
      call<LoginInfo>('GET', '/login/' + encodeURIComponent(code), { signal }),
    approve: (code: string) => call<unknown>('POST', '/login/' + encodeURIComponent(code)),
    /** Sign in with porch run's one-time admin link (pkg/api/claim.go). */
    claim: (token: string) => call<{ status: string }>('POST', '/login/claim', { json: { token } }),
    /** QR sign-in for a phone, from a signed-in browser (pkg/api/pair.go). */
    pair: {
      start: () => call<PairStart>('POST', '/login/pair'),
      status: (token: string, signal?: AbortSignal) =>
        call<PairStatus>('GET', '/login/pair/' + encodeURIComponent(token), { signal }),
      approve: (token: string) => call<unknown>('POST', '/login/pair/' + encodeURIComponent(token)),
      decline: (token: string) => call<unknown>('DELETE', '/login/pair/' + encodeURIComponent(token)),
    },
  },
  logout: () => call<{ status: string }>('POST', '/logout'),

  /** Remembered browsers (pkg/api/devices.go): see lib/device.ts. */
  devices: {
    add: (key: string, name: string) => call<{ id: string }>('POST', '/devices', { json: { key, name } }),
    list: (signal?: AbortSignal) =>
      call<{ devices: Device[] }>('GET', '/devices', { signal }).then((r) => r.devices),
    forget: (id: string) => call<unknown>('DELETE', '/devices/' + encodeURIComponent(id)),
    challenge: () => call<{ nonce: string }>('POST', '/devices/challenge').then((r) => r.nonce),
    signIn: (id: string, nonce: string, sig: string) =>
      request('POST', '/devices/signin', { json: { id, nonce, sig } }).then((r) => r.ok),
  },

  files: {
    list: (signal?: AbortSignal) =>
      call<{ files: FileMeta[] | null }>('GET', '/files', { signal }).then((r) => r.files ?? []),
    /** The files and the pinned folders ("/docs/"), whose files stay in the overlay. */
    index: (signal?: AbortSignal) =>
      call<{ files: FileMeta[] | null; pinned_folders?: string[] }>('GET', '/files', { signal }).then((r) => ({
        files: r.files ?? [],
        folders: r.pinned_folders ?? [],
      })),
    pinFolder: (folder: string, pinned: boolean) =>
      call<{ pinned_folders: string[] }>('PATCH', '/files?' + new URLSearchParams({ folder }), {
        json: { pinned },
      }),
    put: (path: string, file: Blob, version: Version) =>
      call<FileMeta>('PUT', fileURL(path, cond(version)), { body: file, type: file.type || undefined }),
    move: (path: string, to: string, sha: string) =>
      call<FileMeta>('PATCH', fileURL(path, { if: sha }), { json: { path: to } }),
    /** A file's contents (private ones too). */
    async blob(path: string, signal?: AbortSignal): Promise<Blob> {
      const r = await request('GET', fileURL(path), { signal });
      if (!r.ok) throw new ApiError(r.status, await errorOf(r));
      return r.blob();
    },
    pin: (path: string, pinned: boolean, sha: string) =>
      call<FileMeta>('PATCH', fileURL(path, { if: sha }), { json: { pinned } }),
    remove: (path: string, sha: string) => call<unknown>('DELETE', fileURL(path, { if: sha })),
  },

  settings: {
    get: (signal?: AbortSignal) => call<SettingsView>('GET', '/settings', { signal }),
    /** Changes some; null puts one back to its default. */
    update: (patch: Partial<{ [K in keyof Settings]: Settings[K] | null }>) =>
      call<SettingsView>('PATCH', '/settings', { json: patch }),
  },

  comments: {
    /** The latest comments on any post, newest first (public reads: lib/comments). */
    recent: (signal?: AbortSignal) =>
      call<{ comments: Comment[] }>('GET', '/comments', { signal }).then((r) => r.comments),
    remove: (c: Comment) =>
      call<unknown>('DELETE', `/blog/${encodeURIComponent(c.slug)}/comments/${encodeURIComponent(c.id)}`),
  },

  sessions: {
    list: (signal?: AbortSignal) =>
      call<{ sessions: Session[] }>('GET', '/sessions', { signal }).then((r) => r.sessions),
    revoke: (id: string) => call<unknown>('DELETE', '/sessions/' + encodeURIComponent(id)),
  },

  cache: {
    stats: (signal?: AbortSignal) => call<CacheStats>('GET', '/cache', { signal }),
    /** Purge one path (any query, any encoding), or everything. Returns how many entries went. */
    purge: (path?: string) =>
      call<{ purged: number }>('POST', '/cache/purge' + (path ? '?' + new URLSearchParams({ path }) : '')).then(
        (r) => r.purged,
      ),
  },

  analytics: {
    /** Totals for the days from through to (default: the last 30); likely bots left out unless bots. */
    summary: (from?: string, to?: string, signal?: AbortSignal, bots = false) =>
      call<AnalyticsSummary>('GET', '/analytics/summary?' + range(from, to, withBots(bots)), { signal }),
    /** The request log: errors, and what looks like attacks. */
    requests: (from?: string, to?: string, signal?: AbortSignal) =>
      call<RequestSummary>('GET', '/analytics/requests?' + range(from, to), { signal }),
    /** Where page was clicked, in one layout or any. */
    heat: (page: string, layout: Layout | '', from?: string, to?: string, signal?: AbortSignal, bots = false) =>
      call<Heat>('GET', '/analytics/heat?' + range(from, to, { page, layout, ...withBots(bots) }), { signal }),
    /** One page's views, reading and clicks (likely bots left out). */
    page: (page: string, from?: string, to?: string, signal?: AbortSignal) =>
      call<PageStats>('GET', '/analytics/page?' + range(from, to, { page }), { signal }),
    /** The visitors behind key in the summary's list by. */
    find: (by: FindBy, key: string, from?: string, to?: string, signal?: AbortSignal, bots = false) =>
      call<Found>('GET', '/analytics/find?' + range(from, to, { by, key, ...withBots(bots) }), { signal }),
    /** The clients behind key in the request log's list by. */
    findRequests: (by: RequestBy, key: string, from?: string, to?: string, signal?: AbortSignal) =>
      call<FoundRequests>('GET', '/analytics/requests/find?' + range(from, to, { by, key }), { signal }),
  },

  music: {
    /** The converted tracks (uploads under /private/music/ become HLS under /music/). */
    tracks: (signal?: AbortSignal) => call<{ tracks: SiteTrack[] }>('GET', '/music', { signal }).then((r) => r.tracks),
    /** Edit a track's names or credit, or its cover (true: the uploaded /music/<id>/cover.jpg; false: none). */
    edit: (
      id: string,
      changes: Partial<Record<'title' | 'artist' | 'album' | 'credit', string>> & { cover?: boolean },
    ) => call<SiteTrack>('PATCH', '/music/' + encodeURIComponent(id), { json: changes }),
  },

  blog: {
    /** The listed uploaded posts, and the slugs of the unlisted ones. */
    posts: (signal?: AbortSignal) =>
      call<{ posts: Post[]; hidden?: string[] }>('GET', '/blog', { signal }).then((r) => ({
        posts: r.posts,
        hidden: r.hidden ?? [],
      })),
    /** The unlisted uploaded posts (signed in only). */
    drafts: (signal?: AbortSignal) => call<{ posts: Post[] }>('GET', '/blog/drafts', { signal }).then((r) => r.posts),
  },
};

/** A text file from the site (a post's Markdown), revalidated; null if missing. */
export async function fetchText(url: string, signal?: AbortSignal): Promise<string | null> {
  const r = await fetch(url, { cache: 'no-cache', signal });
  return r.ok ? r.text() : null;
}
