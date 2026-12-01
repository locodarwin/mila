<script lang="ts">
	// A comment as it shows: its Markdown drawn by the notes' own nodes
	// (docs/comments.ts), so no HTML of its own reaches the page. Mentions
	// show the person's name now; a reference to a task or page shows its
	// title now, or only "a task" or "a page" to someone who cannot open it;
	// an address of this Mila opens in the app, any other in a new tab.
	// Checklist boxes tick for whoever may change the comment (ontick), and
	// are only shown to everyone else. Drawn once the editor's parts load.
	import { goto } from '$app/navigation';
	import '../../styles/doctext.css';
	import '../../styles/commenttext.css';
	import { appAddress, linkTarget } from '../../links';
	import { SECTION_MARK } from '../../mentions';
	import { openTask } from '../../taskLink';

	interface Props {
		body: string;
		/** A mentioned person's name now; the name stored with the mention otherwise. */
		nameOf?: (userId: string) => string | undefined;
		/** A task or page's title now, if this person can open it. */
		titleOf?: (target: { kind: 'page' | 'task'; id: string }) => string | undefined;
		/** Ticks a checklist box, writing the comment anew; none for someone who may not. */
		ontick?: (body: string) => void;
	}

	let { body, nameOf = () => undefined, titleOf = () => undefined, ontick }: Props = $props();

	type Module = typeof import('../../docs/comments');
	let lib = $state.raw<Module>();
	let element = $state<HTMLDivElement>();
	void import('../../docs/comments').then((m) => (lib = m));

	/** A reference's words: the title now, with the section it was made with. */
	function words(label: string, href: string, title: string): string {
		const section = href.includes('#') ? label.split(SECTION_MARK).pop() : undefined;
		return section ? title + SECTION_MARK + section : title;
	}

	/** Whether an address may be a link: the web, mail, or a path of this Mila. */
	const safe = (href: string) =>
		/^(https?:|mailto:)/i.test(href) || (href.startsWith('/') && !href.startsWith('//'));

	$effect(() => {
		const el = element;
		const m = lib;
		if (!el || !m) return;
		const fragment = m.renderComment(body, document);
		for (const span of fragment.querySelectorAll<HTMLElement>('span[data-mention]')) {
			const id = span.dataset.userId ?? '';
			const name = nameOf(id);
			if (name) span.textContent = `@${name}`;
		}
		for (const a of fragment.querySelectorAll('a')) {
			const href = a.getAttribute('href') ?? '';
			a.removeAttribute('class');
			if (!href || !safe(href)) {
				a.replaceWith(...a.childNodes);
				continue;
			}
			const target = href.startsWith('/') ? linkTarget(href) : null;
			if (target) {
				// A reference: the title now, or what it is to someone who cannot open it.
				const title = titleOf(target);
				if (title === undefined) {
					const unknown = document.createElement('span');
					unknown.className = 'unknown';
					unknown.textContent = target.kind === 'task' ? 'a task' : 'a page';
					a.replaceWith(unknown);
					continue;
				}
				a.textContent = words(a.textContent ?? '', href, title);
				a.removeAttribute('target');
				a.removeAttribute('rel');
			} else if (appAddress(href)) {
				a.removeAttribute('target');
				a.removeAttribute('rel');
			} else {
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
		const href = a.getAttribute('href') ?? '';
		const own = href.startsWith('/') ? { path: href, task: null } : appAddress(href);
		if (!own) return;
		e.preventDefault();
		const target = linkTarget(href);
		const task = href.startsWith('/') ? (target?.kind === 'task' ? target.id : null) : own.task;
		if (task) void openTask(task);
		// eslint-disable-next-line svelte/no-navigation-without-resolve -- an address of this Mila, from its own origin
		else void goto(own.path);
	}

	function change(e: Event) {
		const box = e.target as HTMLInputElement;
		if (box.type !== 'checkbox' || !lib || !ontick) return;
		ontick(lib.setCheck(body, Number(box.dataset.index), box.checked));
	}
</script>

<!-- Links and checklist boxes inside are the comment's own, heard here. -->
<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="doc-text comment-text" bind:this={element} onclick={click} onchange={change}></div>
