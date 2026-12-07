// "Remember this browser" (pkg/api/devices.go): right after signing in, the browser makes an
// Ed25519 key pair whose private half can't be exported, keeps it in IndexedDB, and registers
// the public half. When its session runs out, it signs the server's challenge and is signed in
// again with no code. Forgetting deletes both the key here and the server's record.

import { api, ApiError } from './api';

const DB = 'porch';
const STORE = 'device';
const LABEL = 'porch-device-v1';

interface Saved {
  id: string;
  key: CryptoKey; // private, not extractable
}

function db(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const open = indexedDB.open(DB, 1);
    open.onupgradeneeded = () => open.result.createObjectStore(STORE);
    open.onsuccess = () => resolve(open.result);
    open.onerror = () => reject(open.error);
  });
}

async function tx<T>(mode: IDBTransactionMode, fn: (s: IDBObjectStore) => IDBRequest): Promise<T> {
  const d = await db();
  return new Promise((resolve, reject) => {
    const r = fn(d.transaction(STORE, mode).objectStore(STORE));
    r.onsuccess = () => resolve(r.result as T);
    r.onerror = () => reject(r.error);
  }).finally(() => d.close()) as Promise<T>;
}

const load = () => tx<Saved | undefined>('readonly', (s) => s.get('this')).catch(() => undefined);
const save = (v: Saved) => tx('readwrite', (s) => s.put(v, 'this'));
const clear = () => tx('readwrite', (s) => s.delete('this')).catch(() => {});

const b64 = (b: ArrayBuffer) => btoa(String.fromCharCode(...new Uint8Array(b)));

/** Whether this browser can be remembered (WebCrypto Ed25519 and IndexedDB). */
export async function supported(): Promise<boolean> {
  try {
    if (!crypto.subtle || !('indexedDB' in window)) return false;
    await crypto.subtle.generateKey({ name: 'Ed25519' }, false, ['sign']);
    return true;
  } catch {
    return false;
  }
}

/** This browser's device id, if it's remembered. */
export const id = async () => (await load())?.id;

/** Remember this browser (it must have signed in in the last 10 minutes). */
export async function remember(): Promise<void> {
  const pair = (await crypto.subtle.generateKey({ name: 'Ed25519' }, false, ['sign', 'verify'])) as CryptoKeyPair;
  const pub = b64(await crypto.subtle.exportKey('raw', pair.publicKey));
  const old = await load();
  const { id } = await api.devices.add(pub, name());
  await save({ id, key: pair.privateKey });
  if (old && old.id !== id) api.devices.forget(old.id).catch(() => {});
}

/** Forget this browser, here and (when signed in) on the server. */
export async function forget(): Promise<void> {
  const s = await load();
  await clear();
  resumed = null;
  if (s) await api.devices.forget(s.id).catch(() => {});
}

/** A short name for this browser, from its user agent: Firefox on Android. */
function name(): string {
  const ua = navigator.userAgent;
  const first = (pairs: [RegExp, string][]) => pairs.find(([re]) => re.test(ua))?.[1] ?? '';
  const b = first([[/Edg\//, 'Edge'], [/Firefox\//, 'Firefox'], [/Chrome\//, 'Chrome'], [/Safari\//, 'Safari']]) || 'Browser';
  const o = first([[/Android/, 'Android'], [/iPhone|iPad/, 'iOS'], [/Mac OS/, 'macOS'], [/Windows/, 'Windows'], [/Linux/, 'Linux']]);
  return o ? `${b} on ${o}` : b;
}

/** Sign in with this browser's key; false if it isn't remembered (any more). */
async function signIn(s: Saved): Promise<boolean> {
  const nonce = await api.devices.challenge();
  const msg = new TextEncoder().encode(`${LABEL}\n${location.host}\n${nonce}`);
  const sig = b64(await crypto.subtle.sign({ name: 'Ed25519' }, s.key, msg));
  if (await api.devices.signIn(s.id, nonce, sig)) return true;
  await clear(); // forgotten on the server, or its key no longer allowed
  return false;
}

// A note that this browser has signed in here: without it, signedIn doesn't ask, so visitors'
// pages make no extra request. (The session cookie is HttpOnly: pages can't see it.)
const HINT = 'porch-admin';
/** Note whether this browser is signed in (Admin, on each check). */
export function note(yes: boolean) {
  try {
    if (yes) localStorage.setItem(HINT, '1');
    else localStorage.removeItem(HINT);
  } catch {
    // storage off
  }
}
const noted = () => {
  try {
    return localStorage.getItem(HINT) === '1';
  } catch {
    return false;
  }
};

/** Whether this browser is signed in, signing a remembered one in again if need be. */
export async function signedIn(): Promise<boolean> {
  if (!noted() && !(await load())) return false;
  try {
    await api.whoami();
    return true;
  } catch {
    return resume();
  }
}

let resumed: Promise<boolean> | null = null;

/** Make sure a remembered browser is signed in: true if it is now. Callers at once share one try. */
export function resume(): Promise<boolean> {
  resumed ??= (async () => {
    const s = await load();
    if (!s) return false;
    try {
      await api.whoami();
      return true;
    } catch (e) {
      if (!(e instanceof ApiError) || e.status !== 401) return false;
    }
    return signIn(s).catch(() => false);
  })().finally(() => (resumed = null));
  return resumed;
}
