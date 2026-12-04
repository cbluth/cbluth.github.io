import { describe, expect, it } from 'vitest';
import { layoutOf, optedOut, pageOf } from './analytics';

describe('analytics', () => {
  it('names pages by path and #! route, without admin tokens or other hashes', () => {
    expect(pageOf('/blog/x/', '')).toBe('/blog/x/');
    expect(pageOf('/', '#!/about')).toBe('/#!/about');
    expect(pageOf('/', '#main')).toBe('/');
    expect(pageOf('/', '#!/admin/claim/SECRET')).toBe('/#!/admin');
    expect(pageOf('/', '#!/admin/pair/SECRET')).toBe('/#!/admin');
  });
  it('sorts widths into layouts', () => {
    expect([375, 800, 1440].map(layoutOf)).toEqual(['phone', 'tablet', 'desktop']);
  });
  it('honors Global Privacy Control and Do Not Track', () => {
    expect(optedOut({ globalPrivacyControl: true } as unknown as Navigator)).toBe(true);
    expect(optedOut({ doNotTrack: '1' } as Navigator)).toBe(true);
    expect(optedOut({ doNotTrack: null } as Navigator)).toBe(false);
  });
});
