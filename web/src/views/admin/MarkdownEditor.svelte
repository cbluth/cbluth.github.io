<script lang="ts">
  // A Markdown textarea with a toolbar and shortcuts (Ctrl/Cmd+B, I, K), lists that carry
  // on with Enter, Tab to indent (Esc, then Tab, leaves the box), images uploaded on paste or
  // drop (with onImage), and a side-by-side preview (with preview). Edits go through the
  // browser's own text input, so Ctrl+Z undoes them.
  import type { Snippet } from 'svelte';
  import * as ed from '../../lib/markdown/editing';

  let {
    value = $bindable(''),
    label,
    placeholder = '',
    preview,
    onImage,
    onError,
  }: {
    value: string;
    label: string; // the textarea's accessible name
    placeholder?: string;
    preview?: Snippet;
    onImage?: (file: File) => Promise<string>; // uploads it; returns its URL
    onError?: (message: string) => void;
  } = $props();

  let area = $state<HTMLTextAreaElement>();
  let picker = $state<HTMLInputElement>();
  let split = $state(false);
  let uploading = $state(0);
  let escaped = false;

  const selection = (a: HTMLTextAreaElement): ed.Sel => ({
    text: a.value,
    start: a.selectionStart,
    end: a.selectionEnd,
  });

  /** Make the textarea's text and selection `next`, replacing only what changed. */
  function apply(next: ed.Sel | null): boolean {
    const a = area;
    if (!next || !a) return false;
    const old = a.value;
    const t = next.text;
    let p = 0;
    while (p < old.length && p < t.length && old[p] === t[p]) p++;
    let q = 0;
    while (q < old.length - p && q < t.length - p && old[old.length - 1 - q] === t[t.length - 1 - q]) q++;
    const repl = t.slice(p, t.length - q);
    a.focus();
    a.setSelectionRange(p, old.length - q);
    const done = repl ? document.execCommand('insertText', false, repl) : document.execCommand('delete');
    if (!done || a.value !== t) {
      a.value = t; // no execCommand: no undo for this step, but the right text
      a.dispatchEvent(new Event('input', { bubbles: true }));
    }
    a.setSelectionRange(next.start, next.end);
    return true;
  }

  const run = (cmd: (s: ed.Sel) => ed.Sel | null) => area && apply(cmd(selection(area)));
  const block = (kind: ed.LineKind) => run((s) => ed.lines(s, kind));

  function keydown(e: KeyboardEvent) {
    const was = escaped;
    escaped = e.key === 'Escape';
    if (e.isComposing) return;
    const mod = e.ctrlKey || e.metaKey;
    if (mod && !e.shiftKey && !e.altKey) {
      const k = e.key.toLowerCase();
      const cmd = k === 'b' ? ed.bold : k === 'i' ? ed.italic : k === 'k' ? ed.link : null;
      if (cmd) {
        e.preventDefault();
        run(cmd);
      }
      return;
    }
    if (e.key === 'Enter' && !e.shiftKey && !mod && !e.altKey) {
      if (run(ed.newline)) e.preventDefault();
    } else if (e.key === 'Tab' && !mod && !e.altKey && !was) {
      e.preventDefault();
      run(e.shiftKey ? ed.outdent : ed.indent);
    }
  }

  const images = (files: Iterable<File> | undefined) => [...(files ?? [])].filter((f) => f.type.startsWith('image/'));

  async function upload(files: File[]) {
    if (!onImage) return;
    for (const f of files) {
      uploading++;
      try {
        const url = await onImage(f);
        const alt = f.name.replace(/\.[^.]*$/, '').replace(/[-_]+/g, ' ').trim() || 'image';
        run((s) => ed.insert(s, `![${alt}](${url})`));
      } catch (e) {
        onError?.(e instanceof Error ? e.message : String(e));
      } finally {
        uploading--;
      }
    }
  }

  function paste(e: ClipboardEvent) {
    const files = images(e.clipboardData?.files);
    if (!files.length || !onImage) return;
    e.preventDefault();
    upload(files);
  }

  function drop(e: DragEvent) {
    const files = images(e.dataTransfer?.files);
    if (!files.length || !onImage) return;
    e.preventDefault();
    upload(files);
  }

  const tools: { label: string; title: string; cmd: () => void }[] = [
    { label: 'B', title: 'Bold (Ctrl+B)', cmd: () => run(ed.bold) },
    { label: 'I', title: 'Italic (Ctrl+I)', cmd: () => run(ed.italic) },
    { label: 'H', title: 'Heading', cmd: () => block('heading') },
    { label: 'Link', title: 'Link (Ctrl+K)', cmd: () => run(ed.link) },
    { label: '`code`', title: 'Inline code', cmd: () => run(ed.code) },
    { label: '```', title: 'Code block', cmd: () => run(ed.fence) },
    { label: '• List', title: 'Bulleted list', cmd: () => block('bullet') },
    { label: '1. List', title: 'Numbered list', cmd: () => block('numbered') },
    { label: '❝', title: 'Quote', cmd: () => block('quote') },
  ];
