import { createHash } from 'node:crypto';
import { describe, expect, it } from 'vitest';
import { search, sha256Hex } from './pow';

const node = (s: string) => createHash('sha256').update(s).digest('hex');

describe('pow', () => {
  it('hashes like SHA-256', () => {
    for (const s of ['', 'abc', 'a'.repeat(55), 'a'.repeat(56), 'a'.repeat(64), 'héllo ✓', 'x'.repeat(200)]) {
      expect(sha256Hex(s)).toBe(node(s));
    }
  });
  it('finds a nonce the server accepts', () => {
    const challenge = 'AAAAAGlVY3BhYmNkZWZnaGlqEmhlbGxv.c2lnbmF0dXJl';
    const n = search(challenge, 12)!;
    const first = parseInt(node(challenge + ':' + n).slice(0, 3), 16); // 12 bits
    expect(first).toBe(0);
    expect(search(challenge, 12, 0, Number(n))).toBeNull(); // the first one
  });
});
