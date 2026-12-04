# the site's addresses: built into site as defaults, used by the targets below; override per host
SITE_HOST ?= cobin.io
SITE_URL ?= https://$(SITE_HOST)
UPSTREAM ?= https://cbluth.github.io

.PHONY: all dist webapp build release serve clean api install run-api dev test up down logs purge purge-origin purge-when-live git-commit git-add-commit add-commit-publish publish blog music-pull pull prune

all: dist

# build web/ (Vite + Svelte, an npm workspace) into dist/ for Pages, with blog/ and
# its post list (blog/index.json)
node_modules: package-lock.json
	npm ci
	@touch node_modules
dist: node_modules
	npm run build
	mkdir -p dist/blog
	cp -R blog/. dist/blog/
	go run ./cmd/porch blog-index blog > dist/blog/index.json
	go run ./cmd/porch blog-pages -shell dist/blog/index.html blog dist/blog
	if [ -d music ]; then cp -R music/. dist/music/; fi
	touch dist/.nojekyll
	git rev-parse HEAD > dist/version.txt

# the built site on http://localhost:4173 (API proxied to $(DEV_API_PORT): run make dev's API alongside)
serve: dist
	DEV_API=https://localhost:$(DEV_API_PORT) npm run preview

# Go API (cmd/porch), runs on the NUC behind a tunnel
VERSION ?= $(shell git describe --always --dirty 2>/dev/null || echo dev)
PKG := cobin.io/pkg
LDFLAGS = -X main.version=$(VERSION) -X $(PKG)/cmd.DefaultURL=$(SITE_URL) -X $(PKG)/config.DefaultUpstream=$(UPSTREAM)
SITE_RUN = go run -ldflags "$(LDFLAGS)" ./cmd/porch
api:
	CGO_ENABLED=0 go build -trimpath -ldflags "-s -w $(LDFLAGS)" -o bin/porch ./cmd/porch

# dist/ as the web app built into porch (pkg/webapp). The copied music isn't: it's this site's.
webapp: dist
	rm -rf pkg/webapp/dist && mkdir -p pkg/webapp/dist && cp -R dist/. pkg/webapp/dist/
	find pkg/webapp/dist/music -maxdepth 1 -regextype posix-extended -regex '.*/[0-9a-f]{16}' -exec rm -rf {} +
	rm -f pkg/webapp/dist/music/index.json && touch pkg/webapp/dist/.gitkeep

# porch with the web app built in, for your own site: make build, then ./bin/porch run.
build: webapp
	CGO_ENABLED=0 go build -trimpath -ldflags "-s -w $(LDFLAGS)" -o bin/porch ./cmd/porch
	@echo "built bin/porch with the web app; run it: ./bin/porch run"

# make build's porch for each platform, into release/: porch-OS-ARCH.gz and SHA256SUMS, for a
# GitHub release (.github/workflows/release.yml), which web/public/porch-install.sh installs from.
#   make release VERSION=v0.1.0
PLATFORMS ?= linux/amd64 linux/arm64 darwin/amd64 darwin/arm64
release: webapp
	rm -rf release && mkdir release
	@for p in $(PLATFORMS); do os=$${p%/*}; arch=$${p#*/}; echo "porch-$$os-$$arch ($(VERSION))"; \
	  CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags "-s -w $(LDFLAGS)" \
	    -o release/porch-$$os-$$arch ./cmd/porch || exit 1; \
	  gzip -9n release/porch-$$os-$$arch; \
	done
	cd release && sha256sum *.gz > SHA256SUMS
	@ls -lh release

# porch on your PATH (the client: porch api, porch files, ...), with go install: into
# $GOBIN (go env GOBIN; ~/go/bin by default), or PREFIX/bin with make install PREFIX=~/.local
install:
	$(if $(PREFIX),GOBIN=$(PREFIX)/bin )CGO_ENABLED=0 go install -trimpath -ldflags "-s -w $(LDFLAGS)" ./cmd/...
	@d="$(PREFIX)"; d=$${d:+$$d/bin}; d=$${d:-$$(go env GOBIN)}; d=$${d:-$$(go env GOPATH)/bin}; \
	 echo "installed $$d/porch ($(VERSION), default URL $(SITE_URL))"

