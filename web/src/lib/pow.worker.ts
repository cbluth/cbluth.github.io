// Solves one comment check off the page's thread (lib/pow.ts).
import { search } from './pow';

self.onmessage = (e: MessageEvent<{ challenge: string; bits: number }>) => {
  self.postMessage(search(e.data.challenge, e.data.bits));
};
