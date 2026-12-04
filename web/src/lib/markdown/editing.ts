// Markdown editing commands for a textarea: each takes the text and selection and returns
// the new text and selection (or null: nothing to do, let the key do its usual thing).

export interface Sel {
  text: string;
  start: number;
  end: number;
}

const lineStart = (t: string, i: number) => t.lastIndexOf('\n', i - 1) + 1;
const lineEnd = (t: string, i: number) => {
  const j = t.indexOf('\n', i);
  return j < 0 ? t.length : j;
};

/** Replace the selection with s, the cursor after it. */
export function insert({ text, start, end }: Sel, s: string): Sel {
  const at = start + s.length;
  return {
    text: text.slice(0, start) + s + text.slice(end),
    start: at,
    end: at,
  };
}

/** Wrap the selection in marks (or the placeholder, selected, if there's none); a wrapped
 * selection is unwrapped. */
export function wrap({ text, start, end }: Sel, open: string, placeholder: string, close = open): Sel {
  const inner = text.slice(start, end);
  if (text.slice(start - open.length, start) === open && text.slice(end, end + close.length) === close) {
    const a = start - open.length;
    return {
      text: text.slice(0, a) + inner + text.slice(end + close.length),
      start: a,
      end: a + inner.length,
    };
  }
  if (inner.length >= open.length + close.length && inner.startsWith(open) && inner.endsWith(close)) {
    const bare = inner.slice(open.length, inner.length - close.length);
    return {
      text: text.slice(0, start) + bare + text.slice(end),
      start,
      end: start + bare.length,
    };
  }
  const body = inner || placeholder;
  const a = start + open.length;
  return {
    text: text.slice(0, start) + open + body + close + text.slice(end),
    start: a,
    end: a + body.length,
  };
}

export const bold = (s: Sel) => wrap(s, '**', 'bold');
export const italic = (s: Sel) => wrap(s, '*', 'italic');
export const code = (s: Sel) => wrap(s, '`', 'code');

/** [text](url), with the url selected to type over; a selected URL becomes the link's target. */
export function link(s: Sel): Sel {
  const { text, start, end } = s;
  const inner = text.slice(start, end);
  if (/^https?:\/\/\S+$/.test(inner)) {
    const out = `[](${inner})`;
    return {
      text: text.slice(0, start) + out + text.slice(end),
      start: start + 1,
      end: start + 1,
    };
  }
  const label = inner || 'text';
  const out = `[${label}](https://)`;
  const u = start + label.length + 3;
  return {
    text: text.slice(0, start) + out + text.slice(end),
    start: u,
    end: u + 'https://'.length,
  };
}

// a line's block marker: heading, quote, bullet or number
const MARKER = /^(#{1,6} |> ?|[-*+] |\d+\. )/;

interface Kind {
  is: RegExp; // a line already of this kind
  make: (n: number) => string; // the marker for the nth line
}
const KINDS = {
  heading: { is: /^#{1,6} /, make: () => '## ' },
  quote: { is: /^> ?/, make: () => '> ' },
  bullet: { is: /^[-*+] /, make: () => '- ' },
  numbered: { is: /^\d+\. /, make: (n: number) => `${n + 1}. ` },
} satisfies Record<string, Kind>;
export type LineKind = keyof typeof KINDS;

/** Make the selected lines a kind of block (replacing another marker), or plain again if
 * they all are already. */
export function lines(s: Sel, kind: LineKind): Sel {
  const { text, start, end } = s;
  const k = KINDS[kind];
  const a = lineStart(text, start);
  const b = lineEnd(text, end > start && text[end - 1] === '\n' ? end - 1 : end);
  const block = text.slice(a, b).split('\n');
  const used = block.filter((l) => l.trim() || block.length === 1);
  const off = used.every((l) => k.is.test(l));
  let n = 0;
  const out = block.map((l) => {
    if (!l.trim() && block.length > 1) return l;
    return off ? l.replace(k.is, '') : k.make(n++) + l.replace(MARKER, '');
  });
  const joined = out.join('\n');
  const t = text.slice(0, a) + joined + text.slice(b);
  if (start === end && block.length === 1) {
    const at = Math.max(a, start + joined.length - (b - a));
    return { text: t, start: at, end: at };
  }
  return { text: t, start: a, end: a + joined.length };
}

/** A fenced code block around the selected lines (or a new one after the cursor's line),
 * the cursor where the language goes. */
export function fence(s: Sel): Sel {
  const { text, start, end } = s;
  if (start === end) {
    const b = lineEnd(text, start);
    const before = text.slice(lineStart(text, start), b).trim() ? '\n' : '';
    const out = `${before}\`\`\`\n\n\`\`\``;
    const at = b + before.length + 3;
    return { text: text.slice(0, b) + out + text.slice(b), start: at, end: at };
  }
  const a = lineStart(text, start);
  const b = lineEnd(text, text[end - 1] === '\n' ? end - 1 : end);
  const out = `\`\`\`\n${text.slice(a, b)}\n\`\`\``;
  return {
    text: text.slice(0, a) + out + text.slice(b),
    start: a + 3,
    end: a + 3,
  };
}

/** Enter in a list or quote: the next item (numbered on), or, on an empty item, the end of
 * the list. Elsewhere in an indented line: keep the indent. */
export function newline(s: Sel): Sel | null {
  const { text, start, end } = s;
  if (start !== end) return null;
  const a = lineStart(text, start);
  const line = text.slice(a, start);
  const m = line.match(/^(\s*)([-*+] |(\d+)\. |> ?)/);
  if (!m) {
    const indent = line.match(/^[ \t]+/)?.[0];
    return indent ? insert(s, '\n' + indent) : null;
  }
  const rest = line.slice(m[0].length) + text.slice(start, lineEnd(text, start));
  if (!rest.trim()) return { text: text.slice(0, a) + text.slice(start), start: a, end: a };
  const marker = m[3] ? `${Number(m[3]) + 1}. ` : m[2]!;
  return insert(s, '\n' + m[1] + marker);
}

/** Tab: indent the selected lines (or a list item) by two spaces; elsewhere, a tab. */
export function indent(s: Sel): Sel {
  const { text, start, end } = s;
  const a = lineStart(text, start);
  const multi = text.slice(start, end).includes('\n');
  if (!multi && !/^\s*([-*+] |\d+\. )/.test(text.slice(a, lineEnd(text, start)))) return insert(s, '\t');
  return eachLine(s, (l) => '  ' + l);
}

/** Shift+Tab: unindent the selected lines (two spaces or a tab). */
export const outdent = (s: Sel): Sel => eachLine(s, (l) => l.replace(/^( {1,2}|\t)/, ''));

function eachLine(s: Sel, f: (line: string) => string): Sel {
  const { text, start, end } = s;
  const a = lineStart(text, start);
  const b = lineEnd(text, end > start && text[end - 1] === '\n' ? end - 1 : end);
  const old = text.slice(a, b).split('\n');
  const out = old.map(f);
  const joined = out.join('\n');
  const t = text.slice(0, a) + joined + text.slice(b);
  if (start === end) {
    const at = Math.max(a, start + out[0]!.length - old[0]!.length);
    return { text: t, start: at, end: at };
  }
  return {
    text: t,
    start: Math.max(a, start + out[0]!.length - old[0]!.length),
    end: a + joined.length,
  };
}
