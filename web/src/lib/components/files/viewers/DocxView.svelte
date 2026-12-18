<script lang="ts">
	// A Word document, read only, drawn with docx-preview (Apache-2.0),
	// which reads the file with JSZip (MIT, of its MIT or GPL-3.0 choice);
	// both load with this component alone. The document's own colors and
	// layout stay, on its own paper; nothing it holds runs (embedded HTML
	// is left out) and its links go only to web pages, email and its own
	// headings.
	//
	// It is drawn inside a frame of its own, which runs no script: the
	// library writes the document's style names, fonts and colors into CSS
	// as they are, so a crafted file could otherwise add rules for Mila's
	// whole page. In the frame its rules reach only the document.
	//
	// A phone starts with the text across the view, which reads at its width;
	// its page view scales each page down to fit.
	import Button from '../../Button.svelte';

	let { src, name, onfail }: { src: string; name: string; onfail?: () => void } = $props();

	const phone = matchMedia('(max-width: 720px)').matches;
	let paged = $state(!phone);
	let failed = $state('');
	let ready = $state(false);
	let frame = $state<HTMLIFrameElement>();
	let loaded = $state(false);
	let probe = $state<HTMLDivElement>();
	let bytes: ArrayBuffer | null = null;
	let from = '';

	// What the frame starts as: a place for the library's styles and one for
	// the document. Same origin, so this page can draw into it, and no
	// allow-scripts, so nothing in it can run.
	const SHELL =
		'<!doctype html><html><head><meta charset="utf-8"><title></title><style id="own"></style></head>' +
		'<body><div id="styles"></div><main id="doc"></main></body></html>';

	/** Keeps a link only to the web, email, or a place in the document. */
	function safeLinks(root: HTMLElement) {
		for (const a of root.querySelectorAll('a[href]')) {
			const href = a.getAttribute('href') ?? '';
			if (href.startsWith('#')) continue;
			let ok: boolean;
			try {
				ok = ['http:', 'https:', 'mailto:'].includes(new URL(href, location.href).protocol);
			} catch {
				ok = false;
			}
			if (!ok) {
				a.removeAttribute('href');
				continue;
			}
			if (!href.startsWith('mailto:')) {
				a.setAttribute('target', '_blank');
				a.setAttribute('rel', 'noopener noreferrer');
			}
		}
	}

	/**
	 * The frame's own rules: the pages on the app's backdrop (the frame's
	 * background, drawn by this page) with the app's font, spacing and
	 * shadow, as the probe beside the frame resolves them for the theme in
	 * use.
	 */
	function ownStyles(probe: HTMLElement): string {
		const cs = getComputedStyle(probe);
		const gap = cs.paddingTop;
		const side = cs.paddingLeft;
		return `html, body { margin: 0; background: transparent; }
body { font-family: ${cs.fontFamily}; }
body .docx-wrapper { background: none; padding: ${gap}; }
body .docx-wrapper > section.docx { box-shadow: ${cs.boxShadow}; margin-bottom: ${gap}; }
body.flowing section.docx { box-sizing: border-box; max-width: 100%; min-height: 100vh; margin: 0; padding: ${gap} ${side}; }
body.flowing img { max-width: 100%; height: auto; }${phone ? PHONE_FLOW : ''}`;
	}
	/** A phone's text across the view: its own margins, not the page's, and tables as wide as the view. */
	const PHONE_FLOW = `
body.flowing section.docx { width: auto !important; padding: 16px !important; }
body.flowing table { width: 100% !important; }
body.flowing td, body.flowing th { width: auto !important; overflow-wrap: anywhere; }`;

	/**
	 * The app's own fonts (its stylesheets' @font-face rules, each file's
	 * address made whole), so text with no font of its own reads as it does
	 * in the app. Only the faces the document uses are fetched.
	 */
	function appFonts(): string {
		const faces: string[] = [];
		for (const sheet of Array.from(document.styleSheets)) {
			let rules: CSSRuleList;
			try {
				rules = sheet.cssRules;
			} catch {
				continue; // Another site's sheet: none of the app's fonts.
			}
			const base = sheet.href ?? location.href;
			for (const rule of Array.from(rules)) {
				if (!(rule instanceof CSSFontFaceRule)) continue;
				faces.push(
					rule.cssText.replace(
						/url\((['"]?)([^'")]+)\1\)/g,
						(_, _q: string, u: string) => `url("${new URL(u, base).href}")`
					)
				);
			}
		}
		return faces.join('\n');
	}

	/**
	 * Keys pressed while the document has focus go on to the page around it,
	 * as they did when it was drawn in the page: the app's shortcuts still
	 * work, and the frame still scrolls with the keys the app leaves alone.
	 */
	function forwardKeys(doc: Document, to: HTMLIFrameElement) {
		doc.addEventListener('keydown', (e) => {
			const copy = new KeyboardEvent('keydown', e);
			if (!to.dispatchEvent(copy)) e.preventDefault();
		});
	}

	$effect(() => {
		const url = src;
		const page = paged;
		const into = frame;
		const shown = loaded;
		const look = probe;
		if (!into || !shown || !look) return;
		const doc = into.contentDocument;
		const body = doc?.getElementById('doc');
		const styleInto = doc?.getElementById('styles');
		if (!doc || !body || !styleInto) return;
		let stale = false;
		failed = '';
		ready = false;
		void (async () => {
			try {
				if (!bytes || from !== url) {
					const res = await fetch(url);
					if (!res.ok) throw new Error(String(res.status));
					bytes = await res.arrayBuffer();
					from = url;
				}
				const { renderAsync } = await import('docx-preview');
				if (stale) return;
				await renderAsync(bytes, body, styleInto, {
					className: 'docx',
					inWrapper: page,
					breakPages: page,
					ignoreWidth: !page,
					ignoreHeight: !page,
					ignoreFonts: true,
					ignoreLastRenderedPageBreak: true,
					useBase64URL: false,
					renderAltChunks: false,
					renderChanges: true,
					renderComments: false,
					renderHeaders: page,
					renderFooters: page,
					renderFootnotes: true,
					renderEndnotes: true
				});
				if (stale) return;
				safeLinks(body);
				doc.documentElement.lang = document.documentElement.lang;
				doc.documentElement.style.colorScheme = getComputedStyle(into).colorScheme;
				doc.title = name;
				doc.body.classList.toggle('flowing', !page);
				const own = doc.getElementById('own');
				if (own) own.textContent = appFonts() + '\n' + ownStyles(look);
				fitPages(doc, into, page);
				ready = true;
			} catch {
				if (stale) return;
				body.replaceChildren();
				styleInto.replaceChildren();
				failed = "Mila couldn't read this document.";
				onfail?.();
			}
		})();
		return () => {
			stale = true;
		};
	});

	/** On a phone, pages wider than the view are scaled down to fit it. */
	function fitPages(doc: Document, into: HTMLIFrameElement, page: boolean) {
		doc.documentElement.style.zoom = '';
		if (!phone || !page) return;
		// The widest page and the wrapper's room around it: a centered page
		// wider than the view runs off both sides, which scrollWidth misses.
		const wrapper = doc.querySelector<HTMLElement>('.docx-wrapper');
		const pages = [...doc.querySelectorAll<HTMLElement>('section.docx')];
		if (!wrapper || !pages.length) return;
		const side = parseFloat(getComputedStyle(wrapper).paddingLeft) || 0;
		const wide = Math.max(...pages.map((p) => p.offsetWidth)) + 2 * side;
		const room = into.clientWidth;
		if (wide > room && room > 0) doc.documentElement.style.zoom = String(room / wide);
	}

	function onload() {
		const doc = frame?.contentDocument;
		if (!frame || !doc?.getElementById('doc')) return;
		forwardKeys(doc, frame);
		loaded = true;
	}
</script>

<div class="docx-view">
	<div class="bar" role="toolbar" aria-label="Document">
		<Button
			size="sm"
			variant="ghost"
			aria-pressed={paged}
			title="Show the document's pages, or its text across the view"
			onclick={() => (paged = !paged)}>Page view</Button
		>
	</div>
	{#if failed}
		<p class="failed" role="alert">{failed}</p>
	{:else if !ready}
		<p class="loading">Reading {name}…</p>
	{/if}
	<div class="probe" bind:this={probe} aria-hidden="true"></div>
	<iframe
		class="body"
		class:hidden={!!failed}
		bind:this={frame}
		title={name}
		srcdoc={SHELL}
		sandbox="allow-same-origin allow-popups allow-popups-to-escape-sandbox allow-top-navigation-to-custom-protocols"
		{onload}
	></iframe>
</div>

<style>
	.docx-view {
		display: flex;
		flex-direction: column;
		height: 100%;
		min-height: 0;
	}
	.bar {
		display: flex;
		align-items: center;
		gap: var(--space-2);
		padding: var(--space-2) var(--space-3) calc(var(--space-2) + 1px - var(--border-width));
		border-bottom: var(--border-width) solid var(--border);
	}
	.loading,
	.failed {
		padding: var(--space-5);
		font-size: var(--text-sm);
		color: var(--text-secondary);
	}
	.failed {
		color: var(--text-primary);
	}
	/* Never shown: it resolves the font, spacing and shadow the frame's pages use. */
	.probe {
		display: none;
		padding: var(--space-5) var(--space-6);
		box-shadow: var(--shadow-md);
	}
	.body {
		flex: 1;
		min-height: 0;
		width: 100%;
		border: 0;
		display: block;
		background: var(--surface-2);
	}
	.body.hidden {
		display: none;
	}
	.body:focus-visible {
		outline: none;
		box-shadow: inset var(--focus-ring);
	}
</style>
