# blogllermo phase 2, part 03/3: dev.grillermo gets tags and uploads; release v0.2.0 — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use subagent-driven-development (recommended) or executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** dev.grillermo's theme declares tags (picker for the admin, "Tagged …" line and `/tags/<tag>/` pages for visitors), blogllermo `v0.2.0` is published, Caddy serves dev's `/uploads/*`, and production runs the new build on its migrated database.

**Architecture:** dev builds against the local engine through a gitignored `go.work` while its branch `phase2` is worked on, then requires the published tag. Visitor pages of posts without tags stay byte-identical, which `scripts/compare-render.sh` proves before any CSS changes. The store migrates the production database to schema 2 by itself on start (two new tables, nothing rewritten).

**Tech Stack:** Go 1.27, go workspaces, bash, sqlite3, curl, Caddy (macmini, `~/c/server/Caddyfile`), the chrome-devtools CLI, ssh.

**Spec:** `~/c/blogllermo/docs/superpowers/specs/2026-12-16-blogllermo-design.md` ("Phases" 2, "Cutover" step 3's note on dev's `/uploads/*`, "Testing").
**Index:** `2026-12-17-phase2-00-index.md`. **Previous part:** `2026-12-17-phase2-02-editor-images.md`.

---

## Prerequisites

- ~/c/blogllermo on branch `phase2` with Tasks 1–10 committed, `go vet ./... && go test ./...` green.
- ~/c/dev_grillermo_com on `main` (= `4da2014` or later), clean, requiring `github.com/grillermo/blogllermo v0.1.0`, no `go.work` file.
- Before any ssh: read `~/c/agents-configs/reference/my-machines.md` (use `command ssh macmini`; `/opt/homebrew/bin` is not on the PATH over ssh).
- Tasks 14, 15 and 16 change things outside this machine (GitHub, Caddy, production). **Ask the user before each of them.**

~~~bash
cd ~/c/blogllermo && git branch --show-current && go test ./... >/dev/null && echo engine-ok
cd ~/c/dev_grillermo_com && git status --short --branch && grep blogllermo go.mod && ls go.work 2>/dev/null || echo no-go.work
~~~

Expected: `phase2`, `engine-ok`; `## main...github/main`, `github.com/grillermo/blogllermo v0.1.0`, `no-go.work`.

---

### Task 11: dev's theme declares tags

**Files (all in ~/c/dev_grillermo_com):**
- Modify: `theme/theme.yml`, `theme/templates/home.html`, `theme/templates/post.html`, `.gitignore`, `.env.example`, `README.md`
- Create: `theme/templates/_post-card.html`, `theme/templates/term.html`, `go.work` (gitignored, not committed)
- Test: `theme_test.go`

- [ ] **Step 1: Branch and workspace**

~~~bash
cd ~/c/dev_grillermo_com
git switch -c phase2
go work init . ../blogllermo
git status --short
~~~

Expected: no status lines (`go.work` and `go.work.sum` are in `.gitignore`). Until Task 14, never run `go mod tidy` here: it ignores `go.work` and would resolve the engine from the published v0.1.0.

- [ ] **Step 2: Write the failing test.** Append to `theme_test.go`:

