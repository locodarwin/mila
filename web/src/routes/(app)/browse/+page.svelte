<script lang="ts">
	import Browse from '#lib/components/Browse.svelte';
	import { session } from '#lib/session.svelte.js';

	const ws = $derived(session.workspace?.id);
	let scrolled = $state(false);
	// Another workspace's Browse is drawn anew, from its top.
	$effect(() => {
		void ws;
		scrolled = false;
	});
</script>

<svelte:head><title>Browse · Mila</title></svelte:head>

<div class="frame" data-screen>
	<header class="page" class:scrolled><h1>Browse</h1></header>
	{#key ws}
		<div class="body" onscroll={(e) => (scrolled = e.currentTarget.scrollTop > 0)}>
			<Browse />
		</div>
	{/key}
</div>

<style>
	/* One screen tall, less what the layout puts over it: the title stays
	   while what is under it scrolls. */
	.frame {
		display: flex;
		flex-direction: column;
		height: calc(100% - var(--above, 0px));
	}
	.page {
		flex: none;
	}
	.body {
		flex: 1;
		min-height: 0;
		overflow: hidden auto;
	}
	/* On a phone the title's line shows once something is under it. */
	@media (max-width: 720px) {
		.page:not(.scrolled) {
			border-bottom-color: transparent;
		}
	}
	/* In a wider window, under the title's edge and no wider than reads well. */
	@media (min-width: 720.02px) {
		.body {
			padding: var(--space-3) var(--space-2) 0;
		}
		.body > :global(*) {
			max-width: 720px;
		}
	}
</style>
