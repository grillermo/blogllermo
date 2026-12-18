# blogllermo phase 3, part 04/4: release and cutover — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use subagent-driven-development (recommended) or executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** blog.grillermo.com is served by the Go app on the macmini, with every old URL answering as before, Node kept running as an instant rollback until the user retires it; then Astro leaves the repo.

**Architecture:** blogllermo `v0.3.0` is published and required. On the macmini the app runs on `127.0.0.1:4331` (`./serve`, tmux session `blog_grillermo_com`, pane `web`) beside Node on `:4321`. A new Caddy block on `:4330` serves `/uploads/` from disk and proxies the rest to it. Switching is repointing the tunnel route from 4321 to 4330 (index D7); rollback is pointing it back.

**Tech Stack:** git, Go, bash (serve-in-place.sh), Caddy, the Cloudflare tunnel (cloudflare-routes skill), curl.

**Spec:** "Migrations → blog.grillermo.com → Cutover" and "Rollback". **Index:** `2026-12-17-phase3-00-index.md` (D7, D8, hazards 1–3). **Previous part:** `2026-12-17-phase3-03-import.md`.

---

## Prerequisites

- Parts 01–03 done: blogllermo on `phase3` and blog_grillermo_com on `blogllermo`, both green; the local import passes; the review and the editor walk-through are done.
- Read `~/c/agents-configs/reference/my-machines.md` (ssh conventions) and `~/c/agents-configs/reference/single-node-version.md` (Node on the macmini) before Tasks 19 and 20.
- Tasks 16, 18, 19 and 20 each need the user's go-ahead.

---

### Task 16: Publish blogllermo v0.3.0 and require it

**Ask the user first**: this pushes to GitHub, and a pushed tag can never move (the Go proxy and checksum database keep the first copy).

- [ ] **Step 1: Land the engine and tag it**

~~~bash
cd ~/c/blogllermo
git switch main
git merge --ff-only phase3
go vet ./... && go test ./...
git tag -a v0.3.0 -m "Date fields, list pages with a post's body, sitemap"
git push github main
git push github v0.3.0
git branch -d phase3
~~~

Tags must be annotated (`-a`): this machine's git config refuses lightweight tags.

- [ ] **Step 2: Require it in the blog**

~~~bash
cd ~/c/blog_grillermo_com
GOWORK=off go get github.com/grillermo/blogllermo@v0.3.0
GOWORK=off go mod tidy
GOWORK=off go vet ./... && GOWORK=off go test ./...
~~~

Expected: `ok` for every package against the published module. If `go get` cannot find v0.3.0 yet, wait a minute (the module proxy) and retry; if a pseudo-version got written, `git checkout go.mod go.sum` and retry.

- [ ] **Step 3: Require it in dev too**, so both blogs run the same engine (dev uses none of the additions; its golden output must not change):

~~~bash
cd ~/c/dev_grillermo_com
GOWORK=off go get github.com/grillermo/blogllermo@v0.3.0
GOWORK=off go mod tidy
GOWORK=off go vet ./... && GOWORK=off go test ./...
~~~

Expected: `ok  devgrillermo`. Commit only if green (dev is a production service; git-sync deploys `main`):

~~~bash
git add go.mod go.sum
git commit -m "Require blogllermo v0.3.0

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"
~~~

- [ ] **Step 4: Commit the blog's requirement**

~~~bash
cd ~/c/blog_grillermo_com
git add go.mod go.sum
git commit -m "Require blogllermo v0.3.0

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"
~~~

---

### Task 17: `serve` and `activate` for the Go app

The old `serve` builds Astro and runs Node in the foreground. The new one follows dev_grillermo_com's: build, refuse to start without a database, run in a tmux pane through `~/c/server/serve-in-place.sh`.

**Files (blog_grillermo_com, branch `blogllermo`):**
- Replace: `serve`
- Create: `activate`

- [ ] **Step 1: Write `serve`** (replacing the whole file):