~~~go
// Tags show as a "Tagged" line to visitors only when a post has some, as a
// picker for the admin, and each has a page of post cards.
func TestTags(t *testing.T) {
	sub, _ := fs.Sub(themeFS, "theme")
	th, err := theme.Load(sub)
	if err != nil {
		t.Fatal(err)
	}
	post := &store.Post{ID: 1, Slug: "hello", URL: "/hello/", PublishedAt: time.Date(2026, 12, 10, 12, 0, 0, 0, th.Loc),
		Fields:  map[string]string{"title": "Hello", "dek": "Dek"},
		TermsBy: map[string][]store.Term{"tags": {{Taxonomy: "tags", Slug: "agents", Name: "Agents"}}}}
	render := func(name string, p *theme.Page) string {
		var b bytes.Buffer
		if err := th.Render(&b, name, p); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	visitor := render("post", &theme.Page{Site: &th.Config.Site, Path: "/hello/", Post: post})
	if !strings.Contains(visitor, `<p class="post-tags">Tagged <span class="terms"><a href="/tags/agents/" rel="tag">Agents</a></span></p>`) {
		t.Fatalf("visitor:\n%s", visitor)
	}
	if admin := render("post", &theme.Page{Site: &th.Config.Site, Path: "/hello/", Admin: true, Post: post}); !strings.Contains(admin, `data-bl-term-picker="tags"`) {
		t.Fatalf("admin:\n%s", admin)
	}
	term := &store.Term{Taxonomy: "tags", Slug: "agents", Name: "Agents"}
	page := render("term", &theme.Page{Site: &th.Config.Site, Path: "/tags/agents/", Term: term, Posts: []*store.Post{post}})
	for _, want := range []string{"<title>Posts tagged Agents · dev.grillermo</title>", "<h1>Agents</h1>", `<li class="post-card">`, `<a href="/hello/">`} {
		if !strings.Contains(page, want) {
			t.Fatalf("term page lacks %q:\n%s", want, page)
		}
	}
	post.TermsBy = nil
	if strings.Contains(render("post", &theme.Page{Site: &th.Config.Site, Path: "/hello/", Post: post}), "post-tags") {
		t.Fatal("a post without tags shows a tags line")
	}
}
~~~

- [ ] **Step 3: Run it and see it fail**

Run: `go test ./...`
Expected: FAIL: `visitor:` followed by the page (no tags line yet).

- [ ] **Step 4: Declare tags.** In `theme/theme.yml`, under `fields:` after the `dek` line add `  tags: { type: taxonomy }`, and under `routes:` after `  post: /{slug}/` add:

~~~yaml
  taxonomy:
    tags: /tags/{term}/
~~~

- [ ] **Step 5: Share the post card.** Create `theme/templates/_post-card.html`. Its whitespace is chosen so the home page's bytes do not change: the card starts with a newline and four tabs, and ends at `</li>`.

~~~html
{{define "post-card"}}
				<li class="post-card">
					<a href="{{.URL}}">
						<time datetime="{{.PublishedAt.Format "2006-01-02"}}">{{.PublishedAt.Format "January 2, 2006"}}</time>
						<div class="body">
							<h2>{{.Field "title"}}{{if .Draft}} <span class="draft-badge">Draft</span>{{end}}</h2>
							<p>{{.Field "dek"}}</p>
							<span class="meta">{{.ReadingMin}} min read</span>
						</div>
					</a>
				</li>
{{- end}}
~~~

In `theme/templates/home.html`, replace everything from `				{{- range .Posts}}` to the matching `				{{- end}}` (the card markup between them included) with the single line:

~~~html
				{{- range .Posts}}{{template "post-card" .}}{{end}}
~~~

Create `theme/templates/term.html`:

~~~html
{{define "title"}}Posts tagged {{.Term.Name}} · dev.grillermo{{end}}
{{define "description"}}Posts on dev.grillermo tagged {{.Term.Name}}.{{end}}
{{define "main"}}		<main class="wrap">
			<section class="hero">
				<p class="eyebrow">Tag</p>
				<h1>{{.Term.Name}}</h1>
			</section>
			<ol class="posts" reversed>
				{{- range .Posts}}{{template "post-card" .}}{{end}}
			</ol>
		</main>
{{end}}
~~~

- [ ] **Step 6: Tags on the post.** In `theme/templates/post.html`, find the lines

~~~html
						<p class="meta"><span>By <a href="https://grillermo.com">Guillermo Siliceo Trueba</a></span><time datetime="{{.Post.PublishedAt.Format "2006-01-02"}}">{{.Post.PublishedAt.Format "January 2, 2006"}}</time><span>{{.Post.ReadingMin}} min read</span></p>
						{{- end}}
~~~

and add right after them (before `					</div>` and `				</header>`):

~~~html
						{{- if .Admin}}
						<div class="post-tags">{{template "bl/terms" (terms . "tags")}}{{template "bl/term-picker" (terms . "tags")}}</div>
						{{- else if .Post.Terms "tags"}}
						<p class="post-tags">Tagged {{template "bl/terms" (terms . "tags")}}</p>
						{{- end}}
~~~

Every line starts with `{{-`, so a visitor's page of a post without tags keeps its bytes.

- [ ] **Step 7: Uploads folder.** Append `/uploads/` to `.gitignore`. In `.env.example`, after the `# DB_PATH=data/blog.db` line add `# UPLOADS_DIR=uploads   # images uploaded in the editor; Caddy serves /uploads/* from here`. Append to `README.md`:

~~~
Posts can carry tags (`/tags/<tag>/` lists them). Images dropped or pasted into
the editor are saved under `uploads/YYYY/MM/` (gitignored). In production Caddy's
`:7080` block serves `/uploads/*` from that folder; keep it in backups along with
`data/blog.db`.
~~~

- [ ] **Step 8: Run the tests**

Run: `go vet ./... && go test ./...`
Expected: `ok  devgrillermo`.

- [ ] **Step 9: Commit (on `phase2`; `main` is what deploys)**

~~~bash
git add theme/ theme_test.go .gitignore .env.example README.md
git commit -m "Tags: a picker for the admin, a Tagged line and a page per tag

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"
~~~

---

### Task 12: Visitors see no change (byte comparison)

Compare the production build (`main`, v0.1.0) with this branch on copies of the production database. No post has tags yet and no CSS has changed, so every public URL must answer the same bytes.

- [ ] **Step 1: Copy the production database** (read-only on the macmini)

~~~bash
mkdir -p /tmp/bl-p2/old /tmp/bl-p2/new
command ssh macmini 'sqlite3 ~/c/dev_grillermo_com/data/blog.db ".backup /tmp/bl-p2-blog.db"'
command scp macmini:/tmp/bl-p2-blog.db /tmp/bl-p2/old/blog.db
command ssh macmini '/bin/rm /tmp/bl-p2-blog.db'
cp /tmp/bl-p2/old/blog.db /tmp/bl-p2/new/blog.db
sqlite3 /tmp/bl-p2/old/blog.db "PRAGMA user_version; SELECT count(*) FROM posts"
~~~

Expected: `1`, then the post count (2 on 2026-12-17).

- [ ] **Step 2: Build both**

~~~bash
cd ~/c/dev_grillermo_com
git worktree add /tmp/bl-p2/old-src main
(cd /tmp/bl-p2/old-src && GOWORK=off go build -o /tmp/bl-p2/old-blog .)
git worktree remove /tmp/bl-p2/old-src
go build -o /tmp/bl-p2/new-blog .
~~~

- [ ] **Step 3: Compare**

~~~bash
cd ~/c/dev_grillermo_com
scripts/compare-render.sh /tmp/bl-p2/old-blog /tmp/bl-p2/old/blog.db /tmp/bl-p2/new-blog /tmp/bl-p2/new/blog.db
sqlite3 /tmp/bl-p2/new/blog.db "PRAGMA user_version"
~~~

Expected: `N URLs compared`, no `DIFFERS:` lines, exit 0; then `2` (the new build migrated its copy). If a page differs, the diff shows where: fix the template's whitespace (usually a missing `{{-`), commit on `phase2`, rebuild `new-blog` and rerun.

---

### Task 13: Styles, then check the editor in a browser

**Files:** Modify: `~/c/dev_grillermo_com/theme/static/style.css`, `theme/static/admin.css`

- [ ] **Step 1: Styles.** Append to `theme/static/style.css`:

~~~css
/* Tags under a post's meta line, and images in posts (uploaded in the editor). */
.post-tags { margin: 1rem 0 0; font: 500 0.85rem/1.4 var(--font-mono); color: var(--ink-soft); }
.post-tags a { color: var(--accent); text-decoration: none; }
.post-tags a:hover { text-decoration: underline; }
.prose img { display: block; max-width: 100%; height: auto; margin: 2rem auto; border-radius: 4px; }
~~~

Append to `theme/static/admin.css`:

~~~css
/* The tag picker sits under the meta line, in the post header. */
.post-tags .terms:empty { display: none; }
.post-tags .bl-term-picker { margin-top: 0.5rem; }
~~~

- [ ] **Step 2: Commit**

~~~bash
cd ~/c/dev_grillermo_com
go test ./...
git add theme/static/style.css theme/static/admin.css
git commit -m "Style tags and images in posts

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"
~~~

- [ ] **Step 3: Read the chrome-devtools CLI instructions** (the chrome-devtools rule: the newest `skills/chrome-devtools-cli/SKILL.md` under the chrome-devtools-mcp plugin cache). Start Chrome with `chrome-devtools start --executablePath /usr/bin/chromium --headless --isolated` (it cannot find Chrome otherwise).

- [ ] **Step 4: Run A: the engine's test theme** (it has the `cover` image field and `tags`). From the REPL, start it with a short `.timeout()` so it moves to the background:

~~~bash
cd ~/c/dev_grillermo_com && go build -o blog . && mkdir -p /tmp/bl-p2/a
ADDR=127.0.0.1:7394 DB_PATH=/tmp/bl-p2/a/blog.db UPLOADS_DIR=/tmp/bl-p2/a/uploads THEME_DIR=$HOME/c/blogllermo/testdata/theme ADMIN_EMAIL=me@example.com ADMIN_PASSWORD=check BASE_URL=http://127.0.0.1:7394 ./blog serve -dev
~~~

To feed files to the page, evaluate this in it first. `blTestFile()` is a 1×1 PNG; `blTestFile('x.txt', 'text')` is text that claims to be a PNG.

~~~js
window.blTestFile = (name = 'dot.png', kind = 'png') => {
	const png = Uint8Array.from(atob('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=='), c => c.charCodeAt(0));
	const file = kind === 'png' ? new File([png], name, { type: 'image/png' }) : new File(['hello'], name, { type: 'image/png' });
	const dt = new DataTransfer();
	dt.items.add(file);
	return dt;
};
// drop:  document.querySelector('[data-bl-composer]').dispatchEvent(new DragEvent('drop', { dataTransfer: blTestFile(), bubbles: true, cancelable: true }))
// paste: document.querySelector('[data-bl-composer] textarea').dispatchEvent(new ClipboardEvent('paste', { clipboardData: blTestFile('pasted.png'), bubbles: true, cancelable: true }))
// field: { const i = document.querySelector('[data-bl-image-field] input[type=file]'); i.files = blTestFile().files; i.dispatchEvent(new Event('change')); }
~~~

Sign in at http://127.0.0.1:7394/authz and check, with a screenshot after each:

1. **+ New** opens a draft; give it a title.
2. Tags: type `Go` and press Enter: a chip appears, the `<span class="terms">` beside it shows a `Go` link, the toast says "Saved". Type `go` + Enter: no second chip. Add `Bases de datos`; reload: both chips are still there, in order.
3. Click × on `Go`: it goes. Empty input + Backspace removes the last chip. Re-add `Go`.
4. Create a second draft and focus its tag input: the suggestions (datalist) offer `Go` and `Bases de datos`.
5. Image field: run the "field" snippet: the preview shows the dot, the URL box holds `/uploads/YYYY/MM/dot-xxxxxx.png`, and `curl -sI` of that URL on :7394 answers 200 `image/png`. Type `https://placehold.co/600x200.png` in the URL box and press Enter: the preview changes. Click Remove: the preview hides.
6. Error path: run the "field" snippet with `blTestFile('x.txt', 'text')`: the box turns red and the toast says "Only JPEG, PNG, GIF, WebP and AVIF images can be uploaded."; then a real PNG clears the red.
7. Composer: the "drop" snippet inserts `![](/uploads/…)` in the textarea; the "paste" snippet inserts a second one as its own paragraph; **Add** renders both images in the post.
8. **Publish**; sign out (⋯ → Sign out): the post shows "Tags: Go, Bases de datos" with no editor markup, and `/tags/go/` lists it.

Stop the server.

- [ ] **Step 5: Run B: dev's theme on the migrated production copy**

~~~bash
cd ~/c/dev_grillermo_com
ADDR=127.0.0.1:7395 DB_PATH=/tmp/bl-p2/new/blog.db UPLOADS_DIR=/tmp/bl-p2/b-uploads ADMIN_EMAIL=me@example.com ADMIN_PASSWORD=check BASE_URL=http://127.0.0.1:7395 ./blog serve -dev
~~~

Check, with screenshots:

9. On a published post, signed in: the tag picker sits under the meta line in dev's colours (accent chips, not bl-base's defaults). Add `agents`: the line updates.
10. Signed out: "Tagged agents" in the header, in the mono meta style; `/tags/agents/` shows the post as a card like the home page's, titled "Posts tagged agents · dev.grillermo".
11. Signed in, the "drop" snippet then **Add** on a draft: the image sits inside the prose column, not wider.
12. The home page looks as before (Task 12 proved its bytes; this checks the new CSS did not disturb it).

