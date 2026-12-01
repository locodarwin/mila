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
