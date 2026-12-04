<script lang="ts">
  import { highlight, type TokenKind } from '../../lib/markdown/highlight';

  let { text, lang }: { text: string; lang?: string } = $props();

  const tokens = $derived(highlight(text, lang));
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
</script>

<pre data-lang={lang}><code
    >{#each tokens as tok, i (i)}{#if tok.kind}<span class={color[tok.kind]} class:comment={tok.kind === 'comment'}
          >{tok.text}</span
        >{:else}{tok.text}{/if}{/each}</code
  ></pre>

<style>
  pre {
    position: relative;
    overflow-x: auto;
    margin: 0 0 1.15rem;
    padding: 1rem 1.15rem;
    background: var(--bg2);
    border: 1px solid color-mix(in srgb, var(--muted) 25%, transparent);
    border-radius: 10px;
    line-height: 1.6;
    tab-size: 4;
  }
  pre[data-lang] {
    padding-top: 1.8rem;
  }
  pre[data-lang]::before {
    content: attr(data-lang);
    position: absolute;
    top: 0.4rem;
    right: 0.7rem;
    font-size: 0.7rem;
    text-transform: uppercase;
    letter-spacing: 0.08em;
    color: var(--muted);
  }
  code {
    font: 0.875rem/1.6 var(--mono);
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
