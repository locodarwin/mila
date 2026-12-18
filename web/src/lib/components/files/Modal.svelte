<script lang="ts">
	// A dialog of Files': a title, what it asks, and its buttons, open
	// while mounted. Escape or Cancel closes it, and focus goes back to
	// what had it before. On a phone it is a sheet from the bottom, or, when
	// it starts in a text field (top), a card at the top, where the keyboard
	// coming up leaves it in view.
	import type { Snippet } from 'svelte';
	import Announcer from '../Announcer.svelte';

	interface Props {
		title: string;
		onclose: () => void;
		/** Submitting the form: the dialog's main button is its submit. */
		onsubmit?: () => void;
		wide?: boolean;
		/** On a phone, at the top rather than the bottom: it starts with typing. */
		top?: boolean;
		children: Snippet;
		foot: Snippet;
	}

	let { title, onclose, onsubmit, wide = false, top = false, children, foot }: Props = $props();
	const uid = $props.id();
	let dialog = $state<HTMLDialogElement>();

	$effect(() => {
		if (!dialog || dialog.open) return;
		// What had focus before: a dialog taken away while open (Cancel, Save)
		// drops focus to the page, where the browser's Escape would have put it back.
		const opener = document.activeElement;
		dialog.showModal();
		// The browser starts on the first control, which in a set of choices
		// may be one not chosen: start on the one that is, as Tab would.
		const first = document.activeElement;
		if (first instanceof HTMLInputElement && first.type === 'radio' && !first.checked && first.name)
			dialog
				.querySelector<HTMLInputElement>(
					`input[type="radio"][name="${CSS.escape(first.name)}"]:checked`
				)
				?.focus();
		return () => {
			queueMicrotask(() => {
				const now = document.activeElement;
				if ((!now || now === document.body) && opener instanceof HTMLElement && opener.isConnected)
					opener.focus();
			});
		};
	});

	function submit(e: SubmitEvent) {
		e.preventDefault();
		onsubmit?.();
	}
</script>

<dialog
	bind:this={dialog}
	class="modal"
	class:wide
	class:top
	aria-labelledby="{uid}-title"
	{onclose}
>
	<form onsubmit={submit}>
		<h2 id="{uid}-title">{title}</h2>
		{@render children()}
		<div class="foot">{@render foot()}</div>
	</form>
	<Announcer inDialog />
</dialog>

<style>
	.modal {
		width: min(460px, calc(100vw - 32px));
		max-height: 85vh;
		padding: calc(var(--space-5) - 1px);
		border: var(--border-width) solid var(--border);
		border-radius: var(--radius-lg);
		background: var(--dialog-bg);
		color: var(--text-primary);
		box-shadow: var(--shadow-lg);
	}
	.wide {
		width: min(560px, calc(100vw - 32px));
	}
	.modal::backdrop {
		/* With the value as written, for browsers whose ::backdrop does not inherit custom properties. */
		background: var(--scrim, oklch(0 0 0 / 0.25));
	}
	form {
		display: grid;
		gap: var(--space-3);
	}
	h2 {
		margin: 0;
		font-size: var(--text-lg);
	}
	form :global(p) {
		margin: 0;
		color: var(--text-secondary);
		font-size: var(--text-sm);
		line-height: 1.5;
	}
	.foot {
		display: flex;
		flex-wrap: wrap;
		justify-content: flex-end;
		gap: var(--space-2);
	}
	@media (max-width: 720px) {
		.modal,
		.wide {
			width: 100%;
			max-width: none;
			max-height: calc(100% - env(safe-area-inset-top) - var(--space-6));
			margin: auto 0 0;
			padding: calc(var(--space-5) - 1px) var(--space-4)
				calc(var(--space-4) + env(safe-area-inset-bottom));
			border-bottom: none;
			border-radius: var(--radius-lg) var(--radius-lg) 0 0;
			animation: up var(--dur-panel) var(--ease);
		}
		.modal.top {
			width: auto;
			max-height: calc(100% - env(safe-area-inset-top) - var(--space-6));
			margin: calc(env(safe-area-inset-top) + var(--space-3)) var(--space-3) auto;
			padding-bottom: calc(var(--space-4) - 1px);
			border-bottom: var(--border-width) solid var(--border);
			border-radius: var(--radius-lg);
			animation: none;
		}
		h2 {
			font-size: calc(18px * var(--ui-scale));
		}
		form :global(p) {
			font-size: var(--text-md);
		}
		.foot {
			flex-wrap: nowrap;
			margin-top: var(--space-1);
		}
		.foot > :global(.button) {
			flex: 1 1 0;
			justify-content: center;
			height: var(--touch-target);
			font-size: var(--text-md);
		}
	}
	@keyframes up {
		from {
			transform: translateY(calc(40px * var(--motion)));
			opacity: 0;
		}
	}
</style>
