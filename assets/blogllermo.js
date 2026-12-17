// blogllermo editor, served only to the signed-in admin. It finds the parts of
// the page by their data-bl-* attributes and saves through /api. The theme
// draws everything and reacts to edits through bl:* events on document:
//   bl:block-saved, bl:block-added, bl:block-deleted  {id, html, post}
//   bl:field-saved     {name, value, post}
//   bl:terms-saved     {taxonomy, terms, post}    terms: [{name, slug, url}]
//   bl:post-published  {url, post}
//   bl:error           {message, target}
// where post is {id, slug, url, readingMin}.
(() => {
	const root = document.querySelector('[data-bl-post]');
	const postId = root ? root.dataset.blPost : null;
	let activeEl = null;
	const saves = new Set(); // requests in flight that change the post, so Publish can wait for them
	const track = p => {
		saves.add(p);
		p.finally(() => saves.delete(p));
		return p;
	};

	const emit = (name, detail) => document.dispatchEvent(new CustomEvent('bl:' + name, { detail }));

	const api = async (method, url, body) => {
		try {
			const raw = body === undefined || body instanceof FormData; // FormData sets its own Content-Type
			const res = await fetch(url, {
				method,
				headers: raw ? {} : { 'Content-Type': 'application/json' },
				body: raw ? body : JSON.stringify(body),
			});
			const isJSON = (res.headers.get('Content-Type') || '').includes('application/json');
			const badReply = res.ok && !isJSON; // e.g. a login page instead of the API's answer
			const fallback = badReply ? { error: 'Unexpected reply from the server; your text is still here. Try again.' } : {};
			return { ok: res.ok && isJSON, data: isJSON ? await res.json() : fallback };
		} catch {
			return { ok: false, data: { error: 'Could not reach the server; your text is still here. Try again.' } };
		}
	};
	// upload sends one image file: -> api()'s answer, with data.url on success.
	const upload = file => {
		const form = new FormData();
		form.append('file', file);
		return api('POST', '/api/uploads', form);
	};
	const imagesIn = list => [...(list || [])].filter(f => f.type.startsWith('image/'));
	const onlyImages = 'Only images can be added here.';
	window.blogllermo = { api, upload, postId };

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

	const media = 'img, svg, hr, video, audio, iframe';
	const hasContent = node =>
		node.textContent.trim() !== '' ||
		(node instanceof Element && (node.matches(media) || Boolean(node.querySelector(media))));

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
			el.removeEventListener('beforeinput', blockWhileSaving);
			el.removeEventListener('drop', blockWhileSaving);
			// An emptied optional field goes back to its "+ add" chip.
			const chip = field && chipFor(field);
			if (chip && el.textContent.trim() === '') {
				el.hidden = true;
				chip.hidden = false;
			}
		};

		const finish = save => track(doFinish(save));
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
				if (!saving) document.execCommand('insertText', false, '\n');
			}
		};

		// Whatever is typed during a save would vanish when the reply replaces the content.
		const blockWhileSaving = e => {
			if (saving) e.preventDefault();
		};

		const onPaste = e => {
			e.preventDefault();
			if (saving) return; // execCommand may not fire beforeinput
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
		el.addEventListener('beforeinput', blockWhileSaving);
		el.addEventListener('drop', blockWhileSaving);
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
		const finish = save => track(doFinish(save));
		const doFinish = async save => {
			if (done || saving) return;
			if (!save || ta.value === source) {
				parts.forEach(p => { p.hidden = false; });
				cleanup();
				return;
			}
			saving = true;
			ta.readOnly = true;
			ta.classList.add('bl-is-saving');
			ta.classList.remove('bl-has-error');
			const r = await api('PUT', '/api/blocks/' + id, { markdown: ta.value });
			saving = false;
			ta.readOnly = false;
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
		const submit = () => track(doSubmit());
		const doSubmit = async () => {
			const markdown = ta.value;
			if (!markdown.trim() || composer.classList.contains('bl-is-saving')) return;
			composer.classList.add('bl-is-saving');
			ta.readOnly = true;
			const r = await api('POST', '/api/posts/' + postId + '/blocks', { markdown });
			composer.classList.remove('bl-is-saving');
			ta.readOnly = false;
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
			// Office apps put a picture of copied text next to the text (and HTML or RTF): paste the text.
			// A file copied in Finder or Explorer carries only its name as text: upload the file.
			const types = e.clipboardData?.types || [];
			if (e.clipboardData?.getData('text/plain') && (types.includes('text/html') || types.includes('text/rtf'))) return;
			const files = imagesIn(e.clipboardData?.files);
			if (!files.length) return;
			e.preventDefault();
			addImages(files);
		});
		composer.addEventListener('dragover', e => {
			if (e.dataTransfer?.types.includes('Files')) e.preventDefault();
		});
		composer.addEventListener('drop', e => {
			if (!e.dataTransfer?.files.length) return;
			e.preventDefault(); // or the browser opens the file in place of the editor
			const files = imagesIn(e.dataTransfer.files);
			if (!files.length) return toast(onlyImages, true);
			ta.focus();
			addImages(files);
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
		while (saves.size) await Promise.all(saves); // a title edit may still be changing the URL
		if (document.querySelector('.bl-has-error')) {
			btn.disabled = false;
			fail('Fix the box marked in red first.', btn);
			return;
		}
		if (composer?.querySelector('textarea').value.trim()) {
			btn.disabled = false;
			fail('Add or clear the text in the box first.', btn);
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
				picker.classList.remove('bl-has-error'); // the chips still show what is stored
			}
		});
		picker.addEventListener('click', e => {
			const btn = e.target.closest('[data-bl-term-remove]');
			if (!btn) return;
			const name = btn.closest('[data-bl-term]').dataset.blTerm;
			save(names().filter(n => n !== name));
		});
	}

	// Image fields: upload a file (chosen or dropped) or paste a URL; Remove clears it.
	for (const box of postId ? document.querySelectorAll('[data-bl-image-field]') : []) {
		const name = box.dataset.blImageField;
		const preview = box.querySelector('[data-bl-image-preview]');
		const fileInput = box.querySelector('input[type=file]');
		const urlInput = box.querySelector('input[type=url]');
		const remove = box.querySelector('[data-bl-image-remove]');
		const emptyText = box.querySelector('[data-bl-image-empty]');
		const setText = box.querySelector('[data-bl-image-set]');
		let current = urlInput.value;
		const failed = (message) => {
			box.classList.remove('bl-is-saving');
			box.classList.add('bl-has-error');
			fail(message, box);
		};
		const setValue = value => track((async () => {
			if (box.classList.contains('bl-is-saving')) {
				urlInput.value = current;
				return toast('Still saving…');
			}
			if (value === current) {
				urlInput.value = current;
				box.classList.remove('bl-has-error');
				return;
			}
			box.classList.add('bl-is-saving');
			box.classList.remove('bl-has-error');
			const r = await api('PUT', '/api/posts/' + postId + '/fields/' + encodeURIComponent(name), { value });
			if (!r.ok) return failed(r.data.error || 'Save failed.');
			box.classList.remove('bl-is-saving');
			current = urlInput.value = r.data.value;
			if (current) preview.src = current;
			else preview.removeAttribute('src');
			preview.hidden = !current;
			if (remove) remove.hidden = !current;
			if (emptyText) emptyText.hidden = Boolean(current);
			if (setText) setText.hidden = !current;
			emit('field-saved', { name, value: current, post: r.data.post });
			toast(current ? 'Saved' : 'Removed');
		})());
		const send = file => track((async () => {
			if (!file) return;
			if (box.classList.contains('bl-is-saving')) return toast('Still saving…');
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
			if (e.key === 'Escape') {
				urlInput.value = current;
				box.classList.remove('bl-has-error');
			}
		});
		remove?.addEventListener('click', () => setValue(''));
		box.addEventListener('dragover', e => {
			if (e.dataTransfer?.types.includes('Files')) e.preventDefault();
		});
		box.addEventListener('drop', e => {
			if (!e.dataTransfer?.files.length) return;
			e.preventDefault();
			const [file] = imagesIn(e.dataTransfer.files);
			if (!file) return toast(onlyImages, true);
			send(file);
		});
	}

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
		const pending = document.querySelector('.bl-is-editing, .bl-md-editor') ||
			composer?.querySelector('textarea').value.trim() ||
			[...document.querySelectorAll('[data-bl-term-picker] input')].some(i => i.value.trim());
		if (pending) e.preventDefault();
	});
})();
