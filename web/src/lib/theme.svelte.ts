// The color theme: cycled by the header button, saved in localStorage. index.html applies
// the saved one before first paint; this picks it up from <html theme>.

export const THEMES = ['dark', 'light', 'midnight', 'solarized'] as const;
export type ThemeName = (typeof THEMES)[number];

export const ICONS: Record<ThemeName, string> = {
  dark: '🌚',
  light: '🌞',
  midnight: '🌌',
  solarized: '🌇',
};

// each theme's --bg, for the browser/app bar (meta theme-color)
const BAR: Record<ThemeName, string> = {
  dark: '#1e1e1e',
  light: '#ffffff',
  midnight: '#0d1117',
  solarized: '#fdf6e3',
};

const KEY = 'theme';

function paintBar(t: ThemeName): void {
  document.querySelector('meta[name="theme-color"]')?.setAttribute('content', BAR[t]);
}

export function isTheme(v: unknown): v is ThemeName {
  return typeof v === 'string' && (THEMES as readonly string[]).includes(v);
}

export function nextTheme(t: ThemeName): ThemeName {
  return THEMES[(THEMES.indexOf(t) + 1) % THEMES.length] ?? THEMES[0];
}

class Theme {
  current = $state<ThemeName>('dark');

  constructor() {
    if (typeof document === 'undefined') return;
    const t = document.documentElement.getAttribute('theme');
    this.current = isTheme(t) ? t : 'dark';
    paintBar(this.current);
  }

  cycle(): void {
    this.current = nextTheme(this.current);
    document.documentElement.setAttribute('theme', this.current);
    paintBar(this.current);
    try {
      localStorage.setItem(KEY, this.current);
    } catch {
      // private mode: the theme just isn't remembered
    }
  }
}

export const theme = new Theme();
