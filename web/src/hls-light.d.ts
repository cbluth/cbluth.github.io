// hls.js/light (no subtitles, alternate audio or DRM) has no types of its own: the same API.
declare module 'hls.js/light' {
  export { default } from 'hls.js';
}
