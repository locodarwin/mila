<script lang="ts">
	// Adding an authenticator app: the key as a QR code and as text, then a
	// code from the app to show it works. Loaded only when chosen.
	import { api, call, messageOf, type Schemas } from '../../api/client';
	import Button from '../Button.svelte';
	import Modal from '../files/Modal.svelte';
	import TextInput from '../TextInput.svelte';
	import QrCode from './QrCode.svelte';

	interface Props {
		email: string;
		/** The setup could not start (a recent sign-in needed, say). */
		onfail: (err: unknown) => void;
		onadded: (added: Schemas['SecondStepAdded']) => void;
		oncancel: () => void;
	}

	let { email, onfail, onadded, oncancel }: Props = $props();
	let setup = $state<Schemas['AuthenticatorSetup'] | null>(null);
	let code = $state('');
	let name = $state('');
	let error = $state('');
	let busy = $state(false);

	$effect(() => {
		call(api.POST('/me/second-step/apps')).then(
			(s) => (setup = s),
			(err) => onfail(err)
		);
	});

	async function turnOn() {
		if (!setup || busy) return;
		error = '';
		busy = true;
		try {
			const added = await call(
				api.POST('/me/second-step/apps/{setupId}', {
					params: { path: { setupId: setup.setupId } },
					body: { code, name }
				})
			);
			onadded(added);
		} catch (err) {
			error = messageOf(err);
		} finally {
			busy = false;
		}
	}
</script>

{#if setup}
	<Modal title="Add an authenticator app" onclose={oncancel} onsubmit={turnOn} wide>
		<ol class="how">
			<li>
				Open Microsoft Authenticator, Google Authenticator, 1Password or any app that makes 6-digit
				codes.
			</li>
			<li>Add an account and scan this code.</li>
			<li>Type the code the app shows.</li>
		</ol>
		<div class="key">
			<QrCode rows={setup.qr} label="QR code for your authenticator app" />
			<div class="manual">
				<p>Can't scan it? Type this key in the app instead:</p>
				<code class="secret">{setup.secret}</code>
				<p>It shows as “Mila ({email})” in the app.</p>
				<!-- On the phone with the app, the app opens from this. -->
				<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -- an otpauth: address for the app -->
				<a class="open" href={setup.uri}>Open in an authenticator app on this device</a>
			</div>
		</div>
		<div class="answer">
			<div class="fields">
				<TextInput
					label="Code from the app"
					class="code"
					inputmode="numeric"
					autocomplete="one-time-code"
					maxlength={7}
					required
					bind:value={code}
				/>
				<TextInput
					label="Name it (optional)"
					placeholder="Phone"
					maxlength={60}
					bind:value={name}
				/>
			</div>
			{#if error}<p class="error" role="alert">{error}</p>{/if}
		</div>
		{#snippet foot()}
			<Button onclick={oncancel}>Cancel</Button>
			<Button type="submit" variant="primary" disabled={busy}>Turn it on</Button>
		{/snippet}
	</Modal>
{/if}

<style>
	.how {
		display: grid;
		gap: var(--space-1);
		margin: 0;
		padding-left: var(--space-5);
		font-size: var(--text-sm);
	}
	.key {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-4);
		margin-block: var(--space-2);
	}
	.manual {
		display: grid;
		flex: 1 1 200px;
		gap: var(--space-2);
		min-width: 0;
	}
	.secret {
		padding: calc(var(--space-2) - 1px) calc(var(--space-3) - 1px);
		border: var(--border-width) solid var(--border);
		border-radius: var(--radius-md);
		background: var(--surface-1);
		font-family: var(--font-mono);
		font-size: var(--text-sm);
		word-break: break-all;
		user-select: all;
	}
	/* It may wrap to two lines; the room under the key keeps it off the fields. */
	.open {
		justify-self: start;
		color: var(--accent-text);
		font-size: var(--text-sm);
		font-weight: 550;
		line-height: 1.5;
	}
	/* The fields and what went wrong with them, apart from the buttons below. */
	.answer {
		display: grid;
		gap: var(--space-2);
		margin-bottom: var(--space-3);
	}
	/* Side by side with a gap where there is room, one above the other where
	   not; each field fits its column, whatever its text's own width. */
	.fields {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(100%, 200px), 1fr));
		gap: var(--space-3) var(--space-4);
	}
	.fields :global(input) {
		width: 100%;
		min-width: 0;
	}
	.fields :global(input.code) {
		font-family: var(--font-mono);
		font-size: var(--text-lg);
		letter-spacing: 0.2em;
	}
	.error {
		color: var(--danger);
		font-size: var(--text-sm);
	}
</style>
