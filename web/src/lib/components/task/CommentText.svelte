<script lang="ts">
	// A comment as it shows: its Markdown drawn by the notes' own nodes
	// (docs/comments.ts), so no HTML of its own reaches the page. Mentions
	// show the person's name now; a reference to a task or page shows its
	// title now, or only "a task" or "a page" to someone who cannot open it;
	// an address of this Mila opens in the app, any other in a new tab.
	// Checklist boxes tick for whoever may change the comment (ontick), and
	// are only shown to everyone else. An image shows only when it is one of
	// the task's or page's own files (images); any other stays the words
	// written. Drawn once the editor's parts load.
	import { goto } from '$app/navigation';
	import '../../styles/doctext.css';
	import '../../styles/commenttext.css';
	import { botTitle } from '../../bots';
	import { linkTarget } from '../../links';
	import { openTask } from '../../taskLink';
	import { toasts } from '../../toasts.svelte';

	type Target = { kind: 'page' | 'task'; id: string };
	interface Props {
		body: string;
		/** A mentioned person's name now; the name stored with the mention otherwise. */
		nameOf?: (userId: string) => string | undefined;
		/** A mentioned bot, with its owner's name; undefined for a person. */
		botOf?: (userId: string) => { owner?: string } | undefined;
		/** A task or page's title now, if this person can open it. */
		titleOf?: (target: Target) => string | undefined;
		/** A page's heading now, by the slug a link to it ends with. */
		sectionOf?: (pageId: string, slug: string) => string | undefined;
		/** Ticks a checklist box, writing the comment anew; none for someone who may not. */
		ontick?: (body: string) => void;
		/** Whether an image shows: one of the task's or page's own files. Others stay words. */
		images?: (src: string) => boolean;
	}

	let {
		body,
		nameOf = () => undefined,
		botOf = () => undefined,
		titleOf = () => undefined,
		sectionOf,
		ontick,
		images = () => false
	}: Props = $props();

	type Module = typeof import('../../docs/comments');
	let lib = $state.raw<Module>();
	let element = $state<HTMLDivElement>();
	void import('../../docs/comments').then((m) => (lib = m));

	/** An address as the browser would follow it from here, or null for none it can. */
	function resolved(href: string): URL | null {
		try {
			return new URL(href, location.origin);
		} catch {
			return null;
		}
	}

	$effect(() => {
		const el = element;
		const m = lib;
		if (!el || !m) return;
		const fragment = m.renderComment(body, document, images);
		for (const img of fragment.querySelectorAll('img')) {
			img.loading = 'lazy';
			img.draggable = false;
		}
		for (const span of fragment.querySelectorAll<HTMLElement>('span[data-mention]')) {
			const id = span.dataset.userId ?? '';
			const name = id ? nameOf(id) : undefined;
			if (name) span.textContent = `@${name}`;
			// A bot's mention says so, as its name does everywhere.
			const bot = id ? botOf(id) : undefined;
			if (bot) {
				const mark = document.createElement('span');
				mark.className = 'bot';
				mark.title = botTitle(bot.owner);
				mark.textContent = 'Bot';
				span.append(' ', mark);
			}
		}
		for (const a of fragment.querySelectorAll('a')) {
			const href = a.getAttribute('href') ?? '';
			const url = resolved(href);
			a.removeAttribute('class');
			// Only the web and mail are links; anything else stays as words.
			if (!href || !url || !/^(https?|mailto):$/.test(url.protocol)) {
				a.replaceWith(...a.childNodes);
				continue;
			}
			const target = m.referenceOf(href);
			if (target) {
				// A reference: the title now, or what it is to someone who cannot open it.
				const words = m.referenceWords(target, href, a.textContent ?? '', titleOf, sectionOf);
				if (words === null) {
					const unknown = document.createElement('span');
					unknown.className = 'unknown';
					unknown.textContent = target.kind === 'task' ? 'a task' : 'a page';
					a.replaceWith(unknown);
					continue;
				}
				a.textContent = words;
				a.removeAttribute('target');
				a.removeAttribute('rel');
			} else if (url.origin === location.origin) {
				a.removeAttribute('target');
				a.removeAttribute('rel');
			} else {
				// Another site's, as the browser would go there (`/\host` is another host).
				a.setAttribute('href', url.href);
				a.setAttribute('target', '_blank');
				a.setAttribute('rel', 'noopener noreferrer nofollow');
			}
		}
		fragment.querySelectorAll<HTMLInputElement>('input[type=checkbox]').forEach((box, i) => {
			const item = box.closest('li');
			const text = item?.querySelector(':scope > div')?.textContent?.trim();
			box.setAttribute('aria-label', text || 'Checklist item');
			box.dataset.index = String(i);
			box.disabled = !ontick;
		});
		// A box ticked from the keyboard keeps the focus as the comment draws again.
		const had = el.contains(document.activeElement)
			? (document.activeElement as HTMLElement).dataset.index
			: undefined;
		el.replaceChildren(fragment);
		if (had !== undefined) el.querySelector<HTMLElement>(`input[data-index="${had}"]`)?.focus();
	});

	/**
	 * A link of this Mila opens in the app, in this tab: a task's own over the
	 * page, anything else by going there. A click that asks for a new tab or
	 * window gets one, as for any link.
	 */
	function click(e: MouseEvent) {
		const a = (e.target as Element).closest('a');
		if (!a || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
		const url = resolved(a.getAttribute('href') ?? '');
		if (!url || url.origin !== location.origin) return;
		e.preventDefault();
		const target = linkTarget(url.href);
		if (target?.kind === 'task' && url.pathname === '/') void openTask(target.id);
		// eslint-disable-next-line svelte/no-navigation-without-resolve -- an address of this Mila, from its own origin
		else void goto(url.pathname + url.search + url.hash);
	}

	function change(e: Event) {
		const box = e.target as HTMLInputElement;
		if (box.type !== 'checkbox' || !lib || !ontick) return;
		const next = lib.setCheck(body, Number(box.dataset.index), box.checked);
		if (next === null) {
			// The box is not where the comment's lines say: changed only by editing it.
			box.checked = !box.checked;
			toasts.error('This box can only be changed by editing the comment.');
			return;
		}
		ontick(next);
	}
</script>

<!-- Links and checklist boxes inside are the comment's own, heard here. -->
<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="doc-text comment-text" bind:this={element} onclick={click} onchange={change}></div>
