// Where uploads and renames put a file.

const clean = (p: string) => '/' + p.trim().replace(/^\/+/, '');
const base = (p: string) => p.split('/').pop() ?? '';

/** An upload's path: the given one, or a folder (ending in /) plus the file's name; default /name. */
export function uploadPath(name: string, to: string): string {
  let p = to.trim() || '/';
  if (p.endsWith('/')) p += name;
  return clean(p);
}

/** A rename's new path (ending in / keeps the name), or null when there's nothing to do. */
export function renamePath(from: string, to: string): string | null {
  let p = to.trim();
  if (!p) return null;
  if (p.endsWith('/')) p += base(from);
  p = clean(p);
  return p === from || p === '/' ? null : p;
}

/** A folder of the overlay, for the explorer: path ends in / ("/" is the root). */
export interface Folder<F extends { path: string }> {
  name: string;
  path: string;
  folders: Folder<F>[];
  files: F[];
}

/** The files as a folder tree, folders and files each sorted by name; more holds folders
 * to show even when empty ("/docs/"). */
export function tree<F extends { path: string }>(files: F[], more: string[] = []): Folder<F> {
  const root: Folder<F> = { name: '', path: '/', folders: [], files: [] };
  const folder = (names: string[]) => {
    let d = root;
    for (const name of names) {
      let sub = d.folders.find((s) => s.name === name);
      if (!sub) d.folders.push((sub = { name, path: d.path + name + '/', folders: [], files: [] }));
      d = sub;
    }
    return d;
  };
  for (const f of files) folder(f.path.split('/').filter(Boolean).slice(0, -1)).files.push(f);
  for (const p of more) folder(p.split('/').filter(Boolean));
  const sort = (d: Folder<F>) => {
    d.folders.sort((a, b) => a.name.localeCompare(b.name));
    d.files.sort((a, b) => a.path.localeCompare(b.path));
    d.folders.forEach(sort);
  };
  sort(root);
  return root;
}

/** The pinned folder p is in (it or a folder above it), or undefined. */
export const pinnedBy = (p: string, folders: string[]): string | undefined =>
  folders.find((f) => p !== f && p.startsWith(f));

/** p's folder ("/a/b.txt" -> "/a/") and every folder above it, root first. */
export function parents(p: string): string[] {
  const parts = p.split('/').filter(Boolean).slice(0, -1);
  return parts.map((_, i) => '/' + parts.slice(0, i + 1).join('/') + '/');
}

/** Files the explorer edits as text: text types (and the like) up to 1 MB. */
export function editable(f: { path: string; type: string; size: number }): boolean {
  if (f.size > 1 << 20) return false;
  return (
    /^text\/|json|javascript|xml|yaml|toml|mpegurl|markdown/.test(f.type) ||
    /\.(md|txt|json|js|ts|css|html?|svg|xml|m3u8|csv|ya?ml|toml|webmanifest)$/i.test(f.path)
  );
}
