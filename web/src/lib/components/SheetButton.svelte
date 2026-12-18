<script lang="ts">
	// A header's button that opens a list of choices as the phone's sheet
	// (ContextMenu.svelte): a page's More, or a view's Show as. The list is
	// made as it opens, so it always says how things are now. Pressed again
	// while open, it closes.
	import type { Snippet } from 'svelte';
	import { contextMenu, type MenuSource } from '../contextMenu.svelte';

	interface Props {
		/** What a screen reader hears, and the hover text unless title says more. */
		label: string;
		title?: string;
		/** The list, made when it opens. */
		menu: MenuSource;
		/** A sheet from the bottom (a phone), or a menu under the button. */
		sheet?: boolean;
		class?: string;
		children: Snippet;
	}

	let { label, title, menu, sheet = true, class: cls = '', children }: Props = $props();
	let button = $state<HTMLButtonElement>();
	const open = $derived(!!button && contextMenu.open?.anchor === button);

	function toggle() {
		if (!button) return;
		if (open) return contextMenu.close(true);
		const r = button.getBoundingClientRect();
		void contextMenu.show(menu, button, { x: r.left, y: r.bottom + 4 }, sheet);
	}
</script>

<button
	bind:this={button}
	class={cls}
	type="button"
	aria-label={label}
	title={title ?? label}
	aria-haspopup="menu"
	aria-expanded={open}
	onclick={toggle}>{@render children()}</button
>
