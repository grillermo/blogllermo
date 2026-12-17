# blogllermo phase 2, part 02/3: the term picker, image fields and uploads — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use subagent-driven-development (recommended) or executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The admin picks a post's terms with chips and autocomplete; theme fields of type `image` take an upload or a URL; `POST /api/uploads` stores images under `uploads/YYYY/MM/`; images dropped or pasted into the composer are uploaded and inserted as `![](/uploads/…)`.

**Architecture:** blogllermo.js gains three controllers that work only through `data-bl-*` attributes the theme's controls render (part 01's `bl/term-picker`, this part's `bl/image-field`) and the `[data-bl-composer]` form. Uploads are files only: sniffed, renamed, written once (`O_EXCL`), served by the Go app at `/uploads/` with an immutable cache header (Caddy serves the same folder in production, part 03).

**Tech Stack:** Go 1.27 (net/http multipart, `os.OpenRoot`), vanilla JS, CSS.

**Spec:** `docs/superpowers/specs/2026-12-16-blogllermo-design.md` ("blogllermo.js", "Storage" uploads, "Editing API").
**Index:** `2026-12-17-phase2-00-index.md`. **Previous part:** `2026-12-17-phase2-01-terms-engine.md`. **Next part:** `2026-12-17-phase2-03-dev-release.md`.

---

## Prerequisites

Part 01 done: ~/c/blogllermo on branch `phase2` with Tasks 1–5 committed, tests green.

~~~bash
cd ~/c/blogllermo && git branch --show-current && git status --short && go test ./... && grep -c 'data-bl-term-picker' theme/controls.html
~~~

Expected: `phase2`, no status lines, `ok` lines, `1`.

## Files

| File | Change |
|---|---|
| `assets/blogllermo.js` | term picker; `api` sends FormData; `upload`; image fields; composer drop/paste |
| `assets/bl-base.css` | picker and image-field layout |
| `theme/config.go`, `theme/theme.go`, `theme/controls.html` | type `image`, `site.upload_max_mb`, `bl/image-field` |
| `web/api.go` | image field values checked |
| `web/uploads.go` (new) | `POST /api/uploads`, `GET /uploads/…` |
| `web/server.go` | `Options.UploadsDir`, routes |
| `blogllermo.go`, `README.md` | `UPLOADS_DIR`; theme docs for terms and images |
| `testdata/theme/…` | `cover` image field, `upload_max_mb: 1` |

---

### Task 6: The term picker in blogllermo.js

No automated JS tests exist (the spec runs blogllermo.js checks by hand in a browser: part 03, Task 13). This task checks syntax with `node --check` and the served file with a Go test.

**Files:**
- Modify: `assets/blogllermo.js`, `assets/bl-base.css`
- Test: `web/web_test.go` (`TestStaticFiles`)

- [ ] **Step 1: Write the failing test.** In `web/web_test.go` `TestStaticFiles`, change the last check's condition from `!strings.Contains(body, "bl:block-saved")` to:

~~~go
!strings.Contains(body, "bl:block-saved") || !strings.Contains(body, "[data-bl-term-picker]")
~~~

- [ ] **Step 2: Run it and see it fail**

Run: `go test ./web/ -run TestStaticFiles`
Expected: FAIL with `/_bl/blogllermo.js?v=…: 200`.

- [ ] **Step 3: Document the event.** In `assets/blogllermo.js`, in the header comment, after the line `//   bl:field-saved     {name, value, post}` add:

~~~js
//   bl:terms-saved     {taxonomy, terms, post}    terms: [{name, slug, url}]
~~~

- [ ] **Step 4: Add the picker.** In `assets/blogllermo.js`, insert right before the line `	// "+ New": create a draft and open it.`:

