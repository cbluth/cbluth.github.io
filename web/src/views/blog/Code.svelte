<script lang="ts">
  // A code block: a bar with its language and Copy, then the code with line numbers (from two
  // lines up). The numbers are a separate column, so selecting the code leaves them out, and
  // only the code scrolls sideways.
  import { highlight, type TokenKind } from '../../lib/markdown/highlight';

  let { text, lang }: { text: string; lang?: string } = $props();

  const tokens = $derived(highlight(text, lang));
  const lines = $derived(text.replace(/\n$/, '').split('\n').length);
  // token kinds share colors (tokens.css: --tk keyword, --ts string, ...)
  const color: Record<TokenKind, string> = {
    keyword: 'tk',
    string: 'ts',
    number: 'tn',
    literal: 'tn',
    comment: 'tc',
    call: 'tf',
    type: 'tt',
    var: 'tt',
    key: 'ty',
  };

  let copied = $state(false);
  async function copy() {
    try {
      await navigator.clipboard.writeText(text.replace(/\n$/, ''));
      copied = true;
      setTimeout(() => (copied = false), 1500);
    } catch {
      // no clipboard (http, or denied): nothing to do
    }
  }
</script>

<figure class="code">
  <figcaption>
    <span class="lang">{lang ?? ''}</span>
    <button type="button" class="copy" onclick={copy} aria-live="polite">{copied ? 'Copied' : 'Copy'}</button>
  </figcaption>
  <div class="body">
    {#if lines > 1}
      <span class="nums" aria-hidden="true">{Array.from({ length: lines }, (_, i) => i + 1).join('\n')}</span>
    {/if}
    <pre data-lang={lang}><code
        >{#each tokens as tok, i (i)}{#if tok.kind}<span class={color[tok.kind]} class:comment={tok.kind === 'comment'}
              >{tok.text}</span
            >{:else}{tok.text}{/if}{/each}</code
      ></pre>
  </div>
</figure>

<style>
  .code {
    margin: 0 0 1.15rem;
    background: var(--bg2);
    border: 1px solid color-mix(in srgb, var(--muted) 25%, transparent);
    border-radius: 10px;
    overflow: hidden;
  }
  figcaption {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem;
    padding: 0.3rem 0.5rem 0.3rem 0.9rem;
    border-bottom: 1px solid color-mix(in srgb, var(--muted) 20%, transparent);
    background: color-mix(in srgb, var(--muted) 8%, var(--bg2));
  }
  .lang {
    font: 600 0.7rem/1 var(--mono);
    text-transform: uppercase;
    letter-spacing: 0.08em;
    color: var(--muted);
  }
  .copy {
    font: 0.75rem/1 var(--font);
    color: var(--muted);
    background: none;
    border: 1px solid transparent;
    border-radius: 6px;
    padding: 0.3rem 0.55rem;
    cursor: pointer;
  }
  .copy:hover,
  .copy:focus-visible {
    color: var(--fg);
    border-color: color-mix(in srgb, var(--muted) 35%, transparent);
    outline: none;
  }
  .body {
    display: flex;
    font: 0.875rem/1.6 var(--mono);
  }
  .nums {
    flex: none;
    white-space: pre;
    text-align: right;
    padding: 0.85rem 0.7rem 0.85rem 0.9rem;
    min-width: 2.2rem;
    color: color-mix(in srgb, var(--muted) 70%, transparent);
    border-right: 1px solid color-mix(in srgb, var(--muted) 20%, transparent);
    background: color-mix(in srgb, var(--muted) 5%, var(--bg2));
    user-select: none;
  }
  pre {
    flex: 1;
    min-width: 0;
    overflow-x: auto;
    margin: 0;
    padding: 0.85rem 1.15rem;
    line-height: inherit;
    tab-size: 4;
  }
  code {
    font: inherit;
  }
  .tk { color: var(--tk); }
  .ts { color: var(--ts); }
  .tn { color: var(--tn); }
  .tc { color: var(--tc); }
  .tf { color: var(--tf); }
  .tt { color: var(--tt); }
  .ty { color: var(--ty); }
  .comment { font-style: italic; }
</style>
