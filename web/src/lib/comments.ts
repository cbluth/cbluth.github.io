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

/** What the server asks before a comment is taken, if anything (the admin's settings). */
export type Check =
  | { kind: 'work'; challenge: string; bits: number } // solve it (lib/pow), send challenge + nonce
  | { kind: 'question'; question: string }; // send the answer

export interface Draft {
  name: string;
  link: string;
  body: string;
  email?: string; // the hidden field: only bots fill it in
  challenge?: string;
  nonce?: string;
  answer?: string;
}

/** A comment the check turned down, with a new check to try. */
export class CheckError extends Error {
  constructor(
    message: string,
    readonly check: Check,
  ) {
    super(message);
  }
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

/** The post's comments, oldest first, and the check for a new one; null when comments are off (404). */
export async function list(slug: string, signal?: AbortSignal): Promise<{ comments: Comment[]; check?: Check } | null> {
  const r = await fetch(url(slug), { cache: 'no-store', signal });
  if (r.status === 404) return null;
  if (!r.ok) throw new Error(await errorOf(r));
  return (await r.json()) as { comments: Comment[]; check?: Check };
}

/** Posts a comment; throws with the server's reason. */
export async function add(slug: string, d: Draft): Promise<Comment> {
  const r = await fetch(url(slug), {
    method: 'POST',
    headers: { 'Content-Type': 'text/plain;charset=UTF-8' },
    body: JSON.stringify(d),
  });
  if (r.status === 400) {
    const e = (await r.json().catch(() => ({}))) as { error?: string; check?: Check };
    if (e.check) throw new CheckError(e.error ?? 'the check failed', e.check);
    throw new Error(e.error ?? '400 Bad Request');
  }
  if (!r.ok) throw new Error(await errorOf(r));
  return (await r.json()) as Comment;
}
