<script lang="ts">
  import Avatar from '../components/Avatar.svelte';
  import ProfileLinks from '../components/ProfileLinks.svelte';
  import View from '../components/View.svelte';
  import { TAGLINES } from '../lib/profile';
  import { href } from '../lib/router.svelte';

  let { active = true }: { active?: boolean } = $props();
</script>

<View id="top" hero {active}>
  <h1>👋 Hi, I'm Cobin.</h1>
  <a class="photo" href={href({ view: 'about' })} title="About me">
    <Avatar class="avatar" alt="Cobin Bluth: about me" size={240} />
  </a>
  <p class="tags">
    {#each TAGLINES as line (line)}<span>{line}</span>{/each}
  </p>
  <ProfileLinks />
</View>

<style>
  .photo {
    display: inline-block;
    border-radius: 50%;
  }
  .photo :global(.avatar) {
    display: block;
    width: clamp(10rem, 30vw, 15rem);
    height: clamp(10rem, 30vw, 15rem);
    border-radius: 50%;
    object-fit: cover;
    transition: transform 0.2s;
  }
  .photo:hover :global(.avatar) {
    transform: scale(1.04);
  }
  .tags {
    margin: 1.25rem 0 1rem;
    color: var(--muted);
    font-size: clamp(0.95rem, 4.2vw, 1.1rem);
    line-height: 1.35;
  }
  /* one tagline a line; one too long for the screen wraps evenly, kept apart from the next */
  .tags span {
    display: block;
    text-wrap: balance;
  }
  .tags span + span {
    margin-top: 0.4rem;
  }
  @media print {
    .photo :global(.avatar) {
      width: 6rem;
      height: 6rem;
    }
  }
</style>
