<script lang="ts">
	// A phone's Show as: one button naming the way a list shows (its icon and,
	// with word, its name), which lists the others as the phone's sheet.
	// Loaded apart, so no page's first load carries it.
	import type { Component } from 'svelte';
	import ChevronDown from '@lucide/svelte/icons/chevron-down';
	import SheetButton from './SheetButton.svelte';

	interface Props {
		views: { id: string; label: string; icon: Component<{ size?: number }> }[];
		current: string;
		onpick: (id: string) => void;
		/** The hover text: what the choices are of. */
		title: string;
		/** Its name beside the icon, where the row has room. */
		word?: boolean;
		class?: string;
	}

	let { views, current, onpick, title, word = false, class: cls = '' }: Props = $props();
	const now = $derived(views.find((v) => v.id === current) ?? views[0]);
</script>

<SheetButton
	class={cls}
	label={`Show as: ${now.label}`}
	{title}
	menu={() => ({
		name: 'Show as',
		kind: 'views',
		items: views.map((v) => ({
			id: v.id,
			label: v.label,
			checked: v.id === current,
			run: () => onpick(v.id)
		}))
	})}
	><now.icon size={word ? 16 : 18} />{#if word}<span>{now.label}</span>{/if}<ChevronDown
		size={14}
	/></SheetButton
>
