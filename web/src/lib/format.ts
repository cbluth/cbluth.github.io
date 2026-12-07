// Small display helpers, shared by the views.

/** Bytes as 12B, 3.4K or 1.2M. */
export function size(n: number): string {
  if (n >= 1 << 20) return (n / (1 << 20)).toFixed(1) + 'M';
  if (n >= 1 << 10) return (n / (1 << 10)).toFixed(1) + 'K';
  return n + 'B';
}

/** A YYYY-MM-DD date (any time after it is ignored) as "Dec 1, 2026" (in the reader's
 * locale), read as a local day. */
export function day(date: string, locale?: string): string {
  return new Date(date.slice(0, 10) + 'T00:00:00').toLocaleDateString(locale, {
    year: 'numeric',
    month: 'short',
    day: 'numeric',
  });
}

/** Unix seconds as a local date and time, or "?" when unknown. */
export function dateTime(unix: number | undefined, locale?: string): string {
  return unix ? new Date(unix * 1000).toLocaleString(locale) : '?';
}

/** Time until an RFC 3339 instant, as "4m 5s" or "12s" (never negative). */
export function timeLeft(until: string, now: number = Date.now()): string {
  const s = Math.max(0, Math.round((new Date(until).getTime() - now) / 1000));
  return s >= 60 ? `${Math.floor(s / 60)}m ${s % 60}s` : `${s}s`;
}

/** A stable hue (0-359) for a string: a post without an image gets its color from its slug. */
export function hue(s: string): number {
  return [...s].reduce((h, c) => (h * 31 + c.charCodeAt(0)) % 360, 7);
}
