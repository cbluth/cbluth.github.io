// Syntax highlighting for fenced code: comments, strings, numbers, keywords, constants,
// types, function calls, shell variables and YAML/JSON keys, for a few languages. It
// returns tokens (rendered as text by views/blog/Code.svelte); unknown languages get one
// plain token.

export type TokenKind = 'comment' | 'key' | 'string' | 'var' | 'number' | 'keyword' | 'literal' | 'type' | 'call';
export interface Token {
  text: string;
  kind?: TokenKind;
}

interface Lang {
  comment?: string;
  key?: string;
  string?: string;
  variable?: string;
  keywords?: Set<string>;
  literals?: Set<string>;
  types?: Set<string>;
}

const words = (s: string) => new Set(s.split(' '));
const DQ = String.raw`"(?:\\.|[^"\\\n])*"`;
const SQ = String.raw`'(?:\\.|[^'\\\n])*'`;
const HASH = String.raw`(?:^|(?<=\s))#.*`;
const SLASH = String.raw`//.*|/\*[\s\S]*?\*/`;

const LANGS: Record<string, Lang> = {
  go: {
    comment: SLASH,
    string: DQ + '|`[^`]*`|' + String.raw`'(?:\\.|[^'\\])+'`,
    keywords: words(
      'break case chan const continue default defer else fallthrough for func go goto if import interface map package range return select struct switch type var',
    ),
    literals: words('true false nil iota'),
    types: words(
      'any bool byte error float32 float64 int int8 int16 int32 int64 rune string uint uint8 uint16 uint32 uint64 uintptr',
    ),
  },
  js: {
    comment: SLASH,
    string: DQ + '|' + SQ + '|' + String.raw`\`(?:\\.|[^\`\\])*\``,
    keywords: words(
      'async await break case catch class const continue default delete do else export extends finally for from function if import in instanceof let new of return static switch throw try typeof var void while yield interface type enum implements',
    ),
    literals: words('true false null undefined this NaN Infinity'),
    types: words('string number boolean any unknown never void object'),
  },
  py: {
    comment: '#.*',
    string: `"""[\\s\\S]*?"""|'''[\\s\\S]*?'''|` + DQ + '|' + SQ,
    keywords: words(
      'and as assert async await break class continue def del elif else except finally for from global if import in is lambda nonlocal not or pass raise return try while with yield',
    ),
    literals: words('True False None self'),
    types: words('int str float bool list dict set tuple bytes'),
  },
  sh: {
    comment: HASH,
    string: DQ + "|'[^']*'",
    variable: String.raw`\$\{[^}]*\}|\$\w+|\$[@#?$!*-]`,
    keywords: words(
      'if then else elif fi for while until do done case esac in function return local export source set unset exit',
    ),
    literals: words('true false'),
  },
  yaml: {
    comment: HASH,
    string: DQ + '|' + SQ,
    key: String.raw`^[ \t]*(?:- +)?[\w./-]+(?=:(?:\s|$))`,
    literals: words('true false null yes no on off'),
  },
  json: { key: DQ + String.raw`(?=\s*:)`, string: DQ, literals: words('true false null') },
};

const ALIASES: Record<string, string> = {
  golang: 'go',
  javascript: 'js',
  ts: 'js',
  typescript: 'js',
  jsx: 'js',
  tsx: 'js',
  python: 'py',
  bash: 'sh',
  shell: 'sh',
  zsh: 'sh',
  console: 'sh',
  yml: 'yaml',
};

/** The language a fence names, if it's one we highlight. */
export function language(name: string): string | undefined {
  const n = name.toLowerCase();
  const id = ALIASES[n] ?? n;
  return id in LANGS ? id : undefined;
}

const lexers = new Map<string, RegExp>();
function lexer(id: string, l: Lang): RegExp {
  let re = lexers.get(id);
  if (!re) {
    const alt = (x?: string) => '(' + (x ?? '(?!)') + ')';
    re = new RegExp(
      [alt(l.comment), alt(l.key), alt(l.string), alt(l.variable), String.raw`(\b\d[\w.]*)`].join('|') +
        String.raw`|([A-Za-z_]\w*)(?=(\s*\()?)`,
      'gm',
    );
    lexers.set(id, re);
  }
  return re;
}

