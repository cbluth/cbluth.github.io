import { describe, expect, it } from 'vitest';
import { allTags, filterPosts, mergePosts, validSlug, type Filter } from './blog';
import type { Post } from './types';

const post = (slug: string, date: string, title = slug): Post => ({ slug, date, title, minutes: 1 });

describe('mergePosts', () => {
  it('merges newest first, uploaded copies winning', () => {
    const merged = mergePosts(
      [post('a', '2026-01-01'), post('b', '2026-03-01', 'deployed b')],
      [post('b', '2026-03-01', 'uploaded b'), post('c', '2026-02-01')],
    );
    expect(merged.map((p) => p.slug)).toEqual(['b', 'c', 'a']);
    expect(merged[0]?.title).toBe('uploaded b');
  });
  it('handles empty lists', () => {
    expect(mergePosts([], [])).toEqual([]);
  });
});

describe('validSlug', () => {
  it.each([
    ['hello-world', true],
    ['v1.2_x', true],
    ['', false],
    ['../etc', false],
    ['a/b', false],
    ['a b', false],
  ])('%j', (s, ok) => expect(validSlug(s)).toBe(ok));
});

describe('newestFirst', () => {
  it('orders by date, then upload time, repo posts last', () => {
    const got = mergePosts(
      [post('repo', '2026-12-01')],
      [
        { ...post('early', '2026-12-01'), uploaded: '2026-12-01T09:00:00Z' },
        { ...post('late', '2026-12-01'), uploaded: '2026-12-01T18:00:00Z' },
        post('timed', '2026-12-01 20:00'),
        post('old', '2026-11-30'),
      ],
    );
    expect(got.map((p) => p.slug)).toEqual(['timed', 'late', 'early', 'repo', 'old']);
  });
});

describe('mergePosts hidden and drafts', () => {
  it('hides unlisted uploads and adds drafts', () => {
    const got = mergePosts([post('a', '2026-01-01'), post('b', '2026-02-01')], [], ['b'], [post('c', '2026-03-01')]);
    expect(got.map((p) => [p.slug, p.draft ?? false])).toEqual([
      ['c', true],
      ['a', false],
    ]);
  });
});

describe('filterPosts', () => {
  const posts: Post[] = [
    { slug: 'a', title: 'Alpha', date: '2026-01-01', minutes: 5, tags: ['linux'] },
    { slug: 'b', title: 'Beta', date: '2026-03-01', minutes: 2, tags: ['go', 'linux'], summary: 'Tunnels' },
    { slug: 'c', title: 'Gamma', date: '2026-02-01', minutes: 2 },
  ];
  const run = (f: Partial<Filter>) => filterPosts(posts, { q: '', tag: '', sort: 'newest', ...f }).map((p) => p.slug);

  it('sorts', () => {
    expect(run({})).toEqual(['b', 'c', 'a']);
    expect(run({ sort: 'oldest' })).toEqual(['a', 'c', 'b']);
    expect(run({ sort: 'title' })).toEqual(['a', 'b', 'c']);
    expect(run({ sort: 'quick' })).toEqual(['b', 'c', 'a']);
  });
  it('filters by tag and words', () => {
    expect(run({ tag: 'linux' })).toEqual(['b', 'a']);
    expect(run({ q: 'tunnels' })).toEqual(['b']);
    expect(run({ q: 'LINUX alpha' })).toEqual(['a']);
    expect(run({ q: 'nothing' })).toEqual([]);
  });
  it('does not reorder its input', () => {
    run({ sort: 'oldest' });
    expect(posts.map((p) => p.slug)).toEqual(['a', 'b', 'c']);
  });
  it('lists tags by use', () => {
    expect(allTags(posts)).toEqual(['linux', 'go']);
  });
});
