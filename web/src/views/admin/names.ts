// Names for analytics' codes: countries (NL) with their flags, languages (en); ? is Unknown.

const regions = new Intl.DisplayNames(['en'], { type: 'region' });
const languages = new Intl.DisplayNames(['en'], { type: 'language' });

/** A name for a code, or the code; ? is Unknown. */
function named(names: Intl.DisplayNames, code: string): string {
  if (code === '?') return 'Unknown';
  try {
    return names.of(code) ?? code;
  } catch {
    return code;
  }
}

/** NL as its flag (the two regional indicator letters) and a space; '' for anything else. */
export const flag = (code: string) =>
  /^[A-Z]{2}$/.test(code) ? String.fromCodePoint(...[...code].map((c) => 0x1f1a5 + c.charCodeAt(0))) + ' ' : '';
export const country = (c: string) => flag(c) + named(regions, c);
export const language = (c: string) => named(languages, c);
export const unknown = (c: string) => (c === '?' ? 'Unknown' : c);
