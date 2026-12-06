import { readFileSync } from 'node:fs';
import { expect, test } from '@playwright/test';
import { axe } from './axe';
import { apiCall, emailTo, newPerson, serverSignIn, SIGNED_OUT } from './helpers';

// Settings, Admin, Email: profiles of the servers Mila sends email through
// and the mailboxes email to task reads. This server's own settings write
// email to a folder, so a profile may too, and the one chosen here writes to
// the same folder: other tests reading their email meanwhile still find it.
test.skip(({ isMobile }) => isMobile, 'the phone sees the same page; phone.e2e.ts measures it');

test('an admin adds a sending profile, checks it, tries it, uses it, and moves it to another Mila', async ({
	browser
}) => {
	// Every change here needs a sign-in from the last ten minutes, which the
	// owner's session, made when the run began, may not be.
	const context = await browser.newContext(SIGNED_OUT);
	const page = await serverSignIn(context, 'owner@example.com');
	const name = `Folder ${Date.now().toString(36)}`;

	await page.goto('/settings/admin');
	await page
		.getByRole('navigation', { name: 'Admin' })
		.getByRole('link', { name: 'Email' })
		.click();
	const sending = page.getByRole('list', { name: 'Sending profiles' });
	const server = sending.getByRole('listitem').filter({ hasText: 'Server settings' });
	await expect(server).toContainText("The server's own folder, for tests");
	await expect(page.getByRole('list', { name: 'Receiving profiles' })).toContainText(
		'addresses like mila+{token}@example.test'
	);
	await page.waitForLoadState('networkidle');
	await axe(page);

	// Add one. Cancel goes back to the button that opened the form.
	const add = page.getByRole('button', { name: 'Add a sending profile' });
	await add.click();
	const form = page.getByRole('form', { name: 'A new sending profile' });
	await form.getByRole('button', { name: 'Cancel' }).click();
	await expect(form).toHaveCount(0);
	await expect(add).toBeFocused();
	await add.press('Enter');
	await form.getByLabel('Profile name').fill(name);
	await form.getByLabel('Send through').selectOption('files');
	await form.getByLabel('From').fill('Mila profile <profile@example.test>');
	await axe(page);
	await form.getByRole('button', { name: 'Add' }).click();
	await expect(page.getByText(`Added ${name}`)).toBeVisible();
	const row = sending.getByRole('listitem').filter({ hasText: name });
	await expect(row).toContainText('from Mila profile <profile@example.test>');
	// Focus goes to the profile just added.
	await expect(row).toBeFocused();

	// Check it, and send a test through it: focus stays on the button while it works.
	const checkIt = row.getByRole('button', { name: `Check ${name}` });
	await checkIt.press('Enter');
	await expect(row.getByRole('status')).toContainText('It works: written to files');
	await expect(checkIt).toBeFocused();
	const testIt = row.getByRole('button', { name: `Send a test email through ${name}` });
	await testIt.press('Enter');
	await expect(row.getByRole('status')).toContainText('Sent a test email to owner@example.com');
	await expect(testIt).toBeFocused();
	const sent = await emailTo('owner@example.com', /^Mila: a test email$/, name);
	expect(sent).toContain('From: Mila profile <profile@example.test>');

	// Use it, at once, and go back to the server's settings.
	// The Use button goes, and focus goes to the row now in use.
	await row.getByRole('button', { name: `Use ${name}` }).press('Enter');
	await expect(page.getByText(`${name} is in use`)).toBeVisible();
	await expect(row).toBeFocused();
	await server.getByRole('button', { name: 'Use Server settings' }).click();
	await expect(page.getByText('Server settings is in use')).toBeVisible();
	await expect(server).toBeFocused();

	// Export it: the file holds no password, and says what it is.
	const [download] = await Promise.all([
		page.waitForEvent('download'),
		row.getByRole('button', { name: `Export ${name}` }).click()
	]);
	const file = readFileSync(await download.path(), 'utf8');
	const exported = JSON.parse(file);
	expect(exported.kind).toBe('mila-email-servers');
	expect(exported.version).toBe(1);
	expect(exported.servers).toEqual([
		{
			kind: 'sending',
			name,
			settings: { transport: 'files', from: 'Mila profile <profile@example.test>' }
		}
	]);
	expect(file.toLowerCase()).not.toContain('password');

	// Import it back: it comes in beside the one here, never over it.
	await page.getByLabel('Import profiles from a file').setInputFiles({
		name: 'profiles.json',
		mimeType: 'application/json',
		buffer: Buffer.from(file)
	});
	await expect(page.getByText('Imported 1 profile')).toBeVisible();
	const copy = sending.getByRole('listitem').filter({ hasText: `${name} (2)` });
	await expect(copy).toBeVisible();
	// A file that isn't an export is refused, and says so.
	await page.getByLabel('Import profiles from a file').setInputFiles({
		name: 'other.json',
		mimeType: 'application/json',
		buffer: Buffer.from('{"something":"else"}')
	});
	await expect(page.getByText("This file isn't an export of email server profiles")).toBeVisible();

	// Delete both, each asking first.
	for (const n of [`${name} (2)`, name]) {
		const r = sending.getByRole('listitem').filter({ hasText: n }).first();
		await r.getByRole('button', { name: `Delete ${n}` }).click();
		await r
			.getByRole('group', { name: `Delete ${n}` })
			.getByRole('button', { name: 'Delete' })
			.click();
		await expect(page.getByText(`Deleted ${n}`, { exact: true })).toBeVisible();
	}
	await expect(sending.getByRole('listitem').filter({ hasText: name })).toHaveCount(0);

	// It all went in the security log.
	await page.goto('/settings/security');
	await expect(page.getByText(`Added the sending email server profile ${name}`)).toBeVisible();
	await expect(page.getByText(`Put the sending email server profile ${name} in use`)).toBeVisible();
	await context.close();
});

