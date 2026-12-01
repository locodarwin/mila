// Signing in by email link, and setting up an authenticator app, for the
// second step's browser tests.
import { expect, type BrowserContext, type Page } from '@playwright/test';
import { readFileSync, readdirSync } from 'node:fs';
import { join } from 'node:path';
import { DATA } from '../helpers';
import { appCode } from './totp';

/** The newest sign-in or invite link sent to an address, or '' if none. */
function newestLink(to: string): string {
	const dir = join(DATA, 'mail');
	let files: string[];
	try {
		files = readdirSync(dir).filter((f) => f.endsWith('.eml'));
	} catch {
		return '';
	}
	for (const f of files.sort().reverse()) {
		const text = readFileSync(join(dir, f), 'utf8');
		const found = text.match(/https?:\/\/\S+token=[\w-]+/)?.[0];
		if (text.includes(`To: ${to}\r\n`) && found) return found;
	}
	return '';
}

/** Asks for a sign-in link in a page of the context, and opens it there. */
export async function emailLink(context: BrowserContext, email: string): Promise<Page> {
	const before = newestLink(email);
	const page = await context.newPage();
	await page.goto('/login');
	await page.getByLabel('Email').fill(email);
	await page.getByRole('button', { name: 'Email me a sign-in link' }).click();
	await expect(page.getByRole('heading', { name: 'Check your email' })).toBeVisible();
	await expect
		.poll(() => newestLink(email), { message: `a new link to ${email}` })
		.not.toBe(before);
	await page.goto(newestLink(email));
	return page;
}

/** Adds an authenticator app in Settings, Security; its key and the recovery codes shown. */
export async function addApp(page: Page, name: string) {
	await page.goto('/settings/security');
	await page.getByRole('button', { name: 'Add an authenticator app' }).click();
	const dialog = page.getByRole('dialog', { name: 'Add an authenticator app' });
	await expect(
		dialog.getByRole('img', { name: 'QR code for your authenticator app' })
	).toBeVisible();
	const secret = (await dialog.locator('.secret').textContent())!.trim();
	await dialog.getByLabel('Code from the app').fill(appCode(secret));
	await dialog.getByLabel('Name it (optional)').fill(name);
	await dialog.getByRole('button', { name: 'Turn it on' }).click();
	const saved = page.getByRole('dialog', { name: 'Save your recovery codes' });
	await expect(saved).toBeVisible();
	const codes = await saved
		.getByRole('list', { name: 'Recovery codes' })
		.locator('code')
		.allTextContents();
	expect(codes).toHaveLength(10);
	await expect(saved.getByRole('button', { name: 'Done' })).toBeDisabled();
	await saved.getByText("I've saved them").click();
	await saved.getByRole('button', { name: 'Done' }).click();
	await expect(saved).toBeHidden();
	return { secret, codes };
}

/** What the page asked of `navigator.credentials`: each call's kind, hints, attachment and credentials allowed. */
export type WebAuthnCall = {
	kind: 'create' | 'get';
	hints?: string[];
	attachment?: string;
	residentKey?: string;
	userVerification?: string;
	allowed?: number;
};

/**
 * Notes, in the tab's session storage (so it lasts from page to page), what
 * every page of the context passes to `navigator.credentials.create` and
 * `get`: the options as they reach the browser, after the app's conversion.
 */
export async function recordWebAuthn(context: BrowserContext) {
	await context.addInitScript(() => {
		type Options = {
			publicKey?: {
				hints?: string[];
				authenticatorSelection?: {
					authenticatorAttachment?: string;
					residentKey?: string;
					userVerification?: string;
				};
				userVerification?: string;
				allowCredentials?: unknown[];
			};
		};
		const creds = navigator.credentials;
		if (!creds) return;
		const note = (call: object) => {
			const calls = JSON.parse(sessionStorage.getItem('webauthn-calls') ?? '[]');
			calls.push(call);
			sessionStorage.setItem('webauthn-calls', JSON.stringify(calls));
		};
		const create = creds.create.bind(creds);
		const get = creds.get.bind(creds);
		creds.create = (o?: CredentialCreationOptions) => {
			const pk = (o as Options | undefined)?.publicKey;
			note({
				kind: 'create',
				hints: pk?.hints,
				attachment: pk?.authenticatorSelection?.authenticatorAttachment,
				residentKey: pk?.authenticatorSelection?.residentKey,
				userVerification: pk?.authenticatorSelection?.userVerification
			});
			return create(o);
		};
		creds.get = (o?: CredentialRequestOptions) => {
			const pk = (o as Options | undefined)?.publicKey;
			if (pk)
				note({
					kind: 'get',
					hints: pk.hints,
					userVerification: pk.userVerification,
					allowed: pk.allowCredentials?.length ?? 0
				});
			return get(o);
		};
	});
}

/** The calls `recordWebAuthn` noted in this page's tab, oldest first. */
export async function webauthnCalls(page: Page): Promise<WebAuthnCall[]> {
	return page.evaluate(() => JSON.parse(sessionStorage.getItem('webauthn-calls') ?? '[]'));
}
