<script lang="ts">
	// A phone header's More, three dots: what a wider header shows as
	// buttons, as the phone's sheet. Its list is the thing's own menu (the
	// one a right-click or a held finger brings up), less what the page
	// already is, with the page's own tools first. Loaded apart, so no
	// page's first load carries it.
	import { goto } from '$app/navigation';
	import Ellipsis from '@lucide/svelte/icons/ellipsis';
	import type { MenuItem, MenuSource } from '../contextMenu.svelte';
	import SheetButton from './SheetButton.svelte';

	interface Props {
		label: string;
		/** The thing's own menu. */
		menu: MenuSource;
		/** The page's tools, before the menu's items. */
		extra?: MenuItem[];
		/** Items of the menu with no use here (Open, on the page itself). */
		omit?: string[];
		/** The page's own ways to end it (Archive, Delete), last, in the menu's place. */
		last?: MenuItem[];
		/** Places the page links to (Subscribe in a calendar app), after the menu's items. */
		links?: { label: string; href: string }[];
		class?: string;
	}

	let {
		label,
		menu,
		extra = [],
		omit = [],
		last = [],
		links = [],
		class: cls = ''
	}: Props = $props();

	async function list(anchor: HTMLElement) {
		const spec = await menu(anchor);
		if (!spec) return null;
		const kept = spec.items.filter((i) => i === 'separator' || !omit.includes(i.id));
		const away: MenuItem[] = links.map((l) => ({
			id: l.href,
			label: l.label,
			// eslint-disable-next-line svelte/no-navigation-without-resolve -- the page resolved it
			run: () => goto(l.href)
		}));
		return {
			...spec,
			items: [
				...extra,
				...(extra.length ? (['separator'] as const) : []),
				...kept,
				...away,
				...last
			]
		};
	}
</script>

<SheetButton class={cls} {label} title="More" menu={list}><Ellipsis size={20} /></SheetButton>