test('a receiving profile needs its password after an import, and the form keeps one saved', async ({
	browser
}) => {
	const context = await browser.newContext(SIGNED_OUT);
	const page = await serverSignIn(context, 'owner@example.com');
	const name = `Mailbox ${Date.now().toString(36)}`;
	await page.goto('/settings/admin/email');
	const receiving = page.getByRole('list', { name: 'Receiving profiles' });

	await page.getByRole('button', { name: 'Add a receiving profile' }).click();
	const form = page.getByRole('form', { name: 'A new receiving profile' });
	await form.getByLabel('Profile name').fill(name);
	await form.getByLabel('Host').fill('imap.example.test');
	await form.getByLabel('User name').fill('tasks@example.test');
	await form.getByLabel('Password', { exact: true }).fill('a-secret-password');
	await form.getByLabel('Addresses look like').fill('tasks+{token}@example.test');
	await form.getByRole('button', { name: 'Add' }).click();
	const row = receiving.getByRole('listitem').filter({ hasText: name });
	await expect(row).toContainText('imap.example.test:993, TLS');

	// Its password is kept, never shown, and kept again when left empty.
	const changeIt = row.getByRole('button', { name: `Change ${name}` });
	await changeIt.click();
	const change = page.getByRole('form', { name: `Change ${name}` });
	await expect(change.getByLabel('Password', { exact: true })).toHaveValue('');
	await expect(change.getByLabel('Password', { exact: true })).toHaveAttribute(
		'placeholder',
		'Saved; leave empty to keep it'
	);
	await change.getByLabel('Check every (seconds)').fill('120');
	await change.getByRole('button', { name: 'Save' }).click();
	await expect(page.getByText(`Saved ${name}`)).toBeVisible();
	// Back to the button that opened the form.
	await expect(change).toHaveCount(0);
	await expect(changeIt).toBeFocused();
	await expect(row.getByText('Needs a password')).toHaveCount(0);

	// An imported copy has no password, so it can't be used yet.
	const list = (await apiCall(page, 'GET', '/admin/email-servers')).body;
	const id = list.receiving.find((p: { name: string }) => p.name === name).id;
	const exported = await apiCall(page, 'GET', `/admin/email-servers/export?id=${id}`);
	expect(JSON.stringify(exported.body)).not.toContain('a-secret-password');
	await page.getByLabel('Import profiles from a file').setInputFiles({
		name: 'profiles.json',
		mimeType: 'application/json',
		buffer: Buffer.from(JSON.stringify(exported.body))
	});
	await expect(page.getByText('One needs a password or sign-in before use')).toBeVisible();
	const copy = receiving.getByRole('listitem').filter({ hasText: `${name} (2)` });
	await expect(copy.getByText('Needs a password')).toBeVisible();
	await expect(copy.getByRole('button', { name: `Use ${name} (2)` })).toBeDisabled();
	await page.waitForLoadState('networkidle');
	await axe(page);

	for (const n of [`${name} (2)`, name]) {
		const r = receiving.getByRole('listitem').filter({ hasText: n }).first();
		await r.getByRole('button', { name: `Delete ${n}` }).click();
		await r
			.getByRole('group', { name: `Delete ${n}` })
			.getByRole('button', { name: 'Delete' })
			.click();
		await expect(page.getByText(`Deleted ${n}`, { exact: true })).toBeVisible();
	}
	await context.close();
});

test('someone else has no Email tab, and the API refuses them', async ({ browser }) => {
	const { page, context } = await newPerson(() => browser.newContext(SIGNED_OUT), 'Nomail');
	for (const [method, path] of [
		['GET', '/admin/email-servers'],
		['POST', '/admin/email-servers'],
		['PUT', '/admin/email-servers/in-use'],
		['GET', '/admin/email-servers/export']
	]) {
		expect((await apiCall(page, method, path, method === 'GET' ? undefined : {})).status).toBe(403);
	}
	await page.goto('/settings/admin/email');
	await expect(page.getByText('Only an admin of this Mila can see this page.')).toBeVisible();
	await context.close();
});
