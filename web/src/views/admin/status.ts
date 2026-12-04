// How admin views report outcomes: one status line above the tabs.
import { ApiError } from '../../lib/api';

export type Say = (message: string) => void;

/** An error as a short message (the server's own words, when it gave some). */
export function errorText(e: unknown): string {
  if (e instanceof ApiError) return e.message;
  if (e instanceof Error) return e.name === 'TypeError' ? 'the API is unreachable' : e.message;
  return String(e);
}
