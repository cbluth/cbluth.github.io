<script lang="ts">
  // Sign in a phone: a QR code (made by the server, renewed while unused) that the phone's
  // camera opens; the phone then asks, and this shows who and its code, to approve here.
  import Button from '../../components/Button.svelte';
  import { api } from '../../lib/api';
  import type { PairStart, PairStatus } from '../../lib/types';
  import { errorText, type Say } from './status';

  let { say, onApproved }: { say: Say; onApproved: () => void } = $props();

  let open = $state(false);
  let qr = $state<PairStart | null>(null);
  let st = $state<PairStatus | null>(null);

  async function fresh() {
    try {
      qr = await api.login.pair.start();
      st = { status: 'waiting' };
    } catch (e) {
      say('QR sign-in: ' + errorText(e));
      open = false;
    }
  }

  // while open: a QR code, then every 2s its status; a new one when it lapses unused
  $effect(() => {
    if (!open) return;
    const ctl = new AbortController();
    let timer: ReturnType<typeof setTimeout>;
    const tick = async () => {
      if (!qr || (st?.status === 'waiting' && Date.now() / 1000 > qr.expires - 5)) await fresh();
      else if (qr) {
        try {
          st = await api.login.pair.status(qr.token, ctl.signal);
        } catch {
          if (ctl.signal.aborted) return;
          qr = null; // gone (expired, or declined): start over
        }
      }
      if (!ctl.signal.aborted) timer = setTimeout(tick, 2000);
    };
    tick();
    return () => {
      clearTimeout(timer);
      ctl.abort();
    };
  });

  function close() {
    if (qr && st?.status === 'asking') api.login.pair.decline(qr.token).catch(() => {});
    open = false;
    qr = st = null;
  }

  async function approve() {
    if (!qr) return;
    try {
      await api.login.pair.approve(qr.token);
      say('Phone signed in.');
      setTimeout(onApproved, 3000); // once the phone has picked up its session
    } catch (e) {
      say('Approve failed: ' + errorText(e));
    }
    open = false;
    qr = st = null;
  }

  async function decline() {
    if (qr) await api.login.pair.decline(qr.token).catch(() => {});
    qr = null; // a new QR code next tick
    say('Declined.');
  }
</script>

<div class="pair">
  {#if !open}
    <Button onclick={() => (open = true)}>Sign in a phone (QR code)</Button>
  {:else}
    {#if st?.status === 'asking'}
      <div class="ask">
        <p><b>A phone wants to sign in as you.</b> Its screen shows <code class="code">{st.code}</code></p>
        <p class="muted">{st.ip} · {st.agent} · {st.age} ago</p>
        <p class="buttons">
          <Button onclick={approve}>Approve</Button>
          <Button onclick={decline}>Decline</Button>
        </p>
      </div>
    {:else if qr}
      <!-- the server's SVG of qr.url: generated, no outside text in it -->
      <div class="qr" role="img" aria-label="QR code to sign in a phone">{@html qr.svg}</div>
      <p class="muted">Scan with your phone's camera. It works once; a new one appears every 90 seconds.</p>
    {:else}
      <p class="muted">Making a QR code…</p>
    {/if}
    <Button small onclick={close}>Cancel</Button>
  {/if}
</div>

<style>
  .pair {
    margin: 1rem 0 1.5rem;
  }
  .qr {
    width: min(16rem, 70vw);
    margin: 0.5rem 0;
  }
  .qr :global(svg) {
    display: block;
    width: 100%;
    height: auto;
    border-radius: 6px;
  }
  .ask {
    padding: 0.75rem 1rem;
    border: 1px dashed var(--accent);
    border-radius: var(--radius);
    margin-bottom: 0.75rem;
  }
  .ask p {
    margin: 0.3rem 0;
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
