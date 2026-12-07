// Blog data. Posts are Markdown files at /blog/SLUG.md from two places: deployed with the
// page (blog/ in the repo, listed in /blog/index.json) and, on cobin.io, uploaded to the
// site (listed by /api/blog). The list merges both; an uploaded copy wins, and an unlisted
// upload hides its deployed copy. Signed in, the unlisted posts are listed too, marked draft.

import { api, fetchText } from './api';
import { compose, decompose } from './compose';
import { parse, type Doc } from './markdown/markdown';
import type { FileMeta, Post } from './types';

export const BLOG = '/blog/';

/** GitHub Pages: static files only, no API. */
export const onPages = (): boolean => location.hostname === 'cbluth.github.io';

/** Slugs are file names: letters, digits, dot, dash, underscore. */
export const validSlug = (s: string): boolean => /^[\w.-]+$/.test(s);

/** Newest first: by date, then the later upload (a repo post, with none, counts as older). */
export function newestFirst(a: Post, b: Post): number {
  const by = (x = '', y = '') => (x < y ? 1 : x > y ? -1 : 0);
  return by(a.date, b.date) || by(a.uploaded, b.uploaded);
}

/** One list, newest first: for a slug in both, the uploaded post wins; hidden slugs are
 * left out; drafts (the unlisted posts, for the admin) go in marked as such. */
export function mergePosts(deployed: Post[], uploaded: Post[], hidden: string[] = [], drafts: Post[] = []): Post[] {
  const bySlug = new Map<string, Post>();
  for (const p of [...deployed, ...uploaded]) bySlug.set(p.slug, p);
  for (const s of hidden) bySlug.delete(s);
  for (const p of drafts) bySlug.set(p.slug, { ...p, draft: true });
  return [...bySlug.values()].sort(newestFirst);
}

/** The posts deployed with the page (blog/index.json; drafts aren't listed). */
export async function deployedPosts(): Promise<Post[]> {
  try {
    const r = await fetch(BLOG + 'index.json', { cache: 'no-cache' });
    if (!r.ok) return [];
    const j = (await r.json()) as { posts?: Post[] };
    return j.posts ?? [];
  } catch {
    return [];
  }
}

/** Every listed post; a list that can't be fetched counts as empty. */
export async function loadPosts(): Promise<Post[]> {
  const none = { posts: [], hidden: [] };
  const [deployed, uploaded, drafts] = await Promise.all([
    deployedPosts(),
    onPages() ? none : api.blog.posts().catch(() => none),
    onPages() ? [] : api.blog.drafts().catch(() => []), // fails unless signed in
  ]);
  return mergePosts(deployed, uploaded.posts, uploaded.hidden, drafts);
}

/** List or unlist a post: flip `draft` in its front matter and upload it (a post that's
 * only in the repo gets an uploaded copy). */
export async function setListed(slug: string, listed: boolean): Promise<void> {
  const path = `${BLOG}${slug}.md`;
  const [src, files] = await Promise.all([fetchText(path), api.files.list()]);
  if (src === null) throw new Error(`no post ${path}`);
  const d = decompose(src, slug);
  d.draft = !listed;
  const sha = files.find((f) => f.path === path)?.sha256;
  await api.files.put(path, new Blob([compose(d)], { type: 'text/markdown' }), sha ? { sha } : 'new');
}

/** A Markdown file under /blog/, parsed, or null if there's none. */
export async function loadDoc(name: string): Promise<Doc | null> {
  const src = await fetchText(BLOG + name);
  return src === null ? null : parse(src, { base: BLOG });
}

export const SORTS = {
  newest: 'Newest first',
  oldest: 'Oldest first',
  title: 'Title, A–Z',
  quick: 'Quickest read',
} as const;
export type SortKey = keyof typeof SORTS;

export interface Filter {
  q: string; // words that must all appear in the title, summary or tags
  tag: string; // '' for any
  sort: SortKey;
}

/** Every tag in use, most used first, then A–Z. */
export function allTags(posts: Post[]): string[] {
  const n = new Map<string, number>();
  for (const p of posts) for (const t of p.tags ?? []) n.set(t, (n.get(t) ?? 0) + 1);
  return [...n.keys()].sort((a, b) => n.get(b)! - n.get(a)! || a.localeCompare(b));
}

/** The posts matching f, in its order. */
export function filterPosts(posts: Post[], f: Filter): Post[] {
  const words = f.q.toLowerCase().split(/\s+/).filter(Boolean);
  const hits = posts.filter((p) => {
    if (f.tag && !p.tags?.includes(f.tag)) return false;
    const text = [p.title, p.summary ?? '', ...(p.tags ?? [])].join(' ').toLowerCase();
    return words.every((w) => text.includes(w));
  });
  const newest = newestFirst;
  const order: Record<SortKey, (a: Post, b: Post) => number> = {
    newest,
    oldest: (a, b) => -newest(a, b),
    title: (a, b) => a.title.localeCompare(b.title),
    quick: (a, b) => a.minutes - b.minutes || newest(a, b),
  };
  return hits.sort(order[f.sort]);
}

/** A post's uploaded files: SLUG.md (if uploaded) and its SLUG-cover.* images. */
export function postFiles(slug: string, files: FileMeta[]): { file?: FileMeta; covers: FileMeta[] } {
  return {
    file: files.find((f) => f.path === `${BLOG}${slug}.md`),
    covers: files.filter((f) => f.path.startsWith(`${BLOG}${slug}-cover.`)),
  };
}

/** Ask, then delete a post's uploaded files. False if not confirmed. `deployed`: the repo
 * has the post too, so its version shows again. */
export async function deletePost(slug: string, files: FileMeta[], deployed: boolean): Promise<boolean> {
  const { file, covers } = postFiles(slug, files);
  if (!file) return false;
  const extra = covers.length ? ` and its cover (${covers.map((c) => c.path).join(', ')})` : '';
  const ask = deployed
    ? `Delete the uploaded copy of ${slug}${extra}? The repo's version will show again.`
    : `Delete ${slug}${extra}? This can't be undone.`;
  if (!confirm(ask)) return false;
  for (const f of [file, ...covers]) await api.files.remove(f.path, f.sha256);
  return true;
}
