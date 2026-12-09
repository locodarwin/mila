<script lang="ts">
	// The editor's tools, loaded with the editor:
	// the formatting bar over selected text (and in a table, the table's
	// actions), which Alt+F10 reaches from the keyboard; the `/` menu at
	// the start of a line and the `[[` menu of links; and the image picker. DocEditor passes key
	// presses in the text through keydown() first. A wiki page's toolbar
	// (DocToolbar) puts blocks in and starts links through insert(),
	// startLink() and linkTo(). In a comment's box (CommentEditor) the bar has
	// the lists and code blocks a comment may hold instead of fonts and sizes, `@`
	// mentions someone, and `/` also refers to a task or a wiki page.
	import ALargeSmall from '@lucide/svelte/icons/a-large-small';
	import Bold from '@lucide/svelte/icons/bold';
	import Captions from '@lucide/svelte/icons/captions';
	import ChevronsDownUp from '@lucide/svelte/icons/chevrons-down-up';
	import Columns2 from '@lucide/svelte/icons/columns-2';
	import Check from '@lucide/svelte/icons/check';
	import Highlighter from '@lucide/svelte/icons/highlighter';
	import ListCollapse from '@lucide/svelte/icons/list-collapse';
	import Scaling from '@lucide/svelte/icons/scaling';
	import TextAlignCenter from '@lucide/svelte/icons/text-align-center';
	import Type from '@lucide/svelte/icons/type';
	import Ungroup from '@lucide/svelte/icons/ungroup';
	import { Fragment } from '@tiptap/pm/model';
	import { NodeSelection, TextSelection } from '@tiptap/pm/state';
	import BetweenHorizontalEnd from '@lucide/svelte/icons/between-horizontal-end';
	import BetweenVerticalEnd from '@lucide/svelte/icons/between-vertical-end';
	import Code from '@lucide/svelte/icons/code';
	import Heading from '@lucide/svelte/icons/heading';
	import Italic from '@lucide/svelte/icons/italic';
	import Link from '@lucide/svelte/icons/link';
	import List from '@lucide/svelte/icons/list';
	import ListChecks from '@lucide/svelte/icons/list-checks';
	import ListOrdered from '@lucide/svelte/icons/list-ordered';
	import SquareCode from '@lucide/svelte/icons/square-code';
	import TextQuote from '@lucide/svelte/icons/text-quote';
	import Strikethrough from '@lucide/svelte/icons/strikethrough';
	import TableCellsMerge from '@lucide/svelte/icons/table-cells-merge';
	import TableColumnsSplit from '@lucide/svelte/icons/table-columns-split';
	import TableRowsSplit from '@lucide/svelte/icons/table-rows-split';
	import LayoutDashboard from '@lucide/svelte/icons/layout-dashboard';
	import ChartLine from '@lucide/svelte/icons/chart-line';
	import { REPORT_CHARTS, chartOf, type ReportTab } from '../../reportKinds';
	import { viewReport } from '../../reportSetup.svelte';
	import type { Editor } from '@tiptap/core';
	import type { Component } from 'svelte';
	import { tick, untrack } from 'svelte';
	import MessageSquarePlus from '@lucide/svelte/icons/message-square-plus';
	import { announce } from '../../announce.svelte';
	import { keymap } from '../../keys/keymap.svelte';
	import { BLOCKS, findBlocks, insertDiagram, slashAt, type Block } from '../../docs/blocks';
	import { IN_PLACE, openLine } from '../../docs/toolbar';
	import { placeMenu, visibleArea } from '../../docs/placement';
	import type { Starter } from '../../docs/diagrams';
	import { linkAt, linkChoices } from '../../docs/mentions';
	import {
		activeQuery,
		activeSlash,
		matching,
		SECTION_MARK,
		SLASH_COMMANDS,
		slugOf,
		type Person
	} from '../../mentions';
	import Avatar from '../task/Avatar.svelte';
	import BotBadge from '../BotBadge.svelte';
	import { ownersWord, peopleThenBots } from '../../bots';
	import type { ReferenceChoice, ReferenceSource } from '../task/commentSources';
	import { createPage } from '../../sync/data';
	import { engine } from '../../sync/engine.svelte';
	import { wikiMain, wikiOfMain } from '../../sync/pages';
	import { toasts } from '../../toasts.svelte';
	import { pageHref } from '../../wiki';
	import type { DocTarget } from '../../sync/docs';
	import ImagePicker from './ImagePicker.svelte';
	import DiagramPicker from './DiagramPicker.svelte';
	import DrawingPicker from '../drawing/DrawingPicker.svelte';
	import { MAX_DRAWINGS, type DrawingStarter } from '../../drawing';
	import { session } from '../../session.svelte';
	import ViewPicker from './ViewPicker.svelte';
	import {
		FONT_NAMES,
		FONT_STACKS,
		HIGHLIGHT_COLORS,
		IMAGE_SIDES,
		IMAGE_SIZES,
		PAGE_FONTS,
		WORD_SIZES
	} from '../../docs/formatting';
	import { stepSize, typedSize } from '../../docs/imageResize';
	import { putImageLines, type NewImage } from '../../docs/imageLines';
	import { ownUndoStep, resizeSelected, shownPercent, sizedAttrs } from '../../docs/imageView';

	interface Props {
		ws: string;
		target: DocTarget;
		editor: Editor;
		/** Changes with every change to the editor's state, so what is shown follows it. */
		version: number;
		/** Whether the text has focus. */
		focused: boolean;
		/** The box the bar and menu are placed in. */
		frame: HTMLElement;
		/** Begins a comment on the selected words: a wiki page's. */
		oncomment?: () => void;
		/** Moves focus to the page's toolbar, when it has one showing: false when not. */
		ontoolbar?: () => boolean;
		/** A comment's box: who `@` can mention, and what `/` can refer to. */
		comment?: { people: Person[]; references: ReferenceSource };
	}

	let { ws, target, editor, version, focused, frame, oncomment, ontoolbar, comment }: Props =
		$props();
	const uid = $props.id();

	// The menus in the text: `/` at the start of a line inserts a block,
	// `[[` links to a page or task. Each stays open until Escape. In a
	// comment, `@` names someone, and `/task` or `/wiki` (at the start or
	// after a space) refers to a task or a page, as in the box before.
	type Item = {
		id: string;
		label: string;
		detail?: string;
		person?: Person;
		/** The first bot, under the Bots heading after people. */
		firstBot?: boolean;
		choose: () => void;
	};
	type Typed = {
		kind: 'people' | 'commands' | 'tasks' | 'pages';
		from: number;
		to: number;
		query: string;
		/** Whether the `/` starts an empty paragraph, where a block can go. */
		lineStart: boolean;
	};
	/** The blocks a comment's `/` offers: what a comment may hold. */
	const COMMENT_BLOCKS = new Set(['heading', 'bullets', 'numbers', 'checklist', 'quote', 'code']);
	const typed = $derived.by((): Typed | null => {
		void version;
		if (!comment || !focused) return null;
		const { selection } = editor.state;
		if (!selection.empty) return null;
		const here = selection.$from;
		if (!here.parent.isTextblock || here.parent.type.name === 'codeBlock') return null;
		// A line break is a new line to `@` and `/`; a mention is one character.
		const before = here.parent.textBetween(0, here.parentOffset, undefined, (n) =>
			n.type.name === 'hardBreak' ? '\n' : '\ufffc'
		);
		const base = here.pos - before.length;
		const q = activeQuery(before, before.length);
		if (q)
			return {
				kind: 'people',
				from: base + q.start,
				to: here.pos,
				query: q.query,
				lineStart: false
			};
		const s = activeSlash(before, before.length);
		if (!s) return null;
		return {
			kind: s.query === null ? 'commands' : s.word === 'task' ? 'tasks' : 'pages',
			from: base + s.start,
			to: here.pos,
			query: s.query ?? s.word,
			lineStart: s.start === 0 && here.parent.type.name === 'paragraph'
		};
	});
	// A page picked with `/wiki` that has sections to choose from.
	let forPage = $state<ReferenceChoice | null>(null);
	const typedKey = $derived(typed ? `${typed.kind}\n${typed.from}\n${typed.query}` : '');
	$effect(() => {
		void typedKey;
		forPage = null;
	});
	const slash = $derived.by(() => {
		void version;
		return focused && !comment ? slashAt(editor) : null;
	});
	const mention = $derived.by(() => {
		void version;
		return focused && !slash && !typed ? linkAt(editor) : null;
	});
	const at = $derived(typed ?? slash ?? mention);
	const kind = $derived(typed ? (forPage ? 'sections' : typed.kind) : slash ? 'blocks' : 'links');
	const replica = $derived(engine.replica(ws));
	let dismissed = $state<number | null>(null);
	const items = $derived.by((): Item[] => {
		if (typed && comment) return commentItems(typed, comment);
		if (slash)
			return (
				findBlocks(slash.query)
					// Columns don't go inside columns, and drawings are a page's.
					.filter((b) => !(b.id.startsWith('columns') && editor.isActive('column')))
					.filter((b) => !b.pageOnly || target.kind === 'page')
					.map((b) => ({
						id: b.id,
						label: b.label,
						choose: () => insertBlock(b)
					}))
			);
		if (!mention || !replica) return [];
		const r = replica;
		const found = linkChoices(
			ws,
			mention.query,
			r.allPages(),
			r.allTasks(),
			(id) => (id ? r.project(id) : undefined),
			target.id
		).map((c): Item => ({
			id: `${c.kind}-${c.id}`,
			label: c.title,
			detail: `${c.kind === 'page' ? 'Page' : 'Task'} in ${c.where}`,
			choose: () => insertLink(c.title, c.href)
		}));
		const title = mention.query.trim();
		if (title && !comment)
			found.push({
				id: 'new-page',
				label: `New page “${title}”`,
				detail: target.kind === 'page' ? 'Under this page' : "In the project's wiki",
				choose: () => void linkNewPage(title)
			});
		return found;
	});
	const menuOpen = $derived(!!at && at.from !== dismissed && items.length > 0);
	let active = $state(0);
	$effect(() => {
		if (!at) dismissed = null;
	});
	// The list is made again on every change to the editor's state, a save
	// or someone's cursor included; the choice goes back to the top only
	// when what the list holds changes.
	const listKey = $derived(`${kind}\n${items.map((i) => i.id).join('\n')}`);
	$effect(() => {
		void listKey;
		active = 0;
	});
	const optionId = (i: number) => `${uid}-item-${i}`;
	const MENU_NAMES: Record<typeof kind, string> = {
		blocks: 'Insert a block',
		links: 'Link to a page or task',
		people: 'People to mention',
		commands: 'Commands',
		tasks: 'Tasks',
		pages: 'Wiki pages',
		sections: 'Sections'
	};
	const menuName = $derived(MENU_NAMES[kind]);

	/** What a comment's `@` and `/` offer. */
	function commentItems(t: Typed, c: NonNullable<typeof comment>): Item[] {
		const refer = (choice: ReferenceChoice, kind: string): Item => ({
			id: `${kind}-${choice.id}`,
			label: choice.title,
			detail: choice.where,
			choose: () => {
				if (kind === 'page' && c.references.sections(choice.id).length) {
					forPage = choice;
					announce('Choose a section, or the whole page');
				} else insertLink(choice.title, choice.href);
			}
		});
		if (forPage) {
			const page = forPage;
			return [
				{
					id: 'whole',
					label: 'The whole page',
					choose: () => insertLink(page.title, page.href)
				},
				...c.references.sections(page.id).map((h, i): Item => ({
					id: `section-${i}`,
					label: h,
					choose: () => insertLink(page.title + SECTION_MARK + h, `${page.href}#${slugOf(h)}`)
				}))
			];
		}
		switch (t.kind) {
			case 'people': {
				// Bots after people, as the assignee list has them.
				const found = peopleThenBots(matching(c.people, t.query));
				return [...found.people, ...found.bots].map((p) => ({
					id: `person-${p.userId}`,
					label: p.name,
					person: p,
					firstBot: p === found.bots[0],
					...(p.bot && ownersWord(p.owner) ? { detail: `· ${ownersWord(p.owner)}` } : {}),
					choose: () => insertMention(p)
				}));
			}
			case 'commands':
				return [
					...SLASH_COMMANDS.filter((s) => s.word.startsWith(t.query)).map((s): Item => ({
						id: `command-${s.word}`,
						label: `/${s.word}: ${s.label}`,
						choose: () => putText(`/${s.word} `)
					})),
					...(t.lineStart ? findBlocks(t.query) : [])
						.filter((b) => COMMENT_BLOCKS.has(b.id))
						.map((b): Item => ({ id: b.id, label: b.label, choose: () => insertBlock(b) }))
				];
			case 'tasks':
				return c.references.tasks(t.query).map((r) => refer(r, 'task'));
			case 'pages':
				return c.references.pages(t.query).map((r) => refer(r, 'page'));
		}
	}

	/** Puts text in place of what was typed for the menu. */
	function putText(text: string) {
		if (!at) return;
		const { from, to } = at;
		editor
			.chain()
			.focus()
			.command(({ tr }) => {
				tr.insertText(text, from, to);
				return true;
			})
			.run();
	}

	/** Someone mentioned, in place of the `@` and what followed it. */
	function insertMention(p: Person) {
		if (!at) return;
		editor
			.chain()
			.focus()
			.insertContentAt({ from: at.from, to: at.to }, [
				{ type: 'mention', attrs: { id: p.userId, name: p.name } },
				{ type: 'text', text: ' ' }
			])
			.run();
		announce(`Mentioned ${p.name}`);
	}

	// What a comment's menu says when it finds nothing.
	const none = $derived.by(() => {
		if (!typed || !comment || forPage || (at && at.from === dismissed) || items.length) return '';
		if (typed.kind === 'people')
			return comment.people.length
				? 'Nobody with access to this has that name.'
				: 'Nobody else has access to this.';
		if ((typed.kind === 'tasks' || typed.kind === 'pages') && typed.query.trim())
			return 'Nothing found by that name.';
		return '';
	});
	// A comment's box says what its list holds in a status of its own, as the box did
	// before: while the list is open, Enter and Tab pick from it.
	const COUNTED: Partial<Record<typeof kind, [string, string]>> = {
		people: ['person to mention', 'people to mention'],
		commands: ['command', 'commands'],
		tasks: ['task', 'tasks'],
		pages: ['page', 'pages'],
		sections: ['section', 'sections'],
		links: ['page or task to link', 'pages and tasks to link']
	};
	const said = $derived.by(() => {
		if (!comment) return '';
		if (!menuOpen) return none;
		const [one, many] = COUNTED[kind] ?? ['choice', 'choices'];
		return `${items.length} ${items.length === 1 ? one : many}. Arrow keys to choose, Enter or Tab to pick.`;
	});

	// What the text says about the menu, for screen readers.
	$effect(() => {
		const dom = editor.view.dom;
		if (menuOpen) {
			dom.setAttribute('aria-controls', `${uid}-menu`);
			dom.setAttribute('aria-activedescendant', optionId(active));
		} else {
			dom.removeAttribute('aria-controls');
			dom.removeAttribute('aria-activedescendant');
		}
	});
	// The chosen item stays in view as the arrows move past the menu's edge.
	$effect(() => {
		if (menuOpen) document.getElementById(optionId(active))?.scrollIntoView({ block: 'nearest' });
	});
	let wasOpen = false;
	$effect(() => {
		if (menuOpen && !wasOpen && !comment) {
			const what =
				kind === 'blocks'
					? 'blocks to insert'
					: kind === 'links'
						? 'pages and tasks to link'
						: MENU_NAMES[kind].toLowerCase();
			announce(`${items.length} ${what}. ${items[active]?.label}`);
		}
		wasOpen = menuOpen;
	});

	let picking = $state(false);
	/** Takes out the `/` or `[[` typed, and what followed it. */
	function clearTyped() {
		if (at) editor.chain().focus().deleteRange({ from: at.from, to: at.to }).run();
	}
	function insertBlock(block: Block) {
		clearTyped();
		if (block.insert) block.insert(editor);
		else if (block.id === 'image') picking = true;
		else if (block.id === 'view') pickingView = true;
		else if (block.id === 'report') pickingReport = true;
		else if (block.id === 'diagram') pickingDiagram = true;
		else if (block.id === 'drawing') pickingDrawing = true;
		announce(
			block.id === 'image'
				? 'Choose an image'
				: block.id === 'view'
					? 'Choose a view'
					: block.id === 'report'
						? 'Choose a report'
						: block.id === 'diagram'
							? 'Choose a kind of diagram'
							: block.id === 'drawing'
								? 'Choose how the drawing starts'
								: `Inserted ${block.label.toLowerCase()}`
		);
	}
	/**
	 * A block from the `/` menu's list, put in from the toolbar: a kind of
	 * line changes the line the caret is on, anything else goes on a line
	 * of its own, as `/` puts it.
	 */
	export function insert(id: string) {
		const block = findBlock(id);
		if (!block) return;
		if (!IN_PLACE.has(id)) openLine(editor);
		insertBlock(block);
	}

	/** Opens the `[[` menu at the caret, to link to a page or task. */
	export function linkTo() {
		const here = editor.state.selection.$from;
		const before = here.parent.textBetween(0, here.parentOffset, undefined, '￼');
		editor
			.chain()
			.focus()
			.insertContent(before && !/\s$/.test(before) ? ' [[' : '[[')
			.run();
	}

	function insertLink(title: string, href: string) {
		clearTyped();
		editor
			.chain()
			.focus()
			.insertContent([
				{ type: 'text', text: title, marks: [{ type: 'link', attrs: { href } }] },
				{ type: 'text', text: ' ' }
			])
			.run();
		announce(`Linked to ${title}`);
	}
	/** A new subpage, linked: under this page, or in the task's project's wiki. */
	async function linkNewPage(title: string) {
		const r = replica;
		if (!r) return;
		let projectId: string | null;
		let parentId: string;
		if (target.kind === 'page') {
			// A wiki's main page may not be saved on this device yet; its ID
			// says whose it is, and making the subpage makes it too.
			const page = r.page(target.id);
			const wiki = page
				? page.projectId
				: wikiOfMain(
						ws,
						target.id,
						r.projects().map((p) => p.id)
					);
			if (wiki === undefined) {
				toasts.error('This page is not on this device yet, so a page cannot go under it.');
				return;
			}
			projectId = wiki;
			parentId = target.id;
		} else {
			projectId = r.task(target.id)?.projectId ?? null;
			parentId = wikiMain(ws, projectId);
		}
		const id = await createPage(ws, projectId, parentId, title);
		insertLink(title, pageHref({ id, projectId }));
	}

	/** Puts the images chosen in where the caret is, each with a line after it, the caret on the last. */
	function insertImages(images: NewImage[]) {
		if (!editor.isEditable) return;
		editor.commands.focus();
		const { state } = editor;
		const tr = state.tr;
		if (!tr.selection.empty) tr.deleteSelection();
		const caret = putImageLines(tr, tr.selection.from, images);
		if (caret == null) return;
		tr.setSelection(TextSelection.create(tr.doc, caret)).scrollIntoView();
		editor.view.dispatch(ownUndoStep(state, tr));
	}
	let pickingView = $state(false);
	function insertView(id: string, name: string) {
		editor.chain().focus().insertContent({ type: 'viewEmbed', attrs: { id, name } }).run();
		announce(`Inserted the view ${name}`);
	}
	let pickingDrawing = $state(false);
	async function insertDrawing(starter: DrawingStarter) {
		if (target.kind !== 'page') return;
		const me = session.user?.id ?? '';
		if ((engine.replica(ws)?.drawingCount(target.id) ?? 0) >= MAX_DRAWINGS) {
			toasts.error(`A page holds ${MAX_DRAWINGS} drawings at most.`);
			return;
		}
		const { makeDrawing } = await import('../../sync/drawings.svelte');
		const { openWhenDrawn } = await import('../../docs/nodeviews.svelte');
		let id: string;
		try {
			id = await makeDrawing(ws, target.id, me, starter);
		} catch {
			toasts.error('The drawing could not be made.');
			return;
		}
		openWhenDrawn(id);
		editor
			.chain()
			.focus()
			.insertContent({
				type: 'drawingEmbed',
				attrs: { id, name: starter.name, src: '', size: null }
			})
			.run();
		announce(`Inserted a drawing`);
	}
	let pickingDiagram = $state(false);
	function insertStarter(starter: Starter) {
		editor.commands.focus();
		insertDiagram(editor, starter.source);
		announce(`Inserted ${starter.label.toLowerCase()}`);
	}
	// A report shows the chart its view opens on first; Chart changes it.
	const FIRST_CHART: Record<ReportTab, string> = {
		status: 'burnup',
		workload: 'by-person',
		flow: 'made-done'
	};
	let pickingReport = $state(false);
	function insertReport(id: string, name: string) {
		const view = replica?.view(id);
		const chart = FIRST_CHART[view ? viewReport(view).tab : 'status'];
		editor.chain().focus().insertContent({ type: 'reportEmbed', attrs: { id, name, chart } }).run();
		announce(`Inserted ${chartOf(chart)?.label ?? 'a chart'} from ${name}`);
	}

	/** The nearest block of a kind around the caret, and where it starts. */
	function around(name: string) {
		const from = editor.state.selection.$from;
		for (let d = from.depth; d > 0; d--)
			if (from.node(d).type.name === name) return { node: from.node(d), pos: from.before(d) };
		return null;
	}

	// The formatting bar: over selected text, or brought by Alt+F10, and while
	// it has focus. Escape puts it away until the selection changes.
	let bar = $state<HTMLElement>();
	let barFocus = $state(false);
	let summoned = $state(false);
	let putAway = $state<{ from: number; to: number } | null>(null);
	const sel = $derived.by(() => {
		void version;
		const s = editor.state.selection;
		return {
			empty: s.empty,
			from: s.from,
			to: s.to,
			inCode: editor.isActive('codeBlock'),
			inTable: editor.isActive('table'),
			image: editor.isActive('image'),
			view: editor.isActive('viewEmbed'),
			report: editor.isActive('reportEmbed'),
			drawing: editor.isActive('drawingEmbed'),
			columns: around('columns')?.node.childCount ?? 0,
			fold: around('fold'),
			inFoldTitle: editor.isActive('foldTitle')
		};
	});
	const away = $derived(putAway !== null && putAway.from === sel.from && putAway.to === sel.to);
	$effect(() => {
		// Another selection, and the bar may come back.
		if (putAway && !away) untrack(() => (putAway = null));
	});
	const barShown = $derived(
		!menuOpen &&
			!away &&
			!picking &&
			!pickingView &&
			!pickingReport &&
			!pickingDiagram &&
			!pickingDrawing &&
			(barFocus || summoned || (focused && !sel.inCode && !sel.empty))
	);
	$effect(() => {
		// The bar gone, by a click elsewhere or Escape: so are its short lists and fields.
		if (!barShown) untrack(() => ((choosing = null), (linking = false), (captioning = false)));
	});
	// Back in the text from the bar, by a click: what the bar had open goes,
	// so the bar follows the selection again.
	let wasFocused = false;
	$effect(() => {
		const now = focused;
		untrack(() => {
			if (now && !wasFocused && !barFocus) {
				summoned = false;
				choosing = null;
				linking = false;
				captioning = false;
			}
			wasFocused = now;
		});
	});

	/** Escape from the bar or the text: the bar goes until the selection changes. */
	function putBarAway() {
		const { from, to } = editor.state.selection;
		putAway = { from, to };
		closeBar();
	}

	/** Where something goes under or over the caret, inside the frame. */
	function placeAt(pos: number, above: boolean, height = 0, width = 280) {
		try {
			const c = editor.view.coordsAtPos(pos);
			const f = frame.getBoundingClientRect();
			const left = Math.max(0, Math.min(c.left - f.left, f.width - width));
			const top = above ? c.top - f.top - height - 6 : c.bottom - f.top + 4;
			return { left: `${left}px`, top: `${above && top < 0 ? c.bottom - f.top + 4 : top}px` };
		} catch {
			return { left: '0px', top: '0px' };
		}
	}
	let barHeight = $state(36);
	let barWidth = $state(280);
	const barPlace = $derived.by(() => {
		void version;
		// A comment's bar keeps inside its box, however wide the bar.
		return barShown ? placeAt(sel.from, true, barHeight, comment ? barWidth : 280) : null;
	});
	// The menu at the caret: under it, or over it where there is more room,
	// in what can be seen of the page (a comment's box is at the bottom of the
	// task panel), its items scrolling inside it when there are more than fit.
	let menuEl = $state<HTMLElement>();
	let noneEl = $state<HTMLElement>();
	let menuSize = $state({ width: 200, height: 0 });
	$effect(() => {
		void version;
		void items;
		void none;
		const el = menuEl ?? noneEl;
		// The whole list's height, however much of it shows.
		if (el)
			menuSize = {
				width: el.offsetWidth,
				height: el.scrollHeight + el.offsetHeight - el.clientHeight
			};
	});
	const menuPlace = $derived.by(() => {
		void version;
		if (!(menuOpen || none) || !at) return null;
		try {
			const c = editor.view.coordsAtPos(at.to);
			const f = frame.getBoundingClientRect();
			const p = placeMenu(c, visibleArea(frame), menuSize);
			return {
				left: `${p.left - f.left}px`,
				top: `${p.top - f.top}px`,
				maxHeight: `${p.maxHeight}px`
			};
		} catch {
			return { left: '0px', top: '0px', maxHeight: '280px' };
		}
	});

	type Tool = {
		id: string;
		label: string;
		icon: Component<{ size?: number }>;
		run: () => void;
		pressed?: () => boolean;
	};
	const run = () => editor.chain().focus();
	const FORMAT: Tool[] = [
		{
			id: 'bold',
			label: 'Bold',
			icon: Bold,
			run: () => run().toggleBold().run(),
			pressed: () => editor.isActive('bold')
		},
		{
			id: 'italic',
			label: 'Italic',
			icon: Italic,
			run: () => run().toggleItalic().run(),
			pressed: () => editor.isActive('italic')
		},
		{
			id: 'strike',
			label: 'Strikethrough',
			icon: Strikethrough,
			run: () => run().toggleStrike().run(),
			pressed: () => editor.isActive('strike')
		},
		{
			id: 'code',
			label: 'Code',
			icon: Code,
			run: () => run().toggleCode().run(),
			pressed: () => editor.isActive('code')
		},
		{
			id: 'link',
			label: 'Link',
			icon: Link,
			run: () => startLink(),
			pressed: () => editor.isActive('link')
		},
		{
			id: 'heading',
			label: 'Heading',
			icon: Heading,
			run: () => run().toggleHeading({ level: 2 }).run(),
			pressed: () => editor.isActive('heading')
		}
	];
	const TABLE: Tool[] = [
		{
			id: 'row',
			label: 'Add a row',
			icon: BetweenHorizontalEnd,
			run: () => run().addRowAfter().run()
		},
		{
			id: 'column',
			label: 'Add a column',
			icon: BetweenVerticalEnd,
			run: () => run().addColumnAfter().run()
		},
		{
			id: 'delete-row',
			label: 'Delete this row',
			icon: TableRowsSplit,
			run: () => run().deleteRow().run()
		},
		{
			id: 'delete-column',
			label: 'Delete this column',
			icon: TableColumnsSplit,
			run: () => run().deleteColumn().run()
		},
		{
			id: 'delete-table',
			label: 'Delete the table',
			icon: TableCellsMerge,
			run: () => run().deleteTable().run()
		}
	];
	// Font, size and highlight open a short list of their own in the bar. A choice
	// changes the text without the focus command, which would put the selection
	// back a moment later, over whatever key came next; closing the bar focuses it.
	const edit = () => editor.chain();
	type Choice = { id: string; label: string; pressed: boolean; style?: string; run: () => void };
	let choosing = $state<
		| null
		| 'font'
		| 'size'
		| 'highlight'
		| 'image-size'
		| 'image-side'
		| 'drawing-size'
		| 'widths'
		| 'layout'
		| 'chart'
	>(null);
	const word = () =>
		editor.getAttributes('textStyle') as { font?: string | null; size?: string | null };
	function setStyle(change: { font?: string | null; size?: string | null }) {
		const next = { font: word().font ?? null, size: word().size ?? null, ...change };
		if (!next.font && !next.size) edit().unsetMark('textStyle').run();
		else edit().setMark('textStyle', next).run();
	}
	const image = () =>
		editor.getAttributes('image') as {
			size?: number | null;
			side?: string | null;
			caption?: string | null;
		};
	/** How wide the selected image is now, as a percent of its column: its size, or as drawn. */
	function imageWidth(): number {
		const size = image().size;
		if (size != null) return size;
		const shown = shownPercent(editor.view.nodeDOM(editor.state.selection.from) as Element | null);
		return Math.min(100, shown ?? 100);
	}
	// The Size field among the image's sizes: any whole percent from 10 to 100.
	let sizeValue = $state<number | null>(null);
	function applySize() {
		const n = typedSize(String(sizeValue ?? ''));
		if (n == null) return;
		edit().updateAttributes('image', sizedAttrs(image(), n)).run();
		closeBar();
	}
	const choices = $derived.by((): Choice[] => {
		void version;
		// A choice made, back to the text, as setting a link is.
		const pick = (fn: () => void) => () => {
			fn();
			closeBar();
		};
		switch (choosing) {
			case 'font':
				return [
					{
						id: 'theme',
						label: "Theme's",
						pressed: !word().font,
						run: pick(() => setStyle({ font: null }))
					},
					...PAGE_FONTS.map((f) => ({
						id: f,
						label: FONT_NAMES[f],
						style: `font-family: ${FONT_STACKS[f]}`,
						pressed: word().font === f,
						run: pick(() => setStyle({ font: f }))
					}))
				];
			case 'size':
				return [
					{
						id: 'normal',
						label: 'Normal',
						pressed: !word().size,
						run: pick(() => setStyle({ size: null }))
					},
					...WORD_SIZES.map((z) => ({
						id: z,
						label: z === 'small' ? 'Small' : z === 'large' ? 'Large' : 'Huge',
						pressed: word().size === z,
						run: pick(() => setStyle({ size: z }))
					}))
				];
			case 'highlight':
				return [
					...HIGHLIGHT_COLORS.map((c) => ({
						id: c,
						label: `${c[0].toUpperCase()}${c.slice(1)}`,
						style: `background: var(--highlight-${c})`,
						pressed: editor.isActive('highlight', { color: c }),
						run: pick(() => edit().setMark('highlight', { color: c }).run())
					})),
					{
						id: 'none',
						label: 'No highlight',
						pressed: false,
						run: pick(() => edit().unsetMark('highlight').run())
					}
				];
			case 'image-size':
				return [
					...IMAGE_SIZES.map((n) => ({
						id: String(n),
						label:
							n === 100
								? 'Full width'
								: n === 25
									? 'A quarter'
									: n === 50
										? 'Half'
										: 'Three quarters',
						pressed: image().size === n,
						run: pick(() => edit().updateAttributes('image', sizedAttrs(image(), n)).run())
					})),
					{
						id: 'natural',
						label: 'As it is',
						pressed: image().size == null,
						run: pick(() => edit().updateAttributes('image', sizedAttrs(image(), null)).run())
					}
				];
			case 'drawing-size':
				return IMAGE_SIZES.map((n) => ({
					id: String(n),
					label:
						n === 100
							? 'Full width'
							: n === 25
								? 'A quarter'
								: n === 50
									? 'Half'
									: 'Three quarters',
					pressed: ((editor.getAttributes('drawingEmbed').size as number | null) ?? 100) === n,
					run: pick(() =>
						edit()
							.updateAttributes('drawingEmbed', { size: n === 100 ? null : n })
							.run()
					)
				}));
			case 'image-side':
				return IMAGE_SIDES.map((d) => ({
					id: d,
					label: d === 'left' ? 'On the left' : d === 'right' ? 'On the right' : 'In the middle',
					pressed: image().side === d,
					// Its size stays as it is; the side chosen again takes it off, back
					// to the left with the text around it.
					run: pick(() =>
						edit()
							.updateAttributes('image', { side: image().side === d ? null : d })
							.run()
					)
				}));
			case 'layout': {
				// A saved view in the page: as the view lays it out, or as asked.
				const at = editor.getAttributes('viewEmbed') as { id?: string; layout?: string | null };
				return [
					['', 'As the view'],
					['list', 'List'],
					['board', 'Board'],
					['table', 'Table']
				].map(([layout, label]) => ({
					id: layout || 'view',
					label,
					pressed: (at.layout ?? '') === layout,
					run: pick(() =>
						edit()
							.updateAttributes('viewEmbed', { layout: layout || null })
							.run()
					)
				}));
			}
			case 'chart': {
				// A report in the page: any of its charts, in the tabs' order.
				const at = editor.getAttributes('reportEmbed') as { chart?: string };
				return REPORT_CHARTS.map((c) => ({
					id: c.key,
					label: c.label,
					pressed: at.chart === c.key,
					run: pick(() => edit().updateAttributes('reportEmbed', { chart: c.key }).run())
				}));
			}
			case 'widths':
				return [
					['1:1', 'Equal'],
					['2:1', 'Left wider'],
					['1:2', 'Right wider']
				].map(([layout, label]) => ({
					id: layout,
					label,
					pressed: around('columns')?.node.attrs.layout === layout,
					run: pick(() => edit().updateAttributes('columns', { layout }).run())
				}));
		}
		return [];
	});
	async function choose(kind: NonNullable<typeof choosing>) {
		if (kind === 'image-size') sizeValue = Math.round(imageWidth());
		choosing = kind;
		summoned = true;
		await tick();
		const buttons = bar?.querySelectorAll<HTMLButtonElement>('button');
		const on = [...(buttons ?? [])].findIndex((b) => b.getAttribute('aria-pressed') === 'true');
		buttons?.[Math.max(0, on)]?.focus();
	}
	// A comment's lists, quote and code block, which a page has in its toolbar and the `/` menu.
	const LISTS: Tool[] = [
		{
			id: 'bullets',
			label: 'Bulleted list',
			icon: List,
			run: () => run().toggleBulletList().run(),
			pressed: () => editor.isActive('bulletList')
		},
		{
			id: 'numbers',
			label: 'Numbered list',
			icon: ListOrdered,
			run: () => run().toggleOrderedList().run(),
			pressed: () => editor.isActive('orderedList')
		},
		{
			id: 'checklist',
			label: 'Checklist',
			icon: ListChecks,
			run: () => run().toggleTaskList().run(),
			pressed: () => editor.isActive('taskList')
		},
		{
			id: 'quote',
			label: 'Quote',
			icon: TextQuote,
			run: () => run().toggleBlockquote().run(),
			pressed: () => editor.isActive('blockquote')
		},
		{
			id: 'code-block',
			label: 'Code block',
			icon: SquareCode,
			run: () => run().toggleCodeBlock().run(),
			pressed: () => editor.isActive('codeBlock')
		}
	];
	const STYLE: Tool[] = [
		{
			id: 'font',
			label: 'Font',
			icon: Type,
			run: () => void choose('font'),
			pressed: () => !!word().font
		},
		{
			id: 'size',
			label: 'Size',
			icon: ALargeSmall,
			run: () => void choose('size'),
			pressed: () => !!word().size
		},
		{
			id: 'highlight',
			label: 'Highlight',
			icon: Highlighter,
			run: () => void choose('highlight'),
			pressed: () => editor.isActive('highlight')
		}
	];
	const VIEW: Tool[] = [
		{ id: 'layout', label: 'Show as', icon: LayoutDashboard, run: () => void choose('layout') }
	];
	const REPORT: Tool[] = [
		{ id: 'chart', label: 'Chart', icon: ChartLine, run: () => void choose('chart') }
	];
	const DRAWING: Tool[] = [
		{
			id: 'drawing-size',
			label: 'Drawing size',
			icon: Scaling,
			run: () => void choose('drawing-size')
		}
	];
	const IMAGE_SIZE: Tool = {
		id: 'image-size',
		label: 'Image size',
		icon: Scaling,
		run: () => void choose('image-size')
	};
	const IMAGE: Tool[] = [
		IMAGE_SIZE,
		{
			id: 'image-side',
			label: 'Where it sits',
			icon: TextAlignCenter,
			run: () => void choose('image-side')
		},
		{
			id: 'caption',
			label: 'Caption',
			icon: Captions,
			run: () => void startCaption(),
			pressed: () => !!image().caption
		}
	];
	/** Takes the blocks out of the columns around the caret, in order. */
	function takeOutColumns() {
		const at = around('columns');
		if (!at) return;
		const blocks: import('@tiptap/pm/model').Node[] = [];
		at.node.forEach((col) => col.forEach((b) => void blocks.push(b)));
		editor.view.dispatch(
			editor.state.tr.replaceWith(at.pos, at.pos + at.node.nodeSize, Fragment.fromArray(blocks))
		);
		editor.commands.focus();
		announce('Took out the columns');
	}
	const COLUMNS = $derived<Tool[]>([
		...(sel.columns === 2
			? [{ id: 'widths', label: 'Column widths', icon: Columns2, run: () => void choose('widths') }]
			: []),
		{ id: 'take-out', label: 'Take out the columns', icon: Ungroup, run: takeOutColumns }
	]);
	const FOLD: Tool[] = [
		{
			id: 'fold-start',
			label: 'Starts open',
			icon: ListCollapse,
			run: () => {
				const at = around('fold');
				if (at) run().updateAttributes('fold', { open: !at.node.attrs.open }).run();
			},
			pressed: () => !!around('fold')?.node.attrs.open
		},
		{
			id: 'fold-toggle',
			label: 'Open or close it here',
			icon: ChevronsDownUp,
			run: () => {
				const at = around('fold');
				const el = at ? editor.view.nodeDOM(at.pos) : null;
				if (el instanceof HTMLElement)
					el.querySelector<HTMLButtonElement>(':scope > .fold-toggle')?.click();
			}
		}
	];

	// An image's caption, typed in the bar like a link's address.
	let captioning = $state(false);
	let caption = $state('');
	let captionInput = $state<HTMLInputElement>();
	async function startCaption() {
		caption = image().caption ?? '';
		captioning = true;
		summoned = true;
		await tick();
		captionInput?.focus();
		captionInput?.select();
	}
	function applyCaption() {
		const text = caption.trim();
		run()
			.updateAttributes('image', { caption: text || null })
			.run();
		closeBar();
	}

	const COMMENT: Tool = {
		id: 'comment',
		label: 'Comment',
		icon: MessageSquarePlus,
		run: () => oncomment?.()
	};
	const tools = $derived(
		comment
			? sel.image
				? [IMAGE_SIZE]
				: [...FORMAT, ...LISTS]
			: sel.image
				? IMAGE
				: sel.drawing
					? DRAWING
					: sel.view
						? VIEW
						: sel.report
							? REPORT
							: sel.inFoldTitle
								? FOLD
								: [
										...FORMAT,
										...STYLE,
										...(sel.inTable ? TABLE : []),
										...(sel.columns ? COLUMNS : []),
										...(sel.fold ? FOLD : []),
										...(oncomment && !sel.empty ? [COMMENT] : [])
									]
	);
	/** Where a line goes between the bar's kinds of tools. */
	const SEPARATE = new Set([
		'font',
		'bullets',
		'row',
		'widths',
		'take-out',
		'fold-start',
		'comment'
	]);
	let current = $state(0);
	const pressed = (t: Tool) => {
		void version;
		return t.pressed?.();
	};

	// A link's address, typed in the bar.
	let linking = $state(false);
	let href = $state('');
	let linkInput = $state<HTMLInputElement>();
	const findBlock = (id: string) => BLOCKS.find((b) => b.id === id);

	/** Asks for a link's address in the bar: for the words selected, or to put in as a link. */
	export async function startLink() {
		href = (editor.getAttributes('link').href as string | undefined) ?? '';
		linking = true;
		summoned = true;
		await tick();
		linkInput?.focus();
		linkInput?.select();
	}
	function applyLink() {
		const url = href.trim();
		// Nothing selected and no link here: the address goes in as a link.
		// setLink checks the address as it does for selected words; one it
		// refuses stays as words.
		if (url && editor.state.selection.empty && !editor.isActive('link')) {
			const from = editor.state.selection.from;
			run()
				.insertContent(url)
				.setTextSelection({ from, to: from + url.length })
				.setLink({ href: url })
				.setTextSelection(from + url.length)
				.unsetMark('link')
				.insertContent(' ')
				.run();
			closeBar();
			return;
		}
		const chain = run().extendMarkRange('link');
		if (url) chain.setLink({ href: url }).run();
		else chain.unsetLink().run();
		closeBar();
	}
	function closeBar() {
		linking = false;
		captioning = false;
		choosing = null;
		summoned = false;
		// At once, before the bar's buttons go, so that no key typed next is lost,
		// and without putting back a selection that a key since has changed.
		editor.view.focus();
	}

	async function focusBar() {
		summoned = true;
		await tick();
		const buttons = bar?.querySelectorAll<HTMLButtonElement>('button');
		buttons?.[Math.min(current, buttons.length - 1)]?.focus();
	}

	function barKeys(e: KeyboardEvent) {
		if (e.key === 'Escape') {
			e.preventDefault();
			e.stopPropagation();
			// Out of a short list, back to the tool that opened it; from the tools, back to the text.
			if (choosing) {
				// The bar holds focus while the list goes, or the bar would go with it.
				bar?.focus();
				choosing = null;
				void focusBar();
			} else putBarAway();
			return;
		}
		// Select all on a button would select the whole page; a field keeps its own.
		if (
			(e.ctrlKey || e.metaKey) &&
			!e.altKey &&
			!e.shiftKey &&
			e.key.toLowerCase() === 'a' &&
			(e.target as HTMLElement).tagName !== 'INPUT'
		) {
			e.preventDefault();
			return;
		}
		if (linking || captioning || (e.target as HTMLElement).tagName === 'INPUT') return;
		const buttons = [...(bar?.querySelectorAll<HTMLButtonElement>('button') ?? [])];
		const at = buttons.indexOf(document.activeElement as HTMLButtonElement);
		// A list one to a line (the fonts): Up and Down go through it, round from the ends.
		const list = (document.activeElement as HTMLElement | null)?.closest('.choices.vertical');
		if (list && (e.key === 'ArrowDown' || e.key === 'ArrowUp')) {
			const items = [...list.querySelectorAll<HTMLButtonElement>('button')];
			const i = items.indexOf(document.activeElement as HTMLButtonElement);
			const to = items[(i + (e.key === 'ArrowDown' ? 1 : items.length - 1)) % items.length];
			e.preventDefault();
			current = buttons.indexOf(to);
			to.focus();
			return;
		}
		let next = -1;
		if (e.key === 'ArrowRight') next = (at + 1) % buttons.length;
		else if (e.key === 'ArrowLeft') next = (at - 1 + buttons.length) % buttons.length;
		else if (e.key === 'Home') next = 0;
		else if (e.key === 'End') next = buttons.length - 1;
		if (next < 0) return;
		e.preventDefault();
		current = next;
		buttons[next].focus();
	}

	/** Keys in the text, before the editor's own: the menu's, and Alt+F10. */
	export function keydown(e: KeyboardEvent): boolean {
		if (menuOpen) {
			const n = items.length;
			switch (e.key) {
				case 'ArrowDown':
				case 'ArrowUp':
					e.preventDefault();
					active = (active + (e.key === 'ArrowDown' ? 1 : n - 1)) % n;
					announce(items[active].label);
					return true;
				case 'Enter':
				case 'Tab':
					e.preventDefault();
					items[active].choose();
					return true;
				case 'Escape':
					e.preventDefault();
					dismissed = at?.from ?? null;
					return true;
			}
		}
		if (e.key === 'Escape' && barShown && !e.ctrlKey && !e.metaKey && !e.altKey) {
			e.preventDefault();
			putBarAway();
			return true;
		}
		const command = keymap.match('elsewhere', e, { field: true, handled: false });
		if (oncomment && command === 'doc.comment') {
			e.preventDefault();
			oncomment();
			return true;
		}
		// The selected image a step bigger or smaller.
		if (
			(command === 'doc.image-grow' || command === 'doc.image-shrink') &&
			editor.isActive('image') &&
			editor.state.selection instanceof NodeSelection
		) {
			e.preventDefault();
			const size = stepSize(imageWidth(), command === 'doc.image-grow');
			if (resizeSelected(editor, size)) announce(`Image size ${size}%`);
			return true;
		}
		if (e.key === 'F10' && e.altKey && !e.ctrlKey && !e.metaKey && !e.shiftKey) {
			e.preventDefault();
			// The bar over selected words, or in a table or a fold's title, where
			// it holds their tools; else the page's toolbar.
			putAway = null;
			if (barShown || sel.inTable || sel.inFoldTitle || !ontoolbar?.()) void focusBar();
			return true;
		}
		return false;
	}

	$effect(() => {
		// A bar summoned with nothing to act on goes when focus leaves it.
		if (!barFocus && !linking && !captioning && !choosing) untrack(() => (summoned = false));
	});
