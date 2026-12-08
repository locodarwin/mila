<script lang="ts">
	// Settings, Admin: its tabs above each of its pages.
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import AdminTabs from '#lib/components/admin/AdminTabs.svelte';
	import { session } from '#lib/session.svelte.js';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();

	const current = $derived(
		page.url.pathname === resolve('/(app)/settings/admin')
			? 'general'
			: page.url.pathname === resolve('/(app)/settings/admin/sign-in')
				? 'sign-in'
				: page.url.pathname === resolve('/(app)/settings/admin/bots')
					? 'bots'
					: page.url.pathname === resolve('/(app)/settings/admin/email')
						? 'email'
						: page.url.pathname === resolve('/(app)/settings/admin/editing')
							? 'editing'
							: undefined
	);
</script>

{#if session.user?.isInstanceAdmin}
	<AdminTabs {current} />
{/if}
{@render children()}
