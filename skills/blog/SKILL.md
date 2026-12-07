---
name: blog
description: |
   Write or edit a post for the cobin.io blog.
   Use when asked to draft, write, revise or publish a blog post.
---

# Blog

Posts are Markdown files in `blog/<slug>.md`. A post's address is `/blog/<slug>/`.
The slug is the filename: letters, digits, `.`, `-`, `_`.

## Steps

1. **Topic and reader:** agree on what the post is about and who it's for.
2. **Outline:** propose headings and the main points before writing.
3. **Draft:** write the post in the voice in [references/voice.md](references/voice.md). Keep
   the author's own wording; propose changes to it rather than making them.
4. **Front matter:** add it at the top (format below).
5. **Check:** reread against the checklist below.
6. **Hand over:** save to `blog/<slug>.md`, or `draft: true` while in progress. Publishing is
   the user's step (`make add-commit-publish`, or upload in Admin → Write).

## Front matter

Every field is optional.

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

## Checklist

- The title says what the post is about.
- The first paragraph tells the reader what they'll get.
- Headings let a skimmer follow the post.
- Commands and code are in fenced blocks and run as written.
- Images live in `blog/` and have `image_alt`.

## Example

`blog/hello-world.md`
