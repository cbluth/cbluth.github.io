<script lang="ts">
  // The latest comments on every post, to delete any that shouldn't stay.
  import Button from '../../components/Button.svelte';
  import { api } from '../../lib/api';
  import type { Comment } from '../../lib/comments';
  import { dateTime } from '../../lib/format';
  import { href } from '../../lib/router.svelte';
  import { errorText, type Say } from './status';

  let { say }: { say: Say } = $props();

  let comments = $state<Comment[] | null>(null);

  async function refresh() {
    try {
      comments = await api.comments.recent();
    } catch (e) {
      say('Comments: ' + errorText(e));
    }
  }
  $effect(() => {
    refresh();
  });

  async function remove(c: Comment) {
    if (!confirm(`Delete ${c.name}'s comment on ${c.slug}?`)) return;
    try {
      await api.comments.remove(c);
      say('Deleted.');
    } catch (e) {
      say('Delete failed: ' + errorText(e));
    }
    refresh();
  }
</script>

<table class="table">
  <thead><tr><th>Post</th><th>From</th><th>Comment</th><th>When</th><th></th></tr></thead>
  <tbody>
    {#each comments ?? [] as c (c.id)}
      <tr>
        <td><a href="{href({ view: 'post', slug: c.slug })}#comment-{c.id}">{c.slug}</a></td>
        <td data-label="From">
          {c.name}{#if c.link}<br /><span class="muted">{c.link}</span>{/if}
        </td>
        <td data-label="Comment" class="body">{c.body}</td>
        <td data-label="When">{dateTime(c.at)}</td>
        <td><Button small onclick={() => remove(c)}>Delete</Button></td>
      </tr>
    {:else}
      <tr><td colspan="5" class="muted">{comments ? 'none' : 'Loading...'}</td></tr>
    {/each}
  </tbody>
</table>

<style>
  .body {
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    max-width: 30rem;
  }
</style>
