import { describe, expect, it } from 'vitest';
import { compose, decompose, now, readValue, slugify, tagList, today, yamlValue, type Draft } from './compose';
import { readFileSync } from 'node:fs';
import { parse } from './markdown/markdown';

describe('slugify', () => {
  it.each([
    ['Hello, World!', 'hello-world'],
    ['  Café — crème brûlée ', 'cafe-creme-brulee'],
    ['C# & Go: tips', 'c-go-tips'],
    ['!!!', ''],
    ['a'.repeat(70), 'a'.repeat(60)],
  ])('%j', (title, want) => expect(slugify(title)).toBe(want));
});

describe('yamlValue', () => {
  it.each([
    ['plain', 'plain'],
    ['C# tips', 'C# tips'],
    ['My #1 tip', '"My #1 tip"'],
    ['#hashtag', '"#hashtag"'],
    ['"quoted"', `'"quoted"'`],
    ['line\nbreak', 'line break'],
  ])('%j', (v, want) => expect(yamlValue(v)).toBe(want));
});

describe('compose', () => {
  const draft: Draft = {
    title: 'My #1 tip',
    slug: 'my-1-tip',
    date: '2026-12-02',
    summary: '',
    tags: ' go, , linux ',
    image: 'cover.png',
    imageAlt: '',
    draft: false,
    body: 'Hello.\r\n',
  };

  it('writes front matter and the title heading', () => {
    expect(compose(draft)).toBe(
      ['---', 'title: "My #1 tip"', 'date: 2026-12-02', 'tags: go, linux', 'image: cover.png', '---', '# My #1 tip', '', 'Hello.', ''].join(
        '\n',
      ),
    );
  });

  it('keeps a heading the body already has', () => {
    const out = compose({ ...draft, body: '# Own title\n\nText', draft: true });
    expect(out).toContain('draft: true');
    expect(parse(out).title).toBe('Own title');
  });

  it('parses back with the renderer', () => {
    expect(parse(compose(draft)).title).toBe('My #1 tip');
  });
});

describe('helpers', () => {
  it('today', () => expect(today(new Date(2026, 0, 5))).toBe('2026-01-05'));
  it('now', () => expect(now(new Date(2026, 0, 5, 9, 4, 3))).toBe('2026-01-05 09:04:03'));
  it('tagList', () => expect(tagList(' a, b ,,c')).toEqual(['a', 'b', 'c']));
});

describe('decompose', () => {
  const d: Draft = {
    title: 'Tips: "quotes" # and hashes',
    slug: 'tips',
    date: '2026-12-01',
    summary: "It's #1",
    tags: 'linux, go',
    image: 'tips-cover.png',
    imageAlt: 'A picture',
    draft: true,
    body: 'Hello.\n\n## Part\n\nMore.',
  };

  it('reads back what compose writes', () => {
    expect(decompose(compose(d), 'tips')).toEqual(d);
  });
  it('keeps a body heading that differs from the title', () => {
    const src = compose({ ...d, body: '# Other\n\nText' });
    expect(decompose(src, 'tips').body).toBe('# Other\n\nText');
  });
  it('takes the title from the heading without front matter', () => {
    const got = decompose('# Plain\n\nJust text.\n', 'plain');
    expect([got.title, got.body, got.draft]).toEqual(['Plain', 'Just text.', false]);
  });
  it('reads [bracketed, "quoted"] tags and comments', () => {
    const got = decompose('---\ntags: [a, "b c"]\ndate: 2026-01-02  # the day\n---\nx', 's');
    expect([got.tags, got.date]).toEqual(['a, b c', '2026-01-02']);
  });
  it('round-trips the hello-world post', () => {
    const src = readFileSync(new URL('../../../blog/hello-world.md', import.meta.url), 'utf8');
    expect(compose(decompose(src, 'hello-world'))).toBe(src);
  });
  it('readValue', () => {
    expect(readValue(' "a # b" # c')).toBe('a # b');
    expect(readValue('plain # c')).toBe('plain');
  });
});

describe('compose', () => {
  it("doesn't take a comment in a code block for the heading", () => {
    const d = { ...decompose('---\ntitle: T\n---\nx', 't'), body: 'x\n\n```sh\n# a comment\n```' };
    expect(compose(d)).toContain('---\n# T\n\nx');
  });
});
