import { expect, test, type Page } from '@playwright/test';
import { EDITOR } from '../playwright.config';
import { apiCall, newPerson, OWNER, SIGNED_OUT } from './helpers';

// Settings, Admin, Editing, and Edit on a Word file, in whichever editor
// mode the server runs (MILA_E2E_EDITOR): none, WordCraft and GridCraft
// (stand-ins, e2e/fixtures/craft), or Collabora (its stand-in). Collabora's
// own editing is office.e2e.ts. The page is the shared owner's, an admin.

test.use({ storageState: OWNER });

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

test.describe('with no editor', () => {
	test.skip(EDITOR !== 'none', 'the server has an editor (MILA_E2E_EDITOR)');

	test('Editing says none and which to choose, and Word files have no Edit', async ({
		page,
		browser
	}) => {
		await page.goto('/settings/admin/editing');
		await expect(page.getByRole('link', { name: 'Editing' })).toHaveAttribute(
			'aria-current',
			'page'
		);
		await expect(page.getByText("This Mila's editor:")).toContainText('None');
		await expect(page.getByRole('heading', { name: 'Which to choose' })).toBeVisible();
		await expect(
			page.getByRole('link', { name: 'Editing Word and Excel files in the self-hosting guide' })
		).toHaveAttribute('href', /self-hosting\.md#editing-word-and-excel-files-optional$/);
		await expect(page.locator('#editing-lines-wordcraft')).toContainText('MILA_EDITOR=wordcraft');
		await expect(page.locator('#editing-lines-collabora')).toContainText('MILA_EDITOR=collabora');
		await expect(page.locator('#editing-lines-none')).toHaveCount(0);

		// The editors' routes refuse, and no Edit shows.
		const { page: olive, workspace } = await newPerson(
			() => browser.newContext(SIGNED_OUT),
			'Olive'
		);
		const id = await put(olive, workspace.id, 'Plan.docx', 'PK not really a document');
		const instance = await apiCall(olive, 'GET', '/instance');
		expect(instance.body.office).toBeUndefined();
		expect(
			(await apiCall(olive, 'POST', `/workspaces/${workspace.id}/files/${id}/office`, {})).status
		).toBe(404);
		expect((await olive.request.get(`/wopi/files/${id}?access_token=x`)).status()).toBe(404);
		expect(await (await olive.request.get('/relay.html')).text()).not.toContain('mila-origin');
		await olive.goto(`/files?ws=${workspace.id}&file=${id}`);
		await expect(olive.getByRole('heading', { name: 'Plan.docx' })).toBeVisible();
		// Once the page has asked the server what it offers.
		await olive.waitForLoadState('networkidle');
		await expect(olive.getByRole('button', { name: 'Edit', exact: true })).toHaveCount(0);
	});
});

test.describe('with WordCraft and GridCraft', () => {
	test.skip(EDITOR !== 'wordcraft', 'WordCraft is not the editor (MILA_E2E_EDITOR)');

	test('Editing shows the versions, installs, and checks the address', async ({ page }) => {
		await page.goto('/settings/admin/editing');
		await expect(page.getByText("This Mila's editor:")).toContainText('WordCraft and GridCraft');
		await expect(page.getByText('Worked out from', { exact: false })).toHaveCount(0);
		const table = page.getByRole('table');
		await expect(table.getByRole('row', { name: /WordCraft/ })).toContainText(
			/0\.0\.1, update to \d/
		);
		await expect(table.getByRole('row', { name: /GridCraft/ })).toContainText(
			/0\.0\.1, update to \d/
		);
		// On this computer's own address: no warning about plain HTTP.
		await expect(page.getByText('The editors are on plain HTTP')).toHaveCount(0);

		// Check asks from the server: the address answers, the versions are behind.
		await page.getByRole('button', { name: 'Check' }).click();
		const found = page.getByRole('list', { name: 'What the check found' });
		await expect(found).toContainText("The editors' address, http://127.0.0.1:");
		await expect(found).toContainText('answers from this server');
		await expect(found).toContainText(
			'WordCraft 0.0.1 is installed, and this Mila was tested with'
		);

		// Install, here answered by the page itself: GitHub is not for tests.
		let polls = 0;
		await page.route('**/api/v1/admin/editing/install', (route) =>
			route.fulfill({
				status: 202,
				json: { state: 'running', message: 'Starting', started_at: new Date().toISOString() }
			})
		);
		await page.route('**/api/v1/admin/editing', async (route) => {
			const res = await route.fetch();
			const body = await res.json();
			polls += 1;
			body.wordcraft.install =
				polls < 3
					? { state: 'running', message: 'Downloading WordCraft 0.21.0: 12 of 41 MB' }
					: {
							state: 'failed',
							message: "Mila couldn't download the editors from GitHub: no route to host."
						};
			await route.fulfill({ response: res, json: body });
		});
		await page.getByRole('button', { name: 'Update' }).click();
		await expect(
			page.getByRole('status').filter({ hasText: 'Downloading WordCraft' })
		).toBeVisible();
		await expect(
			page.getByRole('region', { name: 'WordCraft and GridCraft' }).getByRole('alert')
		).toContainText("couldn't download the editors from GitHub");
	});

	test('Edit checks out, saves a version through the relay, and Done checks in', async ({
		browser
	}) => {
		const { page, workspace } = await newPerson(() => browser.newContext(SIGNED_OUT), 'Wren');
		const ws = workspace.id;
		const id = await put(page, ws, 'Plan.docx', 'PK not really a document');
		const instance = await apiCall(page, 'GET', '/instance');
		expect(instance.body.office).toMatchObject({
			editor: 'wordcraft',
			apps: { wordcraft: '0.0.1' }
		});

		await page.goto(`/files?ws=${ws}&file=${id}`);
		await expect(page.getByRole('heading', { name: 'Plan.docx' })).toBeVisible();
		await page.getByRole('button', { name: 'Edit', exact: true }).click();
		const holder = async () =>
			(await apiCall(page, 'GET', `/workspaces/${ws}/files/${id}`)).body.checked_out_by ?? null;
		await expect.poll(holder).not.toBeNull();
		const editor = page
			.frameLocator('iframe[title="WordCraft, editing Plan.docx"]')
			.frameLocator('iframe');
		await expect(editor.locator('#name')).toHaveText('Plan.docx');
		await expect(editor.locator('#size')).toHaveText('24');

		await editor.getByRole('button', { name: 'Save', exact: true }).click();
		await expect(page.getByText('Saved Plan.docx as a new version')).toBeVisible();
		await expect(page.getByText('version 2')).toBeVisible();

		await page.getByRole('button', { name: 'Done' }).click();
		await expect(page.getByRole('button', { name: 'Edit', exact: true })).toBeVisible();
		await expect.poll(holder).toBeNull();
	});
});

test.describe('with Collabora', () => {
	test.skip(EDITOR !== 'collabora', 'Collabora is not the editor (MILA_E2E_EDITOR)');

	test('Editing shows its address, and Test reads its discovery', async ({ page }) => {
		await page.goto('/settings/admin/editing');
		await expect(page.getByText("This Mila's editor:")).toContainText('Collabora Online');
		await expect(page.getByText('Chosen by MILA_EDITOR.')).toBeVisible();
		await expect(page.locator('#editing-lines-wordcraft')).toContainText('MILA_EDITOR=wordcraft');
		await page.getByRole('button', { name: 'Test' }).click();
		const found = page.getByRole('list', { name: 'What the check found' });
		await expect(found).toContainText('Collabora answers at http://127.0.0.1:');
		await expect(found).toContainText('It edits Word and Excel files.');
		await expect(found).toContainText('It publishes no proof key');
	});
});
