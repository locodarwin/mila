<script lang="ts">
	// Settings, Admin, Editing: the in-browser editor for Word and Excel
	// files. Not in the desktop app's mode, which offers none.
	import { session } from '#lib/session.svelte.js';
</script>

<svelte:head><title>Editing · Admin · Mila</title></svelte:head>

{#if !session.user?.isInstanceAdmin || session.local}
	<section>
		<h2>Admin</h2>
		<p class="hint">Only an admin of this Mila can see this page.</p>
	</section>
{:else}
	<!-- Loaded only here: the admin pages are near nobody's first load. -->
	{#await import('#lib/components/admin/EditingAdmin.svelte') then { default: EditingAdmin }}
		<EditingAdmin />
	{/await}
{/if}