~~~bash
#!/usr/bin/env bash
# (Re)start blog.grillermo.com in tmux session "blog_grillermo_com", pane "web",
# in place, and return. Run by ../server/after-reboot.sh at boot and by
# ./activate after git-sync lands new code. Caddy's :4330 block serves
# /uploads/ from disk and proxies the rest to it.
# Stop it with: tmux kill-session -t blog_grillermo_com
set -euo pipefail
APP_DIR="$(cd "$(dirname "$0")" && pwd)"
cd "$APP_DIR"
# shellcheck disable=SC2034 # read by serve-in-place.sh
SESSION=blog_grillermo_com
# shellcheck source=/dev/null
. "$HOME/c/server/serve-in-place.sh"
export PATH="/opt/homebrew/bin:/usr/local/go/bin:$PATH"
serve_require_clean_main
serve_load_env
PORT=4331

echo "==> go build"
go build -o blog .
if [ ! -f "${DB_PATH:-data/blog.db}" ]; then
	echo "ERROR: no database at ${DB_PATH:-data/blog.db}. Import the posts first: go run ./cmd/import-astro (data/ is not in git)." >&2
	exit 1
fi

serve_pane web "$PORT" "env ADDR=127.0.0.1:$PORT ./blog serve" /
serve_record_deploy
serve_attach
~~~

- [ ] **Step 2: Write `activate`**

~~~sh
#!/bin/sh
# Run by git-sync after it lands new commits here. Restart the service on the
# new code, but only on the machine where it already runs (the Mac mini).
# No login shell under git-sync, and tmux lives in Homebrew.
export PATH="/opt/homebrew/bin:/usr/local/bin:/usr/local/go/bin:$PATH"
tmux has-session -t "=blog_grillermo_com" 2>/dev/null || exit 0
exec "$(dirname "$0")/serve"
~~~

- [ ] **Step 3: Check them**

~~~bash
chmod +x serve activate
shellcheck serve activate
git diff --stat
~~~

Expected: shellcheck prints nothing. (They cannot run here: `serve_require_clean_main` refuses a branch other than `main`.)

- [ ] **Step 4: Commit**

~~~bash
git add serve activate
git commit -m "serve: build and run the Go app on :4331 instead of Astro and Node

activate restarts it after git-sync, as dev_grillermo_com's does.

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"
~~~

---

### Task 18: Caddy block and backups

**Ask the user first**: `~/c/server` runs every site on the macmini. Keep the Caddy change in one commit, so it is easy to revert. Nothing points at `:4330` yet, so this changes no live site.

**Files:** Modify: `~/c/server/Caddyfile`, `~/c/server/backup-sqlite.list`, `~/c/server/backup-files.list`

- [ ] **Step 1: The Caddy block.** In `~/c/server/Caddyfile`, add after the `:7080` block (the one ending `reverse_proxy localhost:7081`, then `}` and `}`):

