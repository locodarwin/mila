<script lang="ts">
	// A Word document, read only, drawn in the page with docx-preview
	// (Apache-2.0), which reads the file with JSZip (MIT, of its MIT or
	// GPL-3.0 choice); both load with this component alone. The document's
	// own colors and layout stay, on its own paper; nothing it holds runs
	// (embedded HTML is left out) and its links go only to web pages, email
	// and its own headings.
	import Button from '../../Button.svelte';

	let { src, name, onfail }: { src: string; name: string; onfail?: () => void } = $props();

	let paged = $state(true);
	let failed = $state('');
	let ready = $state(false);
	let body = $state<HTMLDivElement>();
	let styles = $state<HTMLDivElement>();
	let bytes: ArrayBuffer | null = null;
	let from = '';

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

	$effect(() => {
		const url = src;
		const page = paged;
		const into = body;
		const styleInto = styles;
		if (!into || !styleInto) return;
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
				await renderAsync(bytes, into, styleInto, {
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
				safeLinks(into);
				ready = true;
			} catch {
				if (stale) return;
				into.replaceChildren();
				failed = "Mila couldn't read this document.";
				onfail?.();
			}
		})();
		return () => {
			stale = true;
		};
	});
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
	<div class="styles" bind:this={styles}></div>
	<!-- It scrolls, so it takes the keys that scroll it. -->
	<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
	<div
		class="body"
		class:flowing={!paged}
		class:hidden={!!failed}
		bind:this={body}
		role="document"
		aria-label={name}
		tabindex="0"
	></div>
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
	.styles {
		display: none;
	}
	.body {
		flex: 1;
		min-height: 0;
		overflow: auto;
		background: var(--surface-2);
	}
	.body.hidden {
		display: none;
	}
	.body:focus-visible {
		outline: none;
		box-shadow: inset var(--focus-ring);
	}
	/* The pages, on the app's own backdrop rather than the library's. */
	.body :global(.docx-wrapper) {
		background: none;
		padding: var(--space-5);
	}
	.body :global(.docx-wrapper > section.docx) {
		box-shadow: var(--shadow-md);
		margin-bottom: var(--space-5);
	}
	/* The text across the view: one sheet of paper, as wide as there is room. */
	.body.flowing :global(section.docx) {
		box-sizing: border-box;
		max-width: 100%;
		min-height: 100%;
		margin: 0;
		padding: var(--space-5) var(--space-6);
	}
	.body.flowing :global(img) {
		max-width: 100%;
		height: auto;
	}
</style>
