<script lang="ts">
  // The site's settings, changed live (pkg/settings). config.yaml's values are the defaults;
  // keys, TLS, addresses and folders stay in config.yaml.
  import Button from '../../components/Button.svelte';
  import { api } from '../../lib/api';
  import type { Settings, SettingsView } from '../../lib/types';
  import { errorText, type Say } from './status';

  let { say }: { say: Say } = $props();

  type Key = keyof Settings;
  type Field = {
    key: Key;
    label: string;
    kind: 'toggle' | 'number' | 'list' | 'text' | 'select';
    unit?: string;
    min?: number;
    max?: number;
    hint?: string;
    options?: [string, string][]; // select: value, label
    when?: (s: Settings) => boolean; // shown only then
  };

  const groups: { title: string; fields: Field[] }[] = [
    {
      title: 'Blog',
      fields: [
        { key: 'comments', label: 'Comments on posts', kind: 'toggle', hint: 'Off hides them; none are deleted.' },
        {
          key: 'comment_check',
          label: 'Check before posting',
          kind: 'select',
          options: [
            ['off', 'None'],
            ['work', 'Invisible (proof of work)'],
            ['question', 'A question'],
          ],
          hint: "You skip it while you're signed in.",
          when: (s) => s.comments,
        },
        {
          key: 'comment_work_bits',
          label: 'Difficulty',
          kind: 'number',
          unit: 'bits',
          min: 8,
          max: 24,
          hint: 'The browser works it out while the visitor types. 18 is about a second on a phone; each bit more doubles it.',
          when: (s) => s.comments && s.comment_check === 'work',
        },
        {
          key: 'comment_question',
          label: 'Question',
          kind: 'text',
          hint: "Something a reader knows and a bot doesn't: \"What's this site called?\"",
          when: (s) => s.comments && s.comment_check === 'question',
        },
        {
          key: 'comment_answer',
          label: 'Answer',
          kind: 'text',
          hint: "Case and spacing don't matter. Visitors never see it.",
          when: (s) => s.comments && s.comment_check === 'question',
        },
      ],
    },
    {
      title: 'Analytics',
      fields: [
        { key: 'analytics', label: 'Record visits', kind: 'toggle' },
        {
          key: 'request_log',
          label: 'Log errors and attacks',
          kind: 'toggle',
          hint: 'Analytics → Requests. Only probes and trap hits keep their IP address.',
        },
        {
          key: 'traps',
          label: 'Trap paths',
          kind: 'list',
          hint: 'One per line, like /old/. Requests under them are logged with their address, as kind trap: list them as Disallow in robots.txt to see who ignores it.',
          when: (s) => s.request_log,
        },
        { key: 'analytics_keep_days', label: 'Keep', kind: 'number', unit: 'days', min: 1, max: 3650 },
        { key: 'analytics_origins', label: 'Other sites that may send', kind: 'list', hint: 'One per line, like https://example.com. The Pages copy always may.' },
      ],
    },
    {
      title: 'Files',
      fields: [{ key: 'upload_max_mb', label: 'Largest upload', kind: 'number', unit: 'MB', min: 1, max: 90 }],
    },
    {
      title: 'Site cache',
      fields: [
        { key: 'cache_seconds', label: 'Keep pages for', kind: 'number', unit: 'seconds', min: 0, max: 86400, hint: '0 turns the cache off.' },
        { key: 'cache_max_mb', label: 'Size', kind: 'number', unit: 'MB', min: 1, max: 4096 },
      ],
    },
    {
      title: 'Sign-in',
      fields: [{ key: 'login_hours', label: 'A browser stays signed in for', kind: 'number', unit: 'hours', min: 1, max: 720, hint: 'For new sign-ins.' }],
    },
  ];

  let view = $state<SettingsView | null>(null);
  let draft = $state<Settings | null>(null);
  let lists = $state<Record<string, string>>({}); // the list fields, as typed
  let saving = $state(false);

  function show(v: SettingsView) {
    view = v;
    draft = { ...v.settings };
    lists = { analytics_origins: v.settings.analytics_origins.join('\n'), traps: v.settings.traps.join('\n') };
  }

  $effect(() => {
    api.settings.get().then(show, (e) => say('Settings: ' + errorText(e)));
  });

  const split = (s = '') => s.split('\n').map((l) => l.trim()).filter(Boolean);
  const typed = (): Settings | null =>
    draft && { ...draft, analytics_origins: split(lists.analytics_origins), traps: split(lists.traps) };
  const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);
  const edits = $derived.by(() => {
    const t = typed();
    if (!view || !t) return {};
    return Object.fromEntries((Object.keys(t) as Key[]).filter((k) => !same(t[k], view!.settings[k])).map((k) => [k, t[k]]));
  });
  const dirty = $derived(Object.keys(edits).length > 0);

  async function save(patch: Parameters<typeof api.settings.update>[0], done: string) {
    saving = true;
    try {
      show(await api.settings.update(patch));
      say(done);
    } catch (e) {
      say('Not saved: ' + errorText(e));
    } finally {
      saving = false;
    }
  }

  const fmt = (v: Settings[Key]) => (Array.isArray(v) ? v.join(', ') || 'none' : typeof v === 'boolean' ? (v ? 'on' : 'off') : String(v) || 'none');
