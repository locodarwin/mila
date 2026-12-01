<script lang="ts">
	// Settings, Admin, Sign-in: how people sign in to this Mila. Each part
	// is a component of its own.
	import SecondStepAdmin from '#lib/components/admin/SecondStepAdmin.svelte';
	import { session } from '#lib/session.svelte.js';
</script>

<svelte:head><title>Sign-in · Admin · Mila</title></svelte:head>

{#if !session.user?.isInstanceAdmin}
	<section>
		<h2>Admin</h2>
		<p class="hint">Only an admin of this Mila can see this page.</p>
	</section>
{:else}
	<SecondStepAdmin />
{/if}
