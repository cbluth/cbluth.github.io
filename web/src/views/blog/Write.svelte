<script lang="ts">
  // #!/blog/new and #!/blog/edit/SLUG: the post editor, for a signed-in admin.
  import View from '../../components/View.svelte';
  import { api } from '../../lib/api';
  import { onPages } from '../../lib/blog';
  import { href } from '../../lib/router.svelte';
  import Editor from './Editor.svelte';

  let { edit }: { edit?: string } = $props();

  let auth = $state<'checking' | 'in' | 'out'>('checking');
  let message = $state('');

  $effect(() => {
    if (onPages()) return;
    api.whoami().then(
      () => (auth = 'in'),
      () => (auth = 'out'),
    );
  });
</script>

<svelte:head><title>{edit ? `Editing ${edit}` : 'New post'} · Cobin.io</title></svelte:head>

<View id="write" wide>
  <p class="top">
    <a class="muted" href={href({ view: 'blog' })}>← All posts</a>
    {#if auth === 'in'}<a class="muted" href={href({ view: 'admin' })}>Admin</a>{/if}
  </p>
  <h2>{edit ? 'Edit post' : 'New post'}</h2>
  {#if onPages()}
    <p>Write on cobin.io: <a href="https://cobin.io/#!/blog/new">https://cobin.io/#!/blog/new</a></p>
  {:else if auth === 'checking'}
    <p class="muted">Loading...</p>
  {:else if auth === 'out'}
    <p>Sign in to write: <a href={href({ view: 'admin' })}>Admin</a>, then come back here.</p>
  {:else}
    <p class="muted" role="status">{message}</p>
    <Editor {edit} say={(m) => (message = m)} />
  {/if}
</View>

<style>
  .top {
    display: flex;
    justify-content: space-between;
  }
</style>
