<script lang="ts">
  import Avatar from '../components/Avatar.svelte';
  import ProfileLinks from '../components/ProfileLinks.svelte';
  import View from '../components/View.svelte';
  import { TAGLINES } from '../lib/profile';
  import { href } from '../lib/router.svelte';

  let { active = true }: { active?: boolean } = $props();

  const skills: { area: string; items: string }[] = [
    {
      area: 'Compute & infrastructure',
      items:
        'cloud (AWS, Azure), Kubernetes, bare-metal provisioning (out-of-band, PXE), Linux (RHEL, Debian), containers (Docker, Podman), infrastructure as code (Terraform)',
    },
    { area: 'Automation & tooling', items: 'CI/CD pipelines, GitOps, scripting (Bash, Python), systemd, Ansible' },
    { area: 'Frontend', items: 'Node, TypeScript, HTML/CSS (Svelte)' },
    { area: 'Backend', items: 'Go, Python, REST, databases (Postgres, MySQL)' },
    {
      area: 'And',
      items: 'security and compliance frameworks, identity and access control, kernel tuning, monitoring',
    },
  ];
</script>

<View id="about" {active}>
  <h1 class="hi">👋 Hi, I'm Cobin.</h1>
  <div class="heading">
    <h2>About</h2>
    <a class="next" href={href({ view: 'blog' })}>Blog →</a>
  </div>
  <div class="about">
    <div class="side">
      <a class="back" href={href({ view: 'home' })} title="Back">
        <Avatar alt="Cobin Bluth: back to home" size={128} />
      </a>
      <p>Systems Engineering<br />Scalable Automation</p>
      <ul class="tags">
        {#each TAGLINES as line (line)}<li>{line}</li>{/each}
      </ul>
      <ProfileLinks />
    </div>
    <div>
      <p>
        I'm a systems generalist with a strong focus on Linux and high-performance, low-latency
        infrastructure. I'm passionate about building robust, automated and scalable environments with
        open-source technology. At my core I'm a Linux enthusiast.
      </p>
      <p class="label">What drives me</p>
      <p>
        Scalable architecture, strong typing and well-engineered automation pipelines. I believe in
        repeatability, resilience and observability.
      </p>
      <p class="label">Here are a few things I work with</p>
      <ul>
        {#each skills as { area, items } (area)}
          <li><b>{area}:</b> {items}</li>
        {/each}
      </ul>
      <p class="label">You can contact me by emailing</p>
      <p class="contact">hi [at] cobin [dot] io</p>
    </div>
  </div>
</View>

<style>
  .heading {
    display: flex;
    justify-content: space-between;
    align-items: baseline;
    margin-bottom: 1.25rem;
  }
  .heading h2 {
    margin: 0;
  }
  .next {
    font-size: 0.8rem;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.12em;
    color: var(--muted);
    text-decoration: none;
  }
  .next:hover {
    color: var(--accent);
  }
  .hi {
    text-align: center;
    padding-top: 2.5rem;
  }
  p {
    margin: 0 0 0.75rem;
  }
  .about {
    display: grid;
    grid-template-columns: max-content 1fr; /* as wide as the longest tagline */
    gap: 1.75rem;
  }
  .side {
    text-align: center;
    color: var(--muted);
    font-size: 0.95rem;
  }
  .side > p {
    white-space: nowrap;
  }
  .tags {
    list-style: none;
    padding: 0;
    margin: 0 0 0.75rem;
    font-size: 0.8rem;
    line-height: 1.4;
    white-space: nowrap;
  }
  .tags li + li {
    margin-top: 0.35rem;
  }
  .back {
    display: inline-block;
    border-radius: 12px;
  }
  .side :global(img) {
    display: block;
    width: 8rem;
    height: 8rem;
    margin: 0 auto 0.75rem;
    border-radius: 12px;
    object-fit: cover;
    transition: transform 0.2s;
  }
  .back:hover :global(img) {
    transform: scale(1.04);
  }
  .label {
    margin: 1.5rem 0 0.4rem;
    color: var(--muted);
  }
  ul {
    margin: 0;
    padding-left: 1.1rem;
  }
  li + li {
    margin-top: 0.4rem;
  }
  .contact {
    font-weight: 600;
  }
  @media (max-width: 44rem) {
    .about {
      grid-template-columns: 1fr;
      gap: 1rem;
    }
    .side :global(img) {
      width: 6rem;
      height: 6rem;
    }
  }
  @media print {
    .hi {
      display: none;
    }
  }
</style>
