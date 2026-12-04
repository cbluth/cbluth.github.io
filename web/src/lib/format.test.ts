import { describe, expect, it } from 'vitest';
import { dateTime, day, hue, size, timeLeft } from './format';

describe('size', () => {
  it.each([
    [0, '0B'],
    [1023, '1023B'],
    [1024, '1.0K'],
    [176094, '172.0K'],
    [1 << 20, '1.0M'],
    [3.5 * (1 << 20), '3.5M'],
  ])('%d -> %s', (n, want) => expect(size(n)).toBe(want));
});

describe('dates', () => {
  it('day reads YYYY-MM-DD as a local day', () => {
    expect(day('2026-12-01', 'en-US')).toBe('Dec 1, 2026');
    expect(day('2026-12-01 18:30', 'en-US')).toBe('Dec 1, 2026');
  });
  it('dateTime: unknown is ?', () => {
    expect(dateTime(undefined)).toBe('?');
    expect(dateTime(0)).toBe('?');
    expect(dateTime(1_800_000_000, 'en-US')).toMatch(/2027/);
  });
  it('timeLeft', () => {
    const now = Date.parse('2026-12-01T10:00:00Z');
    expect(timeLeft('2026-12-01T10:04:05Z', now)).toBe('4m 5s');
    expect(timeLeft('2026-12-01T10:00:12Z', now)).toBe('12s');
    expect(timeLeft('2026-12-01T09:00:00Z', now)).toBe('0s');
  });
});

describe('hue', () => {
  it('is stable and in range', () => {
    expect(hue('hello-world')).toBe(hue('hello-world'));
    for (const s of ['', 'a', 'hello-world', 'ünïcode', 'x'.repeat(500)]) {
      expect(hue(s)).toBeGreaterThanOrEqual(0);
      expect(hue(s)).toBeLessThan(360);
    }
    expect(hue('a')).not.toBe(hue('b'));
  });
});