</script>

<div class="editor" class:split={split && preview}>
  <div class="bar" role="toolbar" aria-label="Formatting">
    {#each tools as t (t.label)}
      <!-- mousedown keeps the textarea's selection -->
      <button type="button" title={t.title} onmousedown={(e) => e.preventDefault()} onclick={t.cmd}>{t.label}</button>
    {/each}
    {#if onImage}
      <button type="button" title="Image (or paste / drop one)" onclick={() => picker?.click()}>Image</button>
      <input
        bind:this={picker}
        type="file"
        accept="image/*"
        multiple
        hidden
        onchange={(e) => {
          const input = e.currentTarget;
          upload(images(input.files ?? undefined)).finally(() => (input.value = ''));
        }}
      />
    {/if}
    {#if uploading}<span class="muted">Uploading…</span>{/if}
    {#if preview}
      <button type="button" class="side" aria-pressed={split} onclick={() => (split = !split)}>Side by side</button>
    {/if}
  </div>
  <div class="panes">
    <textarea
      bind:this={area}
      bind:value
      {placeholder}
      aria-label={label}
      spellcheck="true"
      onkeydown={keydown}
      onpaste={paste}
      ondrop={drop}
      ondragover={(e) => e.dataTransfer?.types.includes('Files') && e.preventDefault()}
    ></textarea>
    {#if split && preview}<div class="preview">{@render preview()}</div>{/if}
  </div>
</div>

<style>
  .editor {
    border: 1px solid var(--muted);
    border-radius: var(--radius);
    background: var(--bg);
  }
  .editor:focus-within {
    border-color: var(--accent);
  }
  .bar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.2rem;
    padding: 0.3rem;
    border-bottom: 1px solid var(--bg2);
  }
  .bar button {
    font: inherit;
    font-size: 0.8rem;
    color: var(--fg);
    background: none;
    border: 1px solid transparent;
    border-radius: 6px;
    padding: 0.2rem 0.5rem;
    cursor: pointer;
  }
  .bar button:hover,
  .bar button[aria-pressed='true'] {
    border-color: var(--accent);
    color: var(--accent);
  }
  .bar button:first-child {
    font-weight: 700;
  }
  .bar button:nth-child(2) {
    font-style: italic;
  }
  .bar .muted {
    font-size: 0.8rem;
  }
  .side {
    margin-left: auto;
  }
  .panes {
    display: grid;
  }
  textarea {
    display: block;
    width: 100%;
    min-height: 24rem;
    resize: vertical;
    font: 0.9rem/1.6 var(--mono);
    tab-size: 4;
    color: var(--fg);
    background: none;
    border: 0;
    padding: 0.75rem;
    outline: none;
  }
  .preview {
    padding: 0.75rem 1rem;
    overflow: auto;
    border-top: 1px solid var(--bg2);
  }
  @media (min-width: 50rem) {
    .split .panes {
      grid-template-columns: 1fr 1fr;
    }
    .split .preview {
      border-top: 0;
      border-left: 1px solid var(--bg2);
      max-height: 40rem;
    }
  }
</style>
