<script lang="ts">
	// The Bot badge beside a bot's name, wherever people are shown: a robot
	// and the word, which a screen reader reads after the name.
	import BotIcon from '@lucide/svelte/icons/bot';
	import { botTitle } from '../bots';

	let { owner }: { owner?: string } = $props();
</script>

<span class="bot-badge" title={botTitle(owner)}><BotIcon size={11} strokeWidth={2.2} />Bot</span>

<style>
	.bot-badge {
		display: inline-flex;
		flex: none;
		gap: 2px;
		align-items: center;
		padding: 0 calc(5px * var(--ui-scale));
		border: var(--border-width) solid var(--border-strong);
		border-radius: var(--radius-full);
		background: var(--surface-2);
		color: var(--text-secondary);
		font-size: calc(10px * var(--ui-scale));
		font-weight: 600;
		line-height: 1.5;
		white-space: nowrap;
		vertical-align: middle;
	}
</style>
