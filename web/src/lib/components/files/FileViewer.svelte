<script lang="ts">
	// A file open in Files: its name, where it is and its version above;
	// the file drawn by the viewer for its kind, which loads only when a
	// file of that kind opens; and beside it (on a phone, behind About) its
	// details, where it is used, and its versions. Text and Markdown can be
	// edited here, each save a new version, and so can Word and Excel files
	// when the server has an editor for them (MILA_EDITOR), which then fills
	// the viewer: WordCraft and GridCraft (OfficeEditor), where Edit checks
	// the file out and Done checks it in, or Collabora Online
	// (CollaboraEditor), where people edit together and a file checked out
	// opens read only, for its holder too. Anything Mila can't draw gets its
	// details and Download. A file someone has checked out says so under its
	// header, with Check in for its holder; while someone else has it, its
	// new versions and deletes wait. A file open in Collabora isn't checked
	// out meanwhile. On a phone it has the whole screen: one header row with
	// More, which holds the buttons, and About a sheet from the bottom.
	import ArrowLeft from '@lucide/svelte/icons/arrow-left';
	import Download from '@lucide/svelte/icons/download';
	import Ellipsis from '@lucide/svelte/icons/ellipsis';
	import Eye from '@lucide/svelte/icons/eye';
	import Info from '@lucide/svelte/icons/info';
	import Link from '@lucide/svelte/icons/link';
	import Lock from '@lucide/svelte/icons/lock';
	import Pencil from '@lucide/svelte/icons/pencil';
	import X from '@lucide/svelte/icons/x';
	import { resolve } from '$app/paths';
	import { tick, untrack } from 'svelte';
	import { contextMenu, type MenuItem } from '../../contextMenu.svelte';
	import { SvelteSet } from 'svelte/reactivity';
	import { formatDate } from '../../dates';
	import { Growing } from '../../growing.svelte';
	import {
		OFFICE_NAMES,
		officeAppOf,
		officeEditors,
		type OfficeApp,
		type OfficeEditors
	} from '../../office';
	import {
		checkedOutSince,
		downloadUrl,
		editable,
		heldBy,
		KIND_NAMES,
		kindOf,
		sizeWords,
		versionUrl,
		type FileKind
	} from '../../files';
	import { officeExtensions, opensInOffice } from '../../collabora';
	import { session } from '../../session.svelte';
	import { engine } from '../../sync/engine.svelte';
	import type { StoredFile } from '../../sync/entities';
	import { checkIn, CheckoutError, checkOut } from '../../sync/checkout';
	import { deleteVersion, FilesError, uploadVersion } from '../../sync/files';
	import { openTask } from '../../taskLink';
	import { toasts } from '../../toasts.svelte';
	import { canReleaseCheckouts } from '../../roles';
	import { pageHref, pageTitle } from '../../wiki';
	import Button from '../Button.svelte';
	import FileBadge from './FileBadge.svelte';

	interface Props {
		ws: string;
		file: StoredFile;
		heading?: 'h1' | 'h2' | 'h3';
		/** Where the file is, in words. */
		where: string;
		back: () => void;
		backLabel: string;
		onattach: (f: StoredFile) => void;
		ondelete: (f: StoredFile) => void;
		/** Check out and download, Check in (its dialog) and Release (asked first). */
		oncheckout: (f: StoredFile) => void;
		oncheckin: (f: StoredFile) => void;
		onrelease: (f: StoredFile) => void;
		/** A phone's: the whole screen, and its More. */
		phone?: boolean;
		/** What a phone's More offers beside the viewer's own: from Files. */
		oncopylink?: (f: StoredFile) => void;
		onrename?: (f: StoredFile) => void;
		onmove?: (f: StoredFile) => void;
		onversion?: (f: StoredFile) => void;
	}

	let {
		ws,
		file,
		heading = 'h1',
		where,
		back,
		backLabel,
		onattach,
		ondelete,
		oncheckout,
		oncheckin,
		onrelease,
		phone = false,
		oncopylink,
		onrename,
		onmove,
		onversion
	}: Props = $props();
	const replica = $derived(engine.replica(ws));
	const versions = $derived(replica?.fileVersions(file.id) ?? []);
	/** The version shown: the current one unless an older one was opened. */
	let picked = $state<string | null>(null);
	const version = $derived(versions.find((v) => v.id === picked) ?? versions[0] ?? null);
	const current = $derived(version !== null && version.id === versions[0]?.id);
	const kind = $derived<FileKind>(kindOf(file.name, version?.mime ?? ''));
	const src = $derived(version ? versionUrl(ws, version.id) : '');
	const links = $derived(replica?.fileLinks(file.id) ?? []);
	const first = $derived(versions.at(-1));
	/** A file saved often has a long list: drawn as it scrolls, ten rows tall. */
	const growing = new Growing(() => versions.length);
	const ROWS = 10;
	/**
	 * Holds the versions' box to the height of its first ten rows, so a long
	 * list scrolls inside the panel rather than running down it. Measured,
	 * since a row is one line or two as its words wrap.
	 */
	function tenRows(node: HTMLElement) {
		const fit = () => {
			const rows = node.querySelectorAll<HTMLElement>(':scope > ol > li');
			const last = rows[ROWS - 1];
			node.style.maxHeight =
				rows.length > ROWS && last
					? `${last.offsetTop + last.offsetHeight + node.offsetHeight - node.clientHeight}px`
					: '';
		};
		const watch = new ResizeObserver(fit);
		const list = node.querySelector('ol');
		if (list) watch.observe(list);
		watch.observe(node);
		fit();
		return { destroy: () => watch.disconnect() };
	}
	let about = $state(false);
	let failed = $state(false);
	$effect(() => {
		// Another version, another try.
		void src;
		failed = false;
	});

	let online = $state(navigator.onLine);
	const away = $derived(!online || engine.state === 'offline');

	/** The extensions Collabora opens, when it is the server's editor; none otherwise. */
	let collaboraExts = $state<string[]>([]);
	$effect(() => {
		void officeExtensions().then((list) => (collaboraExts = list));
	});
	const canCollabora = $derived(
		opensInOffice(file.name, collaboraExts) && versions.length > 0 && !away
	);
	/**
	 * The file open in Collabora, which then fills the viewer. Kept by ID:
	 * the file's row comes anew with each version saved, and the editor
	 * stays open through them; another file is another start.
	 */
	let collaboraId = $state<string | null>(null);
	const inCollabora = $derived(collaboraId !== null && collaboraId === file.id);
	function openCollabora() {
		about = false;
		picked = null;
		collaboraId = file.id;
	}
	function closeCollabora() {
		collaboraId = null;
		// The editor's last save arrives by sync; the newest version is the one shown.
		picked = null;
	}

	const who = (id: string | undefined) => (id ? session.nameOf(ws, id) : '');
	const when = (at: string | undefined) => (at ? formatDate(new Date(at)) : '');

	/** Who has it checked out: this person, someone else, or nobody. */
	const held = $derived(heldBy(file, session.user?.id));
	const holder = $derived(file.checkedOutBy ? who(file.checkedOutBy) : '');
	$effect(() => {
		// Checked out by someone else meanwhile: its versions stay.
		if (held === 'other') untrack(stopChoosing);
	});
	const since = $derived(checkedOutSince(file.checkedOutAt));
	const releases = $derived(canReleaseCheckouts(session.workspace?.role ?? 'guest'));

	function download() {
		if (!version) return;
		const a = document.createElement('a');
		a.href = downloadUrl(ws, version.id);
		a.download = file.name;
		a.click();
		// A copy kept on this device holds nothing back from anyone else.
		if (away && held !== 'me')
			toasts.show(`${file.name} isn't checked out: checking out needs a connection.`);
	}

	/** WordCraft or GridCraft for this kind of file, when they are the server's editor. */
	let editors = $state<OfficeEditors | null>(null);
	const officeApp = $derived(officeAppOf(kind));
	$effect(() => {
		if (officeApp) void officeEditors().then((offered) => (editors = offered));
	});
	const canOffice = $derived(
		officeApp !== null && editors?.apps[officeApp] !== undefined && current && !away
	);
	/**
	 * The editor, while open: the version its next save is made over (the one
	 * opened, then its own last save), and every version it opened or made.
	 */
	let editing = $state<{
		origin: string;
		app: OfficeApp;
		base: string;
		src: string;
		own: string[];
	} | null>(null);
	let unsaved = $state(false);
	// The file's ID alone: a save gives the file a new row, the same file,
	// and the editor stays open through it.
	const fileId = $derived(file.id);
	$effect(() => {
		// Another file, another start.
		void fileId;
		editing = null;
		unsaved = false;
	});
	/** Either editor fills the viewer while it is open. */
	const open = $derived(editing !== null || inCollabora);
	/** A version saved by someone else since the one being edited. */
	const newer = $derived(
		editing && versions[0] && !editing.own.includes(versions[0].id) ? versions[0] : null
	);

	/**
	 * Edit checks the file out first, so nobody else's version lands while
	 * it is open; a file this person has checked out already (a tab closed
	 * without Done) carries on. A check-out refused, since someone got there
	 * first, says so and opens nothing.
	 */
	let starting = $state(false);
	async function startEditing() {
		if (!version || !officeApp || !editors || starting || held === 'other') return;
		if (held !== 'me') {
			starting = true;
			try {
				await checkOut(ws, file.id);
			} catch (err) {
				toasts.error(err instanceof CheckoutError ? err.message : 'Checking out failed.');
				return;
			} finally {
				starting = false;
			}
			// The pull after it may have brought a newer version.
			if (!version || !officeApp || !editors) return;
		}
		about = false;
		editing = { origin: editors.origin, app: officeApp, base: version.id, src, own: [version.id] };
	}

	/** Done: the editor closes and the file is checked in, while this person still has it. */
	async function stopEditing() {
		if (unsaved && !confirm('Leave the editor? Changes not saved to Mila will be lost.')) return;
		editing = null;
		unsaved = false;
		if (heldBy(file, session.user?.id) !== 'me') return;
		try {
			await checkIn(ws, file.id);
		} catch (err) {
			toasts.error(
				`${file.name} is still checked out to you. ${err instanceof CheckoutError ? err.message : 'Checking in failed.'}`
			);
		}
	}

	/**
	 * Saves the editor's file as a new version. A version saved by someone
	 * else meanwhile is not overwritten: the save is a version after it, and
	 * the person is told that theirs leaves its changes out.
	 */
	async function saveOffice(blob: Blob) {
		const base = editing?.base;
		if (!base) return;
		sending = true;
		try {
			try {
				await engine.pull(ws);
			} catch {
				// Offline: the upload says so.
			}
			const latest = replica?.fileVersions(file.id)[0];
			const passed = latest && latest.id !== base ? latest : null;
			const up = await uploadVersion(ws, file.id, blob, file.name);
			if (editing?.base === base) {
				editing.base = up.versionId;
				editing.own.push(up.versionId);
			}
			await engine.pull(ws);
			picked = null;
			if (passed) {
				const by = who(passed.uploadedBy);
				toasts.show(
					`Saved ${file.name} as a new version. Version ${passed.number}${by ? `, saved by ${by},` : ''} came in while you were editing, and yours doesn't have its changes. Open it under Versions to compare.`,
					{ sticky: true, closable: true }
				);
			} else {
				toasts.show(`Saved ${file.name} as a new version`);
			}
		} catch (err) {
			toasts.error(err instanceof FilesError ? err.message : 'Saving failed.');
			throw err;
		} finally {
			sending = false;
		}
	}

	let sending = $state(false);
	/** Saves an edit as a new version, the one the file shows from now on. */
	async function save(text: string) {
		if (!version) return;
		sending = true;
		try {
			await uploadVersion(
				ws,
				file.id,
				new Blob([text], { type: version.mime || 'text/plain' }),
				file.name
			);
			await engine.pull(ws);
			picked = null;
			toasts.show(`Saved ${file.name} as a new version`);
		} catch (err) {
			toasts.error(err instanceof FilesError ? err.message : 'Saving failed.');
			throw err;
		} finally {
			sending = false;
		}
	}

	let versionInput = $state<HTMLInputElement>();
	async function newVersion(e: Event & { currentTarget: HTMLInputElement }) {
		const f = e.currentTarget.files?.[0];
		e.currentTarget.value = '';
		if (!f) return;
		sending = true;
		try {
			await uploadVersion(ws, file.id, f, file.name);
			await engine.pull(ws);
			picked = null;
			toasts.show(`Uploaded a new version of ${file.name}`);
		} catch (err) {
			toasts.error(err instanceof FilesError ? err.message : 'The upload failed.');
		} finally {
			sending = false;
		}
	}

	async function dropVersion(id: string, n: number) {
		const { done, undo } = engine.track(() => deleteVersion(ws, id));
		await done;
		if (picked === id) picked = null;
		toasts.show(`Deleted version ${n}`, { onundo: () => void undo() });
	}

	/**
	 * Picking old versions to delete several at once. Every old version can
	 * be picked, drawn yet or not; the current one stays.
	 */
	let choosing = $state(false);
	const chosen = new SvelteSet<string>();
	const old = $derived(versions.slice(1));
	const chosenOld = $derived(old.filter((v) => chosen.has(v.id)));
	const chosenSize = $derived(chosenOld.reduce((n, v) => n + v.size, 0));
	const mine = $derived(old.filter((v) => v.uploadedBy === session.user?.id));
	const dropWords = $derived(
		chosenOld.length === 0
			? 'Delete versions'
			: chosenOld.length === 1
				? 'Delete 1 version'
				: `Delete ${chosenOld.length} versions`
	);
	/** Keeps the newest five, the current one among them. */
	const KEEP = 5;

	function choose(list: { id: string }[]) {
		chosen.clear();
		for (const v of list) chosen.add(v.id);
	}
	function stopChoosing() {
		choosing = false;
		chosen.clear();
	}
	$effect(() => {
		// Another file, nothing picked.
		void fileId;
		untrack(stopChoosing);
	});

	async function dropChosen() {
		const gone = chosenOld;
		if (!gone.length) return;
		const { done, undo } = engine.batch(ws, async () => {
			for (const v of gone) await deleteVersion(ws, v.id);
		});
		await done;
		if (gone.some((v) => v.id === picked)) picked = null;
		stopChoosing();
		toasts.show(
			gone.length === 1 ? `Deleted version ${gone[0].number}` : `Deleted ${gone.length} versions`,
			{ onundo: () => void undo() }
		);
	}

	const Heading = $derived(heading);

	/** A phone's More: everything the header and About's buttons do. */
	function phoneMenu(): MenuItem[] {
		const items: MenuItem[] = [
			{ id: 'download', label: 'Download', run: download },
			...(oncopylink ? [{ id: 'link', label: 'Copy link', run: () => oncopylink(file) }] : [])
		];
		if (!open) {
			if (held === 'me')
				items.push({ id: 'check-in', label: 'Check in…', run: () => oncheckin(file) });
			else if (!held && version)
				items.push({
					id: 'check-out',
					label: 'Check out and download',
					run: () => oncheckout(file)
				});
			else if (held === 'other' && releases)
				items.push({ id: 'release', label: 'Release check-out…', run: () => onrelease(file) });
			if (canCollabora && held)
				items.push({ id: 'read-only', label: 'Open read only', run: openCollabora });
		}
		items.push(
			'separator',
			{ id: 'attach', label: 'Attach to a task or page…', run: () => onattach(file) },
			...(onversion
				? [
						{
							id: 'version',
							label: 'Upload a new version…',
							unavailable:
								held === 'other'
									? `${holder} has it checked out. A new version can be added once it's checked in.`
									: undefined,
							run: () => onversion(file)
						}
					]
				: []),
			{ id: 'about', label: 'Versions and details', run: () => void showAbout() }
		);
		if (onrename || onmove) {
			items.push('separator');
			if (onrename) items.push({ id: 'rename', label: 'Rename…', run: () => onrename(file) });
			if (onmove) items.push({ id: 'move', label: 'Move to…', run: () => onmove(file) });
		}
		items.push('separator', {
			id: 'delete',
			label: 'Delete',
			danger: true,
			unavailable:
				held === 'other'
					? `${holder} has it checked out. It can be deleted once it's checked in.`
					: undefined,
			run: () => ondelete(file)
		});
		return items;
	}
	function more(button: HTMLElement) {
		if (contextMenu.open?.anchor === button) {
			contextMenu.close(true);
			return;
		}
		const r = button.getBoundingClientRect();
		void contextMenu.show(
			() => ({ name: file.name, kind: 'file actions', items: phoneMenu() }),
			button,
			{ x: r.left, y: r.bottom },
			true
		);
	}
	// About, on a phone a sheet: focus goes into it, and back to More after.
	let moreButton = $state<HTMLButtonElement>();
	let closeAbout = $state<HTMLButtonElement>();
	async function showAbout() {
		about = true;
		await tick();
		closeAbout?.focus();
	}
	function hideAbout() {
		about = false;
		if (phone) moreButton?.focus();
	}

	/** What a link leads to, for Used in. */
	function linkOf(l: { kind: 'task' | 'page'; id: string }) {
		if (l.kind === 'task') {
			const t = replica?.task(l.id);
			return { label: `Task · ${t?.title ?? 'A task'}`, href: null };
		}
		const p = replica?.page(l.id);
		return {
			label: `Page · ${p ? pageTitle(ws, p, replica?.project(p.projectId ?? '')) : 'A page'}`,
			href: p ? pageHref(p) : null
		};
	}
	void resolve;
