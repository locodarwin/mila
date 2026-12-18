<script lang="ts">
	// A PDF, drawn with pdf.js (files/pdf.ts), which loads with this
	// component alone. Pages are drawn as they come near the view, at the
	// screen's own density, and again when the zoom changes; their words lie
	// over each picture, so they can be selected and found.
	import ChevronLeft from '@lucide/svelte/icons/chevron-left';
	import ChevronRight from '@lucide/svelte/icons/chevron-right';
	import ZoomIn from '@lucide/svelte/icons/zoom-in';
	import ZoomOut from '@lucide/svelte/icons/zoom-out';
	import Button from '../../Button.svelte';
	import {
		openPdf,
		TextLayer,
		type PDFDocumentLoadingTask,
		type PDFDocumentProxy
	} from '../../../files/pdf';

	let { src, name, onfail }: { src: string; name: string; onfail?: () => void } = $props();

	const ZOOMS = [0.25, 0.5, 0.75, 1, 1.25, 1.5, 2, 3, 4];
	/** The room around the pages: less on a phone. */
	const GAP = matchMedia('(max-width: 720px)').matches ? 8 : 16;

	let doc: PDFDocumentProxy | null = null;
	let loading: PDFDocumentLoadingTask | null = null;
	let count = $state(0);
	// Each page's size at 100%, the first page's until a page is read.
	let sizes = $state.raw<{ w: number; h: number }[]>([]);
	let current = $state(1);
	let zoom = $state<number | 'fit'>('fit');
	let width = $state(0);
	let failed = $state('');
	let body = $state<HTMLDivElement>();

	const widest = $derived(sizes.reduce((m, s) => Math.max(m, s.w), 0));
	const scale = $derived(
		zoom === 'fit'
			? widest && width
				? Math.max(0.1, Math.min(4, (width - 2 * GAP) / widest))
				: 1
			: zoom
	);

	interface Drawn {
		el: HTMLElement;
		scale: number;
		cancel: (() => void) | null;
		near: boolean;
	}
	// eslint-disable-next-line svelte/prefer-svelte-reactivity -- the pages drawn, which nothing shows
	const pages = new Map<number, Drawn>();

	$effect(() => {
		const from = src;
		let stale = false;
		count = 0;
		failed = '';
		sizes = [];
		current = 1;
		void (async () => {
			try {
				const res = await fetch(from);
				if (!res.ok) throw new Error(String(res.status));
				const data = await res.arrayBuffer();
				if (stale) return;
				const task = openPdf(data);
				loading = task;
				const opened = await task.promise;
				if (stale) return;
				doc = opened;
				const first = (await opened.getPage(1)).getViewport({ scale: 1 });
				sizes = Array.from({ length: opened.numPages }, () => ({
					w: first.width,
					h: first.height
				}));
				count = opened.numPages;
			} catch (err) {
				if (stale) return;
				failed =
					err instanceof Error && err.name === 'PasswordException'
						? "This PDF has a password, so Mila can't show it."
						: "Mila couldn't read this PDF.";
				onfail?.();
			}
		})();
		return () => {
			stale = true;
			for (const p of pages.values()) p.cancel?.();
			pages.clear();
			void loading?.destroy();
			loading = null;
			doc = null;
		};
	});

	// Pages near the view are drawn; the rest wait.
	let observer: IntersectionObserver | null = null;
	$effect(() => {
		if (!body) return;
		const seen = new IntersectionObserver(
			(entries) => {
				for (const e of entries) {
					const n = Number((e.target as HTMLElement).dataset.page);
					const p = pages.get(n);
					if (!p) continue;
					p.near = e.isIntersecting;
					if (p.near) void draw(n);
				}
			},
			{ root: body, rootMargin: '100% 0px' }
		);
		observer = seen;
		for (const p of pages.values()) seen.observe(p.el);
		return () => {
			seen.disconnect();
			observer = null;
		};
	});

	function watch(el: HTMLElement, n: number) {
		pages.set(n, { el, scale: 0, cancel: null, near: false });
		observer?.observe(el);
		return {
			destroy() {
				observer?.unobserve(el);
				pages.get(n)?.cancel?.();
				pages.delete(n);
			}
		};
	}

	// A new zoom draws the pages near the view again.
	$effect(() => {
		const s = scale;
		for (const [n, p] of pages) if (p.near && p.scale !== s) void draw(n);
	});

	async function draw(n: number) {
		const p = pages.get(n);
		if (!p || !doc || p.scale === scale) return;
		const want = scale;
		p.cancel?.();
		p.scale = want;
		try {
			const page = await doc.getPage(n);
			const base = page.getViewport({ scale: 1 });
			if (sizes[n - 1]?.w !== base.width || sizes[n - 1]?.h !== base.height) {
				const next = sizes.slice();
				next[n - 1] = { w: base.width, h: base.height };
				sizes = next;
			}
			if (pages.get(n) !== p || p.scale !== want) return;
			const viewport = page.getViewport({ scale: want });
			const dpr = window.devicePixelRatio || 1;
			const canvas = document.createElement('canvas');
			canvas.width = Math.floor(viewport.width * dpr);
			canvas.height = Math.floor(viewport.height * dpr);
			canvas.style.width = `${Math.floor(viewport.width)}px`;
			canvas.style.height = `${Math.floor(viewport.height)}px`;
			const task = page.render({
				canvas,
				viewport,
				transform: dpr === 1 ? undefined : [dpr, 0, 0, dpr, 0, 0]
			});
			p.cancel = () => task.cancel();
			await task.promise;
			if (pages.get(n) !== p || p.scale !== want) return;
			const words = document.createElement('div');
			words.className = 'words';
			words.style.setProperty('--total-scale-factor', String(want));
			const layer = new TextLayer({
				textContentSource: page.streamTextContent(),
				container: words,
				viewport
			});
			p.el.replaceChildren(canvas, words);
			await layer.render().catch(() => undefined);
		} catch {
			// Cancelled for a newer zoom, or a page that could not be drawn:
			// it stays as it was, and is tried again when it next comes near.
			if (p.scale === want) p.scale = 0;
		}
	}

	function follow() {
		if (!body) return;
		const mark = body.scrollTop + body.clientHeight * 0.3;
		let at = 1;
		for (const [n, p] of pages) if (p.el.offsetTop <= mark && n > at) at = n;
		current = at;
	}

	function go(n: number) {
		const to = Math.max(1, Math.min(count, Math.round(n) || 1));
		current = to;
		pages.get(to)?.el.scrollIntoView({ block: 'start' });
	}

	function zoomTo(next: number | 'fit') {
		const page = current;
		zoom = next;
		requestAnimationFrame(() => pages.get(page)?.el.scrollIntoView({ block: 'start' }));
	}
	const zoomIn = () => zoomTo(ZOOMS.find((z) => z > scale + 0.001) ?? ZOOMS[ZOOMS.length - 1]);
	const zoomOut = () => zoomTo([...ZOOMS].reverse().find((z) => z < scale - 0.001) ?? ZOOMS[0]);
