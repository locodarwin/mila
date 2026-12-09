<script lang="ts">
	// Choosing an image for a task's notes or a wiki page: one of the task's
	// or page's own image files, or a new one uploaded to it, picked or
	// dropped on the dialog (several dropped go in, in order); an image in
	// Files, copied into the task's or page's files as it is now
	// (ImageFiles, loaded when that source is opened); or one from another
	// site's address, which Mila's server fetches once into its files. Loaded
	// with the editor's tools (DocTools).
	import ImagePlus from '@lucide/svelte/icons/image-plus';
	import type { Component } from 'svelte';
	import { versionUrl } from '../../files';
	import { engine } from '../../sync/engine.svelte';
	import type { DocTarget } from '../../sync/docs';
	import type { StoredFile } from '../../sync/entities';
	import { toasts } from '../../toasts.svelte';
	import {
		altOf,
		fetchImage,
		fileUrl,
		IMAGE_TYPES,
		MAX_UPLOAD,
		offline,
		uploadFile,
		uploadImages
	} from '../../uploads';
	import Announcer from '../Announcer.svelte';

	interface Props {
		ws: string;
		target: DocTarget;
		/** Whether the dialog is open; closing it sets this false. */
		open: boolean;
		/** Puts the images chosen in the document, in order: each one's address and alt text. */
		onpick: (images: { src: string; alt: string }[]) => void;
	}

	let { ws, target, open = $bindable(), onpick }: Props = $props();
	const uid = $props.id();
	let dialog = $state<HTMLDialogElement>();
	let busy = $state(false);
	const images = $derived.by(() => {
		const r = engine.replica(ws);
		const files =
			target.kind === 'task' ? r?.attachments(target.id) : r?.pageAttachments(target.id);
		return (files ?? []).filter((f) => IMAGE_TYPES.includes(f.mime));
	});
	const where = $derived(target.kind === 'task' ? 'task' : 'page');
	const projectId = $derived.by(() => {
		const r = engine.replica(ws);
		return (target.kind === 'task' ? r?.task(target.id) : r?.page(target.id))?.projectId ?? null;
	});

	/** Where the images come from: the task's or page's own, or Files. */
	let source = $state<'own' | 'files'>('own');
	let Files = $state.raw<Component<Record<string, unknown>>>();
	function showFiles() {
		source = 'files';
		if (!Files) void import('./ImageFiles.svelte').then((m) => (Files = m.default as never));
	}

	$effect(() => {
		if (open && dialog && !dialog.open) dialog.showModal();
		else if (!open && dialog?.open) dialog.close();
	});

	function pick(id: string, filename: string) {
		open = false;
		onpick([{ src: fileUrl(ws, id), alt: altOf(filename) }]);
	}

	/** Uploads the images among `files`, in order, and puts in each one uploaded. */
	async function put(files: File[]) {
		if (busy || !files.length) return;
		busy = true;
		const done = await uploadImages(ws, target, files).finally(() => (busy = false));
		if (!done.length) return;
		open = false;
		onpick(done.map((f) => ({ src: fileUrl(ws, f.id), alt: altOf(f.name) })));
	}

	/** A file in Files: its version as it is now, copied into the task's or page's files. */
	async function copy(f: StoredFile) {
		const v = f.current;
		if (busy || !v) return;
		if (v.size > MAX_UPLOAD) {
			toasts.error('Images can be at most 25 MB.');
			return;
		}
		if (offline()) {
			toasts.error('Adding an image needs a connection.');
			return;
		}
		busy = true;
		try {
			const res = await fetch(versionUrl(ws, v.id));
			if (!res.ok) throw new Error('That file could not be read.');
			const file = new File([await res.blob()], f.name, { type: v.mime });
			const id = await uploadFile(ws, target, file);
			open = false;
			onpick([{ src: fileUrl(ws, id), alt: altOf(f.name) }]);
		} catch (err) {
			toasts.error(
				err instanceof TypeError
					? 'Adding an image needs a connection.'
					: err instanceof Error
						? err.message
						: 'The image could not be copied.'
			);
		} finally {
			busy = false;
		}
	}

	// An image by its address, fetched by Mila's server.
	let address = $state('');
	let problem = $state('');
	async function fromLink(e: SubmitEvent) {
		e.preventDefault();
		const url = address.trim();
		if (busy || !url) return;
		busy = true;
		problem = '';
		try {
			const img = await fetchImage(ws, target, url);
			address = '';
			open = false;
			onpick([{ src: fileUrl(ws, img.id), alt: altOf(img.name) }]);
		} catch (err) {
			problem = err instanceof Error ? err.message : 'The image could not be fetched.';
		} finally {
			busy = false;
		}
	}

	function upload(e: Event & { currentTarget: HTMLInputElement }) {
		const file = e.currentTarget.files?.[0];
		e.currentTarget.value = '';
		if (file) void put([file]);
	}

	// Files dragged over the dialog (or the backdrop around it, which is the
	// dialog's too): it takes them, and the editor behind never sees the drop.
	let over = $state(0);
	const hasFiles = (e: DragEvent) => e.dataTransfer?.types.includes('Files') ?? false;
	function dragenter(e: DragEvent) {
		if (!hasFiles(e)) return;
		e.preventDefault();
		over++;
	}
	function dragover(e: DragEvent) {
		if (!hasFiles(e)) return;
		e.preventDefault();
		e.stopPropagation();
		if (e.dataTransfer) e.dataTransfer.dropEffect = busy ? 'none' : 'copy';
	}
	function dragleave(e: DragEvent) {
		if (!hasFiles(e)) return;
		over = Math.max(0, over - 1);
	}
	function drop(e: DragEvent) {
		if (!hasFiles(e)) return;
		e.preventDefault();
		e.stopPropagation();
		over = 0;
		void put(Array.from(e.dataTransfer?.files ?? []));
	}