</script>

{#if barShown && barPlace}
	<!-- The bar never takes the text's focus from a pointer: buttons act on the selection. -->
	<div
		class="bar"
		class:wrap={!!comment}
		role="toolbar"
		aria-label="Formatting"
		tabindex="-1"
		bind:this={bar}
		bind:clientHeight={barHeight}
		bind:clientWidth={barWidth}
		style:left={barPlace?.left}
		style:top={barPlace?.top}
		onkeydown={barKeys}
		onfocusin={() => (barFocus = true)}
		onfocusout={(e) => {
			if (!bar?.contains(e.relatedTarget as Node)) barFocus = false;
		}}
		onmousedown={(e) => {
			if (!(e.target as HTMLElement).closest('input')) e.preventDefault();
		}}
	>
		{#if linking}
			<input
				class="href"
				type="url"
				aria-label="Link address"
				placeholder="https://"
				bind:this={linkInput}
				bind:value={href}
				onkeydown={(e) => {
					if (e.key === 'Enter') {
						e.preventDefault();
						applyLink();
					}
				}}
			/>
			<button type="button" class="text" onclick={applyLink}
				>{href.trim() ? 'Apply' : 'Remove'}</button
			>
		{:else if captioning}
			<input
				class="href"
				type="text"
				aria-label="Caption"
				placeholder="What's in the picture"
				maxlength="300"
				bind:this={captionInput}
				bind:value={caption}
				onkeydown={(e) => {
					if (e.key === 'Enter') {
						e.preventDefault();
						applyCaption();
					}
				}}
			/>
			<button type="button" class="text" onclick={applyCaption}
				>{caption.trim() ? 'Apply' : 'Remove'}</button
			>
		{:else if choosing}
			<!-- Fonts are a list, one to a line; the other choices sit side by side. -->
			<div
				class="choices"
				class:vertical={choosing === 'font'}
				role="group"
				aria-label={choosing === 'highlight'
					? 'Highlight color'
					: choosing === 'font'
						? 'Font'
						: choosing === 'layout'
							? 'Show as'
							: choosing === 'chart'
								? 'Chart'
								: choosing === 'image-size'
									? 'Image size'
									: 'Choices'}
			>
				{#each choices as c (c.id)}
					<button
						type="button"
						class="text"
						class:swatch={choosing === 'highlight' && c.id !== 'none'}
						aria-pressed={c.pressed}
						title={c.label}
						aria-label={c.label}
						style={c.style}
						onclick={c.run}
						>{#if choosing !== 'highlight' || c.id === 'none'}{c.label}{/if}{#if choosing === 'font' && c.pressed}<Check
								size={14}
								aria-hidden="true"
							/>{/if}</button
					>
				{/each}
				{#if choosing === 'image-size'}
					<!-- Any size: a whole percent of the column, from 10 to 100. -->
					<span class="size-field">
						<label for="image-size-{uid}">Size</label>
						<input
							id="image-size-{uid}"
							class="href size"
							type="number"
							min="10"
							max="100"
							step="1"
							inputmode="numeric"
							aria-label="Size in percent"
							title="A share of the width it sits in, from 10 to 100 percent"
							bind:value={sizeValue}
							onkeydown={(e) => {
								if (e.key === 'Enter') {
									e.preventDefault();
									applySize();
								}
							}}
						/>
						<span aria-hidden="true">%</span>
						<button type="button" class="text" title="Give the image this size" onclick={applySize}
							>Set</button
						>
					</span>
				{/if}
			</div>
		{:else}
			{#each tools as t, i (t.id)}
				{#if i > 0 && SEPARATE.has(t.id)}<span class="sep" aria-hidden="true"></span>{/if}
				<button
					type="button"
					tabindex={i === current ? 0 : -1}
					aria-label={t.label}
					title={t.label}
					aria-pressed={t.pressed ? !!pressed(t) : undefined}
					onclick={() => {
						current = i;
						t.run();
					}}><t.icon size={15} /></button
				>
			{/each}
		{/if}
	</div>
{/if}

{#if menuOpen && menuPlace}
	<ul
		class="blocks"
		id={`${uid}-menu`}
		role="listbox"
		aria-label={menuName}
		bind:this={menuEl}
		style:left={menuPlace?.left}
		style:top={menuPlace?.top}
		style:max-height={menuPlace?.maxHeight}
	>
		{#each items as item, i (item.id)}
			<!-- Chosen with the keys in the text, or a click that keeps the text's focus. -->
			<!-- svelte-ignore a11y_click_events_have_key_events -->
			<li
				id={optionId(i)}
				role="option"
				aria-selected={i === active}
				class:active={i === active}
				class:first-bot={item.firstBot}
				onmousedown={(e) => e.preventDefault()}
				onclick={() => item.choose()}
			>
				{#if item.firstBot}<span class="group" aria-hidden="true">Bots</span>{/if}
				{#if item.person}<Avatar name={item.person.name} src={item.person.avatar} />{/if}
				<span class="label">{item.label}</span>
				{#if item.person?.bot}<BotBadge owner={item.person.owner} />{/if}
				{#if item.detail}<span class="detail">{item.detail}</span>{/if}
			</li>
		{/each}
	</ul>
{:else if none && menuPlace}
	<p class="none" bind:this={noneEl} style:left={menuPlace.left} style:top={menuPlace.top}>
		{none}
	</p>
{/if}
{#if comment}
	<span class="visually-hidden" role="status">{said}</span>
{/if}

{#if picking}
	<ImagePicker {ws} {target} bind:open={picking} onpick={insertImages} />
{/if}
{#if pickingView}
	<ViewPicker {ws} bind:open={pickingView} onpick={insertView} />
{/if}
{#if pickingReport}
	<ViewPicker {ws} kind="report" bind:open={pickingReport} onpick={insertReport} />
{/if}
{#if pickingDiagram}
	<DiagramPicker bind:open={pickingDiagram} onpick={insertStarter} />
{/if}
{#if pickingDrawing}
	<DrawingPicker bind:open={pickingDrawing} onpick={insertDrawing} />
{/if}

<style>
	.bar {
		position: absolute;
		z-index: 5;
		display: flex;
		align-items: center;
		gap: 2px;
		padding: 2px;
		border: var(--border-width) solid var(--border);
		border-radius: var(--radius-md);
		background: var(--menu-bg);
		box-shadow: var(--shadow-md);
	}
	.bar button {
		display: inline-flex;
		align-items: center;
		justify-content: center;
		min-width: max(var(--tap-min), 28px);
		min-height: max(var(--tap-min), 28px);
		border: none;
		border-radius: var(--radius-sm);
		background: none;
		color: var(--text-primary);
		cursor: pointer;
	}
	.bar button:hover {
		background: var(--surface-2);
	}
	.bar button[aria-pressed='true'] {
		background: var(--accent-soft);
		color: var(--accent-text);
	}
	.bar button.text {
		padding: 0 var(--space-2);
		font-size: var(--text-sm);
	}
	.size-field {
		display: inline-flex;
		align-items: center;
		gap: var(--space-1);
		padding-left: var(--space-1);
		font-size: var(--text-sm);
		color: var(--text-secondary);
	}
	.href.size {
		width: 4.5em;
	}
	.choices {
		display: flex;
		flex-wrap: wrap;
		gap: 2px;
		max-width: min(440px, calc(100vw - 48px));
	}
	/* One to a line, each in its own font, the one in use ticked at the end. */
	.choices.vertical {
		flex-direction: column;
		flex-wrap: nowrap;
		align-items: stretch;
		min-width: 12em;
		max-height: min(60vh, 400px);
		overflow-y: auto;
	}
	.choices.vertical button.text {
		justify-content: space-between;
		gap: var(--space-3);
		text-align: left;
	}
	.bar button.swatch {
		min-width: max(var(--tap-min), 28px);
		border: var(--border-width) solid var(--border-strong);
		border-radius: var(--radius-full);
	}
	.bar button.swatch[aria-pressed='true'] {
		outline: 2px solid var(--focus-ring-color);
		outline-offset: 1px;
	}
	.sep {
		width: var(--border-width);
		align-self: stretch;
		margin: 2px calc(3.5px - var(--border-width) / 2);
		background: var(--border);
	}
	.href {
		width: 220px;
		min-height: max(var(--tap-min), 28px);
		padding: 0 calc(var(--space-2) - 1px);
		border: var(--border-width) solid var(--border-control);
		border-radius: var(--radius-sm);
		background: var(--surface-0);
		color: var(--text-primary);
		font-size: var(--text-sm);
	}
	.blocks {
		position: absolute;
		z-index: 5;
		min-width: 200px;
		max-height: 280px;
		margin: 0;
		padding: 3px;
		overflow-y: auto;
		list-style: none;
		border: var(--border-width) solid var(--border);
		border-radius: var(--radius-md);
		background: var(--menu-bg);
		box-shadow: var(--shadow-md);
	}
	.blocks li {
		display: flex;
		align-items: center;
		min-height: max(var(--tap-min), 30px);
		padding: 0 var(--space-2);
		border-radius: var(--radius-sm);
		font-size: var(--text-sm);
		cursor: pointer;
	}
	.blocks li {
		justify-content: space-between;
		gap: var(--space-3);
	}
	/* A person to mention: their face, then their name. */
	.blocks li :global(.avatar) {
		flex: none;
	}
	.blocks li:has(:global(.avatar)) {
		justify-content: flex-start;
		gap: var(--space-2);
	}
	/* Bots come after people, under a heading drawn above the first one and
	   left out of what a screen reader hears (each says Bot). */
	.blocks li.first-bot {
		position: relative;
		margin-top: calc(var(--text-xs) * 1.8);
	}
	.group {
		position: absolute;
		bottom: 100%;
		left: var(--space-2);
		font-size: var(--text-xs);
		font-weight: 600;
		color: var(--text-secondary);
		pointer-events: none;
	}
	/* A comment's bar has more tools than its box is wide. */
	.bar.wrap {
		flex-wrap: wrap;
		max-width: 100%;
	}
	.none {
		position: absolute;
		z-index: 5;
		margin: 0;
		padding: calc(var(--space-1) - 1px) calc(var(--space-3) - 1px);
		border: var(--border-width) solid var(--border);
		border-radius: var(--radius-md);
		background: var(--menu-bg);
		box-shadow: var(--shadow-md);
		color: var(--text-secondary);
		font-size: var(--text-sm);
	}
	.blocks .label {
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.blocks .detail {
		flex: none;
		font-size: var(--text-xs);
		color: var(--text-secondary);
	}
	.blocks li.active {
		background: var(--accent-soft);
		color: var(--accent-text);
	}
</style>
