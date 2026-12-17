# blogllermo phase 1, part 03/7: editor assets — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use subagent-driven-development (recommended) or executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add blogllermo's `assets` package: the admin-only editor `blogllermo.js` and its stylesheet `bl-base.css`, embedded in an `embed.FS` named `assets.FS` that later parts serve at `/_bl/`.

**Architecture:** blogllermo (`~/c/blogllermo`, module `github.com/grillermo/blogllermo`) is a Go library a blog calls. This piece adds only the `assets` package: three files, no dependency on the other packages. `blogllermo.js` is dev_grillermo_com's `edit.js` reworked for the theme contract: it finds the page's parts by `data-bl-*` attributes, saves through `/api/...` addressing posts and blocks by id, uses `bl-*` classes, and announces edits with `bl:*` events on `document` so the theme's own editor JS can react. `bl-base.css` styles those controls from `--bl-*` CSS variables whose defaults have zero specificity, so a theme's `:root` wins. The `theme` package (part 04) computes asset versions from `assets.FS` and the `web` package (part 05) serves it at `GET /_bl/{name}`.

**Tech Stack:** Go 1.27 (`embed`), vanilla JS (checked with `node --check`), plain CSS.

**Spec:** `~/c/blogllermo/docs/superpowers/specs/2026-12-16-blogllermo-design.md` (phase 1 of 3).
**Master plan (source of this part):** `~/c/blogllermo/docs/superpowers/plans/2026-12-16-phase1-extract-engine.md` (Task 4, lines 1360-1926).
**Previous part:** `~/c/blogllermo/docs/superpowers/plans/2026-12-16-phase1-02-store.md`
**Next part:** `~/c/blogllermo/docs/superpowers/plans/2026-12-16-phase1-04-theme.md`

---

## Prerequisites

- `~/c/blogllermo` is a git repo holding the Go module `github.com/grillermo/blogllermo` (`go.mod` with `go 1.27.0`, `go.sum`, `.gitignore`), created in part 01 (Task 1). Parts 01 and 02 also add the `blocks` and `store` packages; this piece does not use them, so it can run right after Task 1.
- No `~/c/blogllermo/assets/` directory exists yet.
- `go` (1.27) and `node` (24, from nvm) are on PATH.

Verify:

```bash
cd ~/c/blogllermo && head -3 go.mod && git status --short && test ! -e assets && go build ./... && node --version
```

Expected: `module github.com/grillermo/blogllermo`, a `go 1.27.0` line, a clean tree, build succeeds, a Node version printed.

## Decisions that apply here

From the master plan's "Before you start" section (numbers kept):