</script>

{#if !view || !draft}
  <p class="muted">Loading...</p>
{:else}
  <form
    onsubmit={(e) => {
      e.preventDefault();
      save(edits, 'Saved.');
    }}
  >
    {#each groups as g (g.title)}
      <fieldset>
        <legend>{g.title}</legend>
        {#each g.fields.filter((f) => !f.when || f.when(draft!)) as f (f.key)}
          {@const changed = view.changed.includes(f.key)}
          <div class="field">
            {#if f.kind === 'toggle'}
              <label class="toggle"><input type="checkbox" bind:checked={draft[f.key] as boolean} /> {f.label}</label>
            {:else if f.kind === 'number'}
              <label>
                <span>{f.label}</span>
                <input type="number" min={f.min} max={f.max} step="1" required bind:value={draft[f.key] as number} />
                <span class="muted">{f.unit}</span>
              </label>
            {:else if f.kind === 'select'}
              <label>
                <span>{f.label}</span>
                <select bind:value={draft[f.key] as string}>
                  {#each f.options ?? [] as [value, text] (value)}<option {value}>{text}</option>{/each}
                </select>
              </label>
            {:else if f.kind === 'text'}
              <label class="list">
                <span>{f.label}</span>
                <input type="text" maxlength={f.key === 'comment_answer' ? 100 : 200} bind:value={draft[f.key] as string} />
              </label>
            {:else}
              <label class="list">
                <span>{f.label}</span>
                <textarea rows="2" bind:value={lists[f.key]} spellcheck="false"></textarea>
              </label>
            {/if}
            <p class="muted small">
              {#if f.hint}{f.hint}{/if}
              {#if changed}
                Default {fmt(view.defaults[f.key])}{f.unit && typeof view.defaults[f.key] === 'number' ? ' ' + f.unit : ''}.
                <button type="button" class="link" disabled={saving} onclick={() => save({ [f.key]: null }, 'Back to the default.')}>Reset</button>
              {/if}
            </p>
          </div>
        {/each}
      </fieldset>
    {/each}
    <div class="actions">
      <Button type="submit" disabled={!dirty || saving}>{saving ? 'Saving...' : 'Save'}</Button>
      {#if dirty}<Button disabled={saving} onclick={() => show(view!)}>Undo</Button>{/if}
    </div>
    <p class="muted small">Changes apply at once. Keys, TLS, addresses and folders are in config.yaml.</p>
  </form>
{/if}

<style>
  form {
    display: grid;
    gap: 1rem;
    max-width: 40rem;
  }
  fieldset {
    border: 1px solid var(--bg2);
    border-radius: var(--radius);
    padding: 0.75rem 1rem;
    margin: 0;
  }
  legend {
    padding: 0 0.4rem;
    font-weight: 600;
  }
  .field + .field {
    margin-top: 0.75rem;
  }
  label {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
    align-items: center;
  }
  .list {
    display: grid;
  }
  input[type='number'],
  input[type='text'],
  select,
  textarea {
    font: inherit;
    color: var(--fg);
    background: var(--bg2);
    border: 1px solid var(--bg2);
    border-radius: 8px;
    padding: 0.35rem 0.6rem;
  }
  input[type='number'] {
    width: 7rem;
  }
  textarea {
    font-family: var(--mono);
    font-size: 0.9rem;
    resize: vertical;
  }
  input:focus,
  textarea:focus {
    outline: none;
    border-color: var(--accent);
  }
  .small {
    font-size: 0.85rem;
    margin: 0.25rem 0 0;
  }
  .small:empty {
    display: none;
  }
  .link {
    font: inherit;
    color: var(--accent);
    background: none;
    border: 0;
    padding: 0;
    cursor: pointer;
    text-decoration: underline;
  }
  .actions {
    display: flex;
    gap: 0.5rem;
  }
</style>
