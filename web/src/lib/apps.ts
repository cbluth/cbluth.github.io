// The apps listed on #!/apps, in this order.

export interface App {
  name: string;
  description: string;
  url: string; // a site address (/#!/…, /blog/…), or https://…
  icon?: string; // an emoji for the card's tile (default: the name's first letter)
  image?: string; // a picture for the card instead of the tile
  tags?: string[];
}

export const APPS: App[] = [
  {
    name: 'Music Player',
    description: 'Play the music on this site, or files from your device. Keeps playing while you browse.',
    url: '/#!/music',
    icon: '🎵',
    tags: ['music'],
  },
  {
    name: 'Blog',
    description: 'Posts written in Markdown and rendered in your browser. Start with the first one: how it works.',
    url: '/blog/hello-world/',
    image: '/blog/hello-world.svg', // the post's own card picture
    tags: ['blog', 'markdown'],
  },
];