</script>

<svelte:window ononline={() => (online = true)} onoffline={() => (online = false)} />

{#snippet keep()}
	{#if editing}
		<Button variant="primary" title="Close the editor and check the file in" onclick={stopEditing}
			>Done</Button
		>
	{:else if inCollabora}
		<Button
			variant="primary"
			title="Close the editor and go back to the file"
			onclick={closeCollabora}>Done</Button
		>
	{:else if canOffice && held === 'other'}
		<span class="held-by" title="Editing waits until it's checked in"
			><Lock size={14} aria-hidden="true" />Checked out by {holder}{since
				? ` since ${since}`
				: ''}</span
		>
	{:else if canOffice && officeApp}
		<Button
			variant="primary"
			aria-disabled={starting}
			title={held === 'me'
				? `Carry on editing in ${OFFICE_NAMES[officeApp]}: you have this checked out, and Done checks it in`
				: `Check it out and edit in ${OFFICE_NAMES[officeApp]}, each save a new version; Done checks it in`}
			onclick={startEditing}><Pencil size={16} />Edit</Button
		>
	{:else if canCollabora && held}
		<Button
			title={held === 'me'
				? 'You have this checked out, so the editor opens it read only until you check it in'
				: `${holder} has this checked out, so the editor opens it read only until it's checked in`}
			onclick={openCollabora}><Eye size={16} />Open read only</Button
		>
	{:else if canCollabora}
		<Button
			variant="primary"
			title="Edit in the browser with anyone else who has it open; each save becomes a new version"
			onclick={openCollabora}><Pencil size={16} />Edit</Button
		>
	{/if}
{/snippet}

<div class="viewer" class:about class:editing={open} class:phone>
	{#if phone}
		<header class="phead">
			<button type="button" class="icon" aria-label={backLabel} onclick={back}
				><ArrowLeft size={22} /></button
			>
			<div class="what">
				<svelte:element this={Heading} class="name">{file.name}</svelte:element>
				<div class="sub">
					{[
						version ? sizeWords(version.size) : '',
						version ? `version ${version.number}${current ? '' : ' (an old one)'}` : '',
						editing
							? `editing in ${OFFICE_NAMES[editing.app]}`
							: inCollabora
								? 'open in the editor'
								: where
					]
						.filter(Boolean)
						.join(' · ')}
				</div>
			</div>
			{#if editing || inCollabora || (canOffice && held !== 'other') || (canCollabora && !held)}
				<span class="pkeep">{@render keep()}</span>
			{/if}
			<button
				bind:this={moreButton}
				type="button"
				class="icon"
				aria-label="More for this file"
				aria-haspopup="menu"
				onclick={(e) => more(e.currentTarget)}><Ellipsis size={22} /></button
			>
		</header>
	{:else}
		<header class="bar">
			<Button variant="ghost" aria-label={backLabel} title={backLabel} onclick={back}
				><ArrowLeft size={18} /></Button
			>
			<FileBadge name={file.name} mime={version?.mime} />
			<div class="what">
				<svelte:element this={Heading} class="name">{file.name}</svelte:element>
				<div class="sub">
					{[
						where,
						version ? sizeWords(version.size) : '',
						version ? `version ${version.number}${current ? '' : ' (an old one)'}` : '',
						held === 'me' ? 'checked out by you' : held ? `checked out by ${holder}` : '',
						editing
							? `editing in ${OFFICE_NAMES[editing.app]}`
							: inCollabora
								? 'open in the editor'
								: ''
					]
						.filter(Boolean)
						.join(' · ')}
				</div>
			</div>
			<div class="actions">
				<span class="keep">{@render keep()}</span>
				{#if !open}
					{#if held === 'me'}
						<Button onclick={() => oncheckin(file)}>Check in</Button>
					{:else if !held}
						<Button
							onclick={() => oncheckout(file)}
							disabled={!version}
							title="Check it out and download it, so nobody else adds a version until you check it in"
							><Lock size={16} />Check out and download</Button
						>
					{/if}
				{/if}
				<Button onclick={download} disabled={!version}><Download size={16} />Download</Button>
				<Button onclick={() => onattach(file)}><Link size={16} />Attach to a task or page…</Button>
				<!-- Wrapped: a Button given a class of its own loses its own. -->
				<span class="about-button"
					><Button
						variant="ghost"
						aria-label="About this file"
						aria-expanded={about}
						onclick={() => (about = !about)}><Info size={18} /></Button
					></span
				>
			</div>
		</header>
	{/if}
	{#if held && !open}
		<div class="held" class:mine={held === 'me'} role="status">
			<Lock size={18} aria-hidden="true" />
			<span class="held-text">
				{#if phone}
					<strong
						>{held === 'me'
							? 'You have this checked out'
							: `${holder} has this checked out`}</strong
					>{since ? ` since ${since}` : ''}.
				{:else if held === 'me'}
					<strong>You have this checked out</strong>{since ? ` since ${since}` : ''}. Others can
					open and download it, but can't save over it until you check it in.
				{:else}
					<strong>{holder} has this checked out</strong>{since ? ` since ${since}` : ''}. You can
					open and download it. Editing and new versions wait until it's checked in.
				{/if}
			</span>
			{#if held === 'me'}
				<Button onclick={() => oncheckin(file)}>Check in</Button>
			{:else if releases}
				<Button
					onclick={() => onrelease(file)}
					title={`End ${holder}'s check-out, so others can add versions. They're told.`}
					>Release…</Button
				>
				{#if !phone}<span class="held-note">owners and admins only</span>{/if}
			{/if}
		</div>
	{/if}

	<div class="body">
		<section class="shown" aria-label={file.name}>
			{#if editing}
				{#if newer}
					<p class="newer" role="status">
						Version {newer.number} was saved{who(newer.uploadedBy)
							? ` by ${who(newer.uploadedBy)}`
							: ''} while you were editing. Your next save becomes a version after it, without its changes.
					</p>
				{/if}
				{#await import('./OfficeEditor.svelte') then { default: Editor }}
					<Editor
						origin={editing.origin}
						app={editing.app}
						name={file.name}
						src={editing.src}
						onsave={saveOffice}
						onunsaved={(u) => (unsaved = u)}
						ondownload={download}
						onclose={stopEditing}
					/>
				{/await}
			{:else if inCollabora}
				{#await import('./CollaboraEditor.svelte') then { default: Editor }}
					<Editor
						{ws}
						fileId={file.id}
						name={file.name}
						heldWords={held === 'me'
							? 'You have this checked out, so it opens read only here: the copy you took is the one being changed. Check it in to edit it here.'
							: held
								? `${holder} has this checked out, so you can read it here but not change it until it's checked in.`
								: ''}
						onclose={closeCollabora}
						ondownload={download}
					/>
				{/await}
			{:else if !version}
				<div class="none">
					<strong>This file has no version to show</strong>
					<p>Its bytes didn't come in. Upload it again as a new version.</p>
				</div>
			{:else if failed || kind === 'other' || kind === 'powerpoint'}
				<div class="none">
					<FileBadge name={file.name} mime={version.mime} />
					{#if failed && away}
						<strong>This file hasn't been opened on this device</strong>
						<p>Opening it needs a connection. Once opened, it opens here offline too.</p>
					{:else if failed}
						<strong>Mila couldn't show this file</strong>
						<p>
							It may be damaged, or of a kind its viewer can't read. Download it to open it in its
							app.
						</p>
					{:else if kind === 'powerpoint'}
						<!-- Drawn in the browser, PowerPoint downloads only. A converter on the server
						     (an option whoever runs the Mila may turn on later) would give a deck a PDF
						     to show here through the PDF viewer instead. -->
						<strong>Mila doesn't show PowerPoint decks yet</strong>
						<p>Download it to open it in PowerPoint, Keynote or LibreOffice Impress.</p>
					{:else}
						<strong>Mila can't show this kind of file</strong>
					{/if}
					<p class="muted">
						{KIND_NAMES[kind]}, {sizeWords(version.size)}, added {when(
							version.at
						)}{#if who(version.uploadedBy)}
							by {who(version.uploadedBy)}{/if}
					</p>
					<div class="row">
						<Button variant="primary" onclick={download}><Download size={16} />Download</Button>
						<Button onclick={() => onattach(file)}>Attach to a task or page…</Button>
					</div>
				</div>
			{:else}
				{#key src}
					{#if kind === 'pdf'}
						{#await import('./viewers/PdfView.svelte') then { default: View }}
							<View {src} name={file.name} onfail={() => (failed = true)} />
						{/await}
					{:else if kind === 'word'}
						{#await import('./viewers/DocxView.svelte') then { default: View }}
							<View {src} name={file.name} onfail={() => (failed = true)} />
						{/await}
					{:else if kind === 'excel'}
						{#await import('./viewers/XlsxView.svelte') then { default: View }}
							<View {src} name={file.name} onfail={() => (failed = true)} />
						{/await}
					{:else if kind === 'image'}
						{#await import('./viewers/ImageView.svelte') then { default: View }}
							<View {ws} {src} {file} mime={version.mime} onfail={() => (failed = true)} />
						{/await}
					{:else if kind === 'audio' || kind === 'video'}
						{#await import('./viewers/MediaView.svelte') then { default: View }}
							<View
								{src}
								name={file.name}
								video={kind === 'video'}
								onfail={() => (failed = true)}
							/>
						{/await}
					{:else if kind === 'markdown'}
						{#await import('./viewers/MarkdownView.svelte') then { default: View }}
							<View
								{src}
								name={file.name}
								canEdit={current && !away && editable(kind) && held !== 'other'}
								{sending}
								onsave={save}
								onfail={() => (failed = true)}
							/>
						{/await}
					{:else}
						{#await import('./viewers/TextView.svelte') then { default: View }}
							<View
								{src}
								name={file.name}
								csv={kind === 'csv'}
								canEdit={current && !away && editable(kind) && held !== 'other'}
								{sending}
								onsave={save}
								onfail={() => (failed = true)}
							/>
						{/await}
					{/if}
				{/key}
			{/if}
		</section>

		{#if phone && about}
			<button
				type="button"
				class="scrim"
				tabindex="-1"
				aria-label="Close About this file"
				onclick={hideAbout}
			></button>
		{/if}
		<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
		<aside
			class="side"
			aria-label="About this file"
			onkeydown={(e) => {
				if (phone && about && e.key === 'Escape') {
					e.preventDefault();
					hideAbout();
				}
			}}
		>
			{#if phone}
				<div class="side-head">
					<strong>About this file</strong>
					<button
						bind:this={closeAbout}
						type="button"
						class="icon"
						aria-label="Close About this file"
						onclick={hideAbout}><X size={20} /></button
					>
				</div>
			{/if}
			<h2 class="label">Details</h2>
			<dl>
				<dt>Type</dt>
				<dd>{KIND_NAMES[kind]}{version ? `, ${sizeWords(version.size)}` : ''}</dd>
				{#if first}
					<dt>Added</dt>
					<dd>{[when(first.at), who(first.uploadedBy)].filter(Boolean).join(' by ')}</dd>
				{/if}
				{#if versions[0] && versions.length > 1}
					<dt>Changed</dt>
					<dd>
						{[when(versions[0].at), who(versions[0].uploadedBy)].filter(Boolean).join(' by ')}
					</dd>
				{/if}
				{#if held}
					<dt>Checked out</dt>
					<dd>{[held === 'me' ? 'By you' : `By ${holder}`, since].filter(Boolean).join(', ')}</dd>
				{/if}
				<dt>Folder</dt>
				<dd><button type="button" class="link" onclick={back}>{where}</button></dd>
			</dl>

			<h2 class="label">Used in</h2>
			{#if links.length}
				<ul class="links">
					{#each links as l (l.linkId)}
						{@const to = linkOf(l)}
						<li>
							{#if to.href}
								<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -- pageHref resolves -->
								<a href={to.href}>{to.label}</a>
							{:else}
								<button type="button" class="link" onclick={() => void openTask(l.id)}
									>{to.label}</button
								>
							{/if}
						</li>
					{/each}
				</ul>
				<p class="muted">Attached by link: they show the newest version.</p>
			{:else}
				<p class="muted">No task or page uses it yet.</p>
			{/if}

			<div class="versions-head">
				<h2 class="label">
					Versions{#if versions.length > ROWS}<span class="count">{` · ${versions.length}`}</span
						>{/if}
				</h2>
				{#if choosing}
					<button type="button" class="link" title="Stop picking versions" onclick={stopChoosing}
						>Cancel</button
					>
				{:else if old.length > 1 && held !== 'other'}
					<button
						type="button"
						class="link"
						title="Pick several old versions to delete at once"
						onclick={() => (choosing = true)}>Select…</button
					>
				{/if}
			</div>
			<div class="versions-box" class:long={versions.length > ROWS} use:tenRows>
				<ol class="versions">
					{#each versions.slice(0, growing.limit) as v, i (v.id)}
						<li class:shown={v.id === version?.id}>
							{#if choosing && i > 0}
								<label class="v pick">
									<input
										type="checkbox"
										checked={chosen.has(v.id)}
										onchange={(e) =>
											e.currentTarget.checked ? chosen.add(v.id) : chosen.delete(v.id)}
									/>
									<span
										><span class="visually-hidden">Version </span><strong>{v.number}</strong>
										{[when(v.at), who(v.uploadedBy)].filter(Boolean).join(', ')}</span
									>
								</label>
								<span class="ops muted">{sizeWords(v.size)}</span>
							{:else}
								<span class="v">
									<strong>{v.number}</strong>
									{[when(v.at), who(v.uploadedBy)].filter(Boolean).join(', ')}
								</span>
								<span class="ops">
									{#if choosing}
										<span class="muted">current, stays</span>
									{:else}
										{#if i === 0}
											<span class="muted">current</span>
										{/if}
										{#if v.id !== version?.id}
											<button type="button" class="link" onclick={() => (picked = v.id)}
												>Open<span class="visually-hidden"> version {v.number}</span></button
											>
										{/if}
										{#if i > 0 && held !== 'other'}
											<button
												type="button"
												class="link danger"
												onclick={() => void dropVersion(v.id, v.number)}
												>Delete<span class="visually-hidden"> version {v.number}</span></button
											>
										{/if}
									{/if}
								</span>
							{/if}
						</li>
					{/each}
				</ol>
				<div use:growing.more aria-hidden="true"></div>
			</div>
			{#if choosing}
				<div class="prune">
					<p class="picks">
						Pick:
						{#if versions.length > KEEP}
							<button
								type="button"
								class="link"
								title="Pick every version but the newest {KEEP}"
								onclick={() => choose(versions.slice(KEEP))}>all but the newest {KEEP}</button
							>
							·
						{/if}
						{#if mine.length}
							<button
								type="button"
								class="link"
								title="Pick the old versions you uploaded"
								onclick={() => choose(mine)}>mine</button
							>
							·
						{/if}
						<button type="button" class="link" title="Pick nothing" onclick={() => chosen.clear()}
							>none</button
						>
					</p>
					<div class="prune-go">
						<span class="muted"
							>{chosenOld.length} selected{chosenOld.length
								? ` · ${sizeWords(chosenSize)}`
								: ''}</span
						>
						<Button
							variant="danger"
							size="sm"
							disabled={!chosenOld.length}
							onclick={() => void dropChosen()}>{dropWords}</Button
						>
					</div>
				</div>
			{:else}
				<label class="new-version" class:busy={sending} class:off={held === 'other'}>
					<input
						bind:this={versionInput}
						type="file"
						class="visually-hidden"
						onchange={newVersion}
						disabled={sending || held === 'other'}
					/>
					{sending ? 'Uploading…' : 'Upload a new version'}
				</label>
			{/if}
			{#if held === 'other'}
				<p class="muted">
					Checked out by {holder}. A new version can be added once it's checked in.
				</p>
			{:else}
				<p class="muted">
					Old versions stay until deleted, and count toward the workspace's room for files.
				</p>
			{/if}
			<div class="danger-zone">
				<Button variant="danger" size="sm" onclick={() => ondelete(file)}>Delete file</Button>
			</div>
		</aside>
	</div>
</div>

<style>
	.viewer {
		display: flex;
		flex-direction: column;
		height: calc(100% - var(--above, 0px));
		min-height: 480px;
	}
	.bar {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-3);
		padding: var(--space-3) var(--space-4) calc(var(--space-3) - 1px);
		border-bottom: var(--border-width) solid var(--border);
	}
	.what {
		flex: 1 1 200px;
		min-width: 0;
	}
	.name {
		margin: 0;
		overflow: hidden;
		font-size: var(--text-md);
		font-weight: 600;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.sub {
		overflow: hidden;
		color: var(--text-secondary);
		font-size: var(--text-xs);
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.actions {
		display: flex;
		flex-wrap: wrap;
		gap: var(--space-2);
	}
	.actions :global(.about-button) {
		display: none;
	}
	.body {
		display: flex;
		flex: 1;
		min-height: 0;
	}
	.shown {
		display: flex;
		flex: 1;
		flex-direction: column;
		min-width: 0;
		min-height: 0;
		overflow: hidden;
		background: var(--surface-1);
	}
	.none {
		display: grid;
		place-items: center;
		align-content: center;
		gap: var(--space-2);
		height: 100%;
		padding: var(--space-6, var(--space-5));
		text-align: center;
	}
	.none p {
		max-width: 46ch;
		margin: 0;
		color: var(--text-secondary);
	}
	.row {
		display: flex;
		flex-wrap: wrap;
		justify-content: center;
		gap: var(--space-2);
		margin-top: var(--space-2);
	}
	.side {
		flex: 0 0 300px;
		padding: var(--space-4) var(--space-4) var(--space-4) calc(var(--space-4) - 1px);
		overflow-y: auto;
		border-left: var(--border-width) solid var(--border);
	}
	.label {
		margin: var(--space-4) 0 var(--space-2);
		color: var(--text-secondary);
		font-size: var(--text-xs);
		font-weight: 700;
		letter-spacing: 0.06em;
		text-transform: uppercase;
	}
	.label:first-child {
		margin-top: 0;
	}
	dl {
		display: grid;
		grid-template-columns: auto 1fr;
		gap: var(--space-1) var(--space-3);
		margin: 0;
		font-size: var(--text-sm);
	}
	dt {
		color: var(--text-secondary);
	}
	dd {
		margin: 0;
		min-width: 0;
		overflow-wrap: anywhere;
	}
	.muted {
		color: var(--text-secondary);
		font-size: var(--text-xs);
	}
	.side p {
		margin: var(--space-1) 0 0;
	}
	.links,
	.versions {
		display: grid;
		gap: var(--space-1);
		margin: 0;
		padding: 0;
		list-style: none;
		font-size: var(--text-sm);
	}
	.links a {
		color: var(--accent-text);
	}
	.versions-box {
		position: relative;
	}
	.versions-box.long {
		overflow-y: auto;
		overscroll-behavior: contain;
		border-block: var(--border-width) solid var(--border);
	}
	.count {
		letter-spacing: normal;
	}
	.versions-head {
		display: flex;
		align-items: baseline;
		justify-content: space-between;
		gap: var(--space-2);
		margin: var(--space-4) 0 var(--space-2);
	}
	.versions-head .label {
		margin: 0;
	}
	.versions-head .link {
		font-size: var(--text-xs);
	}
	.pick {
		display: flex;
		flex: 1 1 0;
		align-items: baseline;
		gap: var(--space-2);
		min-width: 0;
		cursor: pointer;
	}
	.pick input {
		flex: none;
		align-self: center;
	}
	.prune {
		display: grid;
		gap: var(--space-2);
		margin-top: var(--space-2);
		font-size: var(--text-sm);
	}
	.prune .picks {
		margin: 0;
		color: var(--text-secondary);
	}
	.prune-go {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: var(--space-2);
	}
	.versions li {
		display: flex;
		flex-wrap: wrap;
		align-items: baseline;
		justify-content: space-between;
		gap: var(--space-1) var(--space-2);
		padding: var(--space-1) var(--space-2);
		border-radius: var(--radius-sm);
	}
	.versions li.shown {
		background: var(--accent-soft);
	}
	.v strong {
		margin-right: var(--space-1);
	}
	.ops {
		display: flex;
		flex: none;
		gap: var(--space-2);
	}
	.link {
		padding: 0;
		border: none;
		background: none;
		color: var(--accent-text);
		font: inherit;
		text-align: left;
		cursor: pointer;
	}
	.link:hover {
		text-decoration: underline;
	}
	.link.danger {
		color: var(--text-secondary);
	}
	.link.danger:hover {
		color: var(--danger);
	}
	.new-version {
		position: relative;
		display: inline-flex;
		margin-top: var(--space-3);
		padding: calc(var(--space-1) - 1px) calc(var(--space-3) - 1px);
		border: var(--border-width) solid var(--border-control);
		border-radius: var(--button-radius);
		font-size: var(--text-sm);
		font-weight: 550;
		cursor: pointer;
	}
	.new-version:hover {
		background: var(--surface-2);
	}
	.new-version:has(:focus-visible) {
		box-shadow: var(--focus-ring);
	}
	.busy {
		opacity: 0.6;
	}
	.new-version.off {
		border-color: var(--border);
		color: var(--text-muted);
		cursor: not-allowed;
	}
	.new-version.off:hover {
		background: none;
	}
	/* Who has it checked out, under the header. */
	.held {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-2) var(--space-3);
		padding: var(--space-2) var(--space-4);
		border-bottom: var(--border-width) solid var(--border);
		background: var(--palette-amber-soft);
		color: var(--text-primary);
		font-size: var(--text-sm);
	}
	.held.mine {
		background: var(--accent-soft);
	}
	.held-text {
		flex: 1 1 280px;
		line-height: 1.45;
	}
	.keep {
		display: contents;
	}
	.held-note {
		color: var(--text-secondary);
		font-size: var(--text-xs);
	}
	/* In Edit's place while someone else has it checked out. */
	.held-by {
		display: inline-flex;
		align-items: center;
		gap: var(--space-1);
		color: var(--text-secondary);
		font-size: var(--text-sm);
	}
	.danger-zone {
		margin-top: var(--space-4);
	}
	.editing .side,
	.editing .actions :global(.about-button) {
		display: none;
	}
	.newer {
		margin: 0;
		padding: var(--space-2) var(--space-4);
		border-bottom: var(--border-width) solid var(--border);
		background: var(--accent-soft);
		font-size: var(--text-sm);
	}
	@media (max-width: 900px) {
		.actions :global(.about-button) {
			display: inline-flex;
		}
		.side {
			display: none;
		}
		.about .side {
			display: block;
			position: absolute;
			inset: auto 0 0;
			z-index: 10;
			max-height: 70%;
			border-top: var(--border-width) solid var(--border);
			border-left: none;
			background: var(--dialog-bg);
			box-shadow: var(--shadow-lg);
		}
		.body {
			position: relative;
		}
	}
	@media (max-width: 720px) {
		.bar {
			gap: var(--space-2);
			padding: var(--space-2) var(--space-3);
		}
		.actions > :global(.button:not(.about-button)) {
			display: none;
		}
	}

	/* A phone: the whole screen, one header row, About a sheet (drawn only
	   on a phone, where `phone` is set). */
	.viewer.phone {
		position: fixed;
		inset: 0;
		z-index: 30;
		height: auto;
		min-height: 0;
		padding: env(safe-area-inset-top) 0 env(safe-area-inset-bottom);
		background: var(--surface-0);
	}
	.phead {
		display: flex;
		flex: none;
		align-items: center;
		gap: var(--space-1);
		min-height: 52px;
		padding: var(--space-1) var(--space-2) var(--space-1) var(--space-1);
		border-bottom: var(--border-width) solid var(--border);
	}
	.phead .what {
		flex: 1;
		min-width: 0;
		padding-left: var(--space-1);
	}
	.phead .name {
		font-size: calc(17px * var(--ui-scale));
		line-height: 1.3;
	}
	.phead .sub {
		font-size: var(--text-sm);
		line-height: 1.35;
	}
	.pkeep {
		display: flex;
		flex: none;
	}
	.icon {
		display: grid;
		flex: none;
		place-items: center;
		width: var(--touch-target);
		height: var(--touch-target);
		padding: 0;
		border: none;
		border-radius: var(--radius-md);
		background: none;
		color: var(--text-secondary);
		cursor: pointer;
	}
	.icon:active {
		background: var(--button-ghost-hover);
	}
	.phone .held {
		flex-wrap: nowrap;
		gap: var(--space-3);
		padding: var(--space-1) var(--space-3) var(--space-1) var(--space-4);
	}
	.phone .held :global(.button) {
		flex: none;
	}
	.phone .held-text {
		flex: 1 1 auto;
		min-width: 0;
		line-height: 1.35;
	}
	.phone .side {
		display: block;
		position: fixed;
		inset: auto 0 0;
		z-index: 32;
		max-height: 82%;
		padding: 0 var(--space-4) calc(var(--space-5) + env(safe-area-inset-bottom));
		overflow-y: auto;
		border: var(--border-width) solid var(--border);
		border-bottom: none;
		border-radius: var(--radius-lg) var(--radius-lg) 0 0;
		background: var(--dialog-bg);
		box-shadow: var(--shadow-lg);
		visibility: hidden;
		transform: translateY(100%);
		transition:
			transform var(--dur-panel) var(--ease),
			visibility 0s linear var(--dur-panel);
	}
	.phone.about .side {
		visibility: visible;
		transform: none;
		transition: transform var(--dur-panel) var(--ease);
	}
	.phone.editing .side {
		display: none;
	}
	.scrim {
		position: fixed;
		inset: 0;
		z-index: 31;
		padding: 0;
		border: none;
		background: var(--scrim-sheet);
		cursor: default;
	}
	.side-head {
		position: sticky;
		top: 0;
		z-index: 1;
		display: flex;
		align-items: center;
		justify-content: space-between;
		min-height: 52px;
		margin: 0 calc(var(--space-4) * -1) var(--space-3);
		padding: 0 var(--space-2) 0 var(--space-4);
		border-bottom: var(--border-width) solid var(--border);
		background: var(--dialog-bg);
	}
	.side-head strong {
		font-size: calc(17px * var(--ui-scale));
	}
	.phone .side .label {
		font-size: var(--text-xs);
	}
	.phone dl,
	.phone .links,
	.phone .versions {
		font-size: var(--text-md);
	}
	.phone .versions li {
		min-height: var(--touch-target);
		align-items: center;
	}
	.phone .side .link {
		min-height: var(--touch-target);
	}
</style>
