// A small Markdown parser for blog posts: headings, paragraphs, lists, quotes, fenced code,
// rules, **bold**, *italic*, `code`, links and images. It builds a typed tree that the
// components in views/blog render, so text is never injected as HTML: raw HTML in a post
// stays visible text. Link and image URLs are limited to http(s), mailto, and site paths.

export type Inline =
  | { t: 'text'; text: string }
  | { t: 'code'; text: string }
  | { t: 'strong'; children: Inline[] }
  | { t: 'em'; children: Inline[] }
  | { t: 'link'; href: string; children: Inline[] }
  | { t: 'image'; src: string; alt: string };

export type Block =
  | { t: 'heading'; level: 1 | 2 | 3 | 4 | 5 | 6; children: Inline[] }
  | { t: 'para'; children: Inline[] }
  | { t: 'list'; ordered: boolean; items: Inline[][] }
  | { t: 'quote'; children: Block[] }
  | { t: 'code'; lang?: string; text: string }
  | { t: 'hr' };

export interface Doc {
  blocks: Block[];
  /** the first # heading, as plain text */
  title?: string;
}

export interface Options {
  /** prefix for relative image paths (a post's images live next to it: "/blog/") */
  base?: string;
}

/** A URL a post may link to: http(s), mailto, site paths and fragments; else "#". */
export function safeURL(u: string): string {
  return /^(https?:|mailto:|[/#.])/i.test(u) || !u.includes(':') ? u : '#';
}

function resolve(src: string, base?: string): string {
  if (!base || /^([a-z][a-z0-9+.-]*:|\/|#)/i.test(src)) return safeURL(src);
  return safeURL(base + src.replace(/^\.\//, ''));
}

// inline syntax, tried at each position; the earliest match wins
const INLINE: { re: RegExp; make: (m: RegExpExecArray, o: Options) => Inline }[] = [
  { re: /`([^`]+)`/, make: (m) => ({ t: 'code', text: m[1] ?? '' }) },
  {
    re: /!\[([^\]]*)\]\(([^)\s]+)\)/,
    make: (m, o) => ({ t: 'image', alt: m[1] ?? '', src: resolve(m[2] ?? '', o.base) }),
  },
  {
    re: /\[([^\]]+)\]\(([^)\s]+)\)/,
    make: (m, o) => ({ t: 'link', href: safeURL(m[2] ?? ''), children: inline(m[1] ?? '', o) }),
  },
  { re: /\*\*(.+?)\*\*/, make: (m, o) => ({ t: 'strong', children: inline(m[1] ?? '', o) }) },
  { re: /(?<![*\w])\*(?!\s)(.+?)\*(?!\w)/, make: (m, o) => ({ t: 'em', children: inline(m[1] ?? '', o) }) },
];

export function inline(s: string, o: Options = {}): Inline[] {
  const out: Inline[] = [];
  const text = (t: string) => {
    if (!t) return;
    const last = out[out.length - 1];
    if (last?.t === 'text') last.text += t;
    else out.push({ t: 'text', text: t });
  };
  let rest = s;
  while (rest) {
    let best: { m: RegExpExecArray; make: (typeof INLINE)[number]['make'] } | null = null;
    for (const { re, make } of INLINE) {
      const m = re.exec(rest);
      if (m && (!best || m.index < best.m.index)) best = { m, make };
    }
    if (!best) break;
    text(rest.slice(0, best.m.index));
    out.push(best.make(best.m, o));
    rest = rest.slice(best.m.index + best.m[0].length);
  }
  text(rest);
  return out;
}

/** Inline content as plain text (for titles). */
export function plain(nodes: Inline[]): string {
  return nodes
    .map((n) => (n.t === 'text' || n.t === 'code' ? n.text : n.t === 'image' ? n.alt : plain(n.children)))
    .join('');
}

const LIST_ITEM = /^\s*([-*+]|\d+[.)])\s+(.*)$/;
const FRONT_MATTER = /^---\n[\s\S]*?\n---[ \t]*(\n|$)/;

function blocks(lines: string[], o: Options): Block[] {
  const out: Block[] = [];
  let i = 0;
  const at = (j: number) => lines[j] ?? '';
  while (i < lines.length) {
    const l = at(i);
    let m: RegExpMatchArray | null;
    if (!l.trim()) {
      i++;
    } else if (/^```/.test(l)) {
      const lang = l.match(/^```\s*([\w+#.-]+)/)?.[1];
      const code: string[] = [];
      for (i++; i < lines.length && !/^```\s*$/.test(at(i)); i++) code.push(at(i));
      i++; // the closing fence
      out.push({ t: 'code', lang, text: code.join('\n') });
    } else if ((m = l.match(/^(#{1,6})\s+(.*?)[\s#]*$/))) {
      const level = (m[1] ?? '#').length as 1 | 2 | 3 | 4 | 5 | 6;
      out.push({ t: 'heading', level, children: inline(m[2] ?? '', o) });
      i++;
    } else if (/^(\s*[-*_]){3,}\s*$/.test(l)) {
      out.push({ t: 'hr' });
      i++;
    } else if (l.startsWith('>')) {
      const q: string[] = [];
      for (; i < lines.length && at(i).startsWith('>'); i++) q.push(at(i).replace(/^> ?/, ''));
      out.push({ t: 'quote', children: blocks(q, o) });
    } else if ((m = l.match(LIST_ITEM))) {
      const ordered = /\d/.test(m[1] ?? '');
      const items: string[] = [];
      for (; i < lines.length; i++) {
        const x = at(i).match(LIST_ITEM);
        if (x && /\d/.test(x[1] ?? '') !== ordered) break; // the other kind of list starts
        if (x) items.push(x[2] ?? '');
        else if (items.length && /^\s+\S/.test(at(i))) items[items.length - 1] += ' ' + at(i).trim();
        else break;
      }
      out.push({ t: 'list', ordered, items: items.map((t) => inline(t, o)) });
    } else {
      const p: string[] = [];
      for (; i < lines.length && at(i).trim() && !/^(#{1,6}\s|```|>)/.test(at(i)) && !LIST_ITEM.test(at(i)); i++) {
        p.push(at(i).trim());
      }
      out.push({ t: 'para', children: inline(p.join(' '), o) });
    }
  }
  return out;
}

/** Parse a post (front matter, if any, is skipped). */
export function parse(src: string, o: Options = {}): Doc {
  const lines = src.replace(/\r/g, '').replace(FRONT_MATTER, '').split('\n');
  const doc: Doc = { blocks: blocks(lines, o) };
  const h1 = doc.blocks.find((b) => b.t === 'heading' && b.level === 1);
  if (h1?.t === 'heading') doc.title = plain(h1.children);
  return doc;
}

/** Every image source in a document (to avoid showing a cover twice). */
export function images(doc: Doc): string[] {
  const out: string[] = [];
  const walkInline = (ns: Inline[]) =>
    ns.forEach((n) => (n.t === 'image' ? out.push(n.src) : 'children' in n && walkInline(n.children)));
  const walk = (bs: Block[]) =>
    bs.forEach((b) => {
      if (b.t === 'heading' || b.t === 'para') walkInline(b.children);
      else if (b.t === 'list') b.items.forEach(walkInline);
      else if (b.t === 'quote') walk(b.children);
    });
  walk(doc.blocks);
  return out;
}
