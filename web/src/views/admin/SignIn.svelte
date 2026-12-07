<script lang="ts">
  // Browser sign-in, approved from a terminal: the page gets a code, shows
  // "porch login CODE", and polls until the terminal approves (or the code expires).
  // With pair (a phone that opened a QR code's link): approved on the computer showing it.
  // Otherwise it also shows a QR code: a signed-in phone that opens it approves this browser.
  import Button from '../../components/Button.svelte';
  import { api } from '../../lib/api';
  import * as device from '../../lib/device';
  import type { LoginStart } from '../../lib/types';
  import { errorText, type Say } from './status';

  let { onSignedIn, say, pair }: { onSignedIn: () => void; say: Say; pair?: string } = $props();

  let login = $state<LoginStart | null>(null);
  let canRemember = $state(false);
  let remember = $state(true); // this browser, once signed in (lib/device.ts)
  $effect(() => {
    device.supported().then((ok) => (canRemember = ok));
  });

  async function done() {
    if (canRemember && remember) {
      try {
        await device.remember();
      } catch (e) {
        say('Signed in, but not remembered: ' + errorText(e));
      }
    }
    onSignedIn();
  }
  const command = $derived(login ? `porch login ${login.code}` : '');

  async function start() {
    try {
      login = await api.login.start(pair);
      say('');
    } catch (e) {
      say((pair ? '' : 'Sign-in unavailable: ') + errorText(e));
    }
  }

  // a QR code's link: ask at once
  $effect(() => {
    if (pair) start();
  });

  // poll every 2s while a code is shown; leaving the page stops it
  $effect(() => {
    if (!login) return;
    const { id, poll } = login;
    const ctl = new AbortController();
    let timer: ReturnType<typeof setTimeout>;
    const check = async () => {
      try {
        const r = await api.login.poll(id, poll, ctl.signal);
        if (r === 'ok') return done();
        if (r === 'expired') {
          login = null;
          return say('That code expired. Sign in again.');
        }
      } catch {
        if (ctl.signal.aborted) return; // left the page
      }
      timer = setTimeout(check, 2000);
    };
    timer = setTimeout(check, 2000);
    return () => {
      clearTimeout(timer);
      ctl.abort();
    };
  });

  async function copy() {
    try {
      await navigator.clipboard.writeText(command);
      say('Copied.');
    } catch {
      say('Copy failed: select the command instead.');
    }
  }
</script>

{#if pair}
  {#if login}
    <p>Approve this phone on the computer showing the QR code. Both show:</p>
    <pre><code>{login.code}</code></pre>
    <p class="muted">Waiting for approval…</p>
  {:else}
    <p class="muted">Asking the computer…</p>
  {/if}
{:else}
  <Button onclick={start}>Sign in</Button>
{/if}
{#if canRemember}
  <label class="remember">
    <input type="checkbox" bind:checked={remember} />
    Remember this browser <span class="muted">(signs in again by itself; only on your own devices)</span>
  </label>
{/if}
{#if login && !pair}
  {#if login.svg}
    <p>Scan with a phone that's signed in here:</p>
    <!-- the server's SVG of /#!/admin/approve/<code>: generated, no outside text in it -->
    <div class="qr" role="img" aria-label="QR code: approve this sign-in on your phone">{@html login.svg}</div>
    <p>Or in a terminal with your key, run:</p>
  {:else}
    <p>In a terminal with your key, run:</p>
  {/if}
  <pre><code>{command}</code></pre>
  <Button onclick={copy}>Copy</Button>
  <p class="muted">Waiting for approval; the code expires in 5 minutes.</p>
{/if}

<style>
  pre {
    background: var(--bg2);
    padding: 0.75rem 1rem;
    border-radius: var(--radius);
    overflow-x: auto;
    font-size: 1.1rem;
  }
  code {
    font-family: var(--mono);
  }
  .remember {
    display: block;
    margin: 0.75rem 0;
    font-size: 0.9rem;
  }
  .qr {
    width: min(14rem, 70vw);
  }
  .qr :global(svg) {
    display: block;
    width: 100%;
    height: auto;
    border-radius: 6px;
  }
  p {
    margin: 1rem 0 0.75rem;
  }
</style>
