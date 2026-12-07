// Routing: posts by path, /blog/<slug>/ (the build and the server give each its page, all
// this same app); the rest by hash on /: #!/ home, #!/about, #!/blog (the list), #!/apps (and
// its #!/music), #!/admin (unlinked), #!/admin/<tab> (overview, files, write,
// analytics, sessions, cache),
// #!/admin/edit/<slug> (the Write tab, on that post), #!/admin/new (the Write tab, a new post),
// #!/admin/pair/<token> (a phone, from a QR code: sign-in approved on the computer),
// #!/admin/claim/<token> (porch run's one-time admin link),
// #!/admin/approve/<code> (a computer's sign-in, from its QR code: approved on this phone).
// Old links still work: /blog/ becomes #!/blog, #!/blog/<slug> its path, #about and #top
// their views. Any other hash (e.g. the skip link's #main) leaves the view as it is.

export type Route =
  | { view: 'home' }
  | { view: 'about' }
  | { view: 'apps' }
  | { view: 'music' }
  | { view: 'blog' }
  | { view: 'post'; slug: string }
  | { view: 'write'; edit?: string } // a new post, or editing one
  | { view: 'admin'; tab?: AdminTab; pair?: string; claim?: string; approve?: string };

/** The admin page's tabs, in order; each has its address, #!/admin/<tab>. */
export const ADMIN_TABS = ['overview', 'files', 'analytics', 'comments', 'sessions', 'cache', 'settings'] as const;
export type AdminTab = (typeof ADMIN_TABS)[number];

export function parse(hash: string): Route | null {
  if (hash === '#!/about' || hash === '#about') return { view: 'about' };
  if (hash === '#!/apps') return { view: 'apps' };
  if (hash === '#!/music') return { view: 'music' };
  if (hash === '#!/admin') return { view: 'admin' };
  // the editor's old addresses, from when it was the admin's Write tab
  if (hash === '#!/admin/new' || hash === '#!/admin/write') return { view: 'write' };
  const tab = ADMIN_TABS.find((t) => hash === '#!/admin/' + t);
  if (tab) return { view: 'admin', tab };
  if (hash.startsWith('#!/admin/claim/')) {
    const claim = unescape(hash.slice('#!/admin/claim/'.length));
    return claim ? { view: 'admin', claim } : { view: 'admin' };
  }
  if (hash.startsWith('#!/admin/approve/')) {
    const approve = unescape(hash.slice('#!/admin/approve/'.length));
    return approve ? { view: 'admin', approve } : { view: 'admin' };
  }
  if (hash.startsWith('#!/admin/pair/')) {
    const pair = unescape(hash.slice('#!/admin/pair/'.length));
    return pair ? { view: 'admin', pair } : { view: 'admin' };
  }
  if (hash.startsWith('#!/admin/edit/')) {
    const slug = unescape(hash.slice('#!/admin/edit/'.length));
    return slug ? { view: 'write', edit: slug } : { view: 'write' };
  }
  if (hash === '#!/blog' || hash === '#!/blog/') return { view: 'blog' };
  if (hash === '#!/blog/new') return { view: 'write' };
  if (hash.startsWith('#!/blog/edit/')) {
    const slug = unescape(hash.slice('#!/blog/edit/'.length));
    return slug ? { view: 'write', edit: slug } : { view: 'write' };
  }
  if (hash.startsWith('#!/blog/')) {
    const slug = unescape(hash.slice('#!/blog/'.length));
    return slug === null ? { view: 'blog' } : { view: 'post', slug };
  }
  if (['', '#', '#!', '#!/', '#top'].includes(hash)) return { view: 'home' };
  return null;
}

/** decodeURIComponent, or null for a malformed escape. */
function unescape(s: string): string | null {
  try {
    return decodeURIComponent(s);
  } catch {
    return null;
  }
}

/** The route for a page address: /blog/<slug>/ (and the old /blog/) by path, the rest by
 * #! hash (a #!/ hash wins, so old /#!/blog/<slug> links still work). Null: not one of ours. */
export function routeOf(pathname: string, hash: string): Route | null {
  if (hash.startsWith('#!')) return parse(hash);
  if (pathname === '/blog' || pathname === '/blog/') return { view: 'blog' };
  const m = /^\/blog\/([^/]+)\/?$/.exec(pathname);
  if (m && (pathname.endsWith('/') || !m[1]!.includes('.'))) {
    const slug = unescape(m[1]!); // "/blog/x.md" (no slash, a dot) is a file, not a post
    return slug ? { view: 'post', slug } : { view: 'blog' };
  }
  if (pathname === '/' || pathname === '/index.html') return parse(hash);
  return null;
}

/** A route's address: a post by path, the rest as /#!/… */
export function href(route: Route): string {
  switch (route.view) {
    case 'home':
      return '/';
    case 'post':
      return '/blog/' + encodeURIComponent(route.slug) + '/';
    case 'write':
      return route.edit ? '/#!/blog/edit/' + encodeURIComponent(route.edit) : '/#!/blog/new';
    case 'admin':
      if (route.pair) return '/#!/admin/pair/' + encodeURIComponent(route.pair);
      if (route.claim) return '/#!/admin/claim/' + encodeURIComponent(route.claim);
      if (route.approve) return '/#!/admin/approve/' + encodeURIComponent(route.approve);
      return route.tab ? '/#!/admin/' + route.tab : '/#!/admin';
    default:
      return '/#!/' + route.view;
  }
}

/** The nav section a route belongs to (a post is under Blog, an app under Apps). */
export function section(route: Route): 'home' | 'about' | 'apps' | 'blog' | 'admin' {
  if (route.view === 'post' || route.view === 'write') return 'blog';
  if (route.view === 'music') return 'apps';
  return route.view;
}

class Router {
  route = $state<Route>({ view: 'home' });

  #update() {
    const next = routeOf(location.pathname, location.hash);
    if (!next) return;
    const want = href(next);
    const here = location.pathname + location.hash;
    // the old /blog/, an old /#!/blog/<slug> link, or no trailing slash: the right address
    const old =
      next.view === 'blog' ||
      next.view === 'write' || // and the editor's old #!/admin/… addresses
      (next.view === 'post' && (location.hash.startsWith('#!') || !location.pathname.endsWith('/')));
    if (old && here !== want) history.replaceState(null, '', want);
    this.route = next;
  }

  /** Show url (one of ours) without reloading the page; replace keeps it out of history. */
  go(url: string, replace = false): void {
    history[replace ? 'replaceState' : 'pushState'](null, '', url);
    this.#update();
  }

  /** Follow the address from now on (links, back/forward); returns a function that stops. */
  start(): () => void {
    const update = () => this.#update();
    // a click on a link to one of our pages: the app shows it, no reload
    const click = (e: MouseEvent) => {
      if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
      const a = (e.target as Element | null)?.closest?.('a');
      if (!a || (a.target && a.target !== '_self') || a.hasAttribute('download')) return;
      const url = new URL(a.href, location.href);
      if (url.origin !== location.origin || !routeOf(url.pathname, url.hash)) return;
      if (url.pathname === location.pathname && url.search === location.search) return; // a hash: the browser's
      e.preventDefault();
      this.go(url.pathname + url.search + url.hash);
    };
    update();
    addEventListener('hashchange', update);
    addEventListener('popstate', update);
    document.addEventListener('click', click);
    return () => {
      removeEventListener('hashchange', update);
      removeEventListener('popstate', update);
      document.removeEventListener('click', click);
    };
  }
}

export const router = new Router();
