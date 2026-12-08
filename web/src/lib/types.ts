// Shapes of the Go server's JSON (pkg/api, pkg/overlay, pkg/proxy).

export interface Health {
  status: string;
  version: string;
  uptime: string;
}

export interface WhoAmI {
  key: string;
  name?: string;
  roles?: string[];
  site?: string;
  via?: 'browser';
}

/** An overlay file (pkg/overlay.Meta). */
export interface FileMeta {
  path: string;
  type: string;
  size: number;
  sha256: string;
  uploaded: string; // RFC 3339
  pinned?: boolean; // stays in the overlay: make pull and prune skip it
}

/** A browser session (pkg/api/login.go). Times are Unix seconds. */
export interface Session {
  id: string;
  who: string;
  ip: string;
  agent: string;
  created?: number;
  expires: number;
  current: boolean;
}

/** A remembered browser (pkg/api/devices.go). Times are Unix seconds. */
export interface Device {
  id: string;
  who: string;
  name: string;
  agent: string;
  ip: string; // where it last signed in from
  created: number;
  used: number;
}

/** One cached URL (pkg/proxy.CacheEntry). */
export interface CacheEntry {
  path: string;
  status: number;
  type: string;
  size: number;
  encodings: string[];
  hits: number;
  stored: string; // RFC 3339
  expires: string; // RFC 3339
}

export type CacheStats =
  | { enabled: false }
  | {
      enabled: true;
      entries: CacheEntry[];
      bytes: number;
      max_bytes: number;
      ttl: string;
      hits: number;
      misses: number;
    };

/** A pending browser sign-in (POST /api/login). */
export interface PairStart {
  token: string;
  url: string;
  expires: number; // Unix seconds: unused, it's gone then
  svg: string; // the url as a QR code
}

export interface PairStatus {
  status: 'waiting' | 'asking' | 'approved';
  code?: string; // the phone shows it too
  ip?: string;
  agent?: string;
  age?: string;
}

export interface LoginStart {
  id: string;
  code: string;
  poll: string;
  expires: number; // Unix seconds
  svg?: string; // a QR code of /#!/admin/approve/<code>, for a signed-in phone
}

/** GET /api/login/{code}: who's asking to sign in. */
export interface LoginInfo {
  code: string;
  ip: string;
  country?: string; // NL
  agent: string;
  age: string;
  here: boolean; // from this browser's address
  approved: boolean;
}

/** A blog post as listed by GET /api/blog (pkg/api/blog.go). */
export interface Post {
  slug: string;
  title: string;
  date: string; // YYYY-MM-DD, maybe with HH:MM or HH:MM:SS
  summary?: string;
  tags?: string[];
  image?: string;
  image_alt?: string;
  minutes: number;
  draft?: boolean; // unlisted: only from /api/blog/drafts (signed in)
  uploaded?: string; // RFC 3339, for uploaded posts: orders posts of the same date
}

/** pkg/analytics: a key and how often. */
export interface Count {
  key: string;
  n: number;
}

/** A logged request (pkg/analytics/requests.go). */
export interface LoggedRequest {
  at: number;
  kind: 'probe' | 'trap' | 'robots' | 'error' | 'not_found' | 'auth' | 'limited' | 'bad';
  status: number;
  method: string;
  path: string;
  site: string;
  client: string; // a hash that changes daily, as analytics' visitors
  ip?: string; // probes and traps only
  c?: string; // country
  agent?: string;
}

/** GET /api/analytics/requests */
export interface RequestSummary {
  from: string;
  to: string;
  total: number;
  clients: number;
  dropped: number;
  days: { date: string; total: number; probes: number }[] | null;
  kinds: Count[];
  statuses: Count[];
  paths: Count[];
  probes: Count[];
  ips: Count[];
  traps: Count[];
  trappers: Count[]; // user agents
  robots: Count[]; // robots.txt reads per user agent
  countries: Count[];
  agents: Count[];
  recent: LoggedRequest[];
}

