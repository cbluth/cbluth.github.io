# cbluth.github.io

User profile at https://cbluth.github.io

`web/` is the page (Vite + Svelte 5 + TypeScript; the npm root is the repo root, `web/` its workspace).
`cmd/porch` runs elsewhere, behind a tunnel or proxy: it serves `/api/` and proxies everything else to GitHub Pages.

```sh
make dev                        # web/ with hot reload (:5173) + a dev API (:8081)
make dist                       # build web/ (Vite + Svelte, npm workspace) into dist/
make serve                      # the built dist/ on :4173
make test                       # go vet + go test + svelte-check + vitest
make api                        # build bin/porch (the /api server)
make install                    # go install porch: into $GOBIN (~/go/bin), or PREFIX=~/.local → ~/.local/bin
make release VERSION=v0.1.0     # porch (web app built in) for linux/darwin × amd64/arm64 → release/; the release workflow publishes it
make run-api                    # run it with defaults; ~/.config/porch/dev.key (if present) is admin
make up                         # the site via compose, plus SITE_DIR/compose.yaml (state in .site/, see Run)
make down / make logs           # stop / follow logs
make purge                      # purge the CDN's cache (PURGE_URL, PURGE_TOKEN; see Run)
make purge-origin               # empty the site's in-memory page cache (SITE_API_KEY, else your admin key)
make git-add-commit MSG="..."   # stage all, new local commit (history stays local)
make publish                    # GitHub's main := its newest 3 commits "cbluth", local HEAD's files on top; each makes a release v0.1.N (newest 3 kept)
make add-commit-publish MSG="..." # both: commit everything locally, then publish
```

Signed `/api/` requests (every route except `/api/health`):

```sh
go run ./cmd/porch keygen -out ~/.config/porch/admin.key   # prints the public key → api.public_keys
export PORCH_URL=https://cobin.io PORCH_API_KEY=~/.config/porch/admin.key   # (SITE_URL, SITE_API_KEY still work)
go run ./cmd/porch api /whoami                    # = request $PORCH_URL/api/whoami
go run ./cmd/porch api -X POST /cache/purge
go run ./cmd/porch request $PORCH_URL/api/whoami
go run ./cmd/porch request -d '{"a":1}' $PORCH_URL/api/whoami
```

With curl (the URL, method and body must match what was signed):

```sh
curl -H @<(go run ./cmd/porch sign $PORCH_URL/api/whoami) $PORCH_URL/api/whoami

sign api.key POST $PORCH_URL/api/whoami body.json | curl -H @- --data-binary @body.json $PORCH_URL/api/whoami   # sign(), below
```

`porch request` encrypts end to end by default, past any proxy or CDN: a signed handshake (`POST /api/session`)
sets up one-time X25519 keys, then the whole request (method, path, headers, body) and its response travel
sealed with ChaCha20-Poly1305 through `POST /api/sealed`. Keys live only in memory, for `api.session_ttl`
(default 10m), and each `porch request` uses a fresh session. `-plain` sends the signed request as is (curl
and `sign()` are always plain).

Serve your own files in front of GitHub Pages (kept in `./overlay` on the NUC, in memory locally):

```sh
porch files put me.png                   # served at /me.png (type from the extension); porch put = porch files put
porch files put photo.jpg /img/          # PATH ending in / is a folder → /img/photo.jpg
porch files put home.html /index.html    # overrides /
porch files ls [/img/]                   # PATH SIZE TYPE SHA UPLOADED (-json)
porch files get /me.png [-o me.png]      # download
porch files stat /me.png                 # metadata
porch files mv /me.png /img/             # rename (-type T to retype)
porch files rm /me.png /b.txt            # delete
porch files sync ./public [/prefix]      # upload new/changed files; -delete removes remote-only; -n dry run
make purge                              # a CDN may still have the old copy
```

`put -new` fails if the path exists; `put/mv/rm -if SHA` only act on that version (a 12+ char sha prefix, as `ls` shows).
API: `GET/PUT/PATCH/DELETE /api/files/<path>`, `GET /api/files?prefix=`; conditions are query params (`?new`, `?if=SHA`) so plain signed requests cover them too.

With `upstream: ""` there is no GitHub Pages behind the server: the overlay is the whole site and
unknown paths get `/404.html` (or a plain 404). Publish with `porch files sync`, then `make purge`.

`porch api /whoami` shows your key's name and roles (and its site, if federated).

Every `/api/` response is signed with the server's key (`api.server_key`; with `data_dir` the server makes `.site/data/server.key` on first start).
`porch request` checks it and keeps trusted keys per origin in `~/.config/porch/trusted`: a new server is
trusted after a prompt (or `-trust-new`), a changed key is an error. Pin instead with `-server-key KEY`
(`porch pubkey -key .site/data/server.key` on the NUC). A dev server makes a new key each start: use `-trust-file= -trust-new`.