# defaults, plus DEV_KEY (if present) may sign requests, as admin
DEV_KEY ?= $(firstword $(wildcard $(HOME)/.config/porch/dev.key $(HOME)/.config/site/dev.key) $(HOME)/.config/porch/dev.key)
DEV_KEYS = $$(test -f $(DEV_KEY) && go run ./cmd/porch pubkey -key $(DEV_KEY))
run-api:
	API_PUBLIC_KEYS="$(DEV_KEYS)" $(SITE_RUN)

# web/ with hot reload on http://localhost:5173, /api and /blog/ proxied to a dev API on
# https://localhost:$(DEV_API_PORT) (not 8080: that's the compose site). Ctrl+C stops both.
DEV_API_PORT ?= 8081
dev: node_modules api
	@ADDR=127.0.0.1:$(DEV_API_PORT) API_PUBLIC_KEYS="$(DEV_KEYS)" bin/porch & \
	trap 'kill $$! 2>/dev/null' EXIT INT TERM; \
	DEV_API=https://localhost:$(DEV_API_PORT) npm run dev

test: node_modules
	go vet ./...
	go test ./...
	npm run check
	npm test

# compose inputs (see compose.yaml); override per host, e.g. in local.mk (gitignored):
#   SITE_DIR = /srv/example.com   (data/, and the host's own compose.yaml and purge.env)
-include local.mk
SITE_DIR ?= .site
export SITE_DIR SITE_HOST SITE_URL VERSION  # UPSTREAM only for compose's build: site reads it as an override
export SITE_UID := $(shell id -u)
export SITE_GID := $(shell id -g)

# compose.yaml (the site), plus $(SITE_DIR)/compose.yaml if there is one: what this host puts
# in front of it (a tunnel, a proxy), kept out of the repo
COMPOSE = docker compose -f compose.yaml $(if $(wildcard $(SITE_DIR)/compose.yaml),-f $(SITE_DIR)/compose.yaml)

# the site (and the host's own services) via compose (site fills $(SITE_DIR)/data on first start)
up:
	@test -f $(SITE_DIR)/data/config.yaml || { echo 'missing $(SITE_DIR)/data/config.yaml (see Readme: Run)'; exit 1; }
	@mkdir -p -m 700 $(SITE_DIR)/data/tls
	UPSTREAM=$(UPSTREAM) $(COMPOSE) up -d --build --remove-orphans

down:
	$(COMPOSE) down

logs:
	$(COMPOSE) logs -f

clean:
	rm -rf dist bin

# purge the CDN in front of the site, if any: POST PURGE_BODY to PURGE_URL with the bearer
# PURGE_TOKEN (env, or PURGE_URL and PURGE_BODY from $(SITE_DIR)/purge.env)
purge:
	@set -a; [ -f $(SITE_DIR)/purge.env ] && . $(SITE_DIR)/purge.env; set +a; \
	 test -n "$$PURGE_URL" -a -n "$$PURGE_TOKEN" || { echo 'set PURGE_URL and PURGE_TOKEN (or PURGE_URL in $(SITE_DIR)/purge.env)'; exit 1; }; \
	 curl -fsS -X POST "$$PURGE_URL" -H "Authorization: Bearer $$PURGE_TOKEN" -H 'Content-Type: application/json' \
	   --data "$${PURGE_BODY:-{\"purge_everything\":true}}" && echo

# upload new/changed posts in blog/ to /blog/ (ARGS=-n: dry run, ARGS=-delete: also
# remove posts not in blog/); blog/Readme.md is the list's intro. Uses your admin key.
# copy cobin.io's converted tracks (never the originals) into music/, for GitHub Pages
# (make dist puts them in dist/music/); then commit and publish
music-pull:
	go run ./cmd/porch music-pull music