/** GET /api/analytics/summary */
export interface AnalyticsSummary {
  from: string;
  to: string;
  views: number;
  visitors: number;
  visits: number;
  bounces: number; // visits of one view
  bots: number; // visitors (per day) left out as likely bots
  visit_time: number; // seconds, on average
  days: { date: string; views: number; visitors: number }[] | null;
  pages: Count[];
  sites: Count[];
  referrers: Count[];
  layouts: Count[];
  countries: Count[]; // visitors; key: NL, or ? when unknown
  browsers: Count[];
  systems: Count[];
  languages: Count[]; // key: en
  clicks: Count[];
  plays: Count[];
  skips: Count[];
  events: Count[];
  reading: { page: string; seconds: number; depth: number; visits: number }[] | null;
}

export type Layout = 'phone' | 'tablet' | 'desktop';

/** The summary lists GET /api/analytics/find takes. */
export type FindBy =
  | 'page'
  | 'referrer'
  | 'click'
  | 'country'
  | 'browser'
  | 'os'
  | 'lang'
  | 'layout'
  | 'site'
  | 'event'
  | 'play'
  | 'skip';

/** One visitor's day behind a count: who (from their first view) and what they did. */
export interface Profile {
  at: number; // the first matching event
  matches: number;
  site?: string;
  c?: string;
  b?: string;
  os?: string;
  l?: string;
  vw?: string;
  r?: string;
  bot?: string; // why it looks like a bot
  trail: { at: number; t: string; p: string; k?: string; v?: number; match?: boolean }[];
}

/** GET /api/analytics/page: one page over some days. */
export interface PageStats {
  page: string;
  from: string;
  to: string;
  views: number;
  visitors: number;
  readings: number; // visits with time on the page
  seconds: number; // per reading, on average
  depth: number; // percent, on average
  referrers: Count[];
  clicks: Count[];
  days: { date: string; views: number; visitors: number }[];
}

/** GET /api/analytics/find */
export interface Found {
  by: FindBy;
  key: string;
  events: number;
  visitors: number;
  profiles: Profile[]; // newest first, at most 100
}

/** A list of the request log GET /api/analytics/requests/find takes. */
export type RequestBy =
  | 'kind'
  | 'probe'
  | 'ip'
  | 'trap'
  | 'trapper'
  | 'robots'
  | 'path'
  | 'status'
  | 'country'
  | 'agent'
  | 'client';

/** One client's day behind a count of the request log. */
export interface Requester {
  at: number;
  matches: number;
  client: string;
  ip?: string;
  c?: string;
  agent?: string;
  views: number; // pages it viewed that day
  trail: LoggedRequest[];
  match: boolean[];
}

/** GET /api/analytics/requests/find */
export interface FoundRequests {
  by: RequestBy;
  key: string;
  requests: number;
  clients: number;
  requesters: Requester[]; // newest first, at most 100
}

/** GET /api/analytics/heat: clicks binned to 1% of the width and 10px of height. */
export interface Heat {
  page: string;
  layout: string;
  clicks: number;
  points: { x: number; y: number; n: number }[];
  targets: Count[];
}

/** What the admin changes in the Settings tab (pkg/settings), live. */
export interface Settings {
  comments: boolean;
  comment_check: 'off' | 'work' | 'question';
  comment_work_bits: number;
  comment_question: string;
  comment_answer: string;
  analytics: boolean;
  analytics_keep_days: number;
  request_log: boolean;
  analytics_origins: string[];
  traps: string[];
  upload_max_mb: number;
  cache_seconds: number;
  cache_max_mb: number;
  login_hours: number;
}

/** GET /api/settings: the settings, config.yaml's values for them, and which differ. */
export interface SettingsView {
  settings: Settings;
  defaults: Settings;
  changed: (keyof Settings)[];
}
