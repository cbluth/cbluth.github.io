<script lang="ts">
  import { tick } from 'svelte';
  // A post's comments and the form to add one; they show at once (see lib/comments).
  import Button from '../../components/Button.svelte';
  import { api } from '../../lib/api';
  import { onPages } from '../../lib/blog';
  import { add, CheckError, list, type Check, type Comment } from '../../lib/comments';
  import { solve } from '../../lib/pow';
  import { hue } from '../../lib/format';
  import CommentMenu from './CommentMenu.svelte';
  import { safeURL } from '../../lib/markdown/markdown';

  let { slug }: { slug: string } = $props();

  let comments = $state<Comment[] | null>(null);
  let off = $state(false); // comments are off in the admin's settings
  let failed = $state(false);
  // the commenter's name and link, remembered in this browser (storage may be off)
  const recall = (k: string) => {
    try {
      return localStorage.getItem(k) ?? '';
    } catch {
      return '';
    }
  };
  const remember = (k: string, v: string) => {
    try {
      localStorage.setItem(k, v);
    } catch {
      // not kept
    }
  };
  let name = $state(recall('comment-name'));
  let link = $state(recall('comment-link'));
  let body = $state('');
  let email = $state(''); // hidden: a bot's tell
  let sending = $state(false);
  let error = $state('');
  let admin = $state(false); // signed in: each comment gets a ⋯ menu
  // the check before posting, if the admin asks for one: proof of work, solved in the
  // background from the first keystroke, or a question
  let check = $state<Check | undefined>();
  let answer = $state('');
  let solving: { challenge: string; nonce: Promise<string> } | null = null;
  let checking = $state(false); // submitted, waiting on the work

  function startWork() {
    if (check?.kind !== 'work' || solving?.challenge === check.challenge) return;
    const { challenge, bits } = check;
    const nonce = solve(challenge, bits);
    nonce.catch(() => {}); // seen when submitted
    solving = { challenge, nonce };
  }

  /** The check's part of the comment, waiting for the work if need be. */
  async function proof(): Promise<{ challenge?: string; nonce?: string; answer?: string }> {
    if (check?.kind === 'question') return { answer };
    if (check?.kind !== 'work') return {};
    startWork();
    checking = true;
    try {
      return { challenge: solving!.challenge, nonce: await solving!.nonce };
    } finally {
      checking = false;
    }
  }
  let notice = $state('');

  $effect(() => {
    if (onPages()) return; // no sign-in there
    api.whoami().then(
      () => (admin = true),
      () => (admin = false),
    );
  });

  $effect(() => {
    const ctl = new AbortController();
    comments = null;
    failed = off = false;
    list(slug, ctl.signal).then(
      (got) => {
        if (!got) return (off = true);
        comments = got.comments;
        check = got.check;
        solving = null;
        reveal(); // a #comment-… link: the comments weren't there when the page loaded
      },
      (e) => !ctl.signal.aborted && (failed = !!e),
    );
    return () => ctl.abort();
  });

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    sending = true;
    error = '';
    try {
      let c: Comment;
      try {
        c = await add(slug, { name, link, body, email, ...(await proof()) });
      } catch (err) {
        if (!(err instanceof CheckError)) throw err;
        check = err.check;
        if (check.kind !== 'work') throw err; // a wrong answer: theirs to fix
        c = await add(slug, { name, link, body, email, ...(await proof()) }); // expired: once more, with a new one
      }
      if (c.id) {
        comments = [...(comments ?? []), c];
        await tick();
        location.replace('#' + anchor(c)); // scroll to it and mark it, without a history entry
      }
      body = '';
      answer = '';
      list(slug).then((got) => got && ((check = got.check), (solving = null)), () => {}); // a fresh check for the next
      remember('comment-name', name.trim());
      remember('comment-link', link.trim());
    } catch (err) {
      error = err instanceof Error ? err.message : String(err);
    } finally {
      sending = false;
    }
  }

  const anchor = (c: Comment) => 'comment-' + c.id;

  /** Scrolls to the comment the address names, once it's on the page. */
  async function reveal() {
    if (!location.hash.startsWith('#comment-')) return;
    await tick();
    document.getElementById(location.hash.slice(1))?.scrollIntoView({ block: 'center' });
  }

  const when = (at: number) =>
    new Date(at * 1000).toLocaleDateString(undefined, { year: 'numeric', month: 'short', day: 'numeric' });
</script>