export function highlight(code: string, lang: string | undefined): Token[] {
  const id = lang ? language(lang) : undefined;
  const l = id ? LANGS[id] : undefined;
  if (!id || !l) return [{ text: code }];
  if (id === 'sh') return shell(code, l);
  const out: Token[] = [];
  const push = (text: string, kind?: TokenKind) => {
    if (!text) return;
    const last = out[out.length - 1];
    if (!kind && last && !last.kind) last.text += text;
    else out.push(kind ? { text, kind } : { text });
  };
  let last = 0;
  for (const m of code.matchAll(lexer(id, l))) {
    if (!m[0]) continue;
    push(code.slice(last, m.index));
    last = m.index + m[0].length;
    const [, comment, key, str, variable, num, ident, call] = m;
    if (comment) push(comment, 'comment');
    else if (key) push(key, 'key');
    else if (str) push(str, 'string');
    else if (variable) push(variable, 'var');
    else if (num) push(num, 'number');
    else if (ident && l.keywords?.has(ident)) push(ident, 'keyword');
    else if (ident && l.literals?.has(ident)) push(ident, 'literal');
    else if (ident && l.types?.has(ident)) push(ident, 'type');
    else if (ident && call !== undefined) push(ident, 'call');
    else push(m[0]);
  }
  push(code.slice(last));
  return out;
}

// Shell: the command at the start of each line (and after |, &&, ;, sudo, …) as a call,
// flags as literals, NAME= assignments as keys, operators and keywords as keywords, and a
// leading "$ " prompt (console examples) as a comment.
const SH = new RegExp(
  [
    String.raw`(^\$ (?=\S))`, // prompt
    '(' + HASH + ')', // comment
    '(' + DQ + "|'[^']*')", // string
    String.raw`(\$\{[^}]*\}|\$\(|\$\w+|\$[@#?$!*-])`, // variable, or $( opening a command
    String.raw`(\|\||&&|;;|[|;&()]|\d?>>?(?:&\d)?|<)`, // operator
    String.raw`((?<=^|\s)[A-Za-z_]\w*(?==))`, // assignment
    String.raw`((?<=^|[\s=])--?[A-Za-z0-9][\w.-]*)`, // flag
    String.raw`([^\s|;&<>()"'$#=]+)`, // word
  ].join('|'),
  'gm',
);
const PREFIX = words('sudo env exec time nohup command builtin xargs'); // a command comes next
const REOPEN = words('then do else elif if while until !'); // a command comes next

function shell(code: string, l: Lang): Token[] {
  const out: Token[] = [];
  const push = (text: string, kind?: TokenKind) => {
    if (!text) return;
    const last = out[out.length - 1];
    if (!kind && last && !last.kind) last.text += text;
    else out.push(kind ? { text, kind } : { text });
  };
  let last = 0;
  let command = true; // the next word is a command
  let assigned = false; // the last token was NAME, of NAME=value
  for (const m of code.matchAll(SH)) {
    if (!m[0]) continue;
    const gap = code.slice(last, m.index);
    // a new line starts a command, unless the last one ended with a backslash
    if (gap.includes('\n')) {
      const nl = code.lastIndexOf('\n', m.index - 1);
      if (!/\\[ \t]*$/.test(code.slice(code.lastIndexOf('\n', nl - 1) + 1, nl))) command = true;
    }
    push(gap);
    last = m.index + m[0].length;
    const [, prompt, comment, str, variable, op, assign, flag, word] = m;
    const value = assigned && gap === '=';
    assigned = false;
    if (value && word)
      push(word); // NAME=value: the value isn't the command
    else if (prompt) push(prompt, 'comment');
    else if (comment) push(comment, 'comment');
    else if (str) push(str, 'string');
    else if (variable) {
      push(variable, 'var');
      if (variable === '$(') command = true;
    } else if (op) {
      push(op, 'keyword');
      if (/^(\|\||&&|;;|[|;&(])$/.test(op)) command = true;
    } else if (assign) {
      push(assign, 'key'); // a command can still follow: X=1 cmd
      assigned = true;
    } else if (flag) {
      push(flag, 'literal');
      command = false;
    } else if (word) {
      if (l.keywords?.has(word)) {
        push(word, 'keyword');
        command = REOPEN.has(word);
      } else if (command) {
        push(word, 'call');
        command = PREFIX.has(word);
      } else push(word, l.literals?.has(word) ? 'literal' : undefined);
    } else push(m[0]);
  }
  push(code.slice(last));
  return out;
}