Locally, with no `tls.cert`/`tls.key` the server makes a throwaway in-memory cert: use `porch request -insecure ...` / `curl -k ...`.
With a cert on disk (`data_dir`, or `porch certgen`): `porch request -cacert .site/data/tls/site.crt ...` (or `PORCH_CACERT`), `curl --cacert .site/data/tls/site.crt ...`.

## Run (any host with Docker)

Clone or copy this folder; everything a host needs is in `SITE_DIR` (default `.site/`, gitignored,
keep it 0700): `data/config.yaml` (yours) and what the site makes there. Put `SITE_DIR = /path` in
`local.mk` (gitignored) to keep it elsewhere; copy the folder along to move a host.
Inputs are env vars with defaults (`compose.yaml`): `SITE_DIR`, `SITE_BIND`, `SITE_UID/GID`.

```sh
mkdir -p -m 700 .site/data && $EDITOR .site/data/config.yaml   # see Config
make up && make logs            # site makes tls/ and server.key in .site/data on first start
```

`compose.yaml` is only the site, on `SITE_BIND` (127.0.0.1:8080). What's in front of it (a tunnel,
a reverse proxy, a CDN) is the host's own: `make up`, `down` and `logs` add `SITE_DIR/compose.yaml`
when there is one, and `make purge` reads its CDN's purge call from `SITE_DIR/purge.env`
(`PURGE_URL`, `PURGE_BODY`; the token as `PURGE_TOKEN` in the environment). Behind a proxy, tell
the site which headers carry the visitor's address and country (config `proxy:`), or every visitor
looks like the proxy.

A dedicated user works the same (`sudo useradd -m -G docker site`, clone into its home); note that
the docker group is root-equivalent. Containers restart on boot by themselves (`restart: unless-stopped`).

Shell shortcut (`~/.bashrc`): `cobin() { make -C ~/cbluth.github.io "$@"; }`, then `cobin up`, `cobin logs`.

Or a systemd unit, `/etc/systemd/system/cobin.service` (`systemctl enable --now cobin`):

```ini
[Unit]
Description=cobin.io
Requires=docker.service
After=docker.service network-online.target
Wants=network-online.target

[Service]
Type=oneshot
RemainAfterExit=yes
User=site
WorkingDirectory=/home/site/cbluth.github.io
ExecStart=/usr/bin/make up
ExecStop=/usr/bin/make down

[Install]
WantedBy=multi-user.target
```

## Config

`.site/data/config.yaml` (0600, may hold secrets) is mounted read-only at `/var/lib/site/config.yaml`;
`.site/data` is `/var/lib/site`. Keys are listed in `pkg/config`; minimal:

```yaml
addr: 0.0.0.0:8080
data_dir: /var/lib/site   # unset tls/server_key are made here on first start
origin: https://cobin.io  # named in /.well-known/site.json (default: each request's origin)
upstream: https://cbluth.github.io
api:
  public_keys:
    - <base64 key> laptop # a bare key is an admin
  server_key: |           # optional: inline PEM (or a path)
    -----BEGIN PRIVATE KEY-----
    ...
proxy:                    # behind a tunnel or proxy: the headers it sets (e.g. Cloudflare's)
  ip_header: CF-Connecting-IP
  country_header: CF-IPCountry
```

## Keys, roles, federation

Every signed request is checked against its key's rules, `"METHOD PATH"` (`*` for any method;
a path ending in `*` is a prefix; HEAD counts as GET). Sealed requests are checked one by one;
any known key may open a session. Denied: `403 forbidden: <name> may not POST /api/cache/purge`.

```yaml
api:
  roles:                                    # "admin" (everything) is built in
    reader: ["GET /api/whoami", "GET /api/files*"]
  public_keys:
    - <base64 key> laptop                   # admin
    - {key: <base64>, label: ci, allow: ["POST /api/cache/purge"]}
    - {key: <base64>, label: ro, roles: [reader]}
```

Each site serves `GET /.well-known/site.json`: its origin, server key and admin keys, signed with
the server key, valid 24h (`pkg/federation`). To let another site's admins in, pin its server key
and give them roles; its document is fetched every `refresh` and verified, and they're dropped once
the last good one expires:

```sh
porch discover https://friend.example   # verify it, print a ready federation entry
```
```yaml
federation:
  refresh: 10m
  sites:
    - {origin: https://friend.example, server_key: <base64>, roles: [reader]}
```

### Browser sign-in (`/#!/admin`, not linked)

