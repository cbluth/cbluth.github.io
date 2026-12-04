import { describe, expect, it } from 'vitest';
import { editable, parents, pinnedBy, renamePath, tree, uploadPath } from './paths';

describe('uploadPath', () => {
  it.each([
    ['cv.pdf', '', '/cv.pdf'],
    ['cv.pdf', '  ', '/cv.pdf'],
    ['cv.pdf', '/', '/cv.pdf'],
    ['cv.pdf', 'docs/', '/docs/cv.pdf'],
    ['cv.pdf', '/docs/resume.pdf', '/docs/resume.pdf'],
    ['cv.pdf', '//x', '/x'],
  ])('%s to %j', (name, to, want) => expect(uploadPath(name, to)).toBe(want));
});

describe('renamePath', () => {
  it.each<[string, string, string | null]>([
    ['/a/cv.pdf', '/b/cv.pdf', '/b/cv.pdf'],
    ['/a/cv.pdf', 'b/', '/b/cv.pdf'],
    ['/a/cv.pdf', '/', '/cv.pdf'],
    ['/a/cv.pdf', '/a/cv.pdf', null],
    ['/a/cv.pdf', '', null],
    ['/a/cv.pdf', '   ', null],
  ])('%s to %j', (from, to, want) => expect(renamePath(from, to)).toBe(want));
});

describe('tree', () => {
  it('nests and sorts', () => {
    const t = tree([{ path: '/b.txt' }, { path: '/blog/z.md' }, { path: '/a.txt' }, { path: '/blog/img/x.png' }]);
    expect(t.files.map((f) => f.path)).toEqual(['/a.txt', '/b.txt']);
    expect(t.folders.map((d) => d.path)).toEqual(['/blog/']);
    expect(t.folders[0]!.files.map((f) => f.path)).toEqual(['/blog/z.md']);
    expect(t.folders[0]!.folders[0]).toMatchObject({ name: 'img', path: '/blog/img/' });
  });
  it('shows extra folders, empty', () => {
    const t = tree([{ path: '/a/x' }], ['/a/b/', '/c/']);
    expect(t.folders.map((d) => d.path)).toEqual(['/a/', '/c/']);
    expect(t.folders[0]!.folders[0]!.path).toBe('/a/b/');
  });
});

describe('pinnedBy', () => {
  it.each<[string, string | undefined]>([
    ['/docs/a.txt', '/docs/'],
    ['/docs/x/a.txt', '/docs/'],
    ['/docs/x/', '/docs/'],
    ['/docs/', undefined],
    ['/docsx', undefined],
  ])('%s', (p, want) => expect(pinnedBy(p, ['/docs/'])).toBe(want));
});

describe('parents', () => {
  it.each<[string, string[]]>([
    ['/a.txt', []],
    ['/a/b/c.txt', ['/a/', '/a/b/']],
  ])('%s', (p, want) => expect(parents(p)).toEqual(want));
});

describe('editable', () => {
  it.each<[string, string, number, boolean]>([
    ['/a.md', 'text/markdown', 10, true],
    ['/a.json', 'application/json', 10, true],
    ['/m/a.m3u8', 'application/vnd.apple.mpegurl', 10, true],
    ['/a.png', 'image/png', 10, false],
    ['/big.txt', 'text/plain', 2 << 20, false],
  ])('%s', (path, type, size, want) => expect(editable({ path, type, size })).toBe(want));
});
