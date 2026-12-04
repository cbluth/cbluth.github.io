---
title: Hello, world
date: 2026-12-01
summary: A first post, and a short guide to this blog: a quick start, how it works, setting up your own and posting.
tags: meta, howto
image: hello-world.svg
image_alt: A terminal window printing "hello, world"
---
# Hello, world

Welcome to my blog. This is a small personal site: a home page, a few experimental apps
and this blog. You can run your own copy of the site and management is done straight from the
browser.

This first post doubles as its manual: a quick start, how it works, how to set
it up and how to post. Everything below is rendered from one plain Markdown
file.

## Quick start

On Linux or macOS:

```sh
curl -fsSL https://cobin.io/porch-install.sh | sh
porch run   # prints its address and a one-time admin link
```

Or build it yourself, with Go and Node:

```sh
git clone https://github.com/cbluth/cbluth.github.io && cd cbluth.github.io
make build        # the whole site in one program: bin/porch
./bin/porch run
```

Open the admin link: it signs you in and opens the admin page, where you can
write your first post. For now your copy starts out as this site, posts
included.

### Your admin key

There are no passwords. The first `porch run` makes an Ed25519 key pair in
`~/.local/share/porch/admin.key`, and whoever holds that key is the site's
admin. The admin link is made from it: it works once, within 10 minutes. For a
new one, run `porch admin-link`.

The same key works from a terminal. porch signs each request with it, and the
site checks the signature against the public keys it knows:

```sh
export PORCH_URL=https://localhost:8080  # the address porch run printed
export PORCH_API_KEY=~/.local/share/porch/admin.key
porch api /whoami   # the site's answer: you're admin
porch files ls      # what you've uploaded
```

The first time, porch asks you to trust the site's own key. From then on,
every answer must be signed with it.

To sign in another browser, open `/#!/admin` there. It shows a code, which
`porch login CODE` approves with your key, and a QR code, which a phone that's
already signed in can scan.

To pair a key of your own, make one and add its public key to the site's
config, then restart `porch run`:

```sh
porch keygen -out ~/.config/porch/admin.key   # prints the public key
```

```yaml
# ~/.local/share/porch/config.yaml
api:
  public_keys:
    - "PUBLIC_KEY me"   # the printed key, then a name for it
```

porch looks for `~/.config/porch/admin.key` by default, so with that key you
don't need `PORCH_API_KEY`.

## How it works

### How it's built

- **The page** is a small Svelte app, built with Vite and published to GitHub
  Pages.
- **The server** is a small Go program, running on a small server. It proxies
  the page, caches it, and serves extra files such as these posts.
- **Posts** are Markdown files the server keeps under `/blog/`. The page
  fetches and renders them in your browser.

No database: posts are plain files.

```mermaid
flowchart LR
  you([Your browser]) --> server["The server<br/>(a small Go program)"]
  server --> files[("Uploaded files<br/>posts, music, images")]
  server --> cache["Page cache"]
  cache --> pages["GitHub Pages<br/>the built app"]
  you -. "if the server is away" .-> pages
```

### How the blog works

The blog is its own app inside the site, with its own addresses: the list is
`/#!/blog`, and each post is `/blog/<slug>/`, like this one at
`/blog/hello-world/`. Moving between them doesn't reload the page.

**Where posts come from.** There are two sources, merged into one list:

- **The repository.** The `blog/` folder is published with the page. The build
  writes its list, `blog/index.json`, so GitHub Pages can show the blog with no
  server at all.
- **Uploads.** Posts uploaded to the server go live at once, without a rebuild.
  An uploaded post replaces a repository post with the same name, and deleting
  the upload brings the repository version back.

**The list** reads both, puts the newest first and lets you search, sort and
filter by tag. Unlisted posts stay off it, but anyone with the link can still
read them.

**A post** is fetched as Markdown, `/blog/<slug>.md`, and rendered in your
browser by a small renderer of the site's own. It handles the Markdown below,
and nothing that could run code.

```mermaid
flowchart TB
  repo["blog/ in the repository"] -->|"make dist"| built["blog/index.json<br/>and a page per post"]
  editor["Admin editor"] -->|upload| uploads["Uploaded posts"]
  built --> list["/#!/blog<br/>the list"]
  uploads -->|"/api/blog"| list
  list --> post["/blog/slug/<br/>a post"]
  post -->|"fetch slug.md"| render["Rendered in your browser"]
```

**Link previews.** For each post the build also writes a page at
`/blog/<slug>/` with the post's title, summary and picture in its tags, so a
shared link shows a proper preview. For uploaded posts the server does the
same on the fly.

## Setup

### On your computer

`porch run`, from the quick start, needs nothing else:

- **One folder** holds everything: `~/.local/share/porch`, with the admin key,
  sign-ins, uploads and an optional `config.yaml`. `-data` picks another.
- **The address** is `https://localhost:8080`, or a free port when 8080 is
  taken. `-addr` picks another. It's HTTPS only, with a certificate porch makes
  for itself, so your browser warns about it once. The porch command trusts it
  without asking.
- **The admin link** works once, within 10 minutes. `porch admin-link` prints a
  new one.
- **`make install`**, after `make build`, puts `porch` on your PATH.

### On a public server

The high-level steps, on any machine with Docker and Go:

1. **Clone** the [repository](https://github.com/cbluth/cbluth.github.io).
2. **Make a key**: `make install` puts the `porch` tool on your PATH, then
   `porch keygen -out ~/.config/porch/admin.key` makes a key and prints its
   public half.
3. **Configure**: put that public key under `api.public_keys` in
   `.site/data/config.yaml`, and set `upstream` to your own static site.
4. **Connect a domain**: put it behind a tunnel or a reverse proxy with
   HTTPS.
5. **Start it**: `make up`. TLS certificates and the server key are made on
   first start.

The repository's Readme has the details.

## Posting

### 1. Write a post

A post is one file, `blog/my-post.md`. Its address is `/blog/my-post/`.
It can start with front matter, and every field is optional:

```yaml
---
title: My post            # default: the first "# " heading
date: 2026-12-01          # or 2026-12-01 18:30:05; default: the upload day
summary: One line         # default: the first paragraph
tags: linux, homelab
image: my-post.jpg        # the card's picture, from blog/
image_alt: What it shows
draft: true               # keeps it off the list
---
```

Without an `image`, the card uses the first image in the post, or a colored
tile with the title's first letter.

### 2. Format it

Headings, paragraphs, **bold**, *italic*, `inline code` and
[links](https://cobin.io). Lists, numbered or not:

1. One
2. Two
3. Three

> Quotes, for when someone else said it better.

Code blocks, colored when you name the language after the opening backticks
(`go`, `sh`, `yaml`, `json`, `js`/`ts` or `py`):

```go
package main

import "fmt"

func main() {
	fmt.Println("hello, world")
}
```

Diagrams, in a `mermaid` code block, like the ones above.

And images, with `![what it shows](picture.jpg)`. Raw HTML shows as plain
text, so a post can't run scripts.

### 3. Publish it

**In the browser.** Signed in, the admin page has a Markdown editor: a
toolbar, keyboard shortcuts, images pasted or dropped straight in and a
side-by-side preview. Each post then shows buttons to edit it, list or unlist
it, delete it or see its Markdown.

**From the terminal**, for a server on HTTPS, from the repository with an
admin key:

```sh
make blog ARGS=-n    # preview: what would be uploaded
make blog            # upload new and changed files in blog/
```

Or one file at a time: `porch put my-post.md /blog/`. Posts go live at once,
and no rebuild or restart is needed.

---

More soon.
