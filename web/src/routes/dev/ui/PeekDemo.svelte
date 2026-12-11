<script lang="ts">
	// The style guide's picture over the page, loaded apart to keep the page
	// under its size budget, and last so no section moves for it.
	import Button from '#lib/components/Button.svelte';

	const open = () =>
		void import('#lib/imagePeek.js').then((m) => m.peekImage('/favicon.svg', 'favicon.svg'));
</script>

<section>
	<h2>A picture over the page</h2>
	<p class="note">
		A task's image attachment, opened: its name, Download and Close above it, fitted to the window.
		Escape, Close or a click outside the picture goes back. In the desktop app, any link to a stored
		file comes here or downloads, so the window never leaves Mila.
	</p>
	<div><Button onclick={open}>Open a picture</Button></div>
</section>

<style>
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