blog:
	$(SITE_RUN) files sync $(ARGS) blog /blog

# the overlay into git, so it only holds what's new since the last sync: tracks into music/,
# posts into blog/ (not drafts), the rest into web/public/ (ARGS=-n: dry run). Then commit,
# make publish, and make prune. cv.pdf stays out of git (.gitignore).
pull: music-pull
	$(SITE_RUN) files pull $(ARGS) /blog blog
	$(SITE_RUN) files pull $(ARGS) -x blog -x music -x cv.pdf / web/public

# after make pull and publish: wait until GitHub Pages serves origin/main, then delete each
# overlay file it serves byte for byte (ARGS=-n: dry run). Tracks keep their meta.json and
# cover.jpg in the overlay (listed and edited there); their audio is served from Pages.
prune:
	@sha=$$(git rev-parse origin/main); for i in $$(seq 60); do \
	  [ "$$(curl -fsS "$(UPSTREAM)/version.txt" 2>/dev/null)" = "$$sha" ] && break; \
	  [ $$i = 60 ] && { echo "GitHub Pages still not serving $$sha after 5 min"; exit 1; }; \
	  sleep 5; \
	done; echo "live: $$sha"
	$(SITE_RUN) files prune $(ARGS)

# empty the site's in-memory cache (signed with $SITE_API_KEY, else your admin key)
purge-origin:
	@SITE_URL=$(SITE_URL) $(SITE_RUN) api -X POST /cache/purge

# wait until GitHub Pages serves commit SHA, then purge the origin cache, then the CDN's
# (used by CI; each step is skipped without SITE_API_KEY / PURGE_TOKEN)
purge-when-live:
	@test -n "$$PURGE_TOKEN$$SITE_API_KEY" || { echo 'PURGE_TOKEN and SITE_API_KEY not set; skipping purge'; exit 0; }; \
	for i in $$(seq 60); do \
	  live=$$(curl -fsS "$(UPSTREAM)/version.txt" 2>/dev/null); \
	  [ "$$live" = "$(SHA)" ] && break; \
	  [ $$i = 60 ] && { echo "GitHub Pages still not serving $(SHA) after 5 min"; exit 1; }; \
	  sleep 5; \
	done; echo "live: $(SHA)"; \
	if [ -n "$$SITE_API_KEY" ]; then $(MAKE) --no-print-directory purge-origin || exit 1; fi; \
	if [ -n "$$PURGE_TOKEN" ]; then $(MAKE) --no-print-directory purge; fi

# ── git: full history stays local; GitHub's main is one commit holding the current tree ──

# commit staged changes (a new local commit; history is kept): make git-commit MSG="..."
git-commit:
	@test -n "$$MSG" || { echo 'usage: make git-commit MSG="message"'; exit 1; }
	git commit -m "$$MSG"

# stage everything and commit: make git-add-commit MSG="..."
git-add-commit:
	@test -n "$$MSG" || { echo 'usage: make git-add-commit MSG="message"'; exit 1; }
	git add -A
	@$(MAKE) --no-print-directory git-commit

# stage all, commit locally, publish: make add-commit-publish MSG="..."
# (MSG is the local commit's; GitHub's main is always "cbluth", as with publish)
add-commit-publish:
	@test -n "$$MSG" || { echo 'usage: make add-commit-publish MSG="message"'; exit 1; }
	@$(MAKE) --no-print-directory git-add-commit
	@MSG= $(MAKE) --no-print-directory publish

# GitHub's main := its newest KEEP commits, with local HEAD's tree on top (scripts/publish.sh;
# local history, branches and tags never leave this machine). Each push makes a release, v0.1.N
# (.github/workflows/release.yml), which keeps the newest KEEP releases too.
#   make publish   (the message is always "cbluth"; MSG only names the local commit)
KEEP ?= 3
publish:
	@sh scripts/publish.sh $(KEEP)
