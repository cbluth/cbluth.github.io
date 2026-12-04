import { describe, expect, it } from 'vitest';
import { images, inline, parse, plain, safeURL } from './markdown';

describe('inline', () => {
  it('parses emphasis, code, links and images', () => {
    expect(inline('a **b** *c* `d<e>` [f](https://x.y/?a=1&b=2) ![g](/h.png)')).toEqual([
      { t: 'text', text: 'a ' },
      { t: 'strong', children: [{ t: 'text', text: 'b' }] },
      { t: 'text', text: ' ' },
      { t: 'em', children: [{ t: 'text', text: 'c' }] },
      { t: 'text', text: ' ' },
      { t: 'code', text: 'd<e>' },
      { t: 'text', text: ' ' },
      { t: 'link', href: 'https://x.y/?a=1&b=2', children: [{ t: 'text', text: 'f' }] },
      { t: 'text', text: ' ' },
      { t: 'image', src: '/h.png', alt: 'g' },
    ]);
  });
  it('leaves markup inside code alone', () => {
    expect(inline('`**not bold**`')).toEqual([{ t: 'code', text: '**not bold**' }]);
  });
  it('nests emphasis in links', () => {
    expect(inline('[**x**](/y)')).toEqual([
      { t: 'link', href: '/y', children: [{ t: 'strong', children: [{ t: 'text', text: 'x' }] }] },
    ]);
  });
  it('keeps HTML as text', () => {
    expect(inline('<script>alert(1)</script>')).toEqual([{ t: 'text', text: '<script>alert(1)</script>' }]);
  });
  it('does not italicize inside words or around spaces', () => {
    expect(inline('a*b*c 2 * 3 * 4')).toEqual([{ t: 'text', text: 'a*b*c 2 * 3 * 4' }]);
  });
});

describe('safeURL', () => {
  it.each([
    ['https://a.b', 'https://a.b'],
    ['mailto:x@y', 'mailto:x@y'],
    ['/path', '/path'],
    ['#frag', '#frag'],
    ['./rel', './rel'],
    ['rel/x.png', 'rel/x.png'],
    ['javascript:alert(1)', '#'],
    ['JaVaScRiPt:x', '#'],
    ['data:text/html,x', '#'],
  ])('%s', (u, want) => expect(safeURL(u)).toBe(want));
});

describe('parse', () => {
  const doc = parse(
    [
      '---',
      'title: x',
      '---',
      '# Hi *there*',
      '',
      'One',
      'two.',
      '',
      '- a',
      '- b',
      '  continued',
      '1. c',
      '2. d',
      '',
      '> quote **q**',
      '',
      '```go',
      'x := "<y>"',
      '```',
      '---',
      '![pic](pic.png)',
    ].join('\n'),
    { base: '/blog/' },
  );

  it('skips front matter and finds the title', () => {
    expect(doc.title).toBe('Hi there');
  });
  it('builds blocks', () => {
    expect(doc.blocks.map((b) => b.t)).toEqual(['heading', 'para', 'list', 'list', 'quote', 'code', 'hr', 'para']);
    expect(doc.blocks[1]).toEqual({ t: 'para', children: [{ t: 'text', text: 'One two.' }] });
    expect(doc.blocks[2]).toEqual({
      t: 'list',
      ordered: false,
      items: [[{ t: 'text', text: 'a' }], [{ t: 'text', text: 'b continued' }]],
    });
    expect(doc.blocks[3]).toMatchObject({ t: 'list', ordered: true });
    expect(doc.blocks[5]).toEqual({ t: 'code', lang: 'go', text: 'x := "<y>"' });
  });
  it('resolves relative images against base', () => {
    expect(images(doc)).toEqual(['/blog/pic.png']);
    expect(images(parse('![a](/x.png) ![b](https://c/d.png) ![e](javascript:1)', { base: '/blog/' }))).toEqual([
      '/x.png',
      'https://c/d.png',
      '#',
    ]);
  });
  it('handles an unclosed fence and empty input', () => {
    expect(parse('```\ncode').blocks).toEqual([{ t: 'code', lang: undefined, text: 'code' }]);
    expect(parse('').blocks).toEqual([]);
  });
  it('plain flattens inline nodes', () => {
    expect(plain(inline('a [**b**](/c) `d` ![e](/f)'))).toBe('a b d e');
  });
});