~~~js
	// Term pickers: a post's terms as chips, plus an input that suggests
	// existing terms. Every change saves the whole list; the answer redraws
	// the theme's bl/terms wherever it shows this taxonomy.
	for (const picker of postId ? document.querySelectorAll('[data-bl-term-picker]') : []) {
		const taxonomy = picker.dataset.blTermPicker;
		const chips = picker.querySelector('[data-bl-term-chips]');
		const input = picker.querySelector('input');
		const options = picker.querySelector('datalist');
		const chipTpl = picker.querySelector('template');
		const names = () => [...chips.querySelectorAll('[data-bl-term]')].map(li => li.dataset.blTerm);
		const drawChips = list => chips.replaceChildren(...list.map(name => {
			const li = chipTpl.content.firstElementChild.cloneNode(true);
			li.dataset.blTerm = name;
			li.querySelector('[data-bl-term-name]').textContent = name;
			li.querySelector('[data-bl-term-remove]')?.setAttribute('aria-label', 'Remove ' + name);
			return li;
		}));

		// save resolves true once the list is stored.
		const save = list => track((async () => {
			if (picker.classList.contains('bl-is-saving')) return false;
			picker.classList.add('bl-is-saving');
			picker.classList.remove('bl-has-error');
			const r = await api('PUT', '/api/posts/' + postId + '/terms/' + encodeURIComponent(taxonomy), { names: list });
			picker.classList.remove('bl-is-saving');
			if (!r.ok) {
				picker.classList.add('bl-has-error');
				fail(r.data.error || 'Could not save that.', picker);
				return false;
			}
			drawChips(r.data.terms.map(t => t.name));
			for (const el of document.querySelectorAll('[data-bl-terms="' + CSS.escape(taxonomy) + '"]')) {
				const tpl = document.createElement('template');
				tpl.innerHTML = r.data.html;
				el.replaceWith(tpl.content);
			}
			emit('terms-saved', { taxonomy, terms: r.data.terms, post: r.data.post });
			toast('Saved');
			return true;
		})());

		const add = async () => {
			const name = input.value.replace(/,/g, ' ').replace(/\s+/g, ' ').trim();
			if (!name) return;
			const have = names();
			if (have.some(n => n.toLowerCase() === name.toLowerCase())) {
				input.value = '';
				return;
			}
			if (await save([...have, name])) input.value = ''; // on failure the text stays, to retry
		};

		let asked = null, timer = 0;
		const suggest = async () => {
			const q = input.value.trim();
			if (q === asked) return;
			asked = q;
			const r = await api('GET', '/api/terms/' + encodeURIComponent(taxonomy) + '?q=' + encodeURIComponent(q));
			if (!r.ok || asked !== q) return;
			const have = new Set(names().map(n => n.toLowerCase()));
			options.replaceChildren(...r.data.terms.filter(t => !have.has(t.name.toLowerCase())).map(t => new Option(t.name)));
		};

		input.addEventListener('focus', suggest);
		input.addEventListener('input', e => {
			// Choosing a suggestion fills the input in one go: add it at once.
			if ((!e.inputType || e.inputType === 'insertReplacementText') && [...options.options].some(o => o.value === input.value)) {
				add();
				return;
			}
			clearTimeout(timer);
			timer = setTimeout(suggest, 150);
		});
		input.addEventListener('keydown', e => {
			if (e.key === 'Enter' || e.key === ',') {
				e.preventDefault();
				add();
			} else if (e.key === 'Backspace' && input.value === '' && names().length) {
				save(names().slice(0, -1));
			} else if (e.key === 'Escape') {
				input.value = '';
			}
		});
		picker.addEventListener('click', e => {
			const btn = e.target.closest('[data-bl-term-remove]');
			if (!btn) return;
			const name = btn.closest('[data-bl-term]').dataset.blTerm;
			save(names().filter(n => n !== name));
		});
	}

~~~

- [ ] **Step 5: Warn before leaving with a typed term.** Replace the `beforeunload` listener at the end of `assets/blogllermo.js` with:

~~~js
	addEventListener('beforeunload', e => {
		const pending = document.querySelector('.bl-is-editing, .bl-md-editor') ||
			composer?.querySelector('textarea').value.trim() ||
			[...document.querySelectorAll('[data-bl-term-picker] input')].some(i => i.value.trim());
		if (pending) e.preventDefault();
	});
~~~

- [ ] **Step 6: Style it.** Append to `assets/bl-base.css`:

~~~css
.bl-term-picker { display: flex; flex-wrap: wrap; align-items: center; gap: 0.4rem; margin-top: 0.6rem; font: 500 0.85rem/1 var(--bl-font-ui); }
.bl-term-picker.bl-is-saving { opacity: 0.55; }
.bl-term-chips { display: contents; list-style: none; margin: 0; padding: 0; }
.bl-term-chip { display: inline-flex; align-items: center; gap: 0.3rem; padding: 0.3rem 0.4rem 0.3rem 0.7rem; color: var(--bl-fg); background: var(--bl-accent-soft); border-radius: 999px; }
.bl-term-chip button { cursor: pointer; padding: 0 0.25rem; font: inherit; color: var(--bl-muted); background: none; border: 0; border-radius: 999px; }
.bl-term-chip button:hover { color: var(--bl-error); }
.bl-term-picker input {
	flex: 1 0 8rem; min-width: 8rem; padding: 0.35rem 0.7rem; font: inherit; color: var(--bl-fg);
	background: var(--bl-bg); border: 1px dashed var(--bl-rule); border-radius: 999px; outline: none;
}
.bl-term-picker input:focus { border-style: solid; border-color: var(--bl-accent); }
.bl-term-picker.bl-has-error input { border-color: var(--bl-error); }
~~~

- [ ] **Step 7: Check syntax and run the tests**

Run: `node --check assets/blogllermo.js && go test ./...`
Expected: no output from node, then `ok` for every package.

- [ ] **Step 8: Commit**

~~~bash
git add assets/ web/web_test.go
git commit -m "Editor: term picker with chips and suggestions

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"
~~~

---

### Task 7: Image fields

A field of type `image` holds a URL: an upload (`/uploads/…`), an `http(s)` URL, or nothing. Its control `bl/image-field` (admin only) shows a preview, an upload button, a URL box and Remove. Visitors see whatever the theme draws from `.Post.Field "cover"`.

