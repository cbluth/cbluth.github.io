import { describe, expect, it } from 'vitest';
import { ICONS, THEMES, isTheme, nextTheme, type ThemeName } from './theme.svelte';

describe('themes', () => {
  it('cycle through all four and wrap', () => {
    let t: ThemeName = THEMES[0];
    const seen: ThemeName[] = [];
    for (let i = 0; i < THEMES.length; i++) {
      seen.push(t);
      t = nextTheme(t);
    }
    expect(seen).toEqual([...THEMES]);
    expect(t).toBe(THEMES[0]);
  });
  it('each has an icon', () => {
    for (const t of THEMES) expect(ICONS[t]).toBeTruthy();
  });
  it('isTheme', () => {
    expect(isTheme('midnight')).toBe(true);
    expect(isTheme('neon')).toBe(false);
    expect(isTheme(null)).toBe(false);
  });
});