~~~
# blog.grillermo.com — the Cloudflare tunnel points at :4330 (once switched from
# Node's :4321). Go app in ~/c/blog_grillermo_com on :4331 (tmux session
# blog_grillermo_com, pane web); git-sync runs ./activate to rebuild and restart it.
:4330 {
	encode zstd gzip

	@blocked {
		path_regexp \.(php|aspx|asp|jsp|cgi)$
		path /wp-admin* /wp-login.php /xmlrpc.php
	}
	# WordPress-era images (in git) and images uploaded in the editor, straight
	# from disk. Neither ever changes under its name: cache for good.
	handle_path /uploads/* {
		root * /Users/grillermo/c/blog_grillermo_com/uploads
		header Cache-Control "public, max-age=31536000, immutable"
		header X-Content-Type-Options nosniff
		file_server
	}

	handle {
		respond @blocked "Not Found" 404
		reverse_proxy localhost:4331
	}
}
~~~

- [ ] **Step 2: Backups.** The nightly backup must cover the blog's database (from now on the only copy of the posts once Astro is gone) and its uploads:

~~~bash
cd ~/c/server
printf '%s\n' 'blog_grillermo_com/data/blog.db' >> backup-sqlite.list
printf '%s\n' 'blog_grillermo_com/uploads      # WordPress-era images and images uploaded in blogllermo'"'"'s editor' >> backup-files.list
tail -2 backup-sqlite.list backup-files.list
~~~

Expected: each file ends with the new line. (A listed database that does not exist yet is skipped with a warning until Task 19 creates it.)

- [ ] **Step 3: Commit, the Caddy change on its own**

~~~bash
cd ~/c/server
git add Caddyfile
git commit -m "Caddy :4330 for blog.grillermo.com on blogllermo

Serves /uploads/ from disk and proxies the rest to the Go app on :4331.
Nothing points here until the tunnel is switched from Node's :4321.

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"
git add backup-sqlite.list backup-files.list
git commit -m "Back up blog.grillermo.com's database and uploads

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"
~~~

- [ ] **Step 4: Apply on the macmini.** Wait for git-sync to carry the commits (`command ssh macmini 'git -C ~/c/server log -2 --oneline'` shows both), then:

~~~bash
command ssh macmini 'cd ~/c/server && ./reload --check && ./reload'
~~~

Expected: a valid config and a graceful reload. If `--check` fails, nothing changed: fix the Caddyfile in a new commit and repeat.

- [ ] **Step 5: Verify**

~~~bash
command ssh macmini 'curl -s -o /dev/null -w "%{http_code} :4330 (no app yet)\n" http://127.0.0.1:4330/; curl -s -o /dev/null -w "%{http_code} dev\n" http://127.0.0.1:7080/'
~~~

Expected: `502 :4330 (no app yet)` (Caddy is answering; the app starts in Task 19) and `200 dev`.

---

### Task 19: Cutover

**Ask the user first** and agree on a moment. Visitors see no downtime: Node keeps serving until the tunnel switches, and switching back is one route change.

- [ ] **Step 1: Look at the macmini**

~~~bash
command ssh macmini 'cd ~/c/blog_grillermo_com && git status --short --branch && git log -1 --oneline && /opt/homebrew/bin/tmux list-panes -s -t blog_grillermo_com -F "#{pane_id} title=#{pane_title} cmd=#{pane_current_command}"'
~~~

Expected: `## main...github/main` with no changes (if a post was edited there since Task 5, commit and push it the same way, with the user's OK, before going on); one or more panes running `node`. **If a pane is already titled `web`, stop and ask**: `serve_pane web` would restart that pane, and Node may be in it.

- [ ] **Step 2: Merge and land**

~~~bash
cd ~/c/blog_grillermo_com
git switch main
git pull --ff-only github main
git merge --ff-only blogllermo
go vet ./... && go test ./...
git push github main
git branch -d blogllermo
~~~

If `merge --ff-only` fails because the macmini added commits, `git rebase main blogllermo` is not allowed (no history rewriting): merge `main` into `blogllermo` instead (`git switch blogllermo && git merge main`), rerun the tests, then repeat this step. Then wait for git-sync to land it (or pull by hand):

~~~bash
command ssh macmini 'cd ~/c/blog_grillermo_com && git pull --ff-only github main; git log -1 --oneline; test -x serve && test -x activate && echo scripts-ok'
~~~

Expected: the merge commit and `scripts-ok`. git-sync may already have run `./activate`: it stops at "no database" and changes nothing; Node keeps running.

- [ ] **Step 3: A fresh Astro build, away from the live one** (D8; Node serves `astro/dist`, which must not change):

~~~bash
command ssh macmini 'source ~/.nvm/nvm.sh && mkdir -p /tmp/bg-build && rsync -a --delete --exclude node_modules --exclude dist ~/c/blog_grillermo_com/astro/ /tmp/bg-build/astro/ && cd /tmp/bg-build/astro && pnpm install --frozen-lockfile && pnpm build 2>&1 | tail -3 && ls dist/blog | wc -l && ls ~/c/blog_grillermo_com/astro/src/content/blog | wc -l'
~~~

Expected: the build's closing lines without errors; the first count is the second plus one (`index.html`): `873` and `872` unless posts were added. If `pnpm install` complains about the lockfile or Node, stop and read it; do not install another Node (single-node-version rule).

- [ ] **Step 4: Import**

~~~bash
command ssh macmini 'cd ~/c/blog_grillermo_com && export PATH=/opt/homebrew/bin:$PATH && go run ./cmd/import-astro -dist /tmp/bg-build/astro/dist -db data/blog.db -report /tmp/bg-build/report.json'
~~~

Expected: `imported 872, failed 0` (the post count of Step 3). Any failure: stop. Nothing is live yet; fix it as in Task 13, Step 2, here, then rerun from Step 2.

- [ ] **Step 5: Credentials.** Ask the user to create `~/c/blog_grillermo_com/.env` on the macmini from `.env.example`, with `ADMIN_EMAIL` and `ADMIN_PASSWORD` (and optionally `SESSION_SECRET`). Never print the file. Check only that it is there:

~~~bash
command ssh macmini 'cd ~/c/blog_grillermo_com && test -s .env && echo env-present'
~~~

Expected: `env-present`.

- [ ] **Step 6: Start the app**

~~~bash
command ssh macmini 'cd ~/c/blog_grillermo_com && ./serve'
~~~

Expected: `==> go build`, then serve-in-place's lines about pane `web` on port 4331. Then:

~~~bash
command ssh macmini 'cd ~/c/blog_grillermo_com && f=$(cd uploads && ls 2020/07/* | head -1) && for u in http://127.0.0.1:4331/ http://127.0.0.1:4330/ http://127.0.0.1:4330/blog/ "http://127.0.0.1:4330/uploads/$f" http://127.0.0.1:4330/rss.xml http://127.0.0.1:4321/; do curl -s -o /dev/null -w "%{http_code} $u\n" "$u"; done'
~~~

Expected: six lines starting `200` (the last is Node, still up).

- [ ] **Step 7: Switch the tunnel.** Load the `cloudflare-routes` skill and follow it to change `blog.grillermo.com` from `http://localhost:4321` to `http://localhost:4330` on the macmini. Then check that the Go app answers (its pages link `style.css` with a version; Astro's inline their CSS):

~~~bash
curl -s https://blog.grillermo.com/ | grep -c '/style.css?v='
~~~

Expected: `1`. If it prints `0`, wait a minute (the tunnel reconnects) and retry.

- [ ] **Step 8: Every URL, publicly**

~~~bash
curl -s https://blog.grillermo.com/sitemap-0.xml | grep -o '<loc>[^<]*</loc>' | sed 's/<[^>]*>//g' > /tmp/bg-import/prod-urls.txt
wc -l < /tmp/bg-import/prod-urls.txt
xargs -P 8 -n 1 curl -s -o /dev/null -w '%{http_code} %{url_effective}\n' < /tmp/bg-import/prod-urls.txt | grep -v '^200 ' ; echo checked
for u in /1001 /blog/1001 /about/ /journal/ /blog /rss.xml /sitemap-index.xml /robots.txt /favicon.ico /nope-404 /wp-login.php; do curl -s -o /dev/null -w "%{http_code} $u %{redirect_url}\n" "https://blog.grillermo.com$u"; done
~~~

Expected: the URL count of Task 13 (`wc -l < /tmp/bg-import/our-urls.txt`); then only `checked`; then `301 /1001 https://blog.grillermo.com/blog/1001/`, `301 /blog/1001 …/blog/1001/`, `301 /about/ …/about`, `301 /journal/ …/journal`, `301 /blog …/blog/`, `200` for the feed, sitemap, robots and favicon, `404 /nope-404`, `404 /wp-login.php`.

- [ ] **Step 9: The admin.** Ask the user to sign in at https://blog.grillermo.com/authz and fix a typo in a post. Remind them: from now on posts are written here, not in `astro/src/content/blog`.

**Rollback** (any time until Task 20): with the cloudflare-routes skill, point `blog.grillermo.com` back to `http://localhost:4321`. Node never stopped. Posts edited in the Go app since are only in `data/blog.db`; tell the user which (`sqlite3 data/blog.db "SELECT slug FROM posts WHERE updated_at > '<cutover time>'"` on the macmini).

---

### Task 20: Retire Node and remove Astro

**Ask the user first**, and only after the Go app has served for as long as they want (the index suggests a few days). Past this task the rollback is gone: going back would mean restoring Astro from git history.

**Files (blog_grillermo_com, `main`):** delete `astro/`, `wordpress/`, `wordpress_backup.sql`, `migrate.js`, `GeoLite2-City_20260501/`, `node_modules/`, `package.json`, `package-lock.json`, `pnpm-lock.yaml`, `importer/`, `cmd/import-astro/`, `scripts/brook-snapshot.sh`; modify `.gitignore`, `go.mod`, `go.sum`.

- [ ] **Step 1: Stop Node.** Find its pane and stop it:

~~~bash
command ssh macmini '/opt/homebrew/bin/tmux list-panes -s -t blog_grillermo_com -F "#{pane_id} title=#{pane_title} cmd=#{pane_current_command}"'
~~~

Show the user the list; with their OK, kill the pane(s) running `node` (never `web`):

~~~bash
command ssh macmini '/opt/homebrew/bin/tmux list-panes -s -t blog_grillermo_com -F "#{pane_id} #{pane_current_command}" | awk "\$2 == \"node\" {print \$1}" | xargs -n 1 /opt/homebrew/bin/tmux kill-pane -t'
command ssh macmini 'lsof -nP -iTCP:4321 -sTCP:LISTEN || echo 4321-free; curl -s -o /dev/null -w "%{http_code}\n" http://127.0.0.1:4330/'
~~~

Expected: `4321-free` and `200`.

- [ ] **Step 2: Delete the old site from the repo**

~~~bash
cd ~/c/blog_grillermo_com
git switch main && git pull --ff-only github main
git rm -r -q astro wordpress wordpress_backup.sql migrate.js GeoLite2-City_20260501 node_modules package.json package-lock.json pnpm-lock.yaml importer cmd/import-astro scripts/brook-snapshot.sh
sed -i '/^\/import-report.json$/d' .gitignore
GOWORK=off go mod tidy
GOWORK=off go vet ./... && GOWORK=off go test ./...
git status --short | grep -v '^D ' 
~~~

Expected: tests `ok`; the last command lists only `M .gitignore`, `M go.mod`, `M go.sum`. (If `git rm` reports a path that does not exist, drop it from the command: the macmini commits of Task 5 may have moved the lockfiles.) The theme's templates still say they were frozen by `scripts/brook-snapshot.sh`; git history has it.

- [ ] **Step 3: Commit**

~~~bash
git add .gitignore go.mod go.sum
git commit -m "Remove the Astro site, WordPress leftovers and the importer

blog.grillermo.com runs on blogllermo; the posts live in data/blog.db.

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"
git push github main
~~~

- [ ] **Step 4: Clean up on the macmini** once git-sync has landed the commit (untracked build output the commit cannot remove):

~~~bash
command ssh macmini 'cd ~/c/blog_grillermo_com && git log -1 --oneline && git status --short --ignored | head -20'
~~~

Show the user what is left (expected: `astro/` with `dist/` and `node_modules/`, `node_modules/` at the top, `/tmp/bg-build`); with their OK:

~~~bash
command ssh macmini 'cd ~/c/blog_grillermo_com && /bin/rm -rf astro node_modules /tmp/bg-build && ls'
~~~

- [ ] **Step 5: The tunnel route** stays `http://localhost:4330`. Nothing else references 4321: `command ssh macmini 'grep -rn 4321 ~/c/server/Caddyfile ~/c/server/routes.yml || echo none'` prints `none`.

---

## Done when

- [ ] blogllermo `v0.3.0` is on GitHub; blog_grillermo_com and dev_grillermo_com require it and pass their tests against it.
- [ ] https://blog.grillermo.com is the Go app; every sitemap URL answers 200; old redirects answer 301 to the right place.
- [ ] The nightly backup lists the blog's database and uploads.
- [ ] The user has edited a post in the browser.
- [ ] (Task 20, later) Node stopped, Astro gone from the repo and the macmini.

## Notes for the coordinator

- **Production.** blog_grillermo_com becomes a production service at Task 19 (served from the Caddyfile): from then on, commit there only after its tests pass. `~/c/server` and dev_grillermo_com are production throughout.
- **Never `tmux kill-session -t blog_grillermo_com` before Task 20**: Node and the Go app share the session.
- **A hook refuses any command that would print `.env`.** Use `test -s` to check it exists; the user writes it.
- **`rm` is aliased to `trash-put`** here; use `command rm` or `/bin/rm`.