{#if !off}
  <section class="comments" aria-labelledby="comments-h">
    <h2 id="comments-h">
      Comments{#if comments?.length}<span class="count">{comments.length}</span>{/if}
    </h2>

    {#if failed}
      <p class="muted">Comments are unreachable right now.</p>
    {:else if comments === null}
      <p class="muted">Loading...</p>
    {:else}
      {#if admin && notice}<p class="muted notice" role="status">{notice}</p>{/if}
      {#if comments.length}
        <ol class="list">
          {#each comments as c (c.id)}
            <li id={anchor(c)} class="comment">
              <span class="avatar" style:--h={hue(c.name)} aria-hidden="true">{[...c.name][0]?.toUpperCase()}</span>
              <div class="main">
                <header>
                  {#if c.link}
                    <a class="name" href={safeURL(c.link)} rel="nofollow ugc noopener" target="_blank">{c.name}</a>
                  {:else}
                    <span class="name">{c.name}</span>
                  {/if}
                  <a class="when" href="#{anchor(c)}" title="Link to this comment">
                    <time datetime={new Date(c.at * 1000).toISOString()}>{when(c.at)}</time>
                  </a>
                  {#if admin}
                    <CommentMenu
                      comment={c}
                      link={location.origin + location.pathname + '#' + anchor(c)}
                      say={(m) => (notice = m)}
                      onDeleted={() => {
                        comments = comments?.filter((x) => x.id !== c.id) ?? null;
                        notice = 'Deleted.';
                      }}
                    />
                  {/if}
                </header>
                <p>{c.body}</p>
              </div>
            </li>
          {/each}
        </ol>
      {:else}
        <p class="muted">No comments yet. Be the first.</p>
      {/if}

      <form onsubmit={submit} oninput={startWork} aria-label="Leave a comment">
        <h3>Leave a comment</h3>
        <div class="row">
          <input bind:value={name} placeholder="Name (optional)" maxlength="40" autocomplete="name" aria-label="Name" />
          <input
            bind:value={link}
            placeholder="Website (optional)"
            maxlength="200"
            inputmode="url"
            autocomplete="url"
            aria-label="Website"
          />
        </div>
        <input class="trap" bind:value={email} name="email" tabindex="-1" autocomplete="off" aria-hidden="true" />
        <textarea bind:value={body} placeholder="Say something nice" maxlength="2000" rows="4" required aria-label="Comment"
        ></textarea>
        {#if check?.kind === 'question'}
          <label class="question">
            <span>{check.question}</span>
            <input bind:value={answer} required maxlength="100" autocomplete="off" />
          </label>
        {/if}
        <div class="row end">
          {#if error}<span class="error" role="alert">{error}</span>{/if}
          <span class="muted small">{body.length > 1800 ? `${2000 - body.length} left` : ''}</span>
          <Button type="submit" disabled={sending || !body.trim()}
            >{checking ? 'Checking...' : sending ? 'Posting...' : 'Post comment'}</Button
          >
        </div>
      </form>
    {/if}
  </section>
{/if}

<style>
  .comments {
    margin-top: 3.5rem;
    padding-top: 1.5rem;
    border-top: 1px solid var(--bg2);
  }
  h2 {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    font-size: 1.35rem;
    margin: 0 0 1.25rem;
  }
  .count {
    font-size: 0.8rem;
    font-weight: 600;
    line-height: 1;
    color: var(--muted);
    background: var(--bg2);
    border-radius: 999px;
    padding: 0.3rem 0.55rem;
  }
  .notice {
    font-size: 0.9rem;
  }
  .list {
    list-style: none;
    margin: 0;
    padding: 0;
    display: grid;
    gap: 0.25rem;
  }
  .comment {
    display: grid;
    grid-template-columns: 2.25rem 1fr;
    gap: 0.85rem;
    padding: 0.85rem 0.75rem;
    margin: 0 -0.75rem;
    border-radius: var(--radius);
    border-left: 3px solid transparent;
    scroll-margin-top: calc(var(--bar-height) + 1rem);
    transition: background 0.3s;
  }
  .comment + .comment {
    border-top: 1px solid var(--bg2);
  }
  .comment:target {
    background: var(--bg2);
    border-left-color: var(--accent);
  }
  .avatar {
    display: grid;
    place-items: center;
    width: 2.25rem;
    height: 2.25rem;
    border-radius: 50%;
    font-weight: 700;
    color: rgb(255 255 255 / 0.92);
    background: linear-gradient(135deg, hsl(var(--h) 55% 48%), hsl(calc(var(--h) + 50) 60% 32%));
    user-select: none;
  }
  .main {
    min-width: 0;
  }
  header {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 0.25rem 0.6rem;
  }
  .name {
    font-weight: 600;
    color: var(--fg);
  }
  a.name {
    text-decoration: underline;
    text-decoration-color: var(--muted);
    text-underline-offset: 0.2em;
  }
  a.name:hover {
    color: var(--accent);
    text-decoration-color: currentColor;
  }
  .when {
    font-size: 0.85rem;
    color: var(--muted);
    text-decoration: none;
  }
  .when:hover {
    color: var(--accent);
    text-decoration: underline;
  }
  .comment p {
    margin: 0.3rem 0 0;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  form {
    display: grid;
    gap: 0.6rem;
    margin-top: 2rem;
    padding: 1rem;
    border: 1px solid var(--bg2);
    border-radius: calc(var(--radius) + 4px);
  }
  h3 {
    font-size: 1rem;
    margin: 0 0 0.15rem;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    gap: 0.6rem;
    align-items: center;
  }
  .row.end {
    justify-content: flex-end;
  }
  input,
  textarea {
    flex: 1 1 12rem;
    font: inherit;
    font-size: 0.95rem;
    color: var(--fg);
    background: var(--bg2);
    border: 1px solid var(--bg2);
    border-radius: var(--radius);
    padding: 0.5rem 0.7rem;
  }
  textarea {
    resize: vertical;
    min-height: 6rem;
  }
  input:focus,
  textarea:focus {
    outline: none;
    border-color: var(--accent);
  }
  .question {
    display: grid;
    gap: 0.3rem;
    font-size: 0.95rem;
  }
  .trap {
    position: absolute;
    left: -9999px;
    width: 1px;
    height: 1px;
  }
  .error {
    font-size: 0.9rem;
    margin-right: auto;
  }
  .small {
    font-size: 0.85rem;
  }
</style>
