<script lang="ts">
	// What a phone's Browse tab shows (components/Browse.svelte), on the sample
	// workspace, and the sheet its New project opens.
	import Browse from '#lib/components/Browse.svelte';
	import { SAMPLE_ME, SAMPLE_WS } from './sample';
</script>

<section>
	<h2>Browse</h2>
	<p class="note">
		The phone's tab for what the sidebar holds on a wider screen: the workspace's pages as tiles,
		then saved views, projects and Trash. A heading folds its list, which the device remembers.
	</p>
	<div class="demo"><Browse ws={SAMPLE_WS} me={SAMPLE_ME} /></div>
</section>

<style>
	.demo {
		max-width: 412px;
		padding-top: var(--space-3);
		border: var(--border-width) solid var(--border);
		border-radius: var(--radius-lg);
		overflow: hidden;
	}
	/* As the style guide's own sections. */
	section {
		display: grid;
		gap: var(--space-4);
		padding: var(--space-6) 0 calc(var(--space-6) - 1px);
		border-bottom: var(--border-width) solid var(--border);
	}
	h2 {
		font-size: var(--text-xl);
	}
	.note {
		font-size: var(--text-sm);
		color: var(--text-secondary);
	}
</style>
