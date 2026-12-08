<script lang="ts">
	// A Word document or Excel workbook edited in place: WordCraft or
	// GridCraft (Apache-2.0 or MIT, WebAssembly), served on an origin of
	// their own (MILA_OFFICE_ORIGIN). This frames their relay page there,
	// which frames the editor and passes the bridge's messages on; nothing
	// of the editor shares Mila's origin. The editor's wasm loads only inside
	// the frame, and this component only when Edit is chosen. The messages
	// are read by office.ts: the file goes in on ready, a Save of it comes
	// back as bytes the viewer uploads as a new version (onsave), Save As
	// and exports are offered as downloads, and unsaved changes guard
	// leaving the page.
	import { beforeNavigate } from '$app/navigation';
	import { onMount, untrack } from 'svelte';
	import { session } from '../../session.svelte';
	import { toasts } from '../../toasts.svelte';
	import {
		bridgeName,
		editorUrl,
		OFFICE_NAMES,
		officeMime,
		readMessage,
		saveKind,
		type OfficeApp
	} from '../../office';
	import Button from '../Button.svelte';

	interface Props {
		/** The editors' origin, the only one heard from or sent to. */
		origin: string;
		app: OfficeApp;
		/** The file's name, as the editor opens and saves it. */
		name: string;
		/** Where the bytes of the version being edited are served. */
		src: string;
		/** Uploads a Save as a new version; throws (having said why) when it fails. */
		onsave: (bytes: Blob) => Promise<void>;
		/** Whether anything is unsaved: changes in the editor, or a save not stored. */
		onunsaved?: (unsaved: boolean) => void;
		ondownload: () => void;
		onclose: () => void;
	}

	let { origin, app, name, src, onsave, onunsaved, ondownload, onclose }: Props = $props();

	const title = $derived(OFFICE_NAMES[app]);
	let frame = $state<HTMLIFrameElement>();
	// The page's address is fixed once open: a new one would reload the editor.
	const url = untrack(() => editorUrl(origin, app, session.user?.name ?? ''));
	/** The editor said it couldn't start or couldn't take the file. */
	let failed = $state<string | null>(null);
	let started = $state(false);
	let appDirty = $state(false);
	/** Saves handed to Mila and not yet stored, and whether the last one failed. */
	let saving = $state(0);
	let lost = $state(false);
	const unsaved = $derived(appDirty || saving > 0 || lost);
	$effect(() => onunsaved?.(unsaved));

	/** The version's bytes, fetched while the editor loads. */
	let bytes: Promise<ArrayBuffer> | null = null;
	function fetchBytes(): Promise<ArrayBuffer> {
		bytes ??= fetch(src).then((res) => {
			if (!res.ok) throw new Error(String(res.status));
			return res.arrayBuffer();
		});
		return bytes;
	}

	async function sendFile() {
		let data: ArrayBuffer;
		try {
			// A copy each time: the bytes are transferred, and a reloaded
			// editor asks again.
			data = (await fetchBytes()).slice(0);
		} catch {
			bytes = null;
			failed = `Mila couldn't fetch ${name} for ${title}.`;
			return;
		}
		frame?.contentWindow?.postMessage(
			{ type: `${app}:open`, name: bridgeName(name), bytes: data },
			origin,
			[data]
		);
	}

	/** Saves one at a time, in the order the editor made them. */
	let queue: Promise<void> = Promise.resolve();
	function store(blob: Blob) {
		saving += 1;
		queue = queue.then(async () => {
			try {
				await onsave(blob);
				lost = false;
			} catch {
				// The editor counts a save as done once handed over.
				lost = true;
			} finally {
				saving -= 1;
			}
		});
	}

	function download(blob: Blob, as: string) {
		const href = URL.createObjectURL(blob);
		const a = document.createElement('a');
		a.href = href;
		a.download = as;
		a.click();
		setTimeout(() => URL.revokeObjectURL(href), 60_000);
		toasts.show(`Downloaded ${as}. Save As and exports go to your downloads, not to Files.`);
	}

	function heard(e: MessageEvent) {
		// Only the relay in this frame, on the editors' origin.
		if (!frame || e.source === null || e.source !== frame.contentWindow || e.origin !== origin)
			return;
		const m = readMessage(app, e.data);
		if (!m) return;
		switch (m.kind) {
			case 'ready':
				started = true;
				failed = null;
				void sendFile();
				break;
			case 'save': {
				const blob = new Blob([m.bytes], { type: officeMime(m.name) });
				if (saveKind(app, m, name) === 'version') store(blob);
				else download(blob, m.name);
				break;
			}
			case 'dirty':
				appDirty = m.dirty;
				break;
			case 'failed':
				failed = m.error || `${title} stopped.`;
				break;
		}
	}

	onMount(() => {
		void fetchBytes().catch(() => undefined);
		window.addEventListener('message', heard);
		return () => window.removeEventListener('message', heard);
	});

	const LEAVE = 'Leave the editor? Changes not saved to Mila will be lost.';
	beforeNavigate((nav) => {
		if (!unsaved) return;
		// Closing the tab or leaving Mila: the browser asks (beforeunload).
		if (nav.type === 'leave') return;
		if (!confirm(LEAVE)) nav.cancel();
	});
	function beforeUnload(e: BeforeUnloadEvent) {
		if (!unsaved) return;
		e.preventDefault();
	}