Expected: every step as described. Fix anything that is not, committing on the branch that owns the file (engine fixes on blogllermo `phase2`, theme fixes on dev `phase2`; rerun Task 12 after any dev template change). Then stop the server and Chrome (`chrome-devtools stop`).

---

### Task 14: Publish blogllermo v0.2.0 and require it in dev

**Ask the user first**: this pushes to GitHub, and a pushed tag can never move (the Go proxy and checksum database keep the first copy).

- [ ] **Step 1: Land the engine and tag it**

~~~bash
cd ~/c/blogllermo
git switch main
git merge --ff-only phase2
go vet ./... && go test ./...
git tag -a v0.2.0 -m "Terms (categories, tags), image fields and uploads"
git push github main
git push github v0.2.0
git branch -d phase2
~~~

Tags must be annotated (`-a`): this machine's git config refuses lightweight tags.

- [ ] **Step 2: Require it in dev**

~~~bash
cd ~/c/dev_grillermo_com
GOWORK=off go get github.com/grillermo/blogllermo@v0.2.0
GOWORK=off go mod tidy
GOWORK=off go vet ./... && GOWORK=off go test ./...
~~~

Expected: `ok  devgrillermo` against the published module. If `go get` cannot find v0.2.0 yet, wait a minute (the module proxy) and retry; if a pseudo-version got written, `git checkout go.mod go.sum` and retry.