**Files:**
- Modify: `theme/config.go` (`fieldTypes`), `theme/controls.html`, `web/api.go` (`putField`)
- Modify: `testdata/theme/theme.yml`, `testdata/theme/templates/post.html`
- Test: `theme/theme_test.go`, `web/uploads_test.go` (new)

- [ ] **Step 1: Give the test theme an image field.** In `testdata/theme/theme.yml`, under `fields:` add `  cover: { type: image }`. In `testdata/theme/templates/post.html`, right after the `<h1{{editable . "title"}}…</h1>` line add:

~~~html
				{{- if .Admin}}
				{{template "bl/image-field" (field . "cover")}}
				{{- else with .Post.Field "cover"}}
				<img class="cover" src="{{.}}" alt="" />
				{{- end}}
~~~

- [ ] **Step 2: Write the failing tests.** Append to `theme/theme_test.go`:

~~~go
func TestImageFieldControl(t *testing.T) {
	th, err := Load(testTheme(t))
	if err != nil {
		t.Fatal(err)
	}
	post := &store.Post{ID: 3, Slug: "hello", PublishedAt: time.Now(), Fields: map[string]string{"title": "Hello", "cover": "/uploads/2026/12/sea-1b2c3d.png"}}
	render := func(admin bool) string {
		var b bytes.Buffer
		if err := th.Render(&b, "post", &Page{Site: &th.Config.Site, Path: "/hello/", Admin: admin, Post: post}); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	if v := render(false); !strings.Contains(v, `<img class="cover" src="/uploads/2026/12/sea-1b2c3d.png" alt="" />`) || strings.Contains(v, "bl-") {
		t.Fatalf("visitor:\n%s", v)
	}
	admin := render(true)
	for _, want := range []string{`data-bl-image-field="cover"`, `src="/uploads/2026/12/sea-1b2c3d.png"`, `value="/uploads/2026/12/sea-1b2c3d.png"`, "Replace<input"} {
		if !strings.Contains(admin, want) {
			t.Fatalf("admin page lacks %q:\n%s", want, admin)
		}
	}
	post.Fields["cover"] = ""
	if admin := render(true); !strings.Contains(admin, "+ cover<input") {
		t.Fatalf("empty image field:\n%s", admin)
	}
	if strings.Contains(render(false), "<img") {
		t.Fatal("visitor sees an empty image")
	}
}
~~~

Create `web/uploads_test.go`:

~~~go
package web

import (
	"net/http"
	"testing"
)

func TestImageFieldValues(t *testing.T) {
	ts, st := testServer(t)
	c := signIn(t, ts)
	for value, want := range map[string]int{
		"/uploads/2026/12/a-1b2c3d.png":   http.StatusOK,
		"https://example.org/a.png":       http.StatusOK,
		"":                                http.StatusOK,
		"javascript:alert(1)":             http.StatusUnprocessableEntity,
		"/etc/passwd":                     http.StatusUnprocessableEntity,
		"/uploads/../t.db":                http.StatusUnprocessableEntity,
		"ftp://example.org/a.png":         http.StatusUnprocessableEntity,
	} {
		if code, _ := send(t, c, "PUT", ts.URL+"/api/posts/1/fields/cover", `{"value":"`+value+`"}`); code != want {
			t.Errorf("%q: %d, want %d", value, code, want)
		}
	}
	// A refused value leaves the field as it was.
	send(t, c, "PUT", ts.URL+"/api/posts/1/fields/cover", `{"value":"https://example.org/b.png"}`)
	send(t, c, "PUT", ts.URL+"/api/posts/1/fields/cover", `{"value":"javascript:alert(1)"}`)
	if p, _ := st.PostBySlug("hello"); p.Field("cover") != "https://example.org/b.png" {
		t.Fatalf("cover %q", p.Field("cover"))
	}
}
~~~

- [ ] **Step 3: Run them and see them fail**

Run: `go test ./theme/ ./web/`
Expected: FAIL: the theme fails to load with `field "cover": type "image" is not one of text, longtext, taxonomy`.

- [ ] **Step 4: Implement.** In `theme/config.go`:

~~~go
// fieldTypes are the field types, in the order error messages list them.
var fieldTypes = []string{"text", "longtext", "image", "taxonomy"}
~~~

and `Field.Type`'s comment becomes `// text, longtext, image or taxonomy`.

Append to `theme/controls.html`:

~~~html
{{/* bl/image-field edits a field of type image: preview, upload, URL, remove. */}}
{{define "bl/image-field"}}{{if .Page.Admin}}
<div class="bl-image-field" data-bl-image-field="{{.Name}}">
	<img src="{{.Value}}" alt=""{{if not .Value}} hidden{{end}} data-bl-image-preview />
	<div class="bl-image-actions">
		<label class="bl-image-upload">{{if .Value}}Replace{{else}}+ {{.Label}}{{end}}<input type="file" accept="image/jpeg,image/png,image/gif,image/webp,image/avif" hidden /></label>
		<input type="url" value="{{.Value}}" placeholder="or paste an image URL" aria-label="{{.Label}} URL" />
		<button type="button" data-bl-image-remove{{if not .Value}} hidden{{end}}>Remove</button>
	</div>
</div>{{end}}{{end}}
~~~

In `web/api.go` `putField`, after the `if f.Type == "taxonomy" {…}` block from Task 5:

~~~go
	if f.Type == "image" && strings.TrimSpace(in.Value) != "" && !imageURL(strings.TrimSpace(in.Value)) {
		unprocessable(w, "An image is an upload (/uploads/…) or an http(s) URL.")
		return
	}
~~~

and add to `web/api.go` (import `"net/url"`):

~~~go
// imageURL reports whether v may be stored in an image field: an upload's
// path or an absolute http(s) URL.
func imageURL(v string) bool {
	if strings.HasPrefix(v, "/uploads/") {
		return !strings.Contains(v, "..")
	}
	u, err := url.Parse(v)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != ""
}
~~~

- [ ] **Step 5: Run the tests**

Run: `go vet ./... && go test ./...`
Expected: `ok` for every package.

- [ ] **Step 6: Commit**

~~~bash
git add theme/ web/ testdata/theme/
git commit -m "Image fields: type image, the bl/image-field control, checked values

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"
~~~

---

### Task 8: Uploads

~~~
POST /api/uploads   multipart, field "file"   -> {url: "/uploads/YYYY/MM/<name>-<6 hex>.<ext>"}
GET  /uploads/<path>                          -> the file, Cache-Control: public, max-age=31536000, immutable
~~~

Accepted: JPEG, PNG, GIF, WebP, AVIF, by content (never the client's name or type); no SVG, which can carry scripts. Over `site.upload_max_mb` (default 20): 413. Not an image: 415. The extension comes from the sniffed type; the name from the client's file name folded (`store.Fold`, at most 60 bytes, `image` when empty). `YYYY/MM` is now in the theme's time zone.

**Files:**
- Modify: `theme/config.go` (`Site.UploadMaxMB`), `theme/theme.go` (`Load` default), `testdata/theme/theme.yml`
- Create: `web/uploads.go`
- Modify: `web/server.go` (`Options.UploadsDir`, routes), `web/web_test.go` (`testServer`), `blogllermo.go`
- Test: `web/uploads_test.go`, `theme/theme_test.go`

- [ ] **Step 1: Test theme limit.** In `testdata/theme/theme.yml` under `site:` add `  upload_max_mb: 1`.

- [ ] **Step 2: Write the failing tests.** In `theme/theme_test.go` `TestLoadTestTheme`, after the first `if`, add:

~~~go
	if th.Config.Site.UploadMaxMB != 1 {
		t.Fatalf("upload_max_mb %d", th.Config.Site.UploadMaxMB)
	}
	m := testTheme(t)
	m["theme.yml"].Data = []byte(strings.Replace(string(m["theme.yml"].Data), "  upload_max_mb: 1\n", "", 1))
	if th, err := Load(m); err != nil || th.Config.Site.UploadMaxMB != 20 {
		t.Fatalf("default upload_max_mb: %v", err)
	}
~~~

and to the `cases` of `TestBrokenThemesFailAtLoad`:

~~~go
		"negative upload size": {"theme.yml", "upload_max_mb: 1", "upload_max_mb: -1", "site.upload_max_mb"},
~~~

In `web/web_test.go` `testServer`, the `New(Options{…})` line becomes:

~~~go
	s := New(Options{Store: st, Auth: a, Theme: func() (*theme.Theme, error) { return th, nil }, UploadsDir: t.TempDir()})
~~~

Append to `web/uploads_test.go` (its imports become `"bytes"`, `"encoding/base64"`, `"encoding/json"`, `"mime/multipart"`, `"net/http"`, `"path"`, `"regexp"`, `"strings"`, `"testing"`):

~~~go
// pngBytes is a 1×1 PNG.
var pngBytes, _ = base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==")

func uploadFile(t *testing.T, c *http.Client, u, filename string, data []byte) (int, map[string]any) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", filename)
	fw.Write(data)
	mw.Close()
	req, _ := http.NewRequest("POST", u, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	out := map[string]any{}
	json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func TestUploads(t *testing.T) {
	ts, _ := testServer(t)
	api := ts.URL + "/api/uploads"
	anon := client(ts)
	if code, _ := uploadFile(t, anon, api, "a.png", pngBytes); code != http.StatusUnauthorized {
		t.Fatalf("anonymous upload: %d", code)
	}
	c := signIn(t, ts)
	code, out := uploadFile(t, c, api, "Mi Foto Ñandú.PNG", pngBytes)
	u, _ := out["url"].(string)
	if code != 200 || !regexp.MustCompile(`^/uploads/\d{4}/\d{2}/mi-foto-nandu-[0-9a-f]{6}\.png$`).MatchString(u) {
		t.Fatalf("upload: %d %v", code, out)
	}
	res, body := get(t, anon, ts.URL+u)
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/png" || res.Header.Get("Cache-Control") != "public, max-age=31536000, immutable" || body != string(pngBytes) {
		t.Fatalf("GET %s: %d %v", u, res.StatusCode, res.Header)
	}
	// The extension is the content's: a PNG named .jpg is saved as .png; a nameless one is "image".
	if _, out := uploadFile(t, c, api, "photo.jpg", pngBytes); !strings.HasSuffix(out["url"].(string), ".png") {
		t.Fatalf("renamed: %v", out)
	}
	if _, out := uploadFile(t, c, api, "¿?.png", pngBytes); !strings.Contains(out["url"].(string), "/image-") {
		t.Fatalf("nameless: %v", out)
	}
	for name, data := range map[string][]byte{
		"a.html": []byte("<script>alert(1)</script>"),
		"a.svg":  []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
		"a.png":  []byte("not really a png"),
	} {
		if code, _ := uploadFile(t, c, api, name, data); code != http.StatusUnsupportedMediaType {
			t.Errorf("%s: %d", name, code)
		}
	}
	big := append(append([]byte{}, pngBytes...), make([]byte, 1<<20)...) // over the test theme's 1 MB
	if code, _ := uploadFile(t, c, api, "big.png", big); code != http.StatusRequestEntityTooLarge {
		t.Errorf("big: %d", code)
	}
	if code, _ := send(t, c, "POST", api, "{}"); code != http.StatusBadRequest {
		t.Errorf("not multipart: %d", code)
	}
	for _, p := range []string{"/uploads/", path.Dir(u), "/uploads/nope.png"} {
		if res, _ := get(t, anon, ts.URL+p); res.StatusCode != http.StatusNotFound {
			t.Errorf("%s: %d", p, res.StatusCode)
		}
	}
}
~~~

- [ ] **Step 3: Run them and see them fail**

Run: `go test ./theme/ ./web/`
Expected: build failure in `web` (`unknown field UploadsDir`) and a failing `TestLoadTestTheme` (`field upload_max_mb not found` from the strict YAML decoder).

- [ ] **Step 4: The limit in the theme.** In `theme/config.go` add to `Site`, after `FeedType`:

~~~go
	UploadMaxMB int    `yaml:"upload_max_mb"` // largest upload, in MB; default 20
~~~

In `theme/theme.go` `Load`, after the `site.timezone` block:

~~~go
	switch n := t.Config.Site.UploadMaxMB; {
	case n < 0:
		return nil, fmt.Errorf("theme.yml: site.upload_max_mb is %d; use a positive number of MB", n)
	case n == 0:
		t.Config.Site.UploadMaxMB = 20
	}
~~~

- [ ] **Step 5: Write `web/uploads.go`**

~~~go
package web

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/grillermo/blogllermo/store"
)

// imageTypes are the uploads accepted, by sniffed content type, with the
// extension each is saved under. No SVG: it can carry scripts.
var imageTypes = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/gif":  ".gif",
	"image/webp": ".webp",
	"image/avif": ".avif",
}

