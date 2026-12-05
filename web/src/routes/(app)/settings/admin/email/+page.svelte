<script lang="ts">
	// Settings, Admin, Email: the email servers Mila sends through and the
	// mailboxes email to task reads. Not in the desktop app's mode, where
	// nothing leaves the computer.
	import { session } from '#lib/session.svelte.js';
</script>

<svelte:head><title>Email · Admin · Mila</title></svelte:head>

{#if !session.user?.isInstanceAdmin || session.local}
	<section>
		<h2>Admin</h2>
		<p class="hint">Only an admin of this Mila can see this page.</p>
	</section>
{:else}
	<!-- Loaded only here: the admin pages are near nobody's first load. -->
	{#await import('#lib/components/admin/EmailServers.svelte') then { default: EmailServers }}
		<EmailServers />
	{/await}
{/if}
