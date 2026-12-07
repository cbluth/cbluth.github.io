<script lang="ts">
  // /#!/admin (not linked anywhere): sign in, then files, sessions and the cache.
  import Button from '../../components/Button.svelte';
  import View from '../../components/View.svelte';
  import { ApiError, api } from '../../lib/api';
  import { onPages } from '../../lib/blog';
  import { ADMIN_TABS, href, router, type AdminTab } from '../../lib/router.svelte';
  import type { WhoAmI } from '../../lib/types';
  import AnalyticsTab from './AnalyticsTab.svelte';
  import ApproveLogin from './ApproveLogin.svelte';
  import CacheTab from './CacheTab.svelte';
  import CommentsTab from './CommentsTab.svelte';
  import OverviewTab from './OverviewTab.svelte';
  import FilesTab from './FilesTab.svelte';
  import PhonePair from './PhonePair.svelte';
  import SessionsTab from './SessionsTab.svelte';
  import SettingsTab from './SettingsTab.svelte';
  import * as device from '../../lib/device';
  import SignIn from './SignIn.svelte';
  import { errorText } from './status';
  import Tabs from './Tabs.svelte';
  import './table.css';

  let {
    tab: open,
    pair,
    claim,
    approve,
  }: { tab?: AdminTab; pair?: string; claim?: string; approve?: string } =
    $props();

  type Auth = { s: 'checking' } | { s: 'elsewhere' } | { s: 'offline' } | { s: 'signed-out' } | { s: 'in'; me: WhoAmI };

  let auth = $state<Auth>({ s: 'checking' });
  let message = $state('');
  let sessionsVersion = $state(0); // bumped to reload the Sessions list
  const say = (m: string) => (message = m);

  // the tab is in the address (#!/admin/<tab>); posts are written at #!/blog/new
  const tab = $derived<AdminTab>(open ?? 'overview');
  const tabs = ADMIN_TABS.map((id) => ({ id, label: id[0]!.toUpperCase() + id.slice(1) }));
  const pick = (t: AdminTab) => t !== tab && router.go(href({ view: 'admin', tab: t }), true);

  async function check(again = true) {
    if (onPages()) {
      auth = { s: 'elsewhere' };
      return;
    }
    try {
      auth = { s: 'in', me: await api.whoami() };
      device.note(true);
    } catch (e) {
      if (again && e instanceof ApiError && (await device.resume())) return check(false); // a remembered browser
      auth = e instanceof ApiError ? { s: 'signed-out' } : { s: 'offline' };
      if (e instanceof ApiError) device.note(false);
    }
  }
  $effect(() => {
    check();
  });

  // signed in from a QR code's or claim link: drop the used token from the address
  $effect(() => {
    if ((pair || claim) && auth.s === 'in') location.replace('#!/admin');
  });

  // porch run's one-time admin link: sign in with it
  $effect(() => {
    if (!claim || auth.s !== 'signed-out') return;
    api.login.claim(claim).then(
      () => {
        say('Signed in as admin.');
        check();
      },
      (e) => say('That link: ' + errorText(e)),
    );
  });

  async function signOut() {
    await device.forget(); // or it would sign straight back in
    try {
      await api.logout();
      say('Signed out.');
    } catch {
      say('Sign-out failed.');
    }
    check();
  }
</script>

<View id="admin" wide>
  <div class="admin">
    <h2>Admin</h2>
    <p class="muted" role="status">{message}</p>

    {#if auth.s === 'elsewhere'}
      <p>Sign in on cobin.io: <a href="https://cobin.io/#!/admin">https://cobin.io/#!/admin</a></p>
    {:else if auth.s === 'offline'}
      <p class="muted">The API is unreachable.</p>
    {:else if auth.s === 'signed-out'}
      <SignIn onSignedIn={check} {say} {pair} />
    {:else if auth.s === 'in'}
      {@const me = auth.me}
      <p>
        Signed in as <b>{me.name ?? me.key}</b>
        <span class="muted">({(me.roles ?? []).join(', ')})</span>
      </p>
      <Button onclick={signOut}>Sign out</Button>
      <a class="write" href={href({ view: 'write' })}>Write a post</a>

      {#if approve}
        <ApproveLogin code={approve} {say} onDone={() => location.replace('#!/admin')} />
      {/if}

      <Tabs {tabs} bind:selected={() => tab, pick} />
      <div role="tabpanel" id="panel-{tab}">
        {#if tab === 'overview'}
          <OverviewTab />
        {:else if tab === 'files'}
          <FilesTab {say} />
        {:else if tab === 'analytics'}
          <AnalyticsTab {say} />
        {:else if tab === 'comments'}
          <CommentsTab {say} />
        {:else if tab === 'sessions'}
          <PhonePair {say} onApproved={() => sessionsVersion++} />
          {#key sessionsVersion}<SessionsTab {say} onSignedOut={check} />{/key}
        {:else if tab === 'settings'}
          <SettingsTab {say} />
        {:else}
          <CacheTab {say} />
        {/if}
      </div>
    {/if}
  </div>
</View>

<style>
  .write {
    margin-left: 0.75rem;
  }
</style>