</script>

<div class="pdf">
	<div class="bar" role="toolbar" aria-label="Pages and zoom">
		<Button
			size="sm"
			variant="ghost"
			aria-label="Previous page"
			disabled={current <= 1}
			onclick={() => go(current - 1)}><ChevronLeft size={16} /></Button
		>
		<label class="page-no">
			<span class="word">Page</span>
			<input
				type="number"
				min="1"
				max={count || 1}
				value={current}
				disabled={!count}
				onchange={(e) => go(Number(e.currentTarget.value))}
			/>
			<span>of {count || '…'}</span>
		</label>
		<Button
			size="sm"
			variant="ghost"
			aria-label="Next page"
			disabled={current >= count}
			onclick={() => go(current + 1)}><ChevronRight size={16} /></Button
		>
		<span class="gap" aria-hidden="true"></span>
		<Button
			size="sm"
			variant="ghost"
			aria-label="Zoom out"
			disabled={scale <= ZOOMS[0]}
			onclick={zoomOut}><ZoomOut size={16} /></Button
		>
		<span class="zoom" aria-label="Zoom">{Math.round(scale * 100)}%</span>
		<Button
			size="sm"
			variant="ghost"
			aria-label="Zoom in"
			disabled={scale >= ZOOMS[ZOOMS.length - 1]}
			onclick={zoomIn}><ZoomIn size={16} /></Button
		>
		<Button
			size="sm"
			variant="ghost"
			aria-pressed={zoom === 'fit'}
			title="Make the pages as wide as the view"
			onclick={() => zoomTo('fit')}>Fit<span class="word"> width</span></Button
		>
	</div>
	{#if failed}
		<p class="failed" role="alert">{failed}</p>
	{:else}
		<!-- It scrolls, so it takes the keys that scroll it. -->
		<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
		<div
			class="body"
			bind:this={body}
			bind:clientWidth={width}
			onscroll={follow}
			role="region"
			aria-label={count ? `${name}, page ${current} of ${count}` : name}
			tabindex="0"
		>
			{#if !count}
				<p class="loading">Reading {name}…</p>
			{/if}
			{#each sizes as s, i (i)}
				<div
					class="page"
					data-page={i + 1}
					role="group"
					aria-label={`Page ${i + 1}`}
					style:width="{Math.floor(s.w * scale)}px"
					style:height="{Math.floor(s.h * scale)}px"
					use:watch={i + 1}
				></div>
			{/each}
		</div>
	{/if}
</div>

<style>
	.pdf {
		display: flex;
		flex-direction: column;
		height: 100%;
		min-height: 0;
	}
	.bar {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-1);
		padding: var(--space-2) var(--space-3) calc(var(--space-2) + 1px - var(--border-width));
		border-bottom: var(--border-width) solid var(--border);
	}
	.page-no {
		display: inline-flex;
		align-items: center;
		gap: var(--space-2);
		font-size: var(--text-sm);
		color: var(--text-secondary);
	}
	.page-no input {
		width: 4.5em;
		min-height: max(var(--tap-min), 28px);
		padding: 0 calc(var(--space-2) - 1px);
		border: var(--border-width) solid var(--input-border);
		border-radius: var(--input-radius);
		background: var(--surface-0);
		color: var(--text-primary);
		font: inherit;
		font-size: var(--text-sm);
	}
	.gap {
		width: var(--space-3);
	}
	.zoom {
		min-width: 3.5em;
		font-size: var(--text-sm);
		color: var(--text-secondary);
		text-align: center;
		font-variant-numeric: tabular-nums;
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
	.body {
		flex: 1;
		min-height: 0;
		overflow: auto;
		display: flex;
		flex-direction: column;
		align-items: center;
		gap: 16px;
		padding: 16px;
		background: var(--surface-2);
	}
	.body:focus-visible {
		outline: none;
		box-shadow: inset var(--focus-ring);
	}
	.page {
		position: relative;
		flex: none;
		background: var(--surface-0);
		box-shadow: var(--shadow-md);
	}
	.page :global(canvas) {
		display: block;
	}
	/* A phone: the controls on one row, the pages with less room around them. */
	@media (max-width: 720px) {
		.bar {
			flex-wrap: nowrap;
			gap: 0;
			padding: 0 var(--space-1);
			overflow-x: auto;
			scrollbar-width: none;
		}
		.bar .word {
			position: absolute;
			width: 1px;
			height: 1px;
			overflow: hidden;
			clip-path: inset(50%);
			white-space: nowrap;
		}
		.page-no {
			flex: none;
			gap: var(--space-1);
		}
		.page-no input {
			width: 3.2em;
			text-align: center;
			appearance: textfield;
		}
		.page-no input::-webkit-inner-spin-button,
		.page-no input::-webkit-outer-spin-button {
			appearance: none;
			margin: 0;
		}
		.gap {
			flex: 1;
			min-width: var(--space-2);
		}
		.zoom {
			min-width: 3em;
		}
		.bar :global(.button) {
			flex: none;
			justify-content: center;
		}
		.body {
			gap: var(--space-2);
			padding: var(--space-2);
		}
		/* The app's title bar is .page too (base.css): its padding pushed
		   the picture off the page's right edge. */
		.page {
			display: block;
			padding: 0;
			border-bottom: none;
		}
	}
	/* pdf.js's text layer: the page's words, unseen, over its picture. */
	.page :global(.words) {
		position: absolute;
		inset: 0;
		overflow: clip;
		line-height: 1;
		text-align: initial;
		text-size-adjust: none;
		forced-color-adjust: none;
		transform-origin: 0 0;
		z-index: 0;
	}
	.page :global(.words :is(span, br)) {
		position: absolute;
		color: transparent;
		white-space: pre;
		cursor: text;
		transform-origin: 0% 0%;
	}
	.page :global(.words > :not(.markedContent)),
	.page :global(.words .markedContent span:not(.markedContent)) {
		z-index: 1;
		font-size: calc(var(--total-scale-factor) * var(--font-height, 0));
		transform: rotate(var(--rotate, 0deg)) scaleX(var(--scale-x, 1));
	}
	.page :global(.words .markedContent) {
		display: contents;
	}
	.page :global(.words .endOfContent) {
		display: block;
		position: absolute;
		inset: 100% 0 0;
		z-index: 0;
		cursor: default;
		user-select: none;
	}
</style>
