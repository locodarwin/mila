<script lang="ts">
	// A Word or Excel file edited in Collabora Online, framed in the viewer.
	// The server gives the editor's address and an access token
	// (launchOffice), which a form posts into the named frame; Collabora
	// then reads and saves the file through the server itself, each save a
	// new version, and several people can edit at once. Its messages are
	// heard only from that frame and the editor's origin: Frame_Ready is
	// answered with Host_PostmessageReady, and its Close (UI_Close) goes back
	// to the file. While an editor that can save is open, the server hears so
	// every minute, and hears when it closes, since a file open here isn't
	// checked out. Loaded only when Edit is chosen.
	import { onMount, tick } from 'svelte';
	import { messageOf } from '../../api/client';
	import {
		closeOffice,
		hostMessage,
		KEEP_OPEN_MS,
		keepOfficeOpen,
		launchOffice,
		originOf,
		postToken,
		readMessage,
		stepOf,
		type OfficeLaunch
	} from '../../collabora';
	import Button from '../Button.svelte';

	interface Props {
		ws: string;
		fileId: string;
		name: string;
		/** Why it opens read only, when someone has it checked out. */
		heldWords?: string;
		onclose: () => void;
		ondownload: () => void;
	}

	let { ws, fileId, name, heldWords = '', onclose, ondownload }: Props = $props();

	const target = `mila-office-${Math.random().toString(36).slice(2)}`;
	let frame = $state<HTMLIFrameElement>();
	let launch = $state<OfficeLaunch | null>(null);
	let failed = $state<string | null>(null);
	let loaded = $state(false);
	const origin = $derived(launch ? originOf(launch.action_url) : '');

	async function open() {
		failed = null;
		loaded = false;
		finish();
		try {
			launch = await launchOffice(ws, fileId, { lang: navigator.language || 'en-US' });
		} catch (err) {
			failed = messageOf(err);
			return;
		}
		if (launch.can_write) {
			const token = launch.access_token;
			keeping = setInterval(() => void keepOfficeOpen(ws, fileId, token), KEEP_OPEN_MS);
		}
		await tick();
		postToken(document, launch, target);
	}

	let keeping: ReturnType<typeof setInterval> | undefined;
	/** Tells the server this editor is closed, once. */
	function finish(keepalive = false) {
		clearInterval(keeping);
		keeping = undefined;
		if (launch?.can_write) void closeOffice(ws, fileId, launch.access_token, keepalive);
		launch = null;
	}

	function heard(e: MessageEvent) {
		const m = readMessage(e, origin, frame?.contentWindow);
		switch (stepOf(m)) {
			case 'ready':
				frame?.contentWindow?.postMessage(hostMessage('Host_PostmessageReady'), origin);
				break;
			case 'loaded':
				loaded = true;
				break;
			case 'close':
				onclose();
				break;
		}
	}

	onMount(() => {
		void open();
		return () => finish(true);
	});
</script>

<svelte:window
	onmessage={heard}
	onpagehide={() => finish(true)}
	onpageshow={(e) => {
		// Back from the browser's page cache: the editor opens again.
		if (e.persisted) void open();
	}}
/>

<div class="office">
	<div class="status" role="status">
		{#if failed}
			<!-- Shown below instead of the editor. -->
		{:else if !loaded}
			Opening {name}…
		{:else if launch && !launch.can_write}
			{heldWords || 'You can read this file here, but not change it.'}
		{:else}
			Others with the file open edit it with you. Each save becomes a new version.
		{/if}
	</div>
	{#if failed}
		<div class="failed" role="alert">
			<strong>The editor couldn't open {name}</strong>
			<p>{failed}</p>
			<div class="row">
				<Button variant="primary" onclick={() => void open()}>Try again</Button>
				<Button onclick={ondownload}>Download</Button>
				<Button onclick={onclose}>Back to the file</Button>
			</div>
		</div>
	{:else if launch}
		<iframe
			bind:this={frame}
			name={target}
			title={`Editing ${name}`}
			allow="clipboard-read; clipboard-write; fullscreen"
			allowfullscreen
		></iframe>
	{/if}
</div>

<style>
	.office {
		display: flex;
		flex: 1;
		flex-direction: column;
		min-height: 0;
	}
	.status {
		padding: var(--space-1) var(--space-4);
		border-bottom: var(--border-width) solid var(--border);
		color: var(--text-secondary);
		font-size: var(--text-xs);
	}
	.failed {
		display: grid;
		justify-items: center;
		gap: var(--space-2);
		padding: var(--space-5);
		text-align: center;
	}
	.failed p {
		max-width: 52ch;
		margin: 0;
		color: var(--text-secondary);
	}
	.row {
		display: flex;
		flex-wrap: wrap;
		justify-content: center;
		gap: var(--space-2);
	}
	iframe {
		flex: 1;
		width: 100%;
		min-height: 0;
		border: 0;
	}
</style>
