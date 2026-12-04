import { describe, expect, it } from 'vitest';
import { href, parse, routeOf, section, type Route } from './router.svelte';

describe('parse', () => {
  it.each<[string, Route | null]>([
    ['', { view: 'home' }],
    ['#', { view: 'home' }],
    ['#!', { view: 'home' }],
    ['#!/', { view: 'home' }],
    ['#top', { view: 'home' }],
    ['#!/about', { view: 'about' }],
    ['#about', { view: 'about' }],
    ['#!/blog', { view: 'blog' }],
    ['#!/blog/', { view: 'blog' }],
    ['#!/blog/hello-world', { view: 'post', slug: 'hello-world' }],
    ['#!/blog/caf%C3%A9', { view: 'post', slug: 'café' }],
    ['#!/blog/%E0%A4%A', { view: 'blog' }], // malformed escape
    ['#!/apps', { view: 'apps' }],
    ['#!/music', { view: 'music' }],
    ['#!/admin', { view: 'admin' }],
    ['#!/admin/edit/hello-world', { view: 'write', edit: 'hello-world' }],
    ['#!/blog/edit/hello-world', { view: 'write', edit: 'hello-world' }],
    ['#!/blog/new', { view: 'write' }],
    ['#!/admin/write', { view: 'write' }],
    ['#!/admin/edit/', { view: 'write' }],
    ['#!/admin/new', { view: 'write' }],
    ['#!/admin/cache', { view: 'admin', tab: 'cache' }],
    ['#!/admin/overview', { view: 'admin', tab: 'overview' }],
    ['#!/admin/analytics', { view: 'admin', tab: 'analytics' }],
    ['#!/admin/nope', null],
    ['#!/admin/pair/Ab_-9', { view: 'admin', pair: 'Ab_-9' }],
    ['#!/admin/pair/', { view: 'admin' }],
    ['#!/admin/claim/K7_-x', { view: 'admin', claim: 'K7_-x' }],
    ['#!/admin/claim/', { view: 'admin' }],
    ['#!/admin/approve/AB2C-D3EF', { view: 'admin', approve: 'AB2C-D3EF' }],
    ['#!/admin/edit/%E0%A4%A', { view: 'write' }],
    ['#main', null], // the skip link: keep the current view
    ['#!/nope', null],
  ])('%j', (hash, want) => expect(parse(hash)).toEqual(want));
});

describe('routeOf', () => {
  it.each<[string, string, Route | null]>([
    ['/blog/', '', { view: 'blog' }],
    ['/blog', '', { view: 'blog' }],
    ['/blog/hello-world/', '', { view: 'post', slug: 'hello-world' }],
    ['/blog/hello-world', '', { view: 'post', slug: 'hello-world' }],
    ['/blog/my.post/', '', { view: 'post', slug: 'my.post' }],
    ['/blog/caf%C3%A9/', '', { view: 'post', slug: 'café' }],
    ['/blog/hello-world.md', '', null], // a file
    ['/blog/index.json', '', null],
    ['/blog/a/b/', '', null],
    ['/blog/', '#main', { view: 'blog' }], // the skip link
    ['/', '#!/blog/hello-world', { view: 'post', slug: 'hello-world' }], // old link
    ['/blog/x/', '#!/about', { view: 'about' }], // a #! hash wins
    ['/', '#!/about', { view: 'about' }],
    ['/', '', { view: 'home' }],
    ['/music/', '', null], // the music app: not ours
  ])('%s%s', (path, hash, want) => expect(routeOf(path, hash)).toEqual(want));
});

describe('href', () => {
  it('round-trips through routeOf', () => {
    const routes: Route[] = [
      { view: 'home' },
      { view: 'about' },
      { view: 'blog' },
      { view: 'apps' },
      { view: 'music' },
      { view: 'admin' },
      { view: 'write', edit: 'my post' },
      { view: 'write' },
      { view: 'admin', tab: 'sessions' },
      { view: 'admin', pair: 'tok' },
      { view: 'admin', claim: 'tok' },
      { view: 'admin', approve: 'AB2C-D3EF' },
      { view: 'post', slug: 'a b/c?' },
    ];
    for (const r of routes) {
      const u = new URL(href(r), 'https://cobin.io');
      expect(routeOf(u.pathname, u.hash)).toEqual(r);
    }
  });
  it('gives posts paths, the rest /#!/', () => {
    expect(href({ view: 'home' })).toBe('/');
    expect(href({ view: 'blog' })).toBe('/#!/blog');
    expect(href({ view: 'post', slug: 'hello-world' })).toBe('/blog/hello-world/');
    expect(href({ view: 'about' })).toBe('/#!/about');
  });
});

describe('section', () => {
  it('puts posts under blog', () => {
    expect(section({ view: 'post', slug: 'x' })).toBe('blog');
    expect(section({ view: 'about' })).toBe('about');
    expect(section({ view: 'music' })).toBe('apps');
  });
});
