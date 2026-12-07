<script lang="ts">
  // Signed-in browsers (terminal keys sign each request and have none).
  import Button from '../../components/Button.svelte';
  import { api } from '../../lib/api';
  import { dateTime } from '../../lib/format';
  import * as device from '../../lib/device';
  import type { Device, Session } from '../../lib/types';
  import { errorText, type Say } from './status';

  let { say, onSignedOut }: { say: Say; onSignedOut: () => void } = $props();

  let sessions = $state<Session[] | null>(null);
  let devices = $state<Device[] | null>(null);
  let mine = $state<string | undefined>(); // this browser's device id
  let canRemember = $state(false);

  async function refresh() {
    try {
      [sessions, devices, mine] = await Promise.all([api.sessions.list(), api.devices.list(), device.id()]);
      canRemember = await device.supported();
    } catch (e) {
      say('Sessions: ' + errorText(e));
    }
  }

  async function rememberThis() {
    try {
      await device.remember();
      say('This browser is remembered.');
    } catch (e) {
      say('Not remembered: ' + errorText(e));
    }
    refresh();
  }

  async function forget(d: Device) {
    if (!confirm(`Forget ${d.id === mine ? 'this browser' : d.name || d.agent}? It will need a code to sign in again.`)) return;
    try {
      if (d.id === mine) await device.forget();
      else await api.devices.forget(d.id);
      say('Forgotten.');
    } catch (e) {
      say('Forget failed: ' + errorText(e));
    }
    refresh();
  }
  $effect(() => {
    refresh();
  });

  async function revoke(s: Session) {
    if (!confirm(`Sign out ${s.current ? 'this browser' : `${s.who} at ${s.ip || '?'}`}?`)) return;
    try {
      await api.sessions.revoke(s.id);
      say('Revoked.');
    } catch (e) {
      say('Revoke failed: ' + errorText(e));
    }
    if (s.current) onSignedOut();
    else refresh();
  }
</script>

<table class="table">
  <thead><tr><th>Who</th><th>From</th><th>Signed in</th><th>Expires</th><th></th></tr></thead>
  <tbody>
    {#each sessions ?? [] as s (s.id)}
      <tr>
        <td>{s.who}{#if s.current}&nbsp;<span class="muted">(this browser)</span>{/if}</td>
        <td data-label="From" title={s.agent}>{s.ip || '?'}</td>
        <td data-label="Signed in">{dateTime(s.created)}</td>
        <td data-label="Expires">{dateTime(s.expires)}</td>
        <td><Button small onclick={() => revoke(s)}>Revoke</Button></td>
      </tr>
    {:else}
      <tr><td colspan="5" class="muted">{sessions ? 'none' : 'Loading...'}</td></tr>
    {/each}
  </tbody>
</table>

<h3>Remembered browsers</h3>
<p class="muted">They sign in again by themselves when their session ends. Forget one you no longer use.</p>
<table class="table">
  <thead><tr><th>Browser</th><th>Last from</th><th>Last used</th><th>Remembered</th><th></th></tr></thead>
  <tbody>
    {#each devices ?? [] as d (d.id)}
      <tr>
        <td title={d.agent}>{d.name || d.who}{#if d.id === mine}&nbsp;<span class="muted">(this browser)</span>{/if}</td>
        <td data-label="Last from">{d.ip || '?'}</td>
        <td data-label="Last used">{dateTime(d.used)}</td>
        <td data-label="Remembered">{dateTime(d.created)}</td>
        <td><Button small onclick={() => forget(d)}>Forget</Button></td>
      </tr>
    {:else}
      <tr><td colspan="5" class="muted">{devices ? 'none' : 'Loading...'}</td></tr>
    {/each}
  </tbody>
</table>
{#if canRemember && devices && !devices.some((d) => d.id === mine)}
  <Button onclick={rememberThis}>Remember this browser</Button>
  <span class="muted small">Within 10 minutes of signing in.</span>
{/if}



<style>
  h3 {
    margin: 2rem 0 0.25rem;
    font-size: 1rem;
  }
  h3 + p {
    margin: 0 0 0.75rem;
  }
  .small {
    font-size: 0.85rem;
    margin-left: 0.5rem;
  }
</style>