// sniffImage is the content type of an accepted image, "" for anything else.
func sniffImage(b []byte) string {
	// net/http does not know AVIF: an ISO-BMFF file whose brand is avif or avis.
	if len(b) >= 12 && string(b[4:8]) == "ftyp" && (string(b[8:12]) == "avif" || string(b[8:12]) == "avis") {
		return "image/avif"
	}
	if ct := http.DetectContentType(b); imageTypes[ct] != "" {
		return ct
	}
	return ""
}

// upload stores one image: multipart field "file" -> {"url"}.
func (s *Server) upload(w http.ResponseWriter, r *http.Request) {
	th, ok := s.theme(w)
	if !ok {
		return
	}
	mb := th.Config.Site.UploadMaxMB
	max := int64(mb) << 20
	tooBig := func() {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": fmt.Sprintf("That file is over %d MB.", mb)})
	}
	r.Body = http.MaxBytesReader(w, r.Body, max+1<<20) // room for the multipart headers
	mr, err := r.MultipartReader()
	if err != nil {
		badRequest(w)
		return
	}
	var mbe *http.MaxBytesError
	for {
		part, err := mr.NextPart()
		if errors.As(err, &mbe) {
			tooBig()
			return
		}
		if err != nil {
			unprocessable(w, "Send the image in the form field \"file\".")
			return
		}
		if part.FormName() != "file" {
			continue
		}
		b, err := io.ReadAll(io.LimitReader(part, max+1))
		if errors.As(err, &mbe) || int64(len(b)) > max {
			tooBig()
			return
		}
		if err != nil {
			badRequest(w)
			return
		}
		ct := sniffImage(b)
		if ct == "" {
			writeJSON(w, http.StatusUnsupportedMediaType, map[string]string{"error": "Only JPEG, PNG, GIF, WebP and AVIF images can be uploaded."})
			return
		}
		u, err := saveUpload(s.UploadsDir, part.FileName(), imageTypes[ct], b, time.Now().In(th.Loc))
		if err != nil {
			s.fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"url": u})
		return
	}
}