</script>

<svelte:window onbeforeunload={beforeUnload} />

<div class="office">
	<div class="status" role="status">
		{#if failed && !started}
			<!-- Shown below instead of the editor. -->
		{:else if saving > 0}
			Saving to Mila…
		{:else if lost}
			<span class="warn">The last save didn't reach Mila. Save again in {title}.</span>
		{:else if appDirty}
			Unsaved changes. Save in {title} to make a new version.
		{:else}
			Each Save in {title} makes a new version.
		{/if}
	</div>
	{#if failed}
		<div class="failed" role="alert">
			<strong>{started ? `${title} couldn't open this file` : `${title} couldn't start`}</strong>
			<p>{failed}</p>
			<p>Download the file to edit it in another app.</p>
			<div class="row">
				<Button variant="primary" onclick={ondownload}>Download</Button>
				<Button onclick={onclose}>Back to the view</Button>
			</div>
		</div>
	{/if}
	<!-- allow-same-origin keeps the frame's own origin, the editors', so the
	     relay and the editor share it; it is never Mila's. Not allowed: moving
	     Mila's tab, forms, or downloads (saves come here as bytes). -->
	<iframe
		bind:this={frame}
		class:hidden={failed !== null && !started}
		src={url}
		title={`${title}, editing ${name}`}
		allow="clipboard-read; clipboard-write; fullscreen"
		allowfullscreen
		sandbox="allow-scripts allow-same-origin allow-popups allow-modals"
		referrerpolicy="no-referrer"
	></iframe>
</div>

<style>
	.office {
		display: flex;
		flex: 1;
		flex-direction: column;
		min-height: 0;
	}
	.status {
		padding: var(--space-1) var(--space-4);
		border-bottom: var(--border-width) solid var(--border);
		color: var(--text-secondary);
		font-size: var(--text-xs);
	}
	.warn {
		color: var(--danger);
	}
	.failed {
		display: grid;
		justify-items: center;
		gap: var(--space-2);
		padding: var(--space-5);
		text-align: center;
	}
	.failed p {
		max-width: 52ch;
		margin: 0;
		color: var(--text-secondary);
	}
	.row {
		display: flex;
		flex-wrap: wrap;
		justify-content: center;
		gap: var(--space-2);
	}
	iframe {
		flex: 1;
		width: 100%;
		min-height: 0;
		border: 0;
	}
	.hidden {
		display: none;
	}
</style>
