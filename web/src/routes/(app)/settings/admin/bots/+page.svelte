<script lang="ts">
	// Settings, Admin, Bots: whether people may make bots, every bot with
	// its owner, and turning an account into a bot.
	import BotsAdmin from '#lib/components/admin/BotsAdmin.svelte';
	import { session } from '#lib/session.svelte.js';
</script>

<svelte:head><title>Bots · Admin · Mila</title></svelte:head>

{#if !session.user?.isInstanceAdmin}
	<section>
		<h2>Admin</h2>
		<p class="hint">Only an admin of this Mila can see this page.</p>
	</section>
{:else}
	<BotsAdmin />
{/if}
