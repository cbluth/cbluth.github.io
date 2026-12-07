// /music/ (music/index.html): the Music Player on its own, a separate app and bundle from
// the site (main.ts); what they share, Vite puts in common chunks.
import { mount } from 'svelte';
import './styles/tokens.css';
import './styles/base.css';
import './lib/theme.svelte'; // the saved theme, and the matching browser bar color
import MusicApp from './MusicApp.svelte';
import { analytics } from './lib/analytics';

const target = document.getElementById('app');
if (!target) throw new Error('#app missing from music/index.html');

export default mount(MusicApp, { target });

analytics.start();