- [ ] **Step 3: Commit, in its own commit**

~~~bash
git add go.mod go.sum
git commit -m "Require blogllermo v0.2.0

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"
~~~

---

### Task 15: Caddy serves dev's /uploads/*

**Ask the user first**: `~/c/server/Caddyfile` runs every site on the macmini. Keep the change in one commit, so it is easy to revert.

**Files:** Modify: `~/c/server/Caddyfile` (the `:7080` block)

- [ ] **Step 1: Edit.** In the `:7080` block, replace these lines (after the `@blocked` matcher):

~~~
	respond @blocked "Not Found" 404

	reverse_proxy localhost:7081
~~~

with:

~~~
	# Images uploaded in the editor (blogllermo's /api/uploads), straight from
	# disk. Their names carry a random suffix and never change: cache for good.
	handle_path /uploads/* {
		root * /Users/grillermo/c/dev_grillermo_com/uploads
		header Cache-Control "public, max-age=31536000, immutable"
		header X-Content-Type-Options nosniff
		file_server
	}

	handle {
		respond @blocked "Not Found" 404
		reverse_proxy localhost:7081
	}
~~~

`respond` moves inside `handle` because Caddy runs `handle` blocks before `respond`: left outside, the catch-all `handle` would answer first and the block list would never apply.

- [ ] **Step 2: Commit**

~~~bash
cd ~/c/server
git add Caddyfile
git commit -m "Serve dev.grillermo.com's uploads from disk

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"
~~~

- [ ] **Step 3: Apply on the macmini.** Wait for git-sync to carry the commit (`command ssh macmini 'git -C ~/c/server log -1 --oneline'` shows it), then:

~~~bash
command ssh macmini 'mkdir -p ~/c/dev_grillermo_com/uploads && cd ~/c/server && ./reload --check && ./reload'
~~~

Expected: `./reload` reports a valid config and a graceful reload. If `--check` fails, nothing changed: fix the Caddyfile in a new commit and repeat.

- [ ] **Step 4: Verify**

~~~bash
command ssh macmini 'printf "\x89PNG\r\n\x1a\n" > ~/c/dev_grillermo_com/uploads/caddy-check.png'
curl -sI https://dev.grillermo.com/uploads/caddy-check.png | grep -i -E '^(HTTP|cache-control|content-type)'
curl -s -o /dev/null -w "%{http_code} /\n" https://dev.grillermo.com/
curl -s -o /dev/null -w "%{http_code} /wp-login.php\n" https://dev.grillermo.com/wp-login.php
command ssh macmini '/bin/rm ~/c/dev_grillermo_com/uploads/caddy-check.png'
~~~

Expected: `200`, `cache-control: public, max-age=31536000, immutable`, `content-type: image/png`; `200 /`; `404 /wp-login.php`.

---

### Task 16: Deploy dev.grillermo.com

**Ask the user first** and agree on a moment: the site is down for the few seconds `./serve` takes to restart.

- [ ] **Step 1: Back up the production database**

~~~bash
command ssh macmini 'cd ~/c/dev_grillermo_com && sqlite3 data/blog.db ".backup data/blog.db.pre-v0.2.0" && sqlite3 data/blog.db.pre-v0.2.0 "PRAGMA quick_check; PRAGMA user_version"'
~~~

Expected: `ok`, `1`.

- [ ] **Step 2: Merge into main**

~~~bash
cd ~/c/dev_grillermo_com
git rev-parse main   # note it: the rollback reverts everything after this commit
GOWORK=off go test ./...
git switch main
git merge --ff-only phase2
git branch -d phase2
~~~

- [ ] **Step 3: Let it land.** git-sync carries `main` to the macmini and runs `./activate`, which rebuilds through `./serve`. Check:

~~~bash
command ssh macmini 'cd ~/c/dev_grillermo_com && git log -1 --oneline && sqlite3 data/blog.db "PRAGMA user_version"'
~~~

Expected: the "Require blogllermo v0.2.0" commit, and `2` once the new build has started (the store migrates on open). If the version stays `1` for more than a few minutes, run `command ssh macmini 'cd ~/c/dev_grillermo_com && ./serve'` and read its output.

- [ ] **Step 4: Verify production**

~~~bash
for u in / /feed.xml /robots.txt /authz /style.css; do curl -s -o /dev/null -w "%{http_code} $u\n" "https://dev.grillermo.com$u"; done
sqlite3 /tmp/bl-p2/old/blog.db "SELECT slug FROM posts WHERE draft = 0" | while read -r s; do curl -s -o /dev/null -w "%{http_code} /$s/\n" "https://dev.grillermo.com/$s/"; done
~~~

Expected: every line `200`. Then ask the user to sign in at https://dev.grillermo.com/authz and, on a published post: add a tag (`/tags/<tag>/` then answers 200 signed out), drop an image into the composer (its `/uploads/…` URL answers with `cache-control: public, max-age=31536000, immutable`); then remove the tag and the image block. The uploaded test file stays on disk; delete it over ssh only if the user wants.

**Rollback.** v0.1.0 refuses a schema-2 database ("newer than the 1 this build knows"). To go back without losing edits made since: on the macmini, `sqlite3 data/blog.db "DROP TABLE post_terms; DROP TABLE terms; PRAGMA user_version = 1"`; here, `git revert --no-edit <main noted in Step 2>..HEAD` in dev, let it land, and `./serve` on the macmini. `data/blog.db.pre-v0.2.0` is the full backup if anything else is wrong.

---

## Done when

- [ ] dev: `GOWORK=off go vet ./... && GOWORK=off go test ./...` prints `ok  devgrillermo` against blogllermo `v0.2.0`; `main` holds the tags commits and "Require blogllermo v0.2.0".
- [ ] Task 12: `compare-render.sh` exits 0 with no `DIFFERS:` on a copy of production.
- [ ] Task 13: all 12 browser checks pass, each with a screenshot.
- [ ] blogllermo `main` and tag `v0.2.0` are on GitHub.
- [ ] Caddy answers `/uploads/*` on dev with the immutable cache header; `/wp-login.php` is still a 404.
- [ ] Production: schema version 2; every public URL 200; the user has added and removed a tag and an image.

## Notes for the coordinator

- **Production services.** dev_grillermo_com and ~/c/server (the Caddyfile) both run production. Work on `phase2` in dev; `main` changes only in Task 16, after the user agrees. The Caddyfile commit is checked by `./reload --check` before it is applied.
- **`rm` is aliased to `trash-put`** on this machine and fails on empty globs; use `command rm` or `/bin/rm`.
- **The `cd` here prints git status and log** (a shell hook): noise, not errors.
- **In REPL scripts, build SQL strings in JS first**; a `${path}` inside quotes of your own in a sqlite3 command breaks.
- **Uploads are not backed up.** `~/c/server/backup-databases` copies databases only. See the index's open questions.
