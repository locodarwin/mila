<script lang="ts">
	import BotIcon from '@lucide/svelte/icons/bot';
	import KeyRound from '@lucide/svelte/icons/key-round';
	import LogIn from '@lucide/svelte/icons/log-in';
	import LogOut from '@lucide/svelte/icons/log-out';
	import Mail from '@lucide/svelte/icons/mail';
	import ShieldCheck from '@lucide/svelte/icons/shield-check';
	import UserPlus from '@lucide/svelte/icons/user-plus';
	import type { Schemas } from '../api/client';
	import { formatClock, formatDate } from '../dates';
	import { deviceName } from '../device';
	import Button from './Button.svelte';

	type Event = Schemas['SecurityEvent'];

	interface Props {
		events: Event[];
		/** Older events remain; "Show older" calls onmore. */
		more?: boolean;
		busy?: boolean;
		onmore?: () => void;
	}

	let { events, more = false, busy = false, onmore }: Props = $props();

	const METHODS: Record<string, string> = {
		passkey: 'with a passkey',
		magic_link: 'with an email link',
		setup: 'while setting up Mila',
		invite: 'by accepting an invitation',
		desktop: 'in the desktop app',
		local: 'as the desktop app opened this place'
	};

	/** What a sign-in by email link used as its second step: its detail is the kind, then a name. */
	function secondStep(detail: string): string {
		const [kind, name] = detail.split('\n');
		switch (kind) {
			case 'app':
				return `the authenticator app ${name}`;
			case 'key':
				return `the security key ${name}`;
			case 'passkey':
				return `the passkey ${name}`;
		}
		return 'a recovery code';
	}

	/** Who took a second step away, for a reset's entries. */
	const resetBy = (e: Event) =>
		e.method === 'command' ? 'from the server' : `by ${e.detail}, an admin`;

	/** A sign-in with the organization, named by its button's words. */
	function organization(button: string): string {
		const name = button.replace(/^sign in with\s+/i, '');
		return name && name !== button
			? `Signed in with ${name}`
			: `Signed in with your organization${button ? ` (${button})` : ''}`;
	}

	/** What happened, in words. */
	function says(e: Event): string {
		switch (e.kind) {
			case 'sign_in':
				if (e.method === 'second_step')
					return `Signed in with an email link and ${secondStep(e.detail)}`;
				if (e.method === 'organization') return organization(e.detail);
				if (e.method === 'totp')
					return e.detail
						? `Signed in with the authenticator app ${e.detail}`
						: 'Signed in with an authenticator app';
				return `Signed in ${METHODS[e.method] ?? ''}`.trim();
			case 'authenticator_added':
				return `Added the authenticator app ${e.detail}`;
			case 'authenticator_removed':
				return e.method
					? `The authenticator app ${e.detail} was taken away`
					: `Removed the authenticator app ${e.detail}`;
			case 'security_key_added':
				return `Added the security key ${e.detail}`;
			case 'security_key_removed':
				return e.method
					? `The security key ${e.detail} was taken away`
					: `Removed the security key ${e.detail}`;
			case 'recovery_codes_made':
				return 'Made new recovery codes, ending the old ones';
			case 'recovery_code_used':
				return `Used a recovery code to sign in; ${e.detail} left`;
			case 'second_step_reset':
				return `Second step reset ${resetBy(e)}`;
			case 'reset_second_step_of':
				return `Reset the second step of ${e.detail}`;
			case 'second_step_rule':
				return `Set who must use a second step: ${e.detail}`;
			case 'app_code_wrong_before':
				return e.detail === '1'
					? '1 wrong authenticator app code was tried for your address before this sign-in'
					: `${e.detail} wrong authenticator app codes were tried for your address before this sign-in`;
			case 'app_code_paused':
				return `Signing in with an authenticator app code paused after ${e.detail} wrong codes in a row`;
			case 'invite_accepted':
				return `Joined ${e.detail}`;
			case 'passkey_added':
				return `Added the passkey ${e.detail}`;
			case 'passkey_removed':
				return e.method === 'admin'
					? `The passkey ${e.detail} was removed, signing out on every device`
					: `Removed the passkey ${e.detail}`;
			case 'session_revoked':
				if (e.method === 'organization')
					return `Signed out on every device: your address signs in with ${e.detail.replace(/^sign in with\s+/i, '') || 'your organization'} now`;
				return e.method === 'admin'
					? `Signed out on every device by ${e.detail}, an admin`
					: `Signed out ${deviceName(e.detail)}`;
			case 'admin_granted':
				return e.method === 'command'
					? 'Made an admin from the server'
					: `Made an admin by ${e.detail}`;
			case 'admin_revoked':
				return `No longer an admin, by ${e.detail}`;
			case 'email_changed': {
				const [from, to] = e.detail.split('\n');
				return `Changed the email address from ${from} to ${to}`;
			}
			case 'token_made':
				return `Made the API token ${e.detail}`;
			case 'token_revoked':
				return e.method === 'command'
					? `The app ${e.detail} was deleted from the server, ending its token`
					: `Revoked the API token ${e.detail}`;
			case 'app_connected':
				return `Connected the app ${e.detail}`;
			case 'email_address_made':
				return `Made an address for email to task, in ${e.detail}`;
			case 'email_address_removed':
				return `Deleted an address for email to task, in ${e.detail}`;
			case 'email_sender_added':
				return `Let another sender use an address for email to task, in ${e.detail}`;
			case 'webhook_changed':
				return `Set a webhook's address or secret, for ${e.detail}`;
			case 'org_sign_in_changed':
				return e.detail
					? `Turned on or changed signing in with your organization (${e.detail})`
					: 'Turned off signing in with your organization';
			case 'org_linked':
				return 'Linked to your account at your organization, which alone signs in to it from now on';
			case 'org_sign_in_refused':
				return 'A sign-in with your organization was refused: it was another account there than the one linked';
			case 'org_unlinked':
				return e.method === 'command'
					? 'Unlinked from your account at your organization, from the server'
					: `Unlinked from your account at your organization by ${e.detail}, an admin`;
			case 'unlinked_org_of':
				return `Unlinked ${e.detail} from their account at the organization`;
			case 'token_reach_changed':
				return `Changed the workspaces the API token ${e.detail} reaches`;
			case 'bot_made':
				return `Made the bot ${e.detail}`;
			case 'bot_deleted': {
				const [bot, admin] = e.detail.split('\n');
				return e.method === 'admin'
					? `Your bot ${bot} was deleted by ${admin}, an admin`
					: `Deleted the bot ${bot}`;
			}
			case 'bot_token_made':
			case 'bot_token_revoked':
			case 'bot_token_reach_changed': {
				const [bot, token] = e.detail.split('\n');
				if (e.kind === 'bot_token_made') return `Made the API token ${token} for your bot ${bot}`;
				if (e.kind === 'bot_token_revoked')
					return `Revoked the API token ${token} of your bot ${bot}`;
				return `Changed the workspaces your bot ${bot}'s token ${token} reaches`;
			}
			case 'bot_received': {
				const [bot, from, admin] = e.detail.split('\n');
				return `Given the bot ${bot}, owned by ${from} before, by ${admin}, an admin`;
			}
			case 'bot_given_away': {
				const [bot, to, admin] = e.detail.split('\n');
				return `Your bot ${bot} was given to ${to} by ${admin}, an admin`;
			}
			case 'made_bot_of': {
				const [bot, address, owner] = e.detail.split('\n');
				return `Turned the account ${bot} (${address}) into a bot owned by ${owner}`;
			}
			case 'bot_tokens_ended':
				return e.detail === '1'
					? "Your bot's token was revoked too, as you were signed out everywhere"
					: `${e.detail} of your bots' tokens were revoked too, as you were signed out everywhere`;
			case 'bot_converted': {
				const [bot, admin] = e.detail.split('\n');
				return e.method === 'command'
					? `The account ${bot} was turned into a bot of yours, from the server`
					: `The account ${bot} was turned into a bot of yours by ${admin}, an admin`;
			}
			case 'email_server_changed':
				return emailServerChange(e);
		}
		return e.kind;
	}

	/** An email server profile changed, in words: its detail is its kind, then its name. */
	function emailServerChange(e: Event): string {
		if (e.method === 'imported')
			return e.detail === '1'
				? 'Imported an email server profile'
				: `Imported ${e.detail} email server profiles`;
		const [kind, name] = e.detail.split('\n');
		const profile = `the ${kind} email server profile ${name}`;
		switch (e.method) {
			case 'added':
				return `Added ${profile}`;
			case 'changed':
				return `Changed ${profile}`;
			case 'removed':
				return `Deleted ${profile}`;
			case 'chosen':
				if (name === 'none')
					return kind === 'sending'
						? 'Set email to be written to the server log'
						: 'Turned off email to task';
				return `Put ${profile} in use`;
			case 'connected':
				return `Began signing Mila in to the Microsoft mailbox of ${profile}`;
			case 'disconnected':
				return `Signed Mila out of the Microsoft mailbox of ${profile}`;
		}
		return `Changed ${profile}`;
	}

	const icons = {
		sign_in: LogIn,
		invite_accepted: UserPlus,
		passkey_added: KeyRound,
		webhook_changed: KeyRound,
		passkey_removed: KeyRound,
		session_revoked: LogOut,
		admin_granted: ShieldCheck,
		admin_revoked: ShieldCheck,
		token_made: KeyRound,
		token_revoked: KeyRound,
		app_connected: KeyRound,
		email_address_made: Mail,
		email_address_removed: Mail,
		email_sender_added: Mail,
		email_changed: Mail,
		authenticator_added: ShieldCheck,
		authenticator_removed: ShieldCheck,
		security_key_added: KeyRound,
		security_key_removed: KeyRound,
		recovery_codes_made: ShieldCheck,
		recovery_code_used: ShieldCheck,
		second_step_reset: ShieldCheck,
		reset_second_step_of: ShieldCheck,
		second_step_rule: ShieldCheck,
		app_code_paused: ShieldCheck,
		app_code_wrong_before: ShieldCheck,
		org_sign_in_changed: ShieldCheck,
		org_linked: ShieldCheck,
		org_sign_in_refused: ShieldCheck,
		org_unlinked: ShieldCheck,
		unlinked_org_of: ShieldCheck,
		token_reach_changed: KeyRound,
		bot_made: BotIcon,
		bot_deleted: BotIcon,
		bot_token_made: KeyRound,
		bot_token_revoked: KeyRound,
		bot_token_reach_changed: KeyRound,
		bot_received: BotIcon,
		bot_given_away: BotIcon,
		bot_converted: BotIcon,
		made_bot_of: BotIcon,
		bot_tokens_ended: KeyRound,
		email_server_changed: Mail
	};

	function when(at: string): string {
		const d = new Date(at);
		return `${formatDate(d, { weekday: 'short' })}, ${formatClock(d)}`;
	}
