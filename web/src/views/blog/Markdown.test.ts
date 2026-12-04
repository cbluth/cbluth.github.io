import { readFileSync } from 'node:fs';
import { render } from 'svelte/server';
import { describe, expect, it } from 'vitest';
import { parse } from '../../lib/markdown/markdown';
import Markdown from './Markdown.svelte';

// rendered HTML, without Svelte's hydration markers
const html = (src: string) =>
  render(Markdown, { props: { blocks: parse(src, { base: '/blog/' }).blocks } }).body.replace(/<!--.*?-->/g, '');

describe('Markdown.svelte', () => {
  it('renders the hello-world post', () => {
    const out = html(readFileSync(new URL('../../../../blog/hello-world.md', import.meta.url), 'utf8'));
    expect(out).toContain('<h2>How it');
    expect(out).toContain('<ol>');
    expect(out).toContain('<blockquote>');
    expect(out).toMatch(/<pre data-lang="go"[^>]*><code[^>]*>.*<span class="tk[^"]*">package<\/span>/s);
    expect(out).toMatch(/<span class="tc[^"]*comment[^"]*">#/); // a yaml comment
    expect(out).not.toContain('---\ntitle'); // front matter skipped
  });

  it('never emits markup from the source', () => {
    const out = html('<script>alert(1)</script>\n\n[x](javascript:alert(1)) ![y](a.png)\n\n```\n<b>\n```');
    expect(out).not.toContain('<script>');
    expect(out).not.toContain('<b>');
    expect(out).toContain('&lt;script>');
    expect(out).toContain('href="#"');
    expect(out).toContain('src="/blog/a.png"');
  });
});