// saveUpload writes b to dir/YYYY/MM/<name>-<6 hex><ext>, never over an
// existing file, and returns its URL path.
func saveUpload(dir, filename, ext string, b []byte, now time.Time) (string, error) {
	base := path.Base(strings.ReplaceAll(filename, "\\", "/"))
	name := store.Fold(strings.TrimSuffix(base, path.Ext(base)))
	if len(name) > 60 {
		name = strings.TrimRight(name[:60], "-")
	}
	if name == "" {
		name = "image"
	}
	sub := now.Format("2006/01")
	if err := os.MkdirAll(filepath.Join(dir, filepath.FromSlash(sub)), 0o755); err != nil {
		return "", err
	}
	for range 5 {
		var rnd [3]byte
		rand.Read(rnd[:])
		rel := sub + "/" + name + "-" + hex.EncodeToString(rnd[:]) + ext
		full := filepath.Join(dir, filepath.FromSlash(rel))
		f, err := os.OpenFile(full, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = f.Write(b)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			os.Remove(full)
			return "", err
		}
		return "/uploads/" + rel, nil
	}
	return "", errors.New("uploads: no free file name after 5 tries")
}

// serveUpload answers /uploads/<path> from UploadsDir. In production Caddy
// serves /uploads/* itself; this is for running the blog locally. Upload
// names never change, so they are cached for good.
func (s *Server) serveUpload(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("path")
	if s.UploadsDir != "" && fs.ValidPath(name) && name != "." {
		if root, err := os.OpenRoot(s.UploadsDir); err == nil {
			defer root.Close()
			if f, err := root.Open(name); err == nil {
				defer f.Close()
				if st, err := f.Stat(); err == nil && st.Mode().IsRegular() {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
					http.ServeContent(w, r, name, st.ModTime(), f)
					return
				}
			}
		}
	}
	if th, ok := s.theme(w); ok {
		s.notFound(w, r, th)
	}
}
~~~

