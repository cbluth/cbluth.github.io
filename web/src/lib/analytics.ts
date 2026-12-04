// Analytics: what visitors do here, sent to the site's own server (pkg/analytics). No
// cookies, no lasting ID, nothing typed: page views, every click and tap (with x/y for heat
// maps; links, buttons and anything marked data-m="name" also by name), visible time and
// scroll depth per view, and custom events (analytics.track). Off when the browser asks not
// to be tracked. The Pages copy sends to cobin.io; events queue and go every 10s, and when
// the page is hidden.

import { onPages } from './blog';

export interface Event {
  t: string; // view, click, time, or a custom name
  p: string; // the page
  k?: string;
  x?: number;
  y?: number;
  vw?: Layout;
  v?: number;
  d?: number;
  r?: string;
  s?: string;
}

type Layout = 'phone' | 'tablet' | 'desktop';

const SITE = 'https://cobin.io';
const EVERY = 10_000;

/** The page as analytics names it: the path, plus a #! route; admin links lose their tokens. */
export function pageOf(pathname: string, hash: string): string {
  const route = hash.startsWith('#!/') ? hash : '';
  if (route.startsWith('#!/admin')) return '/#!/admin';
  return route ? pathname + route : pathname;
}

/** A click target's name: data-m, a link's page (or another site's host), a button's label. */
export function keyOf(el: Element, origin: string): string {
  const m = el.getAttribute('data-m');
  if (m) return m;
  if (el instanceof HTMLAnchorElement && el.href) {
    try {
      const u = new URL(el.href);
      return u.origin === origin ? pageOf(u.pathname, u.hash) : u.host;
    } catch {
      return 'link';
    }
  }
  const label = el.getAttribute('aria-label') || el.textContent || '';
  return label.trim().replace(/\s+/g, ' ').slice(0, 40) || el.tagName.toLowerCase();
}

export function layoutOf(width: number): Layout {
  return width < 600 ? 'phone' : width < 1024 ? 'tablet' : 'desktop';
}

/** Whether the browser asks not to be tracked (Global Privacy Control, Do Not Track). */
export function optedOut(nav: Navigator): boolean {
  const n = nav as Navigator & { globalPrivacyControl?: boolean };
  return n.globalPrivacyControl === true || n.doNotTrack === '1';
}

class Analytics {
  #on = false;
  #url = '';
  #tab = '';
  #queue: Event[] = [];
  #page = ''; // the current view
  #shown = 0; // when it was last made visible (0: hidden)
  #secs = 0; // visible seconds so far
  #depth = 0; // deepest scroll, percent

  /** Start: once, from each app's entry. */
  start(): void {
    if (this.#on || typeof window === 'undefined' || optedOut(navigator)) return;
    this.#on = true;
    this.#url = (onPages() ? SITE : '') + '/api/analytics';
    this.#tab = tabId();
    this.#view(true);

    const push = history.pushState.bind(history);
    history.pushState = (...a: Parameters<History['pushState']>) => {
      push(...a);
      this.#view();
    };
    addEventListener('popstate', () => this.#view());
    addEventListener('hashchange', () => this.#view());
    addEventListener('click', (e) => this.#click(e), { capture: true, passive: true });
    addEventListener('scroll', () => this.#scrolled(), { passive: true });
    document.addEventListener('visibilitychange', () => {
      if (document.visibilityState === 'hidden') {
        this.#leave();
        this.flush();
      } else this.#shown = Date.now();
    });
    addEventListener('pagehide', () => {
      this.#leave();
      this.flush();
    });
    setInterval(() => this.flush(), EVERY);
  }

  /** A custom event: track('play', trackId). */
  track(name: string, key?: string): void {
    if (this.#on) this.#add({ t: name, k: key });
  }

  #add(e: Omit<Event, 'p' | 's'> & { p?: string }): void {
    if (this.#queue.length < 200) this.#queue.push({ p: this.#page, s: this.#tab, ...e });
  }

  #view(first = false): void {
    const page = pageOf(location.pathname, location.hash);
    if (page === this.#page) return;
    this.#leave();
    this.#page = page;
    this.#secs = this.#depth = 0;
    this.#shown = document.visibilityState === 'visible' ? Date.now() : 0;
    const e: Event = { t: 'view', p: page, vw: layoutOf(innerWidth) };
    if (first && document.referrer) {
      try {
        const host = new URL(document.referrer).host;
        if (host !== location.host) e.r = host;
      } catch {
        // no referrer
      }
    }
    this.#add(e);
    this.#scrolled();
  }

  /** The current view's time and depth so far (sent when it ends or the page is hidden). */
  #leave(): void {
    if (!this.#page) return;
    if (this.#shown) this.#secs += (Date.now() - this.#shown) / 1000;
    this.#shown = document.visibilityState === 'visible' ? Date.now() : 0;
    if (this.#secs >= 1) this.#add({ t: 'time', v: Math.round(this.#secs), d: this.#depth });
    this.#secs = 0;
  }

  #scrolled(): void {
    const el = document.documentElement;
    const d = el.scrollHeight > 0 ? Math.min(100, Math.round(((scrollY + innerHeight) / el.scrollHeight) * 100)) : 100;
    if (d > this.#depth) this.#depth = d;
  }

  #click(e: MouseEvent): void {
    // every tap, for the heat map; a link's or button's has its name (k), others none
    const el = (e.target as Element | null)?.closest?.('[data-m], a[href], button');
    const k = el ? keyOf(el, location.origin) : undefined;
    if (e.detail === 0 || (e.clientX === 0 && e.clientY === 0 && e.screenX === 0 && e.screenY === 0)) {
      // from the keyboard, or a click with no place (some browsers' for a label, assistive
      // tech): not on the heat map
      if (k) this.#add({ t: 'click', k });
      return;
    }
    const w = document.documentElement.scrollWidth || innerWidth;
    this.#add({
      t: 'click',
      k,
      x: Math.round(Math.min(1, Math.max(0, e.pageX / w)) * 1000) / 1000,
      y: Math.round(Math.max(0, e.pageY)),
      vw: layoutOf(innerWidth),
    });
  }

  /** Send what's queued. */
  flush(): void {
    if (!this.#queue.length) return;
    const body = new Blob([JSON.stringify(this.#queue.splice(0, 100))], { type: 'text/plain' });
    try {
      if (navigator.sendBeacon?.(this.#url, body)) return;
    } catch {
      // fall through
    }
    fetch(this.#url, { method: 'POST', body, keepalive: true, credentials: 'same-origin' }).catch(() => {});
  }
}

/** This tab's id: random, for this tab only (sessionStorage), so one visit's events group. */
function tabId(): string {
  try {
    let id = sessionStorage.getItem('a-tab');
    if (!id) sessionStorage.setItem('a-tab', (id = Math.random().toString(36).slice(2, 12)));
    return id;
  } catch {
    return Math.random().toString(36).slice(2, 12);
  }
}

export const analytics = new Analytics();
