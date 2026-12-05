<script lang="ts">
	// Settings, Admin's tabs, each a page of its own (so a tab's address can
	// be shared and its parts load only when it is opened): General (this
	// Mila, Files, accounts and invitations), Sign-in (how people sign in)
	// and Bots (every bot, and turning an account into one). The admin
	// layout shows them above every Admin page.
	import { resolve } from '$app/paths';

	interface Props {
		current: 'general' | 'sign-in' | 'bots' | undefined;
	}

	let { current }: Props = $props();
</script>

<nav class="tabs" aria-label="Admin">
	<a
		href={resolve('/(app)/settings/admin')}
		aria-current={current === 'general' ? 'page' : undefined}>General</a
	>
	<a
		href={resolve('/(app)/settings/admin/sign-in')}
		aria-current={current === 'sign-in' ? 'page' : undefined}>Sign-in</a
	>
	<a
		href={resolve('/(app)/settings/admin/bots')}
		aria-current={current === 'bots' ? 'page' : undefined}>Bots</a
	>
</nav>

<style>
	.tabs {
		display: flex;
		flex-wrap: wrap;
		gap: var(--space-1);
		border-bottom: var(--border-width) solid var(--border);
	}
	a {
		display: flex;
		align-items: center;
		min-height: max(var(--tap-min), calc(36px * var(--control-scale)));
		padding: 0 var(--space-3);
		margin-bottom: calc(-1 * var(--border-width));
		border-bottom: 2px solid transparent;
		color: var(--text-secondary);
		font-size: var(--text-sm);
		font-weight: 500;
		text-decoration: none;
	}
	a:hover {
		color: var(--text-primary);
	}
	a[aria-current='page'] {
		border-bottom-color: var(--accent);
		color: var(--text-primary);
		font-weight: 600;
	}
</style>