- [ ] **Step 6: Wire it.** In `web/server.go`, add to `Options` after `BaseURL`:

~~~go
	// UploadsDir is where POST /api/uploads saves files and GET /uploads/ reads them.
	UploadsDir string
~~~

and in `Handler`, after the `GET /api/terms/{taxonomy}` line:

~~~go
	mux.HandleFunc("POST /api/uploads", s.adminOnly(s.upload))
	mux.HandleFunc("GET /uploads/{path...}", s.serveUpload)
~~~

In `blogllermo.go`: in `Run`'s doc comment, the environment sentence gains `UPLOADS_DIR (default uploads),` after `DB_PATH (default data/blog.db),`; in `serveCtx`, the `web.New` call becomes:

~~~go
	srv := web.New(web.Options{Store: st, Auth: auth, Theme: load, BaseURL: os.Getenv("BASE_URL"), Handlers: site.Handlers, UploadsDir: envOr("UPLOADS_DIR", "uploads")})
~~~

- [ ] **Step 7: Run the tests**

Run: `go vet ./... && go test ./...`
Expected: `ok` for every package.

- [ ] **Step 8: Commit**

~~~bash
git add theme/ web/ blogllermo.go testdata/theme/theme.yml
git commit -m "Uploads: sniffed images under uploads/YYYY/MM, served with a long cache

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"
~~~

---

### Task 9: Images in the editor

**Files:**
- Modify: `assets/blogllermo.js`, `assets/bl-base.css`
- Test: `web/web_test.go` (`TestStaticFiles`)

- [ ] **Step 1: Write the failing test.** In `TestStaticFiles`, extend the condition from Task 6 with `|| !strings.Contains(body, "[data-bl-image-field]")`.

- [ ] **Step 2: Run it and see it fail**

Run: `go test ./web/ -run TestStaticFiles`
Expected: FAIL.

- [ ] **Step 3: `api` sends FormData as it is.** In `assets/blogllermo.js` replace:

~~~js
			const res = await fetch(url, {
				method,
				headers: body === undefined ? {} : { 'Content-Type': 'application/json' },
				body: body === undefined ? undefined : JSON.stringify(body),
			});
~~~

with:

~~~js
			const raw = body === undefined || body instanceof FormData; // FormData sets its own Content-Type
			const res = await fetch(url, {
				method,
				headers: raw ? {} : { 'Content-Type': 'application/json' },
				body: raw ? body : JSON.stringify(body),
			});
~~~

and replace the line `	window.blogllermo = { api, postId };` with:

~~~js
	// upload sends one image file: -> api()'s answer, with data.url on success.
	const upload = file => {
		const form = new FormData();
		form.append('file', file);
		return api('POST', '/api/uploads', form);
	};
	const imagesIn = list => [...(list || [])].filter(f => f.type.startsWith('image/'));
	window.blogllermo = { api, upload, postId };
~~~

- [ ] **Step 4: Drop or paste images into the composer.** In the composer block, replace its last listener and closing brace:

~~~js
		ta.addEventListener('keydown', e => {
			if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) {
				e.preventDefault();
				submit();
			}
		});
	}
~~~

with:

