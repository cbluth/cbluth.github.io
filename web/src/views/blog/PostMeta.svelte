<script lang="ts">
  import { day } from '../../lib/format';
  import type { Post } from '../../lib/types';

  let { post }: { post: Post } = $props();
</script>

<p class="meta">
  <time datetime={post.date}>{day(post.date)}</time> · {post.minutes} min read
  {#each post.tags ?? [] as tag (tag)}<span class="tag">{tag}</span>{/each}
</p>

<style>
  .meta {
    color: var(--muted);
    font-size: 0.85rem;
    font-variant-numeric: tabular-nums;
    margin: 0;
  }
  .tag {
    display: inline-block;
    margin-left: 0.35rem;
    padding: 0 0.5rem;
    border-radius: 999px;
    background: var(--tag-bg, var(--bg2));
    font-size: 0.75rem;
    line-height: 1.6;
  }
</style>
