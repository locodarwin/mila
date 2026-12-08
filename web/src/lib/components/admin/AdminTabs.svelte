<script lang="ts">
	// Settings, Admin's tabs, each a page of its own (so a tab's address can
	// be shared and its parts load only when it is opened): General (this
	// Mila, Files, accounts and invitations), Sign-in (how people sign in),
	// Email (the servers Mila sends through and the mailboxes email to task
	// reads; never in the desktop app's mode, where nothing leaves the
	// computer), Editing (the editor for Word and Excel files; not in the
	// desktop app's mode either) and Bots (every bot, and turning an account
	// into one). The admin layout shows them above every Admin page.
	import { resolve } from '$app/paths';
	import { session } from '../../session.svelte';

	interface Props {
		current: 'general' | 'sign-in' | 'email' | 'editing' | 'bots' | undefined;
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
	{#if !session.local}
		<a
			href={resolve('/(app)/settings/admin/email')}
			aria-current={current === 'email' ? 'page' : undefined}>Email</a
		>
		<a
			href={resolve('/(app)/settings/admin/editing')}
			aria-current={current === 'editing' ? 'page' : undefined}>Editing</a
		>
	{/if}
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