The page asks for a one-time code (`POST /api/login`, 5 minutes) and shows `porch login CODE`. That
command shows which browser is asking (IP, user agent) and, once you confirm, signs the approval with
your key; the page, polling with a secret only it has, then gets a session cookie (`__Host-site`,
HttpOnly, Secure, SameSite=Strict, `api.login_ttl`, default 12h, 0 disables) with that key's rules.
Cookie requests must also send `X-Site-Browser: 1`; browsers can't approve sign-ins. Sessions are kept
in `data_dir/sessions` (one file each: key, expiry, IP and agent, never the token), so they survive
restarts. The page has Files, Sessions and Cache tabs (`GET /api/cache` lists the site cache, `POST /api/cache/purge?path=/x` drops one page); `GET /api/sessions` lists browser sessions and
`DELETE /api/sessions/{id}` signs one out. Locally: `make dev`, then https://localhost:8080/#!/admin.

### Blog (`/blog/`)

Posts are Markdown files in `blog/`: `blog/hello.md` is `/blog/hello/`. They're deployed with the
page (`make dist` copies `blog/` and writes its list, `blog/index.json`, with `porch blog-index`), so
GitHub Pages serves the whole blog. On cobin.io, `make blog` (or `porch put hello.md /blog/`) also
uploads them to the overlay, live without a publish; an uploaded post wins over its deployed copy,
and deleting the upload falls back to it. Optional front
matter: `title:` (default: the first `# ` heading), `date: YYYY-MM-DD` (default: upload day),
`summary:` (default: the first paragraph), `tags: a, b`, `image:` and `image_alt:` (the card's
picture, default: the post's first image; relative paths are under /blog/, so `blog/cover.jpg` is
`image: cover.jpg`), `draft: true` (unlisted, still public by URL). `blog/Readme.md` is shown above the list. `GET /api/blog` lists the uploaded ones; the page merges both lists, newest first, and the page
renders Markdown itself (headings, lists, quotes, code, links, images; no raw HTML), and colors fenced code tagged go, sh, yaml, json, js/ts or py.

### Delegation grants (draft, not built)

To give one key limited access without editing config: a grant, signed by an admin here (or by
the holder of a grant, narrowing it), sent with the request.

```json
{"grant": {"v": "cobin-grant-v1", "id": "<random>", "aud": "https://cobin.io",
           "iss": "<issuer key>", "sub": "<holder key>", "allow": ["GET /api/files/shared/*"],
           "nbf": 1764583200, "exp": 1764669600, "parent": "<sha256 of parent grant, or empty>"},
 "sig": "<Ed25519 by iss over \"cobin-grant-v1\\n\" + grant bytes>"}
```

- Sent as `X-Api-Grant: base64(grant)[,base64(child)...]`, root first. The request signature
  must cover it: a v2 message adds sha256 of that header.
- Valid if: the root's `iss` is a local admin (or federated, within its site's rules); each link's
  `sub` is the next `iss`; each `allow` is within its parent's, and `exp` no later; `aud` is
  this origin; the last `sub` signed the request; at most 3 links; `id` not revoked.
- Effective rules: the last grant's `allow`. Revocation: short `exp`, plus a `revoked` list of ids
  in config and in site.json, so federated sites see it too.

## sign() (openssl 3.x only, no Go)

Paste into a shell or script. `sign KEY METHOD URL [BODYFILE [TYPE]]` prints headers for `curl -H @-`;
the URL must be exactly what curl requests (https; for a local server add `--cacert .site/data/tls/site.crt`).
With BODYFILE, Content-Type is TYPE (default `application/json`) and is printed, so curl sends the same.

```sh
sign() {
  case $3 in https://*|HTTPS://*) ;; *) echo 'sign: URL must be https://' >&2; return 1 ;; esac
  scheme=$(printf %s "${3%%://*}" | tr A-Z a-z); rest=${3#*://}
  host=${rest%%/*}; path=${rest#"$host"}; path=${path:-/}
  host=$(printf %s "$host" | tr A-Z a-z)
  case $scheme in https) host=${host%:443} ;; http) host=${host%:80} ;; esac
  type=; [ -n "$4" ] && type=${5:-application/json}
  ts=$(date +%s); nonce=$(openssl rand -hex 16); msg=$(mktemp)
  hash=$(openssl dgst -sha256 -r < "${4:-/dev/null}" | cut -d' ' -f1)
  printf 'cobin-api-v1\n%s\n%s\n%s\n%s\n%s\n%s\n%s' "$2" "$scheme://$host" "$path" "$type" "$ts" "$nonce" "$hash" > "$msg"
  sig=$(openssl pkeyutl -sign -inkey "$1" -rawin -in "$msg" | openssl base64 -A); rm -f "$msg"
  [ -n "$type" ] && printf 'Content-Type: %s\n' "$type"
  printf 'X-Api-Timestamp: %s\nX-Api-Nonce: %s\nX-Api-Signature: %s\n' "$ts" "$nonce" "$sig"
}
```
