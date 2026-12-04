// Writing a post file: front matter (as pkg/blog reads it) plus the Markdown body.

export interface Draft {
  title: string;
  slug: string;
  date: string; // YYYY-MM-DD
  summary: string;
  tags: string; // comma-separated, as typed
  image: string; // relative to /blog/, a /path, or https://
  imageAlt: string;
  draft: boolean;
  body: string;
}

/** A file name from a title: "Hello, World!" -> "hello-world". */
export function slugify(title: string): string {
  return title
    .normalize('NFKD')
    .replace(/[̀-ͯ]/g, '') // accents
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 60)
    .replace(/-+$/, '');
}

/** Today in the reader's time zone, as YYYY-MM-DD. */
export function today(now = new Date()): string {
  const p = (n: number) => String(n).padStart(2, '0');
  return `${now.getFullYear()}-${p(now.getMonth() + 1)}-${p(now.getDate())}`;
}

/** Now in the reader's time zone, as YYYY-MM-DD HH:MM:SS (a post's date). */
export function now(at = new Date()): string {
  const p = (n: number) => String(n).padStart(2, '0');
  return `${today(at)} ${p(at.getHours())}:${p(at.getMinutes())}:${p(at.getSeconds())}`;
}

/** A front matter value that reads back as itself (pkg/blog's value()). */
export function yamlValue(v: string): string {
  const s = v.replace(/[\r\n]+/g, ' ').trim();
  const plain = s === '' || !/^["']|\s#|^#/.test(s);
  if (plain) return s;
  if (!s.includes('"')) return `"${s}"`;
  if (!s.includes("'")) return `'${s}'`;
  return s.replace(/"/g, '”'); // both kinds of quote: keep it readable
}

export const tagList = (tags: string): string[] =>
  tags
    .split(',')
    .map((t) => t.trim())
    .filter(Boolean);

/** The post file. The title is also the body's # heading, unless the body has one. */
export function compose(d: Draft): string {
  const lines = ['---', `title: ${yamlValue(d.title)}`, `date: ${d.date}`];
  if (d.summary.trim()) lines.push(`summary: ${yamlValue(d.summary)}`);
  const tags = tagList(d.tags);
  if (tags.length) lines.push(`tags: ${tags.map(yamlValue).join(', ')}`);
  if (d.image.trim()) lines.push(`image: ${yamlValue(d.image)}`);
  if (d.image.trim() && d.imageAlt.trim()) lines.push(`image_alt: ${yamlValue(d.imageAlt)}`);
  if (d.draft) lines.push('draft: true');
  lines.push('---');
  const body = d.body.replace(/\r/g, '').trim();
  // a # line inside a code block (a shell or YAML comment) isn't a heading
  const prose = body.replace(/^(```|~~~)[^\n]*\n[\s\S]*?^\1[^\n]*$/gm, '');
  const heading = /^#\s/m.test(prose) ? '' : `# ${d.title.trim()}\n\n`;
  return lines.join('\n') + '\n' + heading + body + '\n';
}

export const emptyDraft = (): Draft => ({
  title: '',
  slug: '',
  date: now(),
  summary: '',
  tags: '',
  image: '',
  imageAlt: '',
  draft: false,
  body: '',
});

/** A front matter value as pkg/blog reads it: quoted up to the closing quote, else up to a " #" comment. */
export function readValue(v: string): string {
  v = v.trim();
  const q = v[0];
  if (v.length >= 2 && (q === '"' || q === "'")) {
    const end = v.indexOf(q, 1);
    if (end > 0) return v.slice(1, end);
  }
  return v.split(' #')[0]!.trim();
}

const unquote = (v: string): string =>
  v.length >= 2 && (v[0] === '"' || v[0] === "'") && v.at(-1) === v[0] ? v.slice(1, -1) : v;

/** A post file back into a Draft (compose's inverse, near enough for any post). */
export function decompose(src: string, slug: string): Draft {
  const d = { ...emptyDraft(), slug };
  let body = src.replace(/\r/g, '');
  const fm = body.match(/^---\n([\s\S]*?)\n---(?:\n|$)/);
  if (fm) {
    body = body.slice(fm[0].length);
    for (const line of fm[1]!.split('\n')) {
      const i = line.indexOf(':');
      if (i < 0) continue;
      const v = readValue(line.slice(i + 1));
      switch (line.slice(0, i).trim().toLowerCase()) {
        case 'title':
          d.title = v;
          break;
        case 'date':
          d.date = v;
          break;
        case 'summary':
          d.summary = v;
          break;
        case 'tags':
          d.tags = tagList(v.replace(/^\[|\]$/g, ''))
            .map(unquote)
            .join(', ');
          break;
        case 'image':
          d.image = v;
          break;
        case 'image_alt':
          d.imageAlt = v;
          break;
        case 'draft':
          d.draft = v === 'true';
      }
    }
  }
  // compose puts the title in as the first heading: take it back out
  const h = body.match(/^\s*#[ \t]+(.+)\n*/);
  if (h) {
    const heading = h[1]!.trim();
    if (!d.title) d.title = heading;
    if (heading === d.title) body = body.slice(h[0].length);
  }
  d.body = body.trim();
  return d;
}