1. **Helpers are plain template functions, controls are named templates.** Go templates cannot call `bl.Field`, so the theme API is: data via `.Post.Field "name"`, `.Post.URL`, `.Post.PublishedAt.Format "…"`, `.Blocks`, `.TOC`, `.Posts`; functions `asset`, `editable`, `postAttrs`, `field`, `placeholder`; controls `{{template "bl/head" .}}`, `bl/scripts`, `bl/new-post`, `bl/admin-menu`, `bl/chip`, `bl/publish`, `bl/composer`, overridable by defining the same name in `theme/templates/_*.html`.
2. **theme.yml gains** `site.timezone`, `site.feed_type` (atom|rss) and `editor: {css, js}` (the theme's admin-only files). Page templates set `<title>` etc. through `{{define "title"}}` blocks.

(1 matters because the default controls, written in part 04, carry the `data-bl-*` attributes and `bl-*` classes this JS and CSS target. 2 matters because the theme's `editor.css`/`editor.js` load after these files and are where a theme sets `--bl-*` and listens for `bl:*`.)

File structure rows for this piece:

| File | Responsibility |
|---|---|
| `assets/assets.go`, `assets/blogllermo.js`, `assets/bl-base.css` | the editor, served at /_bl/ |

## Interfaces this piece provides

- **Go:** package `github.com/grillermo/blogllermo/assets` exporting `var FS embed.FS`, holding exactly `blogllermo.js` and `bl-base.css` at its root (read as `assets.FS.ReadFile("blogllermo.js")`). Part 04 (`theme`) imports it to version `_bl/...` assets; part 05 (`web`, `engineAsset`) serves `GET /_bl/{name}` from it. Part 05's test expects the served `blogllermo.js` to contain the text `bl:block-saved`.
- **DOM contract the JS reads** (the templates in parts 04/08 must emit these):
  - `[data-bl-post="<id>"]`: the post being viewed (its id is used in API URLs).
  - `[data-bl-block="<id>"]`: an editable body block; with `data-bl-md` it is a Markdown block (several elements can share one id).
  - `[data-bl-field="<name>"]`: an editable field; class `bl-placeholder` marks an empty one (a brand-new post opens with the caret in it).
  - `.bl-chip[data-bl-add="<field>"]`: "+ field" chip for an empty optional field.
  - `[data-bl-publish]`: Publish button. `[data-bl-composer]`: a `<form>` containing a `<textarea>`. `[data-bl-new="<kind>"]`: "+ New" button. `.bl-admin-menu` `<details>` with `.bl-admin-menu-panel`.
- **API calls the JS makes** (part 05 implements them): `GET /api/blocks/{id}` → `{markdown|html}`; `PUT /api/blocks/{id}` with `{html}` or `{markdown}` → `{html, post}`; `PUT /api/posts/{id}/fields/{name}` with `{value}` → `{value, post}`; `POST /api/posts/{id}/blocks` with `{markdown}` → `{id, html, post}`; `POST /api/posts/{id}/publish` → `{url, post}`; `POST /api/posts` with `{kind}` → `{url}`. Errors as JSON `{error}`. `post` is `{id, slug, url, readingMin}`.
- **Events** on `document`: `bl:block-saved`, `bl:block-added`, `bl:block-deleted` `{id, html, post}`; `bl:field-saved` `{name, value, post}`; `bl:post-published` `{url, post}`; `bl:error` `{message, target}`. Also `window.blogllermo = {api, postId}`.
- **CSS:** classes `bl-is-editing`, `bl-is-saving`, `bl-has-error`, `bl-placeholder`, `bl-toast`, `bl-new`, `bl-admin-menu`, `bl-admin-menu-panel`, `bl-chip`, `bl-publish`, `bl-md-editor`, `bl-composer`, `bl-composer-foot`; variables `--bl-accent`, `--bl-accent-soft`, `--bl-on-accent`, `--bl-bg`, `--bl-fg`, `--bl-muted`, `--bl-rule`, `--bl-ok`, `--bl-error`, `--bl-radius`, `--bl-font-ui`, `--bl-font-text`, `--bl-font-mono` (defaults under `:where(html)`).

---

### Task 4: Editor assets

`blogllermo.js` is dev's `edit.js` reworked for the theme contract: it finds `data-bl-*` attributes, addresses posts by id, uses `bl-*` classes, fires `bl:*` events instead of rebuilding dev's TOC or tab title itself, and adds "+ New" (`data-bl-new`). `bl-base.css` is dev's `edit.css` with every colour and font turned into a `--bl-*` variable (defaults at zero specificity, so the theme's `:root` wins).

**Files:** Create: `~/c/blogllermo/assets/assets.go`, `~/c/blogllermo/assets/blogllermo.js`, `~/c/blogllermo/assets/bl-base.css`

- [ ] **Step 1: Write the files**

`~/c/blogllermo/assets/assets.go`:

```go
// Package assets holds the editor files blogllermo serves at /_bl/ to the signed-in admin.
package assets

import "embed"

//go:embed blogllermo.js bl-base.css
var FS embed.FS
```

`~/c/blogllermo/assets/blogllermo.js`:

```js
// blogllermo editor, served only to the signed-in admin. It finds the parts of
// the page by their data-bl-* attributes and saves through /api. The theme
// draws everything and reacts to edits through bl:* events on document:
//   bl:block-saved, bl:block-added, bl:block-deleted  {id, html, post}
//   bl:field-saved     {name, value, post}
//   bl:post-published  {url, post}
//   bl:error           {message, target}
// where post is {id, slug, url, readingMin}.
(() => {
	const root = document.querySelector('[data-bl-post]');
	const postId = root ? root.dataset.blPost : null;
	let activeEl = null;
	let pending = Promise.resolve(); // the save in flight, so Publish can wait for it

	const emit = (name, detail) => document.dispatchEvent(new CustomEvent('bl:' + name, { detail }));

	const api = async (method, url, body) => {
		try {
			const res = await fetch(url, {
				method,
				headers: body === undefined ? {} : { 'Content-Type': 'application/json' },
				body: body === undefined ? undefined : JSON.stringify(body),
			});
			const isJSON = (res.headers.get('Content-Type') || '').includes('application/json');
			return { ok: res.ok, data: isJSON ? await res.json() : {} };
		} catch {
			return { ok: false, data: { error: 'Could not reach the server; your text is still here. Try again.' } };
		}
	};
	window.blogllermo = { api, postId };

	let toastEl = null, toastTimer = 0;
	const toast = (msg, isError = false) => {
		clearTimeout(toastTimer);
		if (!toastEl) {
			toastEl = document.createElement('div');
			toastEl.className = 'bl-toast';
			toastEl.setAttribute('role', 'status');
			document.body.append(toastEl);
		}
		toastEl.textContent = msg;
		toastEl.classList.toggle('bl-is-error', isError);
		toastEl.hidden = false;
		toastTimer = setTimeout(() => { toastEl.hidden = true; }, isError ? 4500 : 1600);
	};
	const fail = (message, target) => {
		toast(message, true);
		emit('error', { message, target });
	};

	// While a draft's title changes, its URL does too.
	const followPost = post => {
		if (post && post.url && post.url !== location.pathname) history.replaceState(null, '', post.url + location.hash);
	};

	const editableOf = node => node instanceof Element ? node.closest('[data-bl-block], [data-bl-field]') : null;

	// Caret position under the mouse, so the click lands where the user pointed.
	const caretRangeAt = (x, y) => {
		if (document.caretPositionFromPoint) {
			const pos = document.caretPositionFromPoint(x, y);
			if (!pos) return null;
			const r = document.createRange();
			r.setStart(pos.offsetNode, pos.offset);
			r.collapse(true);
			return r;
		}
		return document.caretRangeFromPoint ? document.caretRangeFromPoint(x, y) : null;
	};

	document.addEventListener('click', e => {
		if (e.button !== 0 || e.defaultPrevented) return;
		const el = editableOf(e.target);
		if (!el || el.hidden || el === activeEl || el.isContentEditable) return;
		if (e.target.closest('a, button, input, textarea, select, summary')) return;
		if (!getSelection()?.isCollapsed) return; // the user was selecting text, not clicking
		if (activeEl) activeEl.blur();
		if ('blMd' in el.dataset) editMarkdown(el.dataset.blBlock);
		else edit(el, caretRangeAt(e.clientX, e.clientY));
	});

	const insertBefore = (anchor, html) => {
		const tpl = document.createElement('template');
		tpl.innerHTML = html;
		anchor.before(tpl.content);
	};

	const autosize = ta => {
		ta.style.height = 'auto';
		ta.style.height = ta.scrollHeight + 'px';
	};

	const chipFor = field => document.querySelector('.bl-chip[data-bl-add="' + field + '"]');

	const hasContent = node =>
		node.textContent.trim() !== '' ||
		(node instanceof Element && Boolean(node.querySelector('img, svg, hr, video, audio, iframe')));

	// Enter inside a paragraph makes the browser nest <div>s or <p>s; turn them into sibling paragraphs.
	const splitParagraph = pClone => {
		const parts = [];
		let cur = document.createElement('p');
		for (const attr of pClone.attributes) cur.setAttribute(attr.name, attr.value);
		const flush = () => {
			if (hasContent(cur)) parts.push(cur.outerHTML);
			cur = document.createElement('p');
		};
		for (const child of [...pClone.childNodes]) {
			if (child instanceof Element && (child.tagName === 'DIV' || child.tagName === 'P')) {
				flush();
				const next = document.createElement('p');
				while (child.firstChild) next.append(child.firstChild);
				if (hasContent(next)) parts.push(next.outerHTML);
			} else {
				cur.append(child);
			}
		}
		flush();
		return parts.join('\n');
	};

	const serializeBlock = el => {
		const clone = el.cloneNode(true);
		clone.removeAttribute('data-bl-block');
		clone.removeAttribute('contenteditable');
		clone.removeAttribute('spellcheck');
		clone.classList.remove('bl-is-editing', 'bl-is-saving', 'bl-has-error');
		if (clone.getAttribute('class') === '') clone.removeAttribute('class');
		if (!hasContent(clone)) return '';
		if (clone.tagName === 'P' && clone.querySelector(':scope > div, :scope > p')) return splitParagraph(clone);
		return clone.outerHTML;
	};

	const placeCaretAtEnd = el => {
		const sel = getSelection();
		if (!sel) return;
		const range = document.createRange();
		range.selectNodeContents(el);
		range.collapse(false);
		sel.removeAllRanges();
		sel.addRange(range);
	};

	const setEditable = (el, plain) => {
		if (plain) {
			el.contentEditable = 'plaintext-only';
			if (el.contentEditable !== 'plaintext-only') el.contentEditable = 'true';
		} else {
			el.contentEditable = 'true';
		}
		el.spellcheck = true;
	};

	// HTML blocks and header fields: edit the live element in place.
	function edit(el, range) {
		activeEl = el;
		const isBlock = 'blBlock' in el.dataset;
		const field = el.dataset.blField;
		const blockId = isBlock ? Number(el.dataset.blBlock) : null;
		const url = isBlock ? '/api/blocks/' + blockId : '/api/posts/' + postId + '/fields/' + field;
		const originalInner = el.innerHTML;
		const originalValue = isBlock ? serializeBlock(el) : el.textContent;
		const wasPlaceholder = el.classList.contains('bl-placeholder');
		if (wasPlaceholder) {
			el.textContent = '';
			el.classList.remove('bl-placeholder');
		}

		setEditable(el, !isBlock);
		el.classList.add('bl-is-editing');
		el.focus({ preventScroll: true });
		if (range && el.contains(range.startContainer)) {
			const sel = getSelection();
			sel.removeAllRanges();
			sel.addRange(range);
		} else {
			placeCaretAtEnd(el);
		}

		let done = false, saving = false;

		const cleanup = () => {
			done = true;
			if (activeEl === el) activeEl = null;
			el.removeAttribute('contenteditable');
			el.removeAttribute('spellcheck');
			el.classList.remove('bl-is-editing', 'bl-is-saving', 'bl-has-error');
			el.removeEventListener('blur', onBlur);
			el.removeEventListener('keydown', onKeydown);
			el.removeEventListener('paste', onPaste);
			el.removeEventListener('click', onClick);
			// An emptied optional field goes back to its "+ add" chip.
			const chip = field && chipFor(field);
			if (chip && el.textContent.trim() === '') {
				el.hidden = true;
				chip.hidden = false;
			}
		};

		const finish = save => (pending = doFinish(save));
		const doFinish = async save => {
			if (done || saving) return;
			const nextValue = isBlock ? serializeBlock(el) : el.textContent;
			if (!save || (wasPlaceholder && nextValue.trim() === '')) {
				el.innerHTML = originalInner;
				if (wasPlaceholder) el.classList.add('bl-placeholder');
				cleanup();
				return;
			}
			if (nextValue === originalValue) {
				cleanup();
				return;
			}
			saving = true;
			el.classList.add('bl-is-saving');
			el.classList.remove('bl-has-error');
			const r = await api('PUT', url, isBlock ? { html: nextValue } : { value: nextValue });
			saving = false;
			el.classList.remove('bl-is-saving');
			if (!r.ok) {
				el.classList.add('bl-has-error');
				fail(r.data.error || 'Save failed.', el);
				return; // keep editing; blurring again retries
			}
			cleanup();
			if (isBlock) {
				const tpl = document.createElement('template');
				tpl.innerHTML = r.data.html;
				el.replaceWith(tpl.content); // zero, one or several blocks
				emit(r.data.html ? 'block-saved' : 'block-deleted', { id: blockId, html: r.data.html, post: r.data.post });
				toast(r.data.html ? 'Saved' : 'Deleted');
			} else {
				el.textContent = r.data.value;
				followPost(r.data.post);
				emit('field-saved', { name: field, value: r.data.value, post: r.data.post });
				toast('Saved');
			}
		};

		const onBlur = () => {
			if (!document.hasFocus()) return; // switched window or tab: keep editing
			finish(true);
		};

		const onKeydown = e => {
			if (e.key === 'Escape') {
				e.preventDefault();
				finish(false);
			} else if (e.key === 'Enter' && (e.metaKey || e.ctrlKey || !isBlock || /^H[1-6]$/.test(el.tagName))) {
				e.preventDefault();
				finish(true);
			} else if (e.key === 'Enter' && el.tagName === 'PRE') {
				e.preventDefault();
				document.execCommand('insertText', false, '\n');
			}
		};

		const onPaste = e => {
			e.preventDefault();
			let text = (e.clipboardData || window.clipboardData).getData('text/plain');
			if (!isBlock) text = text.replace(/\s+/g, ' ');
			document.execCommand('insertText', false, text);
		};

		const onClick = e => {
			if (e.target.closest('a')) e.preventDefault();
		};

		el.addEventListener('blur', onBlur);
		el.addEventListener('keydown', onKeydown);
		el.addEventListener('paste', onPaste);
		el.addEventListener('click', onClick);
	}

	// A Markdown block can be several elements on the page; they all swap for one
	// box holding the source, and back to the rendered HTML when you click outside.
	let opening = false;
	async function editMarkdown(id) {
		const parts = [...document.querySelectorAll('[data-bl-block="' + id + '"]')];
		if (!parts.length || opening) return;
		opening = true;
		const got = await api('GET', '/api/blocks/' + id);
		opening = false;
		if (!got.ok) {
			fail(got.data.error || 'Could not open that block.', parts[0]);
			return;
		}
		const source = got.data.markdown ?? got.data.html;
		const ta = document.createElement('textarea');
		ta.className = 'bl-md-editor';
		ta.value = source;
		ta.setAttribute('aria-label', 'Markdown');
		parts[0].before(ta);
		parts.forEach(p => { p.hidden = true; });
		autosize(ta);
		activeEl = ta;
		ta.focus({ preventScroll: true });
		ta.setSelectionRange(ta.value.length, ta.value.length);

		let done = false, saving = false;
		const cleanup = () => {
			done = true;
			if (activeEl === ta) activeEl = null;
			ta.remove();
		};
		const finish = save => (pending = doFinish(save));
		const doFinish = async save => {
			if (done || saving) return;
			if (!save || ta.value === source) {
				parts.forEach(p => { p.hidden = false; });
				cleanup();
				return;
			}
			saving = true;
			ta.classList.add('bl-is-saving');
			ta.classList.remove('bl-has-error');
			const r = await api('PUT', '/api/blocks/' + id, { markdown: ta.value });
			saving = false;
			ta.classList.remove('bl-is-saving');
			if (!r.ok) {
				ta.classList.add('bl-has-error');
				fail(r.data.error || 'Save failed.', ta);
				return; // keep editing; blurring again retries
			}
			insertBefore(ta, r.data.html); // nothing when the block was emptied (deleted)
			parts.forEach(p => p.remove());
			cleanup();
			emit(r.data.html ? 'block-saved' : 'block-deleted', { id: Number(id), html: r.data.html, post: r.data.post });
			toast(r.data.html ? 'Saved' : 'Deleted');
		};
		ta.addEventListener('input', () => autosize(ta));
		ta.addEventListener('blur', () => { if (document.hasFocus()) finish(true); });
		ta.addEventListener('keydown', e => {
			if (e.key === 'Escape') {
				e.preventDefault();
				finish(false);
			} else if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) {
				e.preventDefault();
				finish(true);
			}
		});
	}

	// The composer: Markdown in, new blocks out, appended before the composer.
	const composer = document.querySelector('[data-bl-composer]');
	if (composer && postId) {
		const ta = composer.querySelector('textarea');
		const submit = async () => {
			const markdown = ta.value;
			if (!markdown.trim() || composer.classList.contains('bl-is-saving')) return;
			composer.classList.add('bl-is-saving');
			const r = await api('POST', '/api/posts/' + postId + '/blocks', { markdown });
			composer.classList.remove('bl-is-saving');
			if (!r.ok) {
				fail(r.data.error || 'Could not add that.', composer);
				return;
			}
			insertBefore(composer, r.data.html);
			ta.value = '';
			ta.placeholder = ta.placeholder.replace('Start writing…', 'Add to the post…');
			autosize(ta);
			emit('block-added', { id: r.data.id, html: r.data.html, post: r.data.post });
			toast('Added');
		};
		composer.addEventListener('submit', e => { e.preventDefault(); submit(); });
		ta.addEventListener('input', () => autosize(ta));
		ta.addEventListener('keydown', e => {
			if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) {
				e.preventDefault();
				submit();
			}
		});
	}

	// "+ field" chips open their empty field for editing.
	document.addEventListener('click', e => {
		const chip = e.target.closest('.bl-chip[data-bl-add]');
		if (!chip) return;
		const el = document.querySelector('[data-bl-field="' + chip.dataset.blAdd + '"]');
		if (!el) return;
		if (activeEl) activeEl.blur();
		chip.hidden = true;
		el.hidden = false;
		edit(el, null);
	});

	document.querySelector('[data-bl-publish]')?.addEventListener('click', async e => {
		const btn = e.currentTarget;
		btn.disabled = true;
		if (activeEl) activeEl.blur();
		await pending; // a title edit may still be changing the URL
		if (document.querySelector('.bl-has-error')) {
			btn.disabled = false;
			fail('Fix the box marked in red first.', btn);
			return;
		}
		const r = await api('POST', '/api/posts/' + postId + '/publish');
		if (!r.ok) {
			btn.disabled = false;
			fail(r.data.error || 'Could not publish.', btn);
			return;
		}
		emit('post-published', { url: r.data.url, post: r.data.post });
		location.href = r.data.url;
	});

	// "+ New": create a draft and open it.
	document.addEventListener('click', async e => {
		const btn = e.target.closest('[data-bl-new]');
		if (!btn) return;
		btn.disabled = true;
		const r = await api('POST', '/api/posts', { kind: btn.dataset.blNew || 'post' });
		if (!r.ok) {
			btn.disabled = false;
			fail(r.data.error || 'Could not create a post.', btn);
			return;
		}
		location.href = r.data.url;
	});

	// Close the admin menu when clicking anywhere else.
	document.addEventListener('click', e => {
		for (const menu of document.querySelectorAll('.bl-admin-menu[open]')) {
			if (!menu.contains(e.target)) menu.open = false;
		}
	});

	// A brand-new post starts with the caret in its title.
	const placeholder = document.querySelector('[data-bl-field].bl-placeholder');
	if (placeholder) edit(placeholder, null);

	addEventListener('beforeunload', e => {
		if (document.querySelector('.bl-is-editing, .bl-md-editor') || composer?.querySelector('textarea').value.trim()) e.preventDefault();
	});
})();
```

`~/c/blogllermo/assets/bl-base.css`:

```css
/* blogllermo editor: loaded only for the signed-in admin, before the theme's
   editor CSS. Colours and fonts come from --bl-* variables, which the theme
   sets (the defaults below have zero specificity, so any theme rule wins). */
:where(html) {
	--bl-accent: #b3402a;
	--bl-accent-soft: rgb(179 64 42 / 0.12);
	--bl-on-accent: #fff;
	--bl-bg: #fff;
	--bl-fg: #1d1d1d;
	--bl-muted: #6b6b6b;
	--bl-rule: #c9c9c9;
	--bl-ok: #2e7d32;
	--bl-error: #c62828;
	--bl-radius: 4px;
	--bl-font-ui: system-ui, sans-serif;
	--bl-font-text: Georgia, serif;
	--bl-font-mono: ui-monospace, SFMono-Regular, Menlo, monospace;
}

[data-bl-block]:hover, [data-bl-field]:hover { cursor: text; outline: 1px dashed var(--bl-rule); outline-offset: 4px; border-radius: 2px; }
[data-bl-block].bl-is-editing, [data-bl-field].bl-is-editing {
	outline: 1px solid var(--bl-accent); outline-offset: 4px; border-radius: 2px;
	caret-color: var(--bl-accent);
}
[data-bl-block].bl-is-saving, [data-bl-field].bl-is-saving { opacity: 0.55; }
[data-bl-block].bl-has-error, [data-bl-field].bl-has-error { outline-color: var(--bl-error); }
[data-bl-field].bl-placeholder { color: var(--bl-muted); opacity: 0.55; }

.bl-toast {
	position: fixed; z-index: 60; top: 1rem; right: 1rem; max-width: 24rem; padding: 0.6rem 0.9rem;
	font: 500 0.85rem/1.3 var(--bl-font-ui); color: var(--bl-ok);
	background: var(--bl-bg); border: 1px solid var(--bl-rule); border-radius: var(--bl-radius);
}
.bl-toast.bl-is-error { color: var(--bl-error); border-color: var(--bl-error); }
.bl-toast[hidden] { display: none; }

.bl-new {
	font: inherit; letter-spacing: inherit; text-transform: inherit; cursor: pointer;
	color: var(--bl-on-accent); background: var(--bl-accent); border: 0; border-radius: 999px; padding: 0.4rem 0.75rem;
}
.bl-new:hover { filter: brightness(1.08); }
.bl-admin-menu { position: relative; }
.bl-admin-menu summary { list-style: none; cursor: pointer; padding: 0.1rem 0.3rem; font: 600 1.25rem/1 var(--bl-font-ui); letter-spacing: 0; color: var(--bl-muted); border-radius: 3px; }
.bl-admin-menu summary::-webkit-details-marker { display: none; }
.bl-admin-menu summary:hover, .bl-admin-menu[open] summary { color: var(--bl-accent); }
.bl-admin-menu-panel {
	position: absolute; right: 0; top: calc(100% + 0.6rem); z-index: 70; min-width: 9rem; margin: 0; padding: 0.3rem;
	background: var(--bl-bg); border: 1px solid var(--bl-rule); border-radius: var(--bl-radius); box-shadow: 0 8px 24px rgb(0 0 0 / 0.35);
}
.bl-admin-menu-panel button {
	width: 100%; text-align: left; cursor: pointer; padding: 0.5rem 0.6rem; border: 0; border-radius: 3px;
	font: 500 0.95rem/1.2 var(--bl-font-ui); letter-spacing: 0; text-transform: none; color: var(--bl-fg); background: none;
}
.bl-admin-menu-panel button:hover { color: var(--bl-accent); background: var(--bl-accent-soft); }

.bl-chip {
	cursor: pointer; padding: 0.35rem 0.75rem; font: 500 0.85rem/1 var(--bl-font-ui); color: var(--bl-muted);
	background: none; border: 1px dashed var(--bl-rule); border-radius: 999px;
}
.bl-chip:hover { color: var(--bl-accent); border-color: var(--bl-accent); }
.bl-chip[hidden] { display: none; }

.bl-publish {
	cursor: pointer; padding: 0.45rem 1rem; font: 600 0.9rem/1 var(--bl-font-ui); color: var(--bl-on-accent);
	background: var(--bl-accent); border: 0; border-radius: 999px;
}
.bl-publish:hover { filter: brightness(1.08); }
.bl-publish:disabled { opacity: 0.55; cursor: progress; }

.bl-md-editor, .bl-composer textarea {
	display: block; width: 100%; resize: none; overflow: hidden;
	font: 400 0.95rem/1.6 var(--bl-font-mono); color: var(--bl-fg); caret-color: var(--bl-accent);
}
.bl-md-editor { padding: 0.6rem 0.75rem; background: var(--bl-bg); border: 1px solid var(--bl-accent); border-radius: var(--bl-radius); outline: none; }
.bl-md-editor.bl-is-saving { opacity: 0.55; }
.bl-md-editor.bl-has-error { border-color: var(--bl-error); }
.bl-composer { margin-top: 2rem; padding: 0.9rem 1rem 0.75rem; border: 1px dashed var(--bl-muted); border-radius: 6px; }
.bl-composer:focus-within { border-color: var(--bl-accent); border-style: solid; }
.bl-composer.bl-is-saving { opacity: 0.55; }
.bl-composer textarea { min-height: 4.8rem; padding: 0; background: none; border: 0; outline: none; }
.bl-composer textarea::placeholder { color: var(--bl-muted); opacity: 0.7; font-family: var(--bl-font-text); font-style: italic; }
.bl-composer-foot { display: flex; align-items: center; justify-content: space-between; gap: 1rem; margin-top: 0.6rem; font: 500 0.8rem/1 var(--bl-font-mono); color: var(--bl-muted); }
.bl-composer-foot button {
	cursor: pointer; padding: 0.45rem 1.1rem; font: 600 0.9rem/1 var(--bl-font-ui); color: var(--bl-on-accent);
	background: var(--bl-accent); border: 0; border-radius: 999px;
}
.bl-composer-foot button:hover { filter: brightness(1.08); }
```

- [ ] **Step 2: Check them**

Run: `cd ~/c/blogllermo && node --check assets/blogllermo.js && go build ./assets/`
Expected: no output, exit 0. (Behaviour is tested through the web tests in Task 6 and in a browser in Task 13.)

- [ ] **Step 3: Commit**

```bash
cd ~/c/blogllermo
git add assets
git commit -m "Add the editor: blogllermo.js and bl-base.css

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"
```
---

## Done when

- [ ] `cd ~/c/blogllermo && node --check assets/blogllermo.js && go build ./assets/` prints nothing and exits 0.
- [ ] `go build ./...` and `go vet ./assets/` pass in `~/c/blogllermo`.
- [ ] `git -C ~/c/blogllermo log -1 --stat` shows the commit "Add the editor: blogllermo.js and bl-base.css" with the three `assets/` files, and `git status` is clean.
- [ ] Spec self-review items this piece owns (from the master plan): "bl-* classes, --bl-* variables, bl:* events" (Task 4, alongside Tasks 5 and 8). Behaviour is exercised later: the web tests in Task 6 (part 05) and the browser check in Task 13 (part 07).

## Notes for the coordinator

- No test of its own: the JS is only syntax-checked here. Its real checks come in part 05 (Task 6: `/_bl/blogllermo.js` served with a year-long cache and containing `bl:block-saved`) and part 07 (Task 13, browser). Bugs in the API contract surface only then.
- Part 04 (`theme`) imports `github.com/grillermo/blogllermo/assets` and part 05 (`web`) reads `assets.FS`, so this piece must be merged before either compiles. It depends only on Task 1 (part 01), not on parts 01's `blocks` or 02's `store`, so it can run in parallel with them.
- The JS's attribute/endpoint names must match what part 04's `controls.html` / `postAttrs` / `editable` emit, what part 05's `renderBlocks` and API return, and what part 06's dev theme (`admin.js` listening for `bl:*`, `admin.css` setting `--bl-*`) expects. They are consistent in the master plan; any change here ripples there.