~~~js
		ta.addEventListener('keydown', e => {
			if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) {
				e.preventDefault();
				submit();
			}
		});

		// Images dropped or pasted into the composer are uploaded; their
		// Markdown goes in at the caret, as a paragraph of its own.
		const addImages = files => track((async () => {
			for (const file of files) {
				toast('Uploading ' + (file.name || 'image') + '…');
				const r = await upload(file);
				if (!r.ok) {
					fail(r.data.error || 'Upload failed.', composer);
					continue;
				}
				const at = ta.selectionStart;
				const before = ta.value.slice(0, at);
				const gap = before === '' || before.endsWith('\n\n') ? '' : before.endsWith('\n') ? '\n' : '\n\n';
				ta.setRangeText(gap + '![](' + r.data.url + ')\n\n', at, ta.selectionEnd, 'end');
				autosize(ta);
				toast('Uploaded');
			}
		})());
		ta.addEventListener('paste', e => {
			const files = imagesIn(e.clipboardData?.files);
			if (!files.length) return;
			e.preventDefault();
			addImages(files);
		});
		composer.addEventListener('dragover', e => {
			if (e.dataTransfer?.types.includes('Files')) e.preventDefault();
		});
		composer.addEventListener('drop', e => {
			const files = imagesIn(e.dataTransfer?.files);
			if (!files.length) return;
			e.preventDefault();
			ta.focus();
			addImages(files);
		});
	}
~~~

- [ ] **Step 5: Image fields.** Insert right before the line `	// "+ New": create a draft and open it.` (after the term pickers from Task 6):

~~~js
	// Image fields: upload a file (chosen or dropped) or paste a URL; Remove clears it.
	for (const box of postId ? document.querySelectorAll('[data-bl-image-field]') : []) {
		const name = box.dataset.blImageField;
		const preview = box.querySelector('[data-bl-image-preview]');
		const fileInput = box.querySelector('input[type=file]');
		const urlInput = box.querySelector('input[type=url]');
		const remove = box.querySelector('[data-bl-image-remove]');
		let current = urlInput.value;
		const failed = (message) => {
			box.classList.remove('bl-is-saving');
			box.classList.add('bl-has-error');
			fail(message, box);
		};
		const setValue = value => track((async () => {
			if (value === current || box.classList.contains('bl-is-saving')) return;
			box.classList.add('bl-is-saving');
			box.classList.remove('bl-has-error');
			const r = await api('PUT', '/api/posts/' + postId + '/fields/' + name, { value });
			if (!r.ok) return failed(r.data.error || 'Save failed.');
			box.classList.remove('bl-is-saving');
			current = urlInput.value = r.data.value;
			if (current) preview.src = current;
			else preview.removeAttribute('src');
			preview.hidden = !current;
			if (remove) remove.hidden = !current;
			emit('field-saved', { name, value: current, post: r.data.post });
			toast(current ? 'Saved' : 'Removed');
		})());
		const send = file => track((async () => {
			if (!file || box.classList.contains('bl-is-saving')) return;
			box.classList.add('bl-is-saving');
			box.classList.remove('bl-has-error');
			const r = await upload(file);
			if (!r.ok) return failed(r.data.error || 'Upload failed.');
			box.classList.remove('bl-is-saving');
			await setValue(r.data.url);
		})());
		fileInput.addEventListener('change', () => {
			send(fileInput.files[0]);
			fileInput.value = '';
		});
		urlInput.addEventListener('change', () => setValue(urlInput.value.trim()));
		urlInput.addEventListener('keydown', e => {
			if (e.key === 'Escape') urlInput.value = current;
		});
		remove?.addEventListener('click', () => setValue(''));
		box.addEventListener('dragover', e => {
			if (e.dataTransfer?.types.includes('Files')) e.preventDefault();
		});
		box.addEventListener('drop', e => {
			const [file] = imagesIn(e.dataTransfer?.files);
			if (!file) return;
			e.preventDefault();
			send(file);
		});
	}

~~~

- [ ] **Step 6: Style it.** Append to `assets/bl-base.css`:

~~~css
.bl-image-field {
	display: grid; gap: 0.6rem; margin: 1rem 0; padding: 0.75rem; font: 500 0.85rem/1.2 var(--bl-font-ui); color: var(--bl-muted);
	border: 1px dashed var(--bl-rule); border-radius: var(--bl-radius);
}
.bl-image-field.bl-is-saving { opacity: 0.55; }
.bl-image-field.bl-has-error { border-color: var(--bl-error); }
.bl-image-field img { display: block; max-width: 100%; max-height: 20rem; object-fit: contain; border-radius: var(--bl-radius); }
.bl-image-field img[hidden], .bl-image-actions [hidden] { display: none; }
.bl-image-actions { display: flex; flex-wrap: wrap; align-items: center; gap: 0.5rem; }
.bl-image-upload { cursor: pointer; padding: 0.4rem 0.8rem; color: var(--bl-on-accent); background: var(--bl-accent); border-radius: 999px; }
.bl-image-upload:hover { filter: brightness(1.08); }
.bl-image-actions input[type=url] {
	flex: 1 1 12rem; padding: 0.35rem 0.6rem; font: inherit; color: var(--bl-fg);
	background: var(--bl-bg); border: 1px solid var(--bl-rule); border-radius: var(--bl-radius);
}
.bl-image-actions button { cursor: pointer; padding: 0.35rem 0.6rem; font: inherit; color: var(--bl-muted); background: none; border: 0; }
.bl-image-actions button:hover { color: var(--bl-error); }
~~~