</script>

{#if events.length}
	<ul class="log" aria-label="Recent activity">
		{#each events as e (e.id)}
			{@const Icon = icons[e.kind] ?? LogIn}
			<li>
				<Icon size={16} aria-hidden="true" />
				<span class="grow">
					{says(e)}
					{#if e.newDevice}<span class="badge">New device</span>{/if}
					<span class="sub">
						<time datetime={e.createdAt}>{when(e.createdAt)}</time>
						{#if e.userAgent}· {deviceName(e.userAgent)}{/if}
						{#if e.ip}· {e.ip}{/if}
					</span>
				</span>
			</li>
		{/each}
	</ul>
	{#if more}
		<div>
			<Button title="Show older activity" size="sm" onclick={() => onmore?.()} disabled={busy}
				>Show older</Button
			>
		</div>
	{/if}
{:else}
	<p class="empty">Nothing yet.</p>
{/if}

<style>
	.log {
		margin: 0;
		padding: 0;
		list-style: none;
		border: var(--border-width) solid var(--border);
		border-radius: var(--radius-lg);
	}
	li {
		display: flex;
		align-items: flex-start;
		gap: var(--space-3);
		min-height: var(--row-height);
		padding: var(--pad-y) var(--space-4);
	}
	li :global(svg) {
		flex: none;
		margin-top: 2px;
		color: var(--text-secondary);
	}
	li + li {
		padding-top: calc(var(--pad-y) + 1px - var(--border-width));
		border-top: var(--border-width) solid var(--border);
	}
	.grow {
		flex: 1;
		min-width: 0;
		overflow-wrap: anywhere;
	}
	.sub {
		display: block;
		font-size: var(--text-xs);
		color: var(--text-secondary);
	}
	.badge {
		margin-left: var(--space-1);
		padding: 1px var(--space-2);
		border-radius: var(--radius-full);
		background: var(--accent-soft);
		font-size: var(--text-xs);
		font-weight: 600;
	}
	.empty {
		font-size: var(--text-sm);
		color: var(--text-secondary);
	}
</style>
