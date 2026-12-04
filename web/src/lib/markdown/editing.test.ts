import { describe, expect, it } from 'vitest';
import { bold, fence, indent, insert, italic, lines, link, newline, outdent, type Sel } from './editing';

// "|" marks the cursor; "[" and "]" a selection
function at(s: string): Sel {
  const c = s.indexOf('|');
  if (c >= 0) return { text: s.replace('|', ''), start: c, end: c };
  const a = s.indexOf('[');
  const b = s.indexOf(']') - 1;
  return { text: s.replace('[', '').replace(']', ''), start: a, end: b };
}
function show(s: Sel | null): string | null {
  if (!s) return null;
  const { text, start, end } = s;
  return start === end
    ? text.slice(0, start) + '|' + text.slice(start)
    : text.slice(0, start) + '[' + text.slice(start, end) + ']' + text.slice(end);
}

describe('wrap', () => {
  it('wraps, and unwraps', () => {
    expect(show(bold(at('a [word] b')))).toBe('a **[word]** b');
    expect(show(bold(at('a **[word]** b')))).toBe('a [word] b');
    expect(show(bold(at('a [**word**] b')))).toBe('a [word] b');
    expect(show(italic(at('a | b')))).toBe('a *[italic]* b');
  });
  it('links', () => {
    expect(show(link(at('see [docs]')))).toBe('see [docs]([https://])');
    expect(show(link(at('[https://x.io]')))).toBe('[|](https://x.io)');
  });
  it('inserts', () => {
    expect(show(insert(at('a [b] c'), 'X'))).toBe('a X| c');
  });
});

describe('lines', () => {
  it('toggles a heading on the cursor line', () => {
    expect(show(lines(at('one\ntw|o'), 'heading'))).toBe('one\n## tw|o');
    expect(show(lines(at('one\n## tw|o'), 'heading'))).toBe('one\ntw|o');
    expect(show(lines(at('> qu|ote'), 'heading'))).toBe('## qu|ote');
  });
  it('numbers selected lines, skipping blank ones', () => {
    expect(show(lines(at('[a\n\nb\n- c]'), 'numbered'))).toBe('[1. a\n\n2. b\n3. c]');
    expect(show(lines(at('[1. a\n2. b]'), 'numbered'))).toBe('[a\nb]');
  });
  it('fences', () => {
    expect(show(fence(at('x\n[let a]')))).toBe('x\n```|\nlet a\n```');
    expect(show(fence(at('x|')))).toBe('x\n```|\n\n```');
  });
});

describe('newline', () => {
  it('continues lists and quotes', () => {
    expect(show(newline(at('- one|')))).toBe('- one\n- |');
    expect(show(newline(at('  * one|')))).toBe('  * one\n  * |');
    expect(show(newline(at('9. nine|')))).toBe('9. nine\n10. |');
    expect(show(newline(at('> said|')))).toBe('> said\n> |');
  });
  it('ends a list on an empty item', () => {
    expect(show(newline(at('- one\n- |')))).toBe('- one\n|');
  });
  it('keeps an indent, else does nothing', () => {
    expect(show(newline(at('\tcode|')))).toBe('\tcode\n\t|');
    expect(newline(at('plain|'))).toBeNull();
    expect(newline(at('[sel]'))).toBeNull();
  });
});

describe('indent', () => {
  it('indents list items and selected lines, else inserts a tab', () => {
    expect(show(indent(at('- it|em')))).toBe('  - it|em');
    expect(show(indent(at('[a\nb]')))).toBe('  [a\n  b]');
    expect(show(indent(at('wo|rd')))).toBe('wo\t|rd');
    expect(show(outdent(at('  - it|em')))).toBe('- it|em');
    expect(show(outdent(at('\tx|')))).toBe('x|');
  });
});