</script>

<dialog
	bind:this={dialog}
	class="picker"
	aria-labelledby="image-picker-title"
	onclose={() => {
		open = false;
		over = 0;
		problem = '';
	}}
	ondragenter={dragenter}
	ondragover={dragover}
	ondragleave={dragleave}
	ondrop={drop}
>
	<h2 id="image-picker-title">Insert an image</h2>
	<div class="sources" role="group" aria-label="Where the image comes from">
		<button
			type="button"
			aria-pressed={source === 'own'}
			title={`The images already on this ${where}`}
			onclick={() => (source = 'own')}>This {where}</button
		>
		<button
			type="button"
			aria-pressed={source === 'files'}
			title="Choose an image from Files: a copy of it goes on this {where}"
			onclick={showFiles}>Files</button
		>
	</div>
	{#if source === 'files'}
		{#if Files}
			<Files {ws} {projectId} {busy} onpick={(f: StoredFile) => void copy(f)} />
		{/if}
	{:else if images.length}
		<ul class="grid" aria-label={`Images on this ${where}`}>
			{#each images as img (img.id)}
				<li>
					<button type="button" onclick={() => pick(img.id, img.filename)}>
						<img src={fileUrl(ws, img.id)} alt="" loading="lazy" draggable="false" />
						<span>{img.filename}</span>
					</button>
				</li>
			{/each}
		</ul>
	{:else}
		<p class="hint">This {where} has no images yet. Upload one or drop it here.</p>
	{/if}
	<form class="link" onsubmit={fromLink}>
		<label for={`${uid}-link`}>From a link</label>
		<div class="row">
			<input
				id={`${uid}-link`}
				type="url"
				placeholder="https://"
				bind:value={address}
				aria-describedby={problem ? `${uid}-problem` : `${uid}-about`}
				aria-invalid={problem ? 'true' : undefined}
				disabled={busy}
			/>
			<button
				type="submit"
				title={`Mila keeps a copy of the image on this ${where}`}
				disabled={busy || !address.trim()}>Put in</button
			>
		</div>
		{#if problem}
			<p class="problem" id={`${uid}-problem`} role="alert">{problem}</p>
		{:else}
			<p class="about" id={`${uid}-about`}>
				Mila keeps a copy of it, so the site never sees who reads this {where}.
			</p>
		{/if}
	</form>
	<div class="actions">
		<label class="upload" class:busy>
			<input
				type="file"
				class="visually-hidden"
				accept={IMAGE_TYPES.join(',')}
				onchange={upload}
				disabled={busy}
			/>
			<ImagePlus size={15} />{busy ? 'Working…' : 'Upload an image'}
		</label>
		<form method="dialog"><button>Cancel</button></form>
	</div>
	{#if over > 0 && !busy}
		<div class="drop" aria-hidden="true"><strong>Drop to put it in the {where}</strong></div>
	{/if}
	{#if open}<Announcer inDialog />{/if}
</dialog>

<style>
	.picker {
		width: min(520px, calc(100vw - 32px));
		max-height: 80vh;
		padding: calc(var(--space-5) - 1px);
		border: var(--border-width) solid var(--border);
		border-radius: var(--radius-lg);
		background: var(--dialog-bg);
		color: var(--text-primary);
		box-shadow: var(--shadow-lg);
	}
	.picker::backdrop {
		/* With the value as written, for browsers whose ::backdrop does not inherit custom properties. */
		background: var(--scrim, oklch(0 0 0 / 0.25));
	}
	h2 {
		font-size: var(--text-xl);
	}
	.hint {
		margin-top: var(--space-3);
		font-size: var(--text-sm);
		color: var(--text-secondary);
	}
	.grid {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(110px, 1fr));
		gap: var(--space-2);
		margin: var(--space-4) 0 0;
		padding: 0;
		list-style: none;
	}
	.grid button {
		display: grid;
		gap: var(--space-1);
		width: 100%;
		padding: calc(var(--space-1) - 1px);
		border: var(--border-width) solid var(--border);
		border-radius: var(--radius-md);
		background: var(--surface-1);
		color: var(--text-primary);
		font-size: var(--text-xs);
		text-align: left;
		cursor: pointer;
	}
	.grid button:hover {
		border-color: var(--border-strong);
	}
	.grid img {
		width: 100%;
		aspect-ratio: 4 / 3;
		object-fit: cover;
		border-radius: var(--radius-sm);
		background: var(--surface-2);
	}
	.grid span {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.sources {
		display: flex;
		gap: var(--space-1);
		margin-top: var(--space-3);
	}
	.sources button {
		min-height: max(var(--tap-min), 28px);
		padding: 0 calc(var(--space-2) - 1px);
		border: var(--border-width) solid var(--border-control);
		border-radius: var(--radius-md);
		background: none;
		color: var(--text-secondary);
		font-size: var(--text-sm);
		cursor: pointer;
	}
	.sources button[aria-pressed='true'] {
		border-color: var(--accent);
		background: var(--accent-soft);
		color: var(--text-primary);
	}
	.link {
		display: grid;
		gap: var(--space-1);
		margin-top: var(--space-4);
		font-size: var(--text-sm);
	}
	.link label {
		font-weight: 600;
	}
	.link .row {
		display: flex;
		gap: var(--space-2);
	}
	.link input {
		flex: 1;
		min-width: 0;
		min-height: max(var(--tap-min), 32px);
		padding: calc(var(--space-1) - 1px) calc(var(--space-2) - 1px);
		border: var(--border-width) solid var(--border-control);
		border-radius: var(--radius-sm);
		background: var(--surface-0);
		color: var(--text-primary);
	}
	.link .row button {
		min-height: max(var(--tap-min), 32px);
		padding: 0 calc(var(--space-3) - 1px);
		border: var(--border-width) solid var(--border-control);
		border-radius: var(--radius-md);
		background: none;
		color: var(--text-primary);
		cursor: pointer;
	}
	.link .row button:disabled {
		cursor: default;
		opacity: 0.5;
	}
	.about {
		color: var(--text-secondary);
		font-size: var(--text-xs);
	}
	.problem {
		color: var(--danger);
		font-size: var(--text-xs);
	}
	.actions {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: var(--space-3);
		margin-top: var(--space-4);
	}
	.upload {
		position: relative;
		display: inline-flex;
		align-items: center;
		gap: var(--space-1);
		min-height: max(var(--tap-min), 32px);
		padding: 0 calc(var(--space-3) - 1px);
		border: var(--border-width) solid var(--border-control);
		border-radius: var(--radius-md);
		cursor: pointer;
	}
	.upload:has(:focus-visible) {
		box-shadow: var(--focus-ring);
	}
	.upload.busy {
		color: var(--text-secondary);
	}
	.drop {
		position: absolute;
		inset: var(--space-2);
		display: flex;
		align-items: center;
		justify-content: center;
		border: var(--border-width) dashed var(--accent);
		border-radius: var(--radius-md);
		background: var(--accent-soft);
		color: var(--text-primary);
		pointer-events: none;
	}
</style>
