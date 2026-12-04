// Comments on blog posts (pkg/api/comments.go). Public, so no session header: the Pages copy
// reads and posts them on cobin.io, sending JSON as text/plain to skip a preflight.

import { onPages } from './blog';

export interface Comment {
  id: string;
  slug: string;
  name: string;
  link?: string;
  body: string;
  at: number; // unix seconds
}

export interface Draft {
  name: string;
  link: string;
  body: string;
  email?: string; // the hidden field: only bots fill it in
}

const base = () => (onPages() ? 'https://cobin.io' : '') + '/api/blog/';
const url = (slug: string) => base() + encodeURIComponent(slug) + '/comments';

async function errorOf(r: Response): Promise<string> {
  try {
    const e = (await r.json()) as { error?: unknown };
    if (typeof e.error === 'string') return e.error;
  } catch {
    // not JSON
  }
  return `${r.status} ${r.statusText}`.trim();
}

/** The post's comments, oldest first; null when comments are off (404). */
export async function list(slug: string, signal?: AbortSignal): Promise<Comment[] | null> {
  const r = await fetch(url(slug), { cache: 'no-store', signal });
  if (r.status === 404) return null;
  if (!r.ok) throw new Error(await errorOf(r));
  return ((await r.json()) as { comments: Comment[] }).comments;
}

/** Posts a comment; throws with the server's reason. */
export async function add(slug: string, d: Draft): Promise<Comment> {
  const r = await fetch(url(slug), {
    method: 'POST',
    headers: { 'Content-Type': 'text/plain;charset=UTF-8' },
    body: JSON.stringify(d),
  });
  if (!r.ok) throw new Error(await errorOf(r));
  return (await r.json()) as Comment;
}
