<script lang="ts">
	// Files: Workspace Files (projectId null), with its folder tree, Projects
	// and a folder per project in it; or one project's files, its Files tab,
	// the same folder. Where it is and the file open are in the address,
	// which the page keeps (folder and file); go() changes them. Uploads by
	// dropping files or folders anywhere on it, or by browsing; folders made,
	// renamed, moved and deleted to the trash; search by name; a file opens
	// in its viewer (FileViewer), which loads only what its kind needs. Rows,
	// the tree's folders and the empty space around them have menus; rows (or
	// the selection) are dragged onto a folder in the list, the tree or the
	// path to move them, by pointer events, so a drag inside Mila never meets
	// the drop of files from the computer, which is HTML's. A file can be
	// checked out and downloaded, for Word or Excel, and checked in again
	// (sync/checkout.ts); its row says who has it.
	//
	// On a phone (max-width: 720px) it is a phone app's list: one header row
	// (back, the place, Search, Upload and More), rows with a tile, the name
	// and a line of details and a More button, no boxes until Select (from
	// More or a row's menu), and then a bar at the bottom for what to do with
	// them; an open file takes the whole screen (phoneChrome).
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { untrack } from 'svelte';
	import ArrowLeft from '@lucide/svelte/icons/arrow-left';
	import ChevronDown from '@lucide/svelte/icons/chevron-down';
	import ChevronRight from '@lucide/svelte/icons/chevron-right';
	import DownloadIcon from '@lucide/svelte/icons/download';
	import Ellipsis from '@lucide/svelte/icons/ellipsis';
	import FolderInput from '@lucide/svelte/icons/folder-input';
	import FolderPlus from '@lucide/svelte/icons/folder-plus';
	import Search from '@lucide/svelte/icons/search';
	import Trash from '@lucide/svelte/icons/trash-2';
	import Upload from '@lucide/svelte/icons/upload';
	import X from '@lucide/svelte/icons/x';
	import { announce } from '../../announce.svelte';
	import { copyText } from '../../clipboard';
	import { contextMenu, menu, type MenuItem, type MenuSpec } from '../../contextMenu.svelte';
	import { formatDate } from '../../dates';
	import {
		checkedOutSince,
		downloadUrl,
		dropWords,
		heldBy,
		matches,
		moveProblem,
		pathTo,
		pickedFolder,
		readDropped,
		sizeWords,
		splitName,
		type Picked
	} from '../../files';
	import { uploads } from '../../fileUploads.svelte';
	import { Growing } from '../../growing.svelte';
	import { immersive, withoutFab } from '../../ui.svelte';
	import { anchored } from '../../popover';
	import { canReleaseCheckouts } from '../../roles';
	import { session } from '../../session.svelte';
	import { checkOutAndDownload, CheckoutError, release } from '../../sync/checkout';
	import { engine } from '../../sync/engine.svelte';
	import type { Folder, Project, StoredFile } from '../../sync/entities';
	import {
		deleteItems,
		filesUsage,
		isThere,
		moveItems,
		newFolder,
		renameFile,
		renameFolder,
		type FilesPlace,
		type Item,
		type Usage
	} from '../../sync/files';
	import { toasts } from '../../toasts.svelte';
	import Button from '../Button.svelte';
	import EmptyState from '../EmptyState.svelte';
	import CheckoutMark from './CheckoutMark.svelte';
	import FileBadge from './FileBadge.svelte';
	import FolderIcon from './FolderIcon.svelte';
	import FolderTree from './FolderTree.svelte';
	import NameDialog from './NameDialog.svelte';
	import UploadPanel from './UploadPanel.svelte';

	interface Props {
		ws: string;
		/** A project's files (its Files tab), or null for Workspace Files. */
		projectId: string | null;
		/** Where, from the address: a folder's ID, 'projects', 'p.<project>', or null for the top. */
		folder: string | null;
		/** The file open, from the address. */
		file: string | null;
		heading?: 'h1' | 'h2' | 'h3';
		go: (to: { folder?: string | null; file?: string | null }) => void;
	}

	let { ws, projectId, folder: folderParam, file: fileParam, heading = 'h1', go }: Props = $props();
	const uid = $props.id();

	const replica = $derived(engine.replica(ws));
	const guest = $derived(session.workspace?.role === 'guest');

	// A phone draws its own header, rows and selection bar.
	const phoneQuery = matchMedia('(max-width: 720px)');
	let phone = $state(phoneQuery.matches);
	$effect(() => {
		const update = (e: MediaQueryListEvent) => (phone = e.matches);
		phoneQuery.addEventListener('change', update);
		return () => phoneQuery.removeEventListener('change', update);
	});
	// Files has no use for the add-a-task button. Untracked: withoutFab and
	// immersive read the counts they change, which would run the effect again.
	$effect(() => untrack(withoutFab));

	/** Where the list is: the top of a scope, Projects, or a folder. */
	type Where =
		| { kind: 'top'; projectId: string | null }
		| { kind: 'projects' }
		| { kind: 'folder'; folder: Folder };

	const where = $derived.by((): Where => {
		const p = folderParam;
		if (projectId) {
			const f = p ? replica?.folder(p) : undefined;
			if (f && !f.deletedAt && f.projectId === projectId) return { kind: 'folder', folder: f };
			return { kind: 'top', projectId };
		}
		if (p === 'projects' || (!p && guest)) return { kind: 'projects' };
		if (p?.startsWith('p.')) {
			const id = p.slice(2);
			if (replica?.project(id)) return { kind: 'top', projectId: id };
		}
		const f = p ? replica?.folder(p) : undefined;
		if (f && !f.deletedAt) return { kind: 'folder', folder: f };
		return guest ? { kind: 'projects' } : { kind: 'top', projectId: null };
	});

	/** The place uploads and new folders go: none in Projects itself. */
	const place = $derived.by((): FilesPlace | null => {
		if (where.kind === 'projects') return null;
		if (where.kind === 'top')
			return guest && !where.projectId ? null : { projectId: where.projectId, folderId: null };
		return { projectId: where.folder.projectId, folderId: where.folder.id };
	});

	const projectName = (id: string | null) => (id ? (replica?.project(id)?.name ?? 'Project') : '');

	/** What a place is called on the screen. */
	const title = $derived.by(() => {
		if (where.kind === 'projects') return 'Projects';
		if (where.kind === 'folder') return where.folder.name;
		if (projectId) return 'Files';
		return where.projectId ? projectName(where.projectId) : 'Workspace Files';
	});

	/** The places above this one, the top first. */
	const crumbs = $derived.by(() => {
		const out: { label: string; param: string | null }[] = [];
		const scope =
			where.kind === 'folder'
				? where.folder.projectId
				: where.kind === 'top'
					? where.projectId
					: null;
		if (projectId) out.push({ label: 'Files', param: null });
		else {
			if (!guest) out.push({ label: 'Workspace Files', param: null });
			if (where.kind === 'projects' || scope) out.push({ label: 'Projects', param: 'projects' });
			if (scope) out.push({ label: projectName(scope), param: `p.${scope}` });
		}
		if (where.kind === 'folder' && replica) {
			for (const f of pathTo(where.folder.id, (id) => replica.folder(id)))
				out.push({ label: f.name, param: f.id });
		}
		return out;
	});

	/** A row of the list: a folder (a project's, in Projects), or a file. */
	type Entry =
		| {
				kind: 'folder';
				id: string;
				name: string;
				param: string;
				folder: Folder | null;
				project: Project | null;
				holds: string;
				path?: string;
		  }
		| { kind: 'file'; id: string; name: string; file: StoredFile; path?: string };

	function holds(projectOf: string | null, folderId: string | null): string {
		const n =
			(replica?.folders(projectOf, folderId).length ?? 0) +
			(replica?.files(projectOf, folderId).length ?? 0);
		return n === 0 ? 'empty' : n === 1 ? '1 item' : `${n} items`;
	}

	const folderEntry = (f: Folder, path?: string): Entry => ({
		kind: 'folder',
		id: f.id,
		name: f.name,
		param: f.id,
		folder: f,
		project: null,
		holds: holds(f.projectId, f.id),
		path
	});

	let query = $state('');
	const searching = $derived(query.trim().length > 0);

	/** Where a folder or file is, in words, for search results. */
	function pathOf(projectOf: string | null, folderId: string | null): string {
		const top = projectOf ? projectName(projectOf) : 'Workspace Files';
		const up = replica ? pathTo(folderId, (id) => replica.folder(id)).map((f) => f.name) : [];
		return [projectId ? 'Files' : top, ...up].join(' › ');
	}

	const entries = $derived.by((): Entry[] => {
		if (!replica) return [];
		if (searching) {
			const inScope = (p: string | null) => (projectId ? p === projectId : true);
			const folders = replica
				.allFolders()
				.filter((f) => inScope(f.projectId) && matches(f.name, query))
				.map((f) => folderEntry(f, pathOf(f.projectId, f.parentId)));
			const files = replica
				.allFiles()
				.filter((f) => inScope(f.projectId) && matches(f.name, query))
				.map((f): Entry => ({
					kind: 'file',
					id: f.id,
					name: f.name,
					file: f,
					path: pathOf(f.projectId, f.folderId)
				}));
			return [...folders, ...files];
		}
		if (where.kind === 'projects') {
			return [...replica.projects(), ...replica.archivedProjects()].map((p): Entry => ({
				kind: 'folder',
				id: `p.${p.id}`,
				name: p.name,
				param: `p.${p.id}`,
				folder: null,
				project: p,
				holds: p.archivedAt ? `archived, ${holds(p.id, null)}` : holds(p.id, null)
			}));
		}
		const scope = where.kind === 'folder' ? where.folder.projectId : where.projectId;
		const folderId = where.kind === 'folder' ? where.folder.id : null;
		const out: Entry[] = [];
		if (where.kind === 'top' && !where.projectId && !projectId)
			out.push({
				kind: 'folder',
				id: 'projects',
				name: 'Projects',
				param: 'projects',
				folder: null,
				project: null,
				holds: `${replica.projects().length} ${replica.projects().length === 1 ? 'folder' : 'folders'}`
			});
		for (const f of replica.folders(scope, folderId)) out.push(folderEntry(f));
		for (const f of replica.files(scope, folderId))
			out.push({ kind: 'file', id: f.id, name: f.name, file: f });
		return out;
	});

	const growing = new Growing(() => entries.length);

	// Selection: folders and files picked with their boxes.
	let picked = $state.raw<Set<string>>(new Set());
	const keyOf = (e: Entry) => `${e.kind}:${e.id}`;
	const selectable = (e: Entry) => e.kind === 'file' || (e.kind === 'folder' && !!e.folder);
	const chosen = $derived(entries.filter((e) => selectable(e) && picked.has(keyOf(e))));
	const chosenFiles = $derived(chosen.flatMap((e) => (e.kind === 'file' ? [e.file] : [])));
	/** On a phone, picking: boxes on the rows, and the bar at the bottom. */
	let selecting = $state(false);
	$effect(() => {
		// A new place starts with nothing picked.
		void folderParam;
		void projectId;
		picked = new Set();
		selecting = false;
	});
	$effect(() => {
		// Crossing the phone's width starts over: a phone's picks are hidden
		// on a wide window and a wide window's boxes on a phone, so a later
		// Delete or Move would act on picks nobody can see.
		void phone;
		untrack(() => {
			picked = new Set();
			selecting = false;
		});
	});
	function startSelecting(first?: Entry) {
		selecting = true;
		searchOpen = false;
		picked = first && selectable(first) ? new Set([keyOf(first)]) : new Set();
		announce(first ? `Selecting: ${picked.size} selected` : 'Selecting: tap items to select them');
	}
	function stopSelecting() {
		selecting = false;
		picked = new Set();
		announce('Done selecting');
	}
	function toggle(e: Entry, on: boolean) {
		// eslint-disable-next-line svelte/prefer-svelte-reactivity -- a new set each time, held raw
		const next = new Set(picked);
		if (on) next.add(keyOf(e));
		else next.delete(keyOf(e));
		picked = next;
		announce(`${next.size} selected`);
	}
	const allPicked = $derived(
		entries.some(selectable) && entries.filter(selectable).every((e) => picked.has(keyOf(e)))
	);
	function toggleAll(on: boolean) {
		picked = on ? new Set(entries.filter(selectable).map(keyOf)) : new Set();
		announce(`${picked.size} selected`);
	}
	const itemsOf = (list: Entry[]): Item[] =>
		list.flatMap((e): Item[] =>
			e.kind === 'file'
				? [{ kind: 'file', id: e.id }]
				: e.folder
					? [{ kind: 'folder', id: e.id }]
					: []
		);

	// What a row says.
	function usedIn(f: StoredFile): string {
		const links = replica?.fileLinks(f.id) ?? [];
		const tasks = links.filter((l) => l.kind === 'task').length;
		const pages = links.length - tasks;
		const parts = [];
		if (tasks) parts.push(`${tasks} ${tasks === 1 ? 'task' : 'tasks'}`);
		if (pages) parts.push(`${pages} ${pages === 1 ? 'page' : 'pages'}`);
		return parts.join(', ');
	}
	const changed = (f: StoredFile) => (f.current ? formatDate(new Date(f.current.at)) : '');
	const byWhom = (f: StoredFile) =>
		f.current?.uploadedBy ? session.nameOf(ws, f.current.uploadedBy) : '';

	function open(e: Entry) {
		if (selecting) {
			if (selectable(e)) toggle(e, !picked.has(keyOf(e)));
			return;
		}
		query = '';
		searchOpen = false;
		if (e.kind === 'file') go({ file: e.id });
		else go({ folder: e.param, file: null });
	}

	// Dialogs: a name for a new folder or a rename; moving; attaching; deleting.
	let naming = $state<{
		title: string;
		label: string;
		value: string;
		action: string;
		done: (name: string) => unknown;
	} | null>(null);
	let moving = $state<Item[] | null>(null);
	let attaching = $state<StoredFile[] | null>(null);
	let deleting = $state<{ items: Item[]; used: string } | null>(null);
	let checkingIn = $state<StoredFile | null>(null);
	let releasing = $state<StoredFile | null>(null);

	// Check-outs: who has a file, and what that holds back from everyone else.
	const me = $derived(session.user?.id);
	const holderOf = (f: StoredFile) => (f.checkedOutBy ? session.nameOf(ws, f.checkedOutBy) : '');
	/** Why a file can't be given a new version or deleted by this person just now, or ''. */
	function heldBack(f: StoredFile, then: string): string {
		if (heldBy(f, me) !== 'other') return '';
		const since = checkedOutSince(f.checkedOutAt);
		return `${holderOf(f)} has ${f.name} checked out${since ? ` since ${since}` : ''}. ${then}`;
	}
	/** A file someone else has checked out among what deleting these would take. */
	function heldAmong(items: Item[]): StoredFile | undefined {
		const folders = new Set(items.filter((i) => i.kind === 'folder').map((i) => i.id));
		const files = new Set(items.filter((i) => i.kind === 'file').map((i) => i.id));
		return replica?.allFiles().find((f) => {
			if (heldBy(f, me) !== 'other') return false;
			if (files.has(f.id)) return true;
			if (!f.folderId || !folders.size) return false;
			return pathTo(f.folderId, (id) => replica?.folder(id)).some((up) => folders.has(up.id));
		});
	}

	async function checkOut(f: StoredFile) {
		try {
			await checkOutAndDownload(ws, f);
			toasts.show(
				`Checked out ${f.name} and downloaded it. When you're done, open it in Files and choose Check in.`,
				fileParam === f.id ? {} : { action: { label: 'Open', run: () => go({ file: f.id }) } }
			);
		} catch (err) {
			toasts.error(err instanceof CheckoutError ? err.message : 'Checking out failed.');
		}
	}
	async function reallyRelease(f: StoredFile) {
		releasing = null;
		const who = holderOf(f);
		try {
			await release(ws, f.id);
			toasts.show(`Released ${who}'s check-out of ${f.name}. They've been told.`);
		} catch (err) {
			toasts.error(err instanceof CheckoutError ? err.message : 'Releasing failed.');
		}
	}
	/** What a file's menu offers for its check-out. */
	function checkoutItems(f: StoredFile): MenuItem[] {
		const held = heldBy(f, me);
		if (held === 'me') return [{ id: 'check-in', label: 'Check in…', run: () => (checkingIn = f) }];
		if (!held)
			return [
				{
					id: 'check-out',
					label: 'Check out and download',
					run: () => void checkOut(f)
				}
			];
		if (canReleaseCheckouts(session.workspace?.role ?? 'guest'))
			return [{ id: 'release', label: 'Release check-out…', run: () => (releasing = f) }];
		return [];
	}

	function askNewFolder(at: FilesPlace | null = place) {
		if (!at) return;
		const taken = replica?.folders(at.projectId, at.folderId).map((f) => f.name) ?? [];
		let name = 'New folder';
		for (let n = 2; taken.some((t) => t.toLowerCase() === name.toLowerCase()); n++)
			name = `New folder ${n}`;
		naming = {
			title: 'New folder',
			label: 'Folder name',
			value: name,
			action: 'Make folder',
			done: async (n) => {
				await newFolder(ws, at, n);
				toasts.show(`Made ${n}`);
			}
		};
	}

	function askRename(e: Entry) {
		if (e.kind === 'file') {
			naming = {
				title: `Rename ${e.name}`,
				label: 'File name',
				value: e.name,
				action: 'Rename',
				done: (n) => tracked(`Renamed to ${n}`, () => renameFile(ws, e.id, n))
			};
		} else if (e.folder) {
			naming = {
				title: `Rename ${e.name}`,
				label: 'Folder name',
				value: e.name,
				action: 'Rename',
				done: (n) => tracked(`Renamed to ${n}`, () => renameFolder(ws, e.id, n))
			};
		}
	}

	async function tracked(said: string, fn: () => Promise<unknown>) {
		const { done, undo } = engine.track(fn);
		await done;
		toasts.show(said, { onundo: () => void undo() });
	}

	/** Files in use are named before they go: the tasks and pages show them as gone. */
	function askDelete(list: Entry[]) {
		const items = itemsOf(list);
		if (!items.length) return;
		const held = heldAmong(items);
		if (held) {
			toasts.show(heldBack(held, "It can be deleted once it's checked in."));
			return;
		}
		const files = list.flatMap((e) => (e.kind === 'file' ? [e.file] : []));
		const used = files.filter((f) => (replica?.fileLinks(f.id).length ?? 0) > 0);
		if (used.length) {
			deleting = {
				items,
				used:
					used.length === 1
						? `${used[0].name} is used in ${usedIn(used[0])}.`
						: `${used.length} of these files are used in tasks or pages.`
			};
			return;
		}
		void reallyDelete(items);
	}
	async function reallyDelete(items: Item[]) {
		deleting = null;
		picked = new Set();
		selecting = false;
		const said =
			items.length === 1 ? `Deleted ${nameOf(items[0])}` : `Deleted ${items.length} items`;
		await tracked(said, () => deleteItems(ws, items));
	}
	function nameOf(i: Item): string {
		return (i.kind === 'file' ? replica?.file(i.id)?.name : replica?.folder(i.id)?.name) ?? 'it';
	}

	function download(files: StoredFile[]) {
		for (const f of files) {
			if (!f.current) continue;
			const a = document.createElement('a');
			a.href = downloadUrl(ws, f.current.id);
			a.download = f.name;
			a.click();
		}
	}

	/** A link to open the file in Mila: only for people who can already see it. */
	function linkTo(f: StoredFile): string {
		if (projectId)
			return `${resolve('/(app)/projects/[id]', { id: projectId })}?tab=files&file=${f.id}`;
		return `${resolve('/(app)/files')}?file=${f.id}`;
	}
	async function copyLinks(files: StoredFile[]) {
		const text = files.map((f) => location.origin + linkTo(f)).join('\n');
		if (await copyText(text)) toasts.show(files.length === 1 ? 'Link copied' : 'Links copied');
	}

	/** The place a folder's key names: 'top', 'p.<project>', a folder's ID; none for Projects. */
	function placeOf(key: string): FilesPlace | null {
		if (key === 'projects') return null;
		if (key === 'top') return guest ? null : { projectId: null, folderId: null };
		if (key.startsWith('p.')) return { projectId: key.slice(2), folderId: null };
		const f = replica?.folder(key);
		return f && !f.deletedAt ? { projectId: f.projectId, folderId: f.id } : null;
	}
	/** What a place is called: its folder's name, Files in its own tab, its project's, or Workspace Files. */
	function placeName(at: FilesPlace): string {
		if (at.folderId) return replica?.folder(at.folderId)?.name ?? 'the folder';
		if (at.projectId) return at.projectId === projectId ? 'Files' : projectName(at.projectId);
		return 'Workspace Files';
	}

	/** Upload, a list one step in: files or a folder from the computer, or a photo on a phone. */
	const uploadChoices = (at: FilesPlace): MenuItem[] => [
		{ id: 'files', label: 'Files…', run: () => choose(filesInput, at) },
		{ id: 'folder', label: 'A folder…', run: () => choose(folderInput, at) },
		...(coarse ? [{ id: 'photo', label: 'Take a photo', run: () => choose(photoInput, at) }] : [])
	];
	/** Making things in a place: a folder, and uploads. */
	const makeItems = (at: FilesPlace, inside: boolean): MenuItem[] => [
		{
			id: 'new-folder',
			label: inside ? 'New folder inside…' : 'New folder…',
			run: () => askNewFolder(at)
		},
		{ id: 'upload', label: inside ? 'Upload here' : 'Upload', sub: () => uploadChoices(at) }
	];

	/** A folder's menu, in the list or the tree: by its key, with the entry when the list has one. */
	function folderMenu(key: string, name: string, openIt: () => void): MenuSpec {
		const at = placeOf(key);
		const items: MenuItem[] = [{ id: 'open', label: 'Open', run: openIt }];
		if (at) items.push(...makeItems(at, true));
		const f = at?.folderId ? replica?.folder(at.folderId) : undefined;
		if (f) {
			const e = folderEntry(f);
			items.push(
				'separator',
				{ id: 'rename', label: 'Rename…', run: () => askRename(e) },
				{ id: 'move', label: 'Move to…', run: () => (moving = itemsOf([e])) },
				'separator',
				{ id: 'delete', label: 'Delete', danger: true, run: () => askDelete([e]) }
			);
		}
		return { name, kind: 'folder actions', items };
	}

	/** What several picked can do together, from the menu of any of them. */
	function manyMenu(list: Entry[]): MenuSpec {
		const files = list.flatMap((e) => (e.kind === 'file' ? [e.file] : []));
		const items: MenuItem[] = [];
		if (files.length)
			items.push(
				{ id: 'download', label: 'Download', run: () => download(files) },
				{ id: 'link', label: 'Copy links', run: () => void copyLinks(files) },
				{ id: 'attach', label: 'Attach to a task or page…', run: () => (attaching = files) },
				'separator'
			);
		items.push(
			{ id: 'move', label: 'Move to…', run: () => (moving = itemsOf(list)) },
			'separator',
			{ id: 'delete', label: 'Delete', danger: true, run: () => askDelete(list) }
		);
		return { name: `${list.length} selected`, kind: 'selection actions', items };
	}

	function rowMenu(e: Entry): MenuSpec | null {
		// A row picked with others acts on all of them.
		if (picked.has(keyOf(e)) && chosen.length > 1) return manyMenu(chosen);
		const spec = rowActions(e);
		// A phone picks several through Select, here and in More.
		if (phone && !selecting && selectable(e))
			spec.items.splice(1, 0, { id: 'select', label: 'Select', run: () => startSelecting(e) });
		return spec;
	}
	function rowActions(e: Entry): MenuSpec {
		if (e.kind === 'folder') return folderMenu(e.param, e.name, () => open(e));
		return {
			name: e.name,
			kind: 'file actions',
			items: [
				{ id: 'open', label: 'Open', run: () => open(e) },
				...checkoutItems(e.file),
				{ id: 'download', label: 'Download', run: () => download([e.file]) },
				{ id: 'link', label: 'Copy link', run: () => void copyLinks([e.file]) },
				'separator',
				{ id: 'attach', label: 'Attach to a task or page…', run: () => (attaching = [e.file]) },
				{
					id: 'version',
					label: 'Upload a new version…',
					unavailable:
						heldBack(e.file, "A new version can be added once it's checked in.") || undefined,
					run: () => askVersion(e.file)
				},
				'separator',
				{ id: 'rename', label: 'Rename…', run: () => askRename(e) },
				{ id: 'move', label: 'Move to…', run: () => (moving = itemsOf([e])) },
				'separator',
				{
					id: 'delete',
					label: 'Delete',
					danger: true,
					unavailable: heldBack(e.file, "It can be deleted once it's checked in.") || undefined,
					run: () => askDelete([e])
				}
			]
		};
	}

	/** The tree's folders: by their place, as the tree names them. */
	function treeMenu(param: string | null): MenuSpec | null {
		const key = param ?? 'top';
		const name =
			key === 'top'
				? 'Workspace Files'
				: key === 'projects'
					? 'Projects'
					: key.startsWith('p.')
						? projectName(key.slice(2))
						: (replica?.folder(key)?.name ?? 'Folder');
		return folderMenu(key, name, () => go({ folder: param, file: null }));
	}

	/** The empty space around the list: making things where you are. */
	function hereMenu(): MenuSpec | null {
		if (!place) return null;
		return { name: title, kind: 'folder actions', items: makeItems(place, false) };
	}

	// The phone's header: back to the place above, Search across it, Upload
	// and More, each a sheet (ContextMenu) rather than a menu.
	let searchOpen = $state(false);
	/** The place one up, for the back arrow: none at the top. */
	const up = $derived(!searching && crumbs.length > 1 ? crumbs[crumbs.length - 2] : null);
	/** Whether the place has a title of its own on the screen: a project's Files tab has its tab. */
	const titled = $derived(!(projectId && where.kind === 'top'));
	function closeSearch() {
		searchOpen = false;
		query = '';
	}
	/** Opens a sheet from a button. */
	function sheet(button: HTMLElement, spec: () => MenuSpec | null) {
		if (contextMenu.open?.anchor === button) {
			contextMenu.close(true);
			return;
		}
		const r = button.getBoundingClientRect();
		void contextMenu.show(spec, button, { x: r.left, y: r.bottom }, true);
	}
	function uploadSheet(button: HTMLElement) {
		const at = place;
		if (!at) return;
		sheet(button, () => ({
			name: `Upload to ${title}`,
			kind: 'upload choices',
			items: uploadChoices(at)
		}));
	}
	/** More, in the phone's header: making, picking, and the place's own actions. */
	function placeMenu(): MenuSpec {
		const items: MenuItem[] = [];
		if (place) items.push({ id: 'new-folder', label: 'New folder…', run: () => askNewFolder() });
		if (entries.some(selectable))
			items.push({ id: 'select', label: 'Select', run: () => startSelecting() });
		const here = where.kind === 'folder' ? folderEntry(where.folder) : null;
		if (here)
			items.push(
				'separator',
				{ id: 'rename', label: 'Rename this folder…', run: () => askRename(here) },
				{ id: 'move', label: 'Move this folder to…', run: () => (moving = itemsOf([here])) }
			);
		if (projectId)
			items.push('separator', {
				id: 'also',
				label: 'Open in Workspace Files',
				// eslint-disable-next-line svelte/no-navigation-without-resolve -- resolved, with a query
				run: () => void goto(`${resolve('/(app)/files')}?folder=p.${projectId}`)
			});
		else if (where.kind === 'top' && where.projectId) {
			const id = where.projectId;
			items.push('separator', {
				id: 'also',
				label: "Open the project's Files tab",
				// eslint-disable-next-line svelte/no-navigation-without-resolve -- resolved, with a query
				run: () => void goto(`${resolve('/(app)/projects/[id]', { id })}?tab=files`)
			});
		}
		if (here)
			items.push('separator', {
				id: 'delete',
				label: 'Delete this folder',
				danger: true,
				run: () => askDelete([here])
			});
		return { name: title, kind: 'folder actions', items };
	}
	/** What a row's More button opens: the same as holding it. */
	function rowSheet(button: HTMLElement, e: Entry) {
		const row = button.closest<HTMLElement>('tr') ?? button;
		if (contextMenu.open?.anchor === row) {
			contextMenu.close(true);
			return;
		}
		const r = button.getBoundingClientRect();
		void contextMenu.show(() => rowMenu(e), row, { x: r.left, y: r.bottom }, true);
	}
	/** The selection bar's More: what only files can do. */
	function chosenMore(button: HTMLElement) {
		const files = chosenFiles;
		sheet(button, () => ({
			name: `${chosen.length} selected`,
			kind: 'selection actions',
			items: [
				{ id: 'attach', label: 'Attach to a task or page…', run: () => (attaching = files) },
				{
					id: 'link',
					label: files.length === 1 ? 'Copy link' : 'Copy links',
					run: () => void copyLinks(files)
				}
			]
		}));
	}
	/** Gives a field focus once it is drawn. */
	function focused(node: HTMLInputElement) {
		node.focus();
	}

	// A new version of a file, from its menu: the computer's file chooser, then the uploads.
	let versionInput = $state<HTMLInputElement>();
	let versionOf: StoredFile | null = null;
	function askVersion(f: StoredFile) {
		versionOf = f;
		versionInput?.click();
	}
	function versionPicked(e: Event & { currentTarget: HTMLInputElement }) {
		const file = e.currentTarget.files?.[0];
		e.currentTarget.value = '';
		if (!file || !versionOf) return;
		uploads.addVersion(ws, versionOf, file);
		announce(`Uploading a new version of ${versionOf.name}`);
		versionOf = null;
	}

	/** Moves folders and files, from Move to or a drop, as one undo, and says where. */
	async function move(items: Item[], to: FilesPlace) {
		const going = items.filter((i) => !isThere(ws, i, to));
		picked = new Set();
		selecting = false;
		if (!going.length) return;
		const what = going.length === 1 ? nameOf(going[0]) : `${going.length} items`;
		const { done, undo } = engine.track(() => moveItems(ws, going, to));
		const renamed = (await done) as number;
		const also = renamed
			? renamed === 1
				? ', with a number after its name, which was taken there'
				: `, ${renamed} with a number after their names`
			: '';
		toasts.show(`Moved ${what} to ${placeName(to)}${also}`, { onundo: () => void undo() });
	}

	// Dragging rows, or the picked ones, onto a folder: in the list, the tree or the path.
	// Mouse and pen only; on a phone a held finger opens the menu, with Move to.
	let drag = $state<{ items: Item[]; what: string; x: number; y: number } | null>(null);
	let target = $state<{ key: string; to: FilesPlace | null; problem: string } | null>(null);
	let root = $state<HTMLElement>();

	/** The folder under the pointer that takes a drop, and whether these can go there. */
	function targetAt(x: number, y: number, items: Item[]) {
		const el = document
			.elementsFromPoint(x, y)
			.map((n) => n.closest<HTMLElement>('[data-drop]'))
			.find((n) => n && root?.contains(n));
		const key = el?.dataset.drop;
		if (!key) return null;
		const to = placeOf(key);
		const problem = !to
			? key === 'projects'
				? 'Projects holds a folder for each project: drop on one of those.'
				: 'Things can’t go there.'
			: moveProblem(items, to, { scope: projectId, guest }, (id) => replica?.folder(id));
		return { key, to, problem };
	}

	function startDrag(ev: PointerEvent, e: Entry) {
		if (ev.button !== 0 || ev.pointerType === 'touch' || !selectable(e)) return;
		if ((ev.target as Element | null)?.closest('input')) return;
		const list = picked.has(keyOf(e)) && chosen.length > 1 ? chosen : [e];
		const items = itemsOf(list);
		const from = { x: ev.clientX, y: ev.clientY };
		let moved = false;
		const onmove = (m: PointerEvent) => {
			if (!moved && Math.hypot(m.clientX - from.x, m.clientY - from.y) < 6) return;
			if (!moved) {
				moved = true;
				drag = {
					items,
					what: list.length === 1 ? list[0].name : `${list.length} items`,
					x: m.clientX,
					y: m.clientY
				};
			}
			m.preventDefault();
			if (drag) {
				drag.x = m.clientX;
				drag.y = m.clientY;
			}
			target = targetAt(m.clientX, m.clientY, items);
		};
		const finish = (drop: boolean) => {
			removeEventListener('pointermove', onmove);
			removeEventListener('pointerup', onup);
			removeEventListener('pointercancel', oncancel);
			removeEventListener('keydown', onkey, true);
			const at = target;
			drag = null;
			target = null;
			if (!moved) return;
			// The button let go over is no click.
			const swallow = (c: Event) => {
				c.preventDefault();
				c.stopPropagation();
			};
			// The click comes with the pointer's release, before any timer.
			addEventListener('click', swallow, { capture: true, once: true });
			setTimeout(() => removeEventListener('click', swallow, { capture: true }));
			if (!drop || !at) return;
			if (at.problem || !at.to) {
				toasts.error(at.problem);
				return;
			}
			void move(items, at.to);
		};
		const onup = () => finish(true);
		const oncancel = () => finish(false);
		const onkey = (k: KeyboardEvent) => {
			if (k.key !== 'Escape' || !moved) return;
			k.preventDefault();
			k.stopPropagation();
			finish(false);
			announce('Move canceled');
		};
		addEventListener('pointermove', onmove);
		addEventListener('pointerup', onup);
		addEventListener('pointercancel', oncancel);
		addEventListener('keydown', onkey, true);
	}

	/** A drop target's state, for a row or a step of the path. */
	const dropState = (key: string) =>
		target?.key === key ? (target.problem ? 'refused' : 'target') : null;

	// Uploading: the Upload button's choices, and dropping on the page.
	let uploadOpen = $state(false);
	let uploadMenu = $state<HTMLElement>();
	/** Where the next files picked go: a folder's, from its menu, or else the place shown. */
	let uploadAt: FilesPlace | null = null;
	function choose(input: HTMLInputElement | undefined, at: FilesPlace | null = place) {
		uploadMenu?.hidePopover();
		uploadAt = at;
		input?.click();
	}
	let filesInput = $state<HTMLInputElement>();
	let folderInput = $state<HTMLInputElement>();
	let photoInput = $state<HTMLInputElement>();
	const coarse = matchMedia('(pointer: coarse)').matches;

	function send(list: Picked[], at: FilesPlace | null = place) {
		if (!at || !list.length) return;
		uploads.add(ws, at, list);
		announce(`Uploading ${dropWords(list.length, 0)}`);
	}
	function picked_(e: Event & { currentTarget: HTMLInputElement }, folders: boolean) {
		const input = e.currentTarget;
		const list = input.files
			? folders
				? pickedFolder(input.files)
				: Array.from(input.files).map((file) => ({ file, dirs: [] }))
			: [];
		input.value = '';
		const at = uploadAt ?? place;
		uploadAt = null;
		send(list, at);
	}

	let over = $state(0);
	const dragging = $derived(over > 0);
	const hasFiles = (e: DragEvent) => e.dataTransfer?.types.includes('Files') ?? false;
	function dragenter(e: DragEvent) {
		if (!hasFiles(e) || !place) return;
		e.preventDefault();
		over++;
	}
	function dragover(e: DragEvent) {
		if (!hasFiles(e) || !place) return;
		e.preventDefault();
		if (e.dataTransfer) e.dataTransfer.dropEffect = 'copy';
	}
	function dragleave(e: DragEvent) {
		if (!hasFiles(e) || !place) return;
		over = Math.max(0, over - 1);
	}
	async function drop(e: DragEvent) {
		if (!hasFiles(e) || !place) return;
		e.preventDefault();
		over = 0;
		send(await readDropped(e.dataTransfer?.items ?? null));
	}

	// The room left, under the tree: only where a limit is set.
	let usage = $state<Usage | null>(null);
	$effect(() => {
		void ws;
		void uploads.pending;
		let stale = false;
		void filesUsage(ws).then((u) => {
			if (!stale) usage = u;
		});
		return () => {
			stale = true;
		};
	});

	const fileOpen = $derived(fileParam ? replica?.file(fileParam) : undefined);
	const viewing = $derived(!!fileOpen && !fileOpen.deletedAt);
	// On a phone an open file, or picking, has the whole screen: no top bar or tabs.
	$effect(() => {
		if (phone && (viewing || selecting)) return untrack(immersive);
	});
	const uploading = $derived(!uploads.hidden && uploads.jobs.some((j) => j.ws === ws));
	const Heading = $derived(heading);
	const headingId = `${uid}-title`;
