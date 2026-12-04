<script lang="ts">
  // Signed-in browsers (terminal keys sign each request and have none).
  import Button from '../../components/Button.svelte';
  import { api } from '../../lib/api';
  import { dateTime } from '../../lib/format';
  import type { Session } from '../../lib/types';
  import { errorText, type Say } from './status';

  let { say, onSignedOut }: { say: Say; onSignedOut: () => void } = $props();

  let sessions = $state<Session[] | null>(null);

  async function refresh() {
    try {
      sessions = await api.sessions.list();
    } catch (e) {
      say('Sessions: ' + errorText(e));
    }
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

