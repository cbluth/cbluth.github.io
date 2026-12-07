<script lang="ts">
  // The profile photo: WebP where supported, PNG otherwise.
  interface Props {
    alt: string;
    size: number; // intrinsic size, for layout before the image loads
    class?: string;
  }
  let { alt, size, class: className = '' }: Props = $props();
</script>

<picture>
  <source srcset="/me.webp" type="image/webp" />
  <img class={className} src="/me.png" {alt} width={size} height={size} />
</picture>