</script>

{#if fileParam}
	{#if fileOpen && viewing}
		{#await import('./FileViewer.svelte') then { default: FileViewer }}
			<FileViewer
				{ws}
				file={fileOpen}
				{heading}
				{phone}
				oncopylink={(f) => void copyLinks([f])}
				onrename={(f) => askRename({ kind: 'file', id: f.id, name: f.name, file: f })}
				onmove={(f) => (moving = [{ kind: 'file', id: f.id }])}
				onversion={(f) => askVersion(f)}
				where={pathOf(fileOpen.projectId, fileOpen.folderId)}
				back={() => go({ file: null })}
				backLabel={`Back to ${title}`}
				onattach={(f) => (attaching = [f])}
				ondelete={(f) => askDelete([{ kind: 'file', id: f.id, name: f.name, file: f }])}
				oncheckout={(f) => void checkOut(f)}
				oncheckin={(f) => (checkingIn = f)}
				onrelease={(f) => (releasing = f)}
			/>
		{/await}
	{:else}
		<div class="gone">
			<Button onclick={() => go({ file: null })}><ArrowLeft size={16} />Back</Button>
			<EmptyState
				title="That file isn't here"
				hint="It may have been deleted or moved somewhere you can't see. The trash keeps deleted files for 30 days."
			/>
		</div>
	{/if}
{:else}
	<div
		bind:this={root}
		class="files"
		class:with-tree={!projectId}
		class:moving={!!drag}
		class:phone
		class:selecting
		class:uploading
		role="region"
		aria-labelledby={headingId}
		ondragenter={dragenter}
		ondragover={dragover}
		ondragleave={dragleave}
		ondrop={drop}
	>
		{#if !projectId}
			<FolderTree
				{ws}
				current={where.kind === 'folder'
					? where.folder.id
					: where.kind === 'projects'
						? 'projects'
						: where.projectId
							? `p.${where.projectId}`
							: null}
				{guest}
				{usage}
				onpick={(param) => go({ folder: param, file: null })}
				menuOf={(param) => () => treeMenu(param)}
				drop={target ? { key: target.key, ok: !target.problem } : null}
			/>
		{/if}
		<div class="main" use:menu={hereMenu}>
			{#if phone}
				<div class="phead">
					<svelte:element
						this={Heading}
						id={headingId}
						class="ptitle"
						class:visually-hidden={!titled || selecting || searchOpen}>{title}</svelte:element
					>
					{#if selecting}
						<button
							type="button"
							class="icon lead"
							aria-label="Done selecting"
							onclick={stopSelecting}><X size={22} /></button
						>
						<span class="ptitle count" aria-hidden="true"
							>{chosen.length ? `${chosen.length} selected` : 'Select items'}</span
						>
						<button type="button" class="word" onclick={() => toggleAll(!allPicked)}
							>{allPicked ? 'None' : 'All'}</button
						>
					{:else if searchOpen || !titled}
						<label class="psearch" class:inline={!searchOpen}>
							<Search size={18} aria-hidden="true" />
							<span class="visually-hidden">Search files</span>
							{#if searchOpen}
								<input type="search" placeholder="Search files" bind:value={query} use:focused />
							{:else}
								<input type="search" placeholder="Search files" bind:value={query} />
							{/if}
						</label>
						{#if searchOpen}
							<button type="button" class="word" onclick={closeSearch}>Cancel</button>
						{/if}
					{:else}
						{#if up}
							{@const to = up}
							<button
								type="button"
								class="icon lead"
								aria-label={`Back to ${to.label}`}
								onclick={() => go({ folder: to.param, file: null })}><ArrowLeft size={22} /></button
							>
						{/if}
						<button
							type="button"
							class="icon"
							aria-label="Search files"
							onclick={() => (searchOpen = true)}><Search size={20} /></button
						>
					{/if}
					{#if !selecting && !searchOpen}
						{#if place}
							<button
								type="button"
								class="pupload"
								aria-haspopup="menu"
								onclick={(e) => uploadSheet(e.currentTarget)}
								><Upload size={18} aria-hidden="true" />Upload</button
							>
						{/if}
						<button
							type="button"
							class="icon"
							aria-label="More for {title}"
							aria-haspopup="menu"
							onclick={(e) => sheet(e.currentTarget, placeMenu)}><Ellipsis size={22} /></button
						>
					{/if}
				</div>
				{#if crumbs.length > 2 && !selecting && !searching}
					<nav class="trail" aria-label="Where in Files">
						{#each crumbs.slice(0, -1) as c, i (i)}
							{#if i > 0}<span aria-hidden="true">›</span>{/if}
							<button type="button" onclick={() => go({ folder: c.param, file: null })}
								>{c.label}</button
							>
						{/each}
					</nav>
				{/if}
			{:else}
				<div class="head">
					<svelte:element
						this={Heading}
						id={headingId}
						class="title"
						class:visually-hidden={!!projectId}>{title}</svelte:element
					>
					<label class="search">
						<Search size={15} aria-hidden="true" />
						<span class="visually-hidden">Search files</span>
						<input type="search" placeholder="Search files" bind:value={query} />
					</label>
					{#if place}
						<Button onclick={() => askNewFolder()}><FolderPlus size={16} />New folder</Button>
						<div class="upload">
							<Button
								variant="primary"
								aria-haspopup="menu"
								aria-expanded={uploadOpen}
								popovertarget="{uid}-upload"
								><Upload size={16} />Upload<ChevronDown size={14} /></Button
							>
							<div
								bind:this={uploadMenu}
								id="{uid}-upload"
								class="menu"
								popover="auto"
								role="menu"
								aria-label="Upload"
								use:anchored
								ontoggle={(e) => (uploadOpen = e.newState === 'open')}
							>
								<button type="button" role="menuitem" onclick={() => choose(filesInput)}
									>Files…</button
								>
								<button type="button" role="menuitem" onclick={() => choose(folderInput)}
									>A folder…</button
								>
								{#if coarse}
									<button type="button" role="menuitem" onclick={() => choose(photoInput)}
										>Take a photo</button
									>
								{/if}
							</div>
						</div>
					{/if}
				</div>
				<nav class="crumbs" aria-label="Where in Files">
					{#each crumbs as c, i (i)}
						{@const key = c.param ?? (projectId ? `p.${projectId}` : 'top')}
						{#if i > 0}<span aria-hidden="true">›</span>{/if}
						{#if i === crumbs.length - 1 && !searching}
							<span aria-current="page" data-drop={key} class={dropState(key)}>{c.label}</span>
						{:else}
							<button
								type="button"
								data-drop={key}
								class={dropState(key)}
								onclick={() => go({ folder: c.param, file: null })}>{c.label}</button
							>
						{/if}
					{/each}
					{#if projectId}
						<span class="also">
							· also at
							<a href="{resolve('/(app)/files')}?folder=p.{projectId}"
								>Workspace Files › Projects › {projectName(projectId)}</a
							>
						</span>
					{:else if where.kind === 'projects'}
						<span class="also">· One folder per project, made with it</span>
					{:else if where.kind === 'top' && where.projectId}
						<span class="also">
							· The same folder is
							<a href="{resolve('/(app)/projects/[id]', { id: where.projectId })}?tab=files"
								>this project's Files tab</a
							>
						</span>
					{/if}
				</nav>
			{/if}

			{#if chosen.length && !phone}
				<div class="selected" role="toolbar" aria-label="Selected files">
					<strong>{chosen.length} selected</strong>
					{#if chosenFiles.length}
						<Button size="sm" onclick={() => download(chosenFiles)}>Download</Button>
					{/if}
					<Button size="sm" onclick={() => (moving = itemsOf(chosen))}>Move to…</Button>
					{#if chosenFiles.length}
						<Button size="sm" onclick={() => (attaching = chosenFiles)}
							>Attach to a task or page…</Button
						>
						<Button size="sm" onclick={() => void copyLinks(chosenFiles)}>Copy link</Button>
					{/if}
					<Button size="sm" variant="danger" onclick={() => askDelete(chosen)}>Delete</Button>
					<Button size="sm" variant="ghost" onclick={() => toggleAll(false)}>Clear</Button>
				</div>
			{/if}

			{#if !entries.length}
				{#if searching}
					<EmptyState
						title="Nothing by that name"
						hint="Search looks at the names of files and folders here."
					/>
				{:else if where.kind === 'projects'}
					<EmptyState
						title="No projects yet"
						hint="Each project has a folder here, made with it."
					/>
				{:else}
					<EmptyState
						title="Nothing here yet"
						hint={place
							? phone
								? 'Choose Upload to add files or a photo.'
								: 'Drop files or folders on this page, or choose Upload.'
							: ''}
					/>
				{/if}
			{:else}
				<div class="table-wrap">
					<table aria-label={searching ? 'Files found' : `In ${title}`}>
						{#if !phone}
							<thead>
								<tr>
									<th scope="col" class="pick">
										{#if entries.some(selectable)}
											<input
												type="checkbox"
												class="box"
												aria-label="Select all"
												checked={allPicked}
												onchange={(e) => toggleAll(e.currentTarget.checked)}
											/>
										{/if}
									</th>
									<th scope="col">Name</th>
									<th scope="col" class="wide">Used in</th>
									<th scope="col" class="wide">Modified</th>
									<th scope="col" class="wider">By</th>
									<th scope="col" class="size">Size</th>
								</tr>
							</thead>
						{/if}
						<tbody>
							{#each entries.slice(0, growing.limit) as e (keyOf(e))}
								<tr
									use:menu={() => rowMenu(e)}
									class:on={picked.has(keyOf(e))}
									class:lifted={!!drag && picked.has(keyOf(e)) && drag.items.length > 1}
									data-drop={e.kind === 'folder' ? e.param : undefined}
									class:target={e.kind === 'folder' && dropState(e.param) === 'target'}
									class:refused={e.kind === 'folder' && dropState(e.param) === 'refused'}
									onpointerdown={(ev) => startDrag(ev, e)}
								>
									{#if !phone || selecting}
										<td class="pick">
											{#if selectable(e)}
												<input
													type="checkbox"
													class="box"
													aria-label={`Select ${e.name}`}
													checked={picked.has(keyOf(e))}
													onchange={(ev) => toggle(e, ev.currentTarget.checked)}
												/>
											{/if}
										</td>
									{/if}
									<td
										class="name"
										colspan={phone && (e.kind === 'folder' || selecting) ? 2 : undefined}
									>
										<button type="button" class="open" onclick={() => open(e)}>
											{#if e.kind === 'file'}
												<FileBadge name={e.name} mime={e.file.current?.mime} tile={phone} />
											{:else}
												<FolderIcon project={!!e.project || e.id === 'projects'} tile={phone} />
											{/if}
											<span class="label">
												{#if phone}
													<!-- The name to read, and to see: its end, the extension, stays in view. -->
													{@const [stem, ext] =
														e.kind === 'file' ? splitName(e.name) : [e.name, '']}
													<span class="visually-hidden">{e.name}</span>
													<span class="pname" aria-hidden="true"
														><span class="stem">{stem}</span>{#if ext}<span class="ext">{ext}</span
															>{/if}</span
													>
												{:else}
													<span class="title"
														><span class="text">{e.name}</span>{#if e.kind === 'file'}<CheckoutMark
																{ws}
																file={e.file}
															/>{/if}</span
													>
												{/if}
												{#if e.path}<span class="path">{e.path}</span>{/if}
												<span class="meta">
													{#if e.kind === 'file'}
														{#if phone}<CheckoutMark {ws} file={e.file} compact />{/if}
														{[
															changed(e.file),
															e.file.current ? sizeWords(e.file.current.size) : '',
															usedIn(e.file)
														]
															.filter(Boolean)
															.join(' · ')}
													{:else}
														{e.holds}
													{/if}
												</span>
											</span>
											{#if phone && e.kind === 'folder' && !selecting}
												<ChevronRight class="chev" size={20} aria-hidden="true" />
											{/if}
										</button>
									</td>
									{#if phone}
										{#if e.kind === 'file' && !selecting}
											<td class="act">
												<button
													type="button"
													class="icon"
													aria-label="More for {e.name}"
													aria-haspopup="menu"
													onclick={(ev) => rowSheet(ev.currentTarget, e)}
													><Ellipsis size={20} /></button
												>
											</td>
										{/if}
									{:else}
										<td class="wide muted">{e.kind === 'file' ? usedIn(e.file) || '—' : '—'}</td>
										<td class="wide muted">{e.kind === 'file' ? changed(e.file) || '—' : '—'}</td>
										<td class="wider muted">{e.kind === 'file' ? byWhom(e.file) || '—' : '—'}</td>
										<td class="size muted">
											{e.kind === 'file'
												? e.file.current
													? sizeWords(e.file.current.size)
													: '—'
												: e.holds}
										</td>
									{/if}
								</tr>
							{/each}
						</tbody>
					</table>
					<div use:growing.more></div>
				</div>
			{/if}
			{#if place && !phone}
				<p class="hint">
					Drop files or folders anywhere on this page to upload them here; folders keep their
					contents.
				</p>
			{/if}
			{#if phone && selecting}
				<div class="pbar" role="toolbar" aria-label="Selected files">
					<button type="button" disabled={!chosenFiles.length} onclick={() => download(chosenFiles)}
						><DownloadIcon size={20} aria-hidden="true" />Download</button
					>
					<button type="button" disabled={!chosen.length} onclick={() => (moving = itemsOf(chosen))}
						><FolderInput size={20} aria-hidden="true" />Move</button
					>
					<button
						type="button"
						class="danger"
						disabled={!chosen.length}
						onclick={() => askDelete(chosen)}><Trash size={20} aria-hidden="true" />Delete</button
					>
					<button
						type="button"
						aria-haspopup="menu"
						aria-label="More for the selected files"
						disabled={!chosenFiles.length}
						onclick={(e) => chosenMore(e.currentTarget)}
						><Ellipsis size={20} aria-hidden="true" /><span aria-hidden="true">More</span></button
					>
				</div>
			{/if}
		</div>
		{#if drag}
			<div
				class="drag-note"
				style:left="{drag.x + 14}px"
				style:top="{drag.y + 14}px"
				aria-hidden="true"
			>
				<strong>{drag.what}</strong>
				{#if target}
					<span class:problem={!!target.problem}
						>{target.problem || (target.to ? `Move to ${placeName(target.to)}` : '')}</span
					>
				{/if}
			</div>
		{/if}
		{#if dragging}
			<div class="drop" aria-hidden="true">
				<strong>Drop to upload to {title}</strong>
				<span>Folders keep their contents</span>
			</div>
		{/if}
	</div>
{/if}

<UploadPanel {ws} />
<!-- The computer's file choosers: uploads, and a file's new version from its menu or viewer. -->
<div class="pickers">
	<input
		bind:this={filesInput}
		title="Choose files to upload"
		class="visually-hidden"
		type="file"
		multiple
		tabindex="-1"
		aria-hidden="true"
		onchange={(e) => picked_(e, false)}
		oncancel={() => (uploadAt = null)}
	/>
	<input
		bind:this={folderInput}
		title="Choose a folder to upload"
		class="visually-hidden"
		type="file"
		webkitdirectory
		tabindex="-1"
		aria-hidden="true"
		onchange={(e) => picked_(e, true)}
		oncancel={() => (uploadAt = null)}
	/>
	<input
		bind:this={photoInput}
		title="Take a photo to upload"
		class="visually-hidden"
		type="file"
		accept="image/*"
		capture="environment"
		tabindex="-1"
		aria-hidden="true"
		onchange={(e) => picked_(e, false)}
		oncancel={() => (uploadAt = null)}
	/>
	<input
		bind:this={versionInput}
		title="Choose a file for the new version"
		class="visually-hidden"
		type="file"
		tabindex="-1"
		aria-hidden="true"
		onchange={versionPicked}
	/>
</div>

{#if naming}
	<NameDialog
		title={naming.title}
		label={naming.label}
		value={naming.value}
		action={naming.action}
		onclose={() => (naming = null)}
		onsave={(n) => {
			const done = naming?.done;
			naming = null;
			void done?.(n);
		}}
	/>
{/if}
{#if moving}
	{#await import('./MoveTo.svelte') then { default: MoveTo }}
		<MoveTo
			{ws}
			items={moving}
			{projectId}
			onclose={() => (moving = null)}
			onmove={(to) => {
				const items = moving ?? [];
				moving = null;
				void move(items, to);
			}}
		/>
	{/await}
{/if}
{#if attaching}
	{#await import('./AttachTo.svelte') then { default: AttachTo }}
		<AttachTo {ws} files={attaching} onclose={() => (attaching = null)} />
	{/await}
{/if}
{#if checkingIn}
	{#await import('./CheckInDialog.svelte') then { default: CheckInDialog }}
		<CheckInDialog {ws} file={checkingIn} onclose={() => (checkingIn = null)} />
	{/await}
{/if}
{#if releasing}
	{#await import('./ConfirmDialog.svelte') then { default: ConfirmDialog }}
		{@const f = releasing}
		{@const who = holderOf(f)}
		<ConfirmDialog
			title={`Release ${who}'s check-out?`}
			action="Release"
			onclose={() => (releasing = null)}
			onconfirm={() => void reallyRelease(f)}
		>
			<p>
				{who} has had {f.name} checked out{checkedOutSince(f.checkedOutAt)
					? ` since ${checkedOutSince(f.checkedOutAt)}`
					: ''}. Releasing it lets others add versions again.
			</p>
			<p>
				Anything {who} changed on their computer stays there until they check it out again and upload
				it. They'll be told you released it.
			</p>
		</ConfirmDialog>
	{/await}
{/if}
{#if deleting}
	{#await import('./ConfirmDialog.svelte') then { default: ConfirmDialog }}
		<ConfirmDialog
			title="Delete what's in use?"
			action="Delete"
			onclose={() => (deleting = null)}
			onconfirm={() => deleting && void reallyDelete(deleting.items)}
		>
			<p>{deleting.used}</p>
			<p>
				They'll show the file as deleted. The trash keeps it for 30 days, so you can bring it back.
			</p>
		</ConfirmDialog>
	{/await}
{/if}

<style>
	.files {
		position: relative;
		display: flex;
		min-height: 100%;
	}
	.main {
		flex: 1;
		min-width: 0;
		padding: var(--space-4) var(--space-5);
	}
	.with-tree .main {
		border-left: var(--border-width) solid var(--border);
	}
	.head {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-2);
		margin-bottom: var(--space-1);
	}
	.title {
		flex: 1 1 auto;
		min-width: 0;
		margin: 0;
		overflow: hidden;
		font-size: var(--text-xl);
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.title.visually-hidden + .search {
		margin-right: auto;
	}
	.search {
		position: relative;
		display: inline-flex;
		align-items: center;
		color: var(--text-muted);
	}
	.search :global(svg) {
		position: absolute;
		left: var(--space-2);
		pointer-events: none;
	}
	.search input {
		width: min(220px, 50vw);
		min-height: max(var(--tap-min), calc(32px * var(--control-scale)));
		padding: 0 var(--space-2) 0 calc(var(--space-2) * 2 + 15px);
		border: var(--border-width) solid var(--border-control);
		border-radius: var(--radius-md);
		background: var(--surface-0);
		color: var(--text-primary);
	}
	.upload {
		position: relative;
	}
	.menu button {
		display: block;
		width: 100%;
		min-height: max(var(--tap-min), 32px);
		padding: var(--space-1) var(--space-3);
		border: none;
		background: none;
		color: var(--text-primary);
		text-align: left;
		cursor: pointer;
	}
	.menu button:hover,
	.menu button:focus-visible {
		background: var(--surface-2);
	}
	.crumbs {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-1);
		margin: 0 0 var(--space-3);
		color: var(--text-secondary);
		font-size: var(--text-sm);
	}
	.crumbs button {
		padding: 0;
		border: none;
		background: none;
		color: var(--text-secondary);
		cursor: pointer;
	}
	.crumbs button:hover {
		color: var(--text-primary);
		text-decoration: underline;
	}
	.crumbs [aria-current] {
		color: var(--text-primary);
	}
	.also a {
		color: var(--accent-text);
	}
	.selected {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-2);
		margin-bottom: var(--space-3);
		padding: calc(var(--space-2) - 1px) calc(var(--space-3) - 1px);
		border: var(--border-width) solid var(--accent);
		border-radius: var(--radius-md);
		background: var(--accent-soft);
	}
	.selected strong {
		margin-right: var(--space-2);
		font-size: var(--text-sm);
	}
	.table-wrap {
		overflow-x: auto;
		border: var(--border-width) solid var(--border);
		border-radius: var(--radius-md);
	}
	table {
		width: 100%;
		border-collapse: collapse;
	}
	th,
	td {
		padding: var(--space-1) var(--space-3);
		font-size: var(--text-sm);
		text-align: left;
		white-space: nowrap;
	}
	thead th {
		background: var(--surface-1);
		color: var(--text-secondary);
		font-weight: 600;
	}
	tbody tr {
		border-top: var(--border-width) solid var(--border);
	}
	tbody tr:hover,
	tbody tr.on {
		background: var(--surface-1);
	}
	/* Dragging: a name, not text, under the pointer; the folder it would go in, outlined. */
	tbody tr {
		user-select: none;
	}
	.moving,
	.moving :global(button) {
		cursor: grabbing;
	}
	tbody tr.target,
	.crumbs .target {
		outline: 2px solid var(--accent);
		outline-offset: -2px;
		background: var(--accent-soft);
	}
	.crumbs .target {
		border-radius: var(--radius-sm);
	}
	tbody tr.lifted {
		opacity: 0.6;
	}
	.moving .refused,
	.moving .refused :global(button) {
		cursor: not-allowed;
	}
	.drag-note {
		position: fixed;
		z-index: 50;
		display: grid;
		gap: 2px;
		max-width: 320px;
		padding: calc(var(--space-1) - 1px) calc(var(--space-3) - 1px);
		border: var(--border-width) solid var(--menu-border);
		border-radius: var(--menu-radius);
		background: var(--menu-bg);
		box-shadow: var(--shadow-lg);
		color: var(--text-primary);
		font-size: var(--text-sm);
		pointer-events: none;
	}
	.drag-note strong {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.drag-note span {
		color: var(--text-secondary);
		font-size: var(--text-xs);
	}
	.drag-note .problem {
		color: var(--danger);
	}
	.pick {
		width: 36px;
	}
	.box {
		width: 16px;
		height: 16px;
		margin: 0;
		cursor: pointer;
	}
	@media (pointer: coarse) {
		.box {
			width: 22px;
			height: 22px;
		}
	}
	.size {
		text-align: right;
	}
	.muted {
		color: var(--text-secondary);
	}
	td.name {
		width: 100%;
		max-width: 0;
	}
	.open {
		display: flex;
		align-items: center;
		gap: var(--space-3);
		width: 100%;
		min-height: max(var(--tap-min), var(--row-height));
		padding: 0;
		border: none;
		background: none;
		color: var(--text-primary);
		font: inherit;
		text-align: left;
		cursor: pointer;
	}
	.open:hover .text {
		text-decoration: underline;
	}
	.label {
		display: grid;
		min-width: 0;
	}
	.text {
		overflow: hidden;
		font-weight: 500;
		text-overflow: ellipsis;
	}
	.title {
		display: flex;
		align-items: center;
		gap: var(--space-2);
		min-width: 0;
	}
	.path,
	.meta {
		overflow: hidden;
		color: var(--text-secondary);
		font-size: var(--text-xs);
		text-overflow: ellipsis;
	}
	.meta {
		display: none;
	}
	.hint {
		margin: var(--space-3) 0 0;
		color: var(--text-secondary);
		font-size: var(--text-sm);
	}
	.drop {
		position: absolute;
		inset: var(--space-3);
		z-index: 5;
		display: flex;
		flex-direction: column;
		align-items: center;
		justify-content: center;
		gap: var(--space-1);
		border: 2px dashed var(--accent);
		border-radius: var(--radius-lg);
		background: var(--accent-soft);
		color: var(--text-primary);
		pointer-events: none;
	}
	.drop strong {
		font-size: var(--text-lg);
	}
	.drop span {
		color: var(--text-secondary);
	}
	.gone {
		padding: var(--space-4) var(--space-5);
	}
	/* Narrower, the columns go, and each row says what they did. */
	@media (max-width: 1100px) {
		.wider {
			display: none;
		}
	}
	@media (max-width: 720px) {
		.main {
			padding: var(--space-3);
		}
		.wide,
		.wider,
		.size {
			display: none;
		}
		.meta {
			display: block;
		}
	}

	/* The computer's file choosers, out of sight. */
	.pickers {
		position: relative;
		height: 0;
	}

	/* A phone: one header row, a phone app's rows, and the selection's bar
	   at the bottom (drawn only on a phone, where `phone` is set). */
	.phone .main {
		display: flex;
		flex-direction: column;
		padding: 0;
		border-left: none;
	}
	.phead {
		position: sticky;
		top: 0;
		z-index: 3;
		display: flex;
		align-items: center;
		gap: var(--space-1);
		min-height: 52px;
		padding: var(--space-1) var(--space-2) var(--space-1) var(--space-4);
		border-bottom: var(--border-width) solid var(--border);
		background: var(--surface-0);
	}
	/* Picking has the whole screen, so the header keeps clear of the phone's own top. */
	.selecting .phead {
		padding-top: calc(var(--space-1) + env(safe-area-inset-top));
	}
	.phead > * {
		order: 2;
	}
	.phead > .lead {
		order: 0;
		margin-left: calc(var(--space-3) * -1);
	}
	.phead > .ptitle {
		order: 1;
		flex: 1;
		min-width: 0;
		margin: 0;
		overflow: hidden;
		font-size: calc(17px * var(--ui-scale));
		font-weight: 600;
		line-height: 1.3;
		text-overflow: ellipsis;
		white-space: nowrap;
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
	.word {
		flex: none;
		min-height: var(--touch-target);
		padding: 0 var(--space-2);
		border: none;
		background: none;
		color: var(--accent-text);
		font: inherit;
		font-size: var(--text-lg);
		font-weight: 600;
		cursor: pointer;
	}
	.pupload {
		display: inline-flex;
		flex: none;
		align-items: center;
		gap: 6px;
		height: 36px;
		margin: 0 var(--space-1);
		padding: 0 var(--space-3);
		border: none;
		border-radius: var(--button-radius);
		background: var(--button-primary-bg);
		color: var(--button-primary-text);
		font: inherit;
		font-size: calc(15px * var(--ui-scale));
		font-weight: 600;
		cursor: pointer;
	}
	.psearch {
		position: relative;
		display: flex;
		flex: 1;
		align-items: center;
		min-width: 0;
		color: var(--text-muted);
	}
	.psearch.inline {
		margin-right: var(--space-1);
	}
	.psearch :global(svg) {
		position: absolute;
		left: var(--space-3);
		pointer-events: none;
	}
	.psearch input {
		width: 100%;
		height: 40px;
		padding: 0 var(--space-3) 0 calc(var(--space-3) + 26px);
		border: var(--border-width) solid var(--border-control);
		border-radius: var(--radius-md);
		background: var(--surface-0);
		color: var(--text-primary);
	}
	.trail {
		display: flex;
		align-items: center;
		gap: var(--space-1);
		padding: 0 var(--space-4);
		overflow-x: auto;
		border-bottom: var(--border-width) solid var(--border);
		color: var(--text-muted);
		font-size: var(--text-sm);
		white-space: nowrap;
		scrollbar-width: none;
	}
	.trail button {
		flex: none;
		padding: 0 var(--space-1);
		border: none;
		background: none;
		color: var(--accent-text);
		font: inherit;
		cursor: pointer;
	}
	.phone .table-wrap {
		flex: none;
		overflow: visible;
		border: none;
		border-radius: 0;
	}
	.phone.uploading .table-wrap {
		margin-bottom: 160px;
	}
	/* Hairlines between rows, from where the words begin. */
	.phone tbody tr,
	.phone tbody tr:hover {
		border-top: none;
		background: linear-gradient(var(--border), var(--border)) right bottom / calc(100% - 72px)
			var(--border-width) no-repeat;
	}
	.phone tbody tr.on {
		background:
			linear-gradient(var(--border), var(--border)) right bottom / calc(100% - 72px)
				var(--border-width) no-repeat,
			var(--accent-soft);
	}
	.selecting tbody tr,
	.selecting tbody tr:hover,
	.selecting tbody tr.on {
		background-size: calc(100% - 110px) var(--border-width);
	}
	.phone td {
		padding: 0;
	}
	.phone td.name {
		padding-left: var(--space-4);
	}
	.selecting td.name {
		padding-left: var(--space-3);
	}
	.phone td.pick {
		width: 24px;
		padding-left: var(--space-4);
	}
	.phone td.name[colspan] .open {
		padding-right: 20px;
	}
	.phone td.act {
		width: var(--touch-target);
		padding-right: var(--space-2);
	}
	.phone .open {
		gap: var(--space-3);
		min-height: 64px;
		padding: var(--space-2) var(--space-1) var(--space-2) 0;
	}
	.phone .label {
		flex: 1;
		gap: 2px;
	}
	.pname {
		display: flex;
		min-width: 0;
		color: var(--text-primary);
		font-size: var(--text-lg);
		font-weight: 500;
		line-height: 1.3;
		white-space: nowrap;
	}
	.stem {
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
	}
	.ext {
		flex: none;
	}
	.phone .meta,
	.phone .path {
		font-size: var(--text-sm);
		line-height: 1.4;
		white-space: nowrap;
	}
	.phone .meta :global(.mark) {
		margin-right: 6px;
		vertical-align: 1px;
	}
	.phone .open :global(.chev) {
		flex: none;
		color: var(--text-muted);
	}
	.pbar {
		position: sticky;
		bottom: 0;
		z-index: 3;
		display: grid;
		grid-template-columns: repeat(4, 1fr);
		margin-top: auto;
		padding: var(--space-1) var(--space-2) calc(var(--space-1) + env(safe-area-inset-bottom));
		border-top: var(--border-width) solid var(--border);
		background: var(--tabbar-bg);
	}
	.pbar button {
		display: flex;
		flex-direction: column;
		align-items: center;
		justify-content: center;
		gap: 2px;
		min-height: 52px;
		border: none;
		border-radius: var(--radius-md);
		background: none;
		color: var(--text-primary);
		font: inherit;
		font-size: var(--text-xs);
		font-weight: 550;
		cursor: pointer;
	}
	.pbar button:active:not(:disabled) {
		background: var(--button-ghost-hover);
	}
	.pbar button:disabled {
		color: var(--text-muted);
		cursor: not-allowed;
	}
	.pbar .danger:not(:disabled) {
		color: var(--danger);
	}
</style>
