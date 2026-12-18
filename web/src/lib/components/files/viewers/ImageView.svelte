<script lang="ts">
	// A picture: fitted to the room, or at its own size and larger, with
	// the folder's next and previous pictures a key away. An SVG is drawn as
	// a picture, so it runs nothing and loads nothing. Two fingers zoom it.
	import ChevronLeft from '@lucide/svelte/icons/chevron-left';
	import ChevronRight from '@lucide/svelte/icons/chevron-right';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { kindOf } from '../../../files';
	import { engine } from '../../../sync/engine.svelte';
	import type { StoredFile } from '../../../sync/entities';
	import Button from '../../Button.svelte';

	interface Props {
		ws: string;
		src: string;
		file: StoredFile;
		mime: string;
		onfail?: () => void;
	}

	let { ws, src, file, mime, onfail }: Props = $props();
	let url = $state('');
	let size = $state<{ w: number; h: number } | null>(null);
	/** Fitted, or a scale of its own size. */
	let zoom = $state<number | null>(null);

	$effect(() => {
		const from = src;
		let made = '';
		let stale = false;
		url = '';
		size = null;
		zoom = null;
		void (async () => {
			try {
				const res = await fetch(from);
				if (!res.ok) throw new Error(String(res.status));
				const blob = await res.blob();
				if (stale) return;
				// The type the server keeps, so an SVG shows even when it was sent as bytes.
				made = URL.createObjectURL(new Blob([blob], { type: mime || blob.type }));
				url = made;
			} catch {
				if (!stale) onfail?.();
			}
		})();
		return () => {
			stale = true;
			if (made) URL.revokeObjectURL(made);
		};
	});

	// The pictures in the same folder, for next and previous.
	const siblings = $derived(
		(engine.replica(ws)?.files(file.projectId, file.folderId) ?? []).filter(
			(f) => kindOf(f.name, f.current?.mime) === 'image'
		)
	);
	const at = $derived(siblings.findIndex((f) => f.id === file.id));
	function step(by: number) {
		if (siblings.length < 2 || at < 0) return;
		const next = siblings[(at + by + siblings.length) % siblings.length];
		const u = new URL(page.url.href);
		u.searchParams.set('file', next.id);
		// eslint-disable-next-line svelte/no-navigation-without-resolve -- same page, new query
		void goto(u, { replaceState: true });
	}
	function keys(e: KeyboardEvent) {
		if (e.key === 'ArrowRight') step(1);
		else if (e.key === 'ArrowLeft') step(-1);
		else if (e.key === '+' || e.key === '=') zoomBy(1.25);
		else if (e.key === '-') zoomBy(0.8);
		else return;
		e.preventDefault();
	}
	let box = $state<HTMLDivElement>();
	function fitScale() {
		if (!box || !size) return 1;
		return Math.min(1, box.clientWidth / size.w, box.clientHeight / size.h);
	}
	function zoomBy(f: number) {
		const from = zoom ?? fitScale();
		zoom = Math.min(8, Math.max(0.05, from * f));
	}

	// Two fingers apart or together zoom; one finger scrolls, as ever.
	// eslint-disable-next-line svelte/prefer-svelte-reactivity -- the fingers down, which nothing shows
	const fingers = new Map<number, { x: number; y: number }>();
	let pinch: { gap: number; zoom: number } | null = null;
	const spread = () => {
		const [a, b] = [...fingers.values()];
		return Math.hypot(a.x - b.x, a.y - b.y);
	};
	function down(e: PointerEvent) {
		if (e.pointerType !== 'touch') return;
		fingers.set(e.pointerId, { x: e.clientX, y: e.clientY });
		if (fingers.size === 2 && size) pinch = { gap: spread(), zoom: zoom ?? fitScale() };
	}
	function move(e: PointerEvent) {
		if (!fingers.has(e.pointerId)) return;
		fingers.set(e.pointerId, { x: e.clientX, y: e.clientY });
		if (!pinch || fingers.size !== 2 || pinch.gap < 1) return;
		zoom = Math.min(8, Math.max(0.05, (pinch.zoom * spread()) / pinch.gap));
	}
	function up(e: PointerEvent) {
		fingers.delete(e.pointerId);
		if (fingers.size < 2) pinch = null;
	}
</script>

<div class="image">
	<div class="bar" role="toolbar" aria-label="Picture">
		{#if size}<span class="note">{size.w} × {size.h}</span>{/if}
		<span class="spacer phone-only"></span>
		<Button size="sm" aria-label="Zoom out" onclick={() => zoomBy(0.8)}>−</Button>
		<Button size="sm" aria-pressed={zoom === null} onclick={() => (zoom = null)}>Fit</Button>
		<Button size="sm" aria-label="Zoom in" onclick={() => zoomBy(1.25)}>+</Button>
		{#if siblings.length > 1}
			<span class="spacer"></span>
			<Button size="sm" aria-label="Previous picture in this folder" onclick={() => step(-1)}
				><ChevronLeft size={16} /></Button
			>
			<span class="note">{at + 1} of {siblings.length}</span>
			<Button size="sm" aria-label="Next picture in this folder" onclick={() => step(1)}
				><ChevronRight size={16} /></Button
			>
		{/if}
	</div>
	<!-- the picture scrolls, so keys reach it -->
	<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
	<div
		class="room"
		class:fit={zoom === null}
		bind:this={box}
		tabindex="0"
		role="group"
		aria-label={file.name}
		onkeydown={keys}
		onpointerdown={down}
		onpointermove={move}
		onpointerup={up}
		onpointercancel={up}
	>
		{#if url}
			<img
				src={url}
				alt={file.name}
				style:width={zoom !== null && size ? `${size.w * zoom}px` : undefined}
				onload={(e) => {
					const img = e.currentTarget as HTMLImageElement;
					size = { w: img.naturalWidth, h: img.naturalHeight };
				}}
				onerror={() => onfail?.()}
			/>
		{/if}
	</div>
</div>

<style>
	.image {
		display: flex;
		flex-direction: column;
		height: 100%;
		min-height: 0;
	}
	.bar {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-2);
		padding: var(--space-2) var(--space-3) calc(var(--space-2) + 1px - var(--border-width));
		border-bottom: var(--border-width) solid var(--border);
	}
	.spacer {
		flex: 1;
	}
	.note {
		color: var(--text-secondary);
		font-size: var(--text-sm);
	}
	.room {
		display: grid;
		flex: 1;
		place-items: center;
		min-height: 0;
		padding: var(--space-4);
		overflow: auto;
		background: var(--surface-1);
	}
	.room:focus-visible {
		outline: none;
		box-shadow: inset var(--focus-ring);
	}
	.fit img {
		max-width: 100%;
		max-height: 100%;
		object-fit: contain;
	}
	img {
		max-width: none;
		box-shadow: var(--shadow-lg);
	}
	.phone-only {
		display: none;
	}
	/* A phone: the controls on one row, the picture with less room around it;
	   two fingers zoom it here, not the page. */
	@media (max-width: 720px) {
		.bar {
			flex-wrap: nowrap;
			gap: var(--space-1);
			padding: var(--space-1) var(--space-2) var(--space-1) var(--space-4);
		}
		.phone-only {
			display: block;
		}
		.bar :global(.button) {
			justify-content: center;
		}
		.room {
			padding: var(--space-2);
			touch-action: pan-x pan-y;
		}
	}
</style>
