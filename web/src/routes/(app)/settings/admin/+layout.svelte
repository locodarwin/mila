<script lang="ts">
	// Settings, Admin's tabs: each a page of its own, so a tab's address can
	// be shared and its parts load only when it is opened.
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { session } from '#lib/session.svelte.js';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();

	const tabs = [
		{ href: resolve('/(app)/settings/admin'), label: 'General' },
		{ href: resolve('/(app)/settings/admin/sign-in'), label: 'Sign-in' }
	];
</script>

{#if session.user?.isInstanceAdmin}
	<nav class="tabs" aria-label="Admin">
		{#each tabs as tab (tab.href)}
			<a href={tab.href} aria-current={page.url.pathname === tab.href ? 'page' : undefined}
				>{tab.label}</a
			>
		{/each}
	</nav>
{/if}
{@render children()}

<style>
	.tabs {
		display: flex;
		flex-wrap: wrap;
		gap: var(--space-1);
		border-bottom: var(--border-width) solid var(--border);
	}
	.tabs a {
		display: flex;
		align-items: center;
		min-height: max(var(--tap-min), calc(36px * var(--control-scale)));
		padding: 0 var(--space-3);
		margin-bottom: calc(-1 * var(--border-width));
		border-bottom: 2px solid transparent;
		color: var(--text-secondary);
		font-size: var(--text-sm);
		font-weight: 500;
	}
	.tabs a:hover {
		color: var(--text-primary);
	}
	.tabs a[aria-current='page'] {
		border-bottom-color: var(--accent);
		color: var(--text-primary);
		font-weight: 600;
	}
</style>
