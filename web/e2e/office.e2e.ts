import { expect, test, type Page } from '@playwright/test';
import { COLLABORA, EDITOR } from '../playwright.config';
import { newPerson, SIGNED_OUT } from './helpers';

// Word and Excel files open in Collabora Online, here a stand-in for it on
// another origin (e2e/fixtures/collabora.mjs), which the test server names
// with --collabora-url.

test.skip(EDITOR !== 'collabora', 'Collabora is not the editor (MILA_E2E_EDITOR)');

async function put(page: Page, ws: string, name: string, data: string): Promise<string> {
	return page.evaluate(
		async ({ ws, name, data }) => {
			const form = new FormData();
			form.append('file', new Blob([data]), name);
			const res = await fetch(`/api/v1/workspaces/${ws}/file-uploads`, {
				method: 'POST',
				body: form
			});
			return (await res.json()).file.id as string;
		},
		{ ws, name, data }
	);
}

test('Edit opens the editor in a frame with its token, and its Close goes back to the file', async ({
	browser
}) => {
	const { page, context, workspace } = await newPerson(
		() => browser.newContext(SIGNED_OUT),
		'Olive'
	);
	const ws = workspace.id;
	const id = await put(page, ws, 'Plan.docx', 'PK not really a document');

	// The form posted into the frame goes to the editor, never through the address.
	const posted = page.waitForRequest(
		(r) => r.url().startsWith(COLLABORA + '/browser/') && r.method() === 'POST'
	);
	await page.goto(`/files?ws=${ws}&file=${id}`);
	await expect(page.getByRole('heading', { name: 'Plan.docx' })).toBeVisible();
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const request = await posted;
	const form = new URLSearchParams(request.postData() ?? '');
	expect(form.get('access_token')).toMatch(/^mw1\./);
	expect(Number(form.get('access_token_ttl'))).toBeGreaterThan(Date.now());
	expect(request.url()).not.toContain(form.get('access_token')!);
	expect(new URL(request.url()).searchParams.get('WOPISrc')).toMatch(/\/wopi\/files\/[0-9a-f-]+$/);

	// The editor read the file with that token, as Collabora does, and heard
	// back from the app once it said its frame was ready.
	const editor = page.frameLocator('iframe[title="Editing Plan.docx"]');
	await expect(editor.locator('#name')).toHaveText('Plan.docx');
	await expect(editor.locator('#user')).toHaveText('Olive');
	await expect(editor.locator('#write')).toHaveText('can write');
	await expect(editor.locator('#state')).toHaveText('host ready');
	await expect(page.getByRole('status').filter({ hasText: 'new version' })).toBeVisible();
	await expect(page.getByRole('button', { name: 'Done' })).toBeVisible();

	// A version saved meanwhile (the editor's own saves come in so) leaves it open.
	const saved = await page.evaluate(
		async ({ ws, id }) => {
			const form = new FormData();
			form.append('file', new Blob(['PK saved']), 'Plan.docx');
			const res = await fetch(`/api/v1/workspaces/${ws}/files/${id}/versions`, {
				method: 'POST',
				body: form
			});
			return res.status;
		},
		{ ws, id }
	);
	expect(saved).toBe(201);
	await expect(page.getByText(/version 2/)).toBeVisible();
	await expect(editor.locator('#state')).toHaveText('host ready');

	// The editor's own Close goes back to the file.
	await editor.getByRole('button', { name: 'Close' }).click();
	await expect(page.locator('iframe[title="Editing Plan.docx"]')).toHaveCount(0);
	await expect(page.getByRole('button', { name: 'Edit', exact: true })).toBeVisible();
	await expect(page.getByRole('heading', { name: 'Plan.docx' })).toBeVisible();

	// And so does Done, in Mila's own bar.
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await expect(editor.locator('#state')).toHaveText('host ready');
	await page.getByRole('button', { name: 'Done' }).click();
	await expect(page.locator('iframe[title="Editing Plan.docx"]')).toHaveCount(0);
	await context.close();
});

test('a file open in the editor is not checked out, and a checked-out file opens read only', async ({
	browser,
	isMobile
}) => {
	const { page, context, workspace } = await newPerson(() => browser.newContext(SIGNED_OUT), 'Pia');
	const ws = workspace.id;
	const id = await put(page, ws, 'Budget.xlsx', 'PK not really a workbook');
	const checkOut = () =>
		page.evaluate(
			async ({ ws, id }) => {
				const res = await fetch(`/api/v1/workspaces/${ws}/actions/check-out-file`, {
					method: 'POST',
					headers: { 'Content-Type': 'application/json' },
					body: JSON.stringify({ file: id })
				});
				return { status: res.status, body: await res.json() };
			},
			{ ws, id }
		);

	await page.goto(`/files?ws=${ws}&file=${id}`);
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const editor = page.frameLocator('iframe[title="Editing Budget.xlsx"]');
	await expect(editor.locator('#write')).toHaveText('can write');

	// Open in the editor: checking it out is refused, saying why.
	const refused = await checkOut();
	expect(refused.status).toBe(409);
	expect(refused.body.error).toBe('file_open_in_editor');
	expect(refused.body.message).toMatch(/^You have this file open in the Word and Excel editor/);

	// Done tells the server it closed; then it checks out.
	const closed = page.waitForRequest(
		(r) => r.method() === 'DELETE' && r.url().endsWith(`/files/${id}/office`)
	);
	await page.getByRole('button', { name: 'Done' }).click();
	await closed;
	expect((await checkOut()).status).toBe(200);
	await expect(page.getByText(/You have this checked out/).first()).toBeVisible();

	// Checked out, Edit becomes Open read only, and the editor can't write.
	await expect(page.getByRole('button', { name: 'Edit', exact: true })).toHaveCount(0);
	if (isMobile) {
		// A phone keeps it in the file's More.
		await page.getByRole('button', { name: 'More for this file' }).click();
		await page.getByRole('menuitem', { name: 'Open read only' }).click();
	} else await page.getByRole('button', { name: 'Open read only' }).click();
	await expect(editor.locator('#write')).toHaveText('read only');
	await expect(
		page.getByRole('status').filter({ hasText: 'it opens read only here' })
	).toBeVisible();
	await page.getByRole('button', { name: 'Done' }).click();
	await context.close();
});
