<script lang="ts">
  // A computer's sign-in, opened from the QR code on its screen (#!/admin/approve/<code>):
  // who's asking, and Approve. A link can be sent by anyone, so this says where the
  // request is from and asks for a computer that's in front of you.
  import Button from '../../components/Button.svelte';
  import { api } from '../../lib/api';
  import type { LoginInfo } from '../../lib/types';
  import { errorText, type Say } from './status';

  let { code, say, onDone }: { code: string; say: Say; onDone: () => void } = $props();

  let info = $state<LoginInfo | null>(null);
  let gone = $state(false);

  $effect(() => {
    const ctl = new AbortController();
    api.login.info(code, ctl.signal).then(
      (i) => (info = i),
      () => {
        if (!ctl.signal.aborted) gone = true;
      },
    );
    return () => ctl.abort();
  });

  const regions = new Intl.DisplayNames(['en'], { type: 'region' });
  function place(c?: string): string {
    if (!c || !/^[A-Z]{2}$/.test(c) || c === 'XX') return '';
    try {
      return regions.of(c) ?? c;
    } catch {
      return c;
    }
  }

  /** "Firefox on Linux", roughly, from a user agent. */
  function device(ua: string): string {
    const b = /Edg/.test(ua)
      ? 'Edge'
      : /OPR\/|Opera/.test(ua)
        ? 'Opera'
        : /Firefox\/|FxiOS/.test(ua)
          ? 'Firefox'
          : /Chrome\/|CriOS/.test(ua)
            ? 'Chrome'
            : /Safari\//.test(ua)
              ? 'Safari'
              : 'a browser';
    const os = /iPhone|iPad/.test(ua)
      ? 'iOS'
      : /Android/.test(ua)
        ? 'Android'
        : /Windows/.test(ua)
          ? 'Windows'
          : /Mac OS X|Macintosh/.test(ua)
            ? 'macOS'
            : /Linux|X11/.test(ua)
              ? 'Linux'
              : '';
    return os ? `${b} on ${os}` : b;
  }

  async function approve() {
    try {
      await api.login.approve(code);
      say('Approved: the computer is signing in.');
    } catch (e) {
      say('Approve failed: ' + errorText(e));
    }
    onDone();
  }

  function notMe() {
    say('Not approved. It expires on its own.');
    onDone();
  }
</script>

<div class="ask">
  {#if gone}
    <p>That sign-in has expired or was used. Make a new QR code on the computer.</p>
    <Button small onclick={onDone}>OK</Button>
  {:else if !info}
    <p class="muted">Looking it up…</p>
  {:else if info.approved}
    <p>That sign-in is already approved.</p>
    <Button small onclick={onDone}>OK</Button>
  {:else}
    <p><b>A computer wants to sign in as you.</b> Its screen shows <code class="code">{info.code}</code></p>
    <ul>
      <li>{device(info.agent)}, {info.age} ago</li>
      <li>
        {#if info.here}
          On the same network as this phone
        {:else}
          On another network{place(info.country) ? `, in ${place(info.country)}` : ''}
          <span class="muted">({info.ip})</span>
        {/if}
      </li>
    </ul>
    <p class="muted">
      Approve only a computer you're in front of, showing that code. If someone sent you this link, don't.
    </p>
    <p class="buttons">
      <Button onclick={approve}>Approve</Button>
      <Button onclick={notMe}>Not me</Button>
    </p>
  {/if}
</div>

<style>
  .ask {
    padding: 0.75rem 1rem;
    border: 1px dashed var(--accent);
    border-radius: var(--radius);
    margin: 1rem 0;
  }
  .ask p {
    margin: 0.4rem 0;
  }
  ul {
    margin: 0.4rem 0;
    padding-left: 1.1rem;
  }
  .code {
    font: 1.1rem var(--mono);
    font-weight: 700;
  }
  .buttons {
    display: flex;
    gap: 0.5rem;
  }
</style>