- [ ] **Step 7: Check syntax and run the tests**

Run: `node --check assets/blogllermo.js && go test ./...`
Expected: no output from node, then `ok` for every package.

- [ ] **Step 8: Commit**

~~~bash
git add assets/ web/web_test.go
git commit -m "Editor: image fields, and images dropped or pasted into the composer

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"
~~~

---

### Task 10: README

**Files:** Modify: `README.md`

- [ ] **Step 1: Environment.** Replace:

~~~
database is opened with: restart after changing it). Environment: `ADDR`, `DB_PATH`
(default `data/blog.db`), `ADMIN_EMAIL`, `ADMIN_PASSWORD`, `SESSION_SECRET`,
`BASE_URL`, `THEME_DIR`.
~~~

with:

~~~
database is opened with: restart after changing it). Environment: `ADDR`, `DB_PATH`
(default `data/blog.db`), `UPLOADS_DIR` (default `uploads`), `ADMIN_EMAIL`,
`ADMIN_PASSWORD`, `SESSION_SECRET`, `BASE_URL`, `THEME_DIR`.

Uploaded images are saved as `UPLOADS_DIR/YYYY/MM/<name>-<6 hex>.<ext>` (JPEG,
PNG, GIF, WebP, AVIF; at most `site.upload_max_mb`, default 20) and served at
`/uploads/…`. The app serves them itself, but in production let the web server
answer `/uploads/*` from that folder (Caddy: `handle_path /uploads/*` with
`root` and `file_server`, plus `Cache-Control: public, max-age=31536000, immutable`).
Keep the folder out of git and in your backups.
~~~

- [ ] **Step 2: Theme docs.** In "A theme", the templates line `404.html, one per list route, feed.xml when site.feed is set,` becomes `404.html, one per list route, term.html when routes.taxonomy is set, feed.xml when site.feed is set,`. Replace the three paragraphs from `Page data:` to the end of the "Editor controls" paragraph with:

~~~
Fields (`fields:` in theme.yml) are `text`, `longtext`, `image` (an upload or a
URL) or `taxonomy` (categories, tags: a list of terms). A taxonomy gets a page
per term with `routes.taxonomy: {tags: /tags/{term}/}`, drawn by `term.html`.

Page data: `.Site`, `.Path`, `.Admin`, `.Post` (`.Field "name"`, `.Terms "tags"`,
`.URL`, `.PublishedAt`, `.UpdatedAt`, `.ReadingMin`, `.Draft`), `.Posts`,
`.Term` (term pages: `.Name`, `.Slug`, `.Taxonomy`), `.Blocks`, `.TOC`,
`.Next`, `.Error`.

Functions: `asset`, `editable . "field"` (attributes making an element its
field's editor), `postAttrs .` (on the element around a post), `field . "name"`
(data for `bl/chip` and `bl/image-field`), `terms . "tags"` (data for
`bl/terms` and `bl/term-picker`), `termURL` (a term's page), `placeholder .`.

Editor controls, each empty for visitors: `{{template "bl/head" .}}`,
`bl/scripts`, `bl/new-post`, `bl/admin-menu`, `bl/chip`, `bl/publish`,
`bl/composer` (drop or paste images into it), `bl/term-picker`, `bl/image-field`.
`bl/terms` shows a post's terms to everyone (as `<span class="terms">` links)
and is what the editor redraws after a change. Style the controls with the
`bl-*` classes and `--bl-*` variables (see `assets/bl-base.css`); react to edits
in the theme's editor JS with the `bl:*` events documented at the top of
`assets/blogllermo.js`.
~~~

- [ ] **Step 3: Commit**

~~~bash
git add README.md
git commit -m "README: terms, image fields and uploads

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"
~~~

---

## Done when

- [ ] `node --check assets/blogllermo.js && go vet ./... && go test ./...` passes on `phase2` with Tasks 6–10 committed.
- [ ] `TestUploads` covers: 401 signed out; a stored PNG named from the client's name; the served file with `image/png` and the immutable cache; 415 for HTML, SVG and fake PNGs; 413 over the limit; 404 for directories and missing files.
- [ ] The browser checks of part 03, Task 13 are what proves the JS; nothing here is released yet.

## Interfaces this part provides (used by part 03)

- theme.yml: field type `image`; `site.upload_max_mb` (default 20).
- Controls: `bl/image-field` (`field . "name"`); composer drop/paste.
- JS: `window.blogllermo = {api, upload, postId}`; events `bl:terms-saved`, `bl:field-saved` (also for image fields).
- API: `POST /api/uploads` → `{url}`; `GET /uploads/<path>`; env `UPLOADS_DIR` (default `uploads`, relative to the working directory, i.e. the blog repo).
