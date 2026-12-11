import { expect, test, type Page } from '@playwright/test';
import * as Y from 'yjs';
import { apiCall, newMember, OWNER, SIGNED_OUT } from './helpers';

test.use({ storageState: OWNER });

/** A workspace of its own with a project and one task; the task's page. */
async function seed(page: Page) {
	await page.goto('/');
	const ws: string = (await apiCall(page, 'POST', '/workspaces', { name: `Notes ${Date.now()}` }))
		.body.id;
	const make = async (entity: string, body: unknown) => {
		const res = await apiCall(page, 'POST', `/workspaces/${ws}/${entity}`, body);
		expect(res.status, JSON.stringify(res.body)).toBe(201);
		return res.body.id as string;
	};
	const project = await make('projects', { name: 'Garden' });
	const status = await make('statuses', { project_id: project, name: 'To do', category: 'todo' });
	const task = await make('tasks', { project_id: project, status_id: status, title: 'Beds' });
	return { ws, task, url: `/projects/${project}?ws=${ws}&task=${task}` };
}

const notes = (page: Page) =>
	page.getByRole('complementary', { name: 'Task details' }).getByLabel('Notes', { exact: true });

async function typeAtEnd(page: Page, text: string) {
	await notes(page).click();
	await page.keyboard.press('Control+End');
	await page.keyboard.type(text);
}

test.describe('live notes', () => {
	test.skip(({ isMobile }) => isMobile, 'two windows side by side are a desktop thing');

	test('merge what two windows type, even offline', async ({ page, browser }) => {
		const { ws, task, url } = await seed(page);
		await page.goto(url);
		const other = await browser.newContext({ storageState: OWNER });
		const phone = await other.newPage();
		await phone.goto(url);
		await expect(notes(phone)).toBeVisible();

		// What one window types shows in the other.
		await typeAtEnd(page, 'Buy cedar boards.');
		await expect(notes(phone)).toContainText('Buy cedar boards.');

		// Both type while one is offline: both edits stay.
		await other.setOffline(true);
		await typeAtEnd(phone, ' Phone, offline.');
		await notes(page).click();
		await page.keyboard.press('Control+Home');
		await page.keyboard.type('Laptop: ');
		await expect(notes(page)).toContainText('Laptop: Buy cedar boards.');
		await other.setOffline(false);
		for (const p of [page, phone])
			await expect(notes(p)).toContainText('Laptop: Buy cedar boards. Phone, offline.');

		// The server renders the notes as Markdown for everything else.
		await expect
			.poll(async () => (await apiCall(page, 'GET', `/workspaces/${ws}/tasks/${task}`)).body.notes)
			.toBe('Laptop: Buy cedar boards. Phone, offline.');

		// A write through the API reaches the open editors.
		const put = await apiCall(page, 'PATCH', `/workspaces/${ws}/tasks/${task}`, {
			notes: 'Rewritten **by the API**.'
		});
		expect(put.status).toBe(200);
		for (const p of [page, phone]) await expect(notes(p)).toContainText('Rewritten by the API.');
		await expect(notes(page).locator('strong')).toHaveText('by the API');

		// And all of it is still there after a reload.
		await phone.reload();
		await expect(notes(phone)).toContainText('Rewritten by the API.');
		await other.close();
	});

	test('keep one history entry for an editing session', async ({ page }) => {
		const { url } = await seed(page);
		await page.goto(url);
		await typeAtEnd(page, 'First thought.');
		await page.waitForTimeout(800);
		await typeAtEnd(page, ' Second thought.');
		await page.waitForTimeout(800);
		const detail = page.getByRole('complementary', { name: 'Task details' });
		await detail.getByRole('button', { name: 'Show history' }).click();
		const history = detail.getByRole('list', { name: 'History' });
		await expect(history).toContainText('created this task');
		await expect(history.getByRole('listitem').filter({ hasText: 'the notes' })).toHaveCount(1);
	});

	test("undo in the notes takes back typing, not the app's last edit", async ({ page }) => {
		const { url } = await seed(page);
		await page.goto(url);
		await typeAtEnd(page, 'Keep this.');
		await page.waitForTimeout(800);
		await page.keyboard.type(' Not this.');
		await page.keyboard.press('Control+z');
		await expect(notes(page)).toHaveText('Keep this.');
	});
});

test('show who else has the notes open, and where they type', async ({
	page,
	browser,
	isMobile
}) => {
	test.skip(isMobile, 'two people side by side are a desktop thing');
	const {
		context,
		page: pia,
		workspace
	} = await newMember(page, () => browser.newContext(SIGNED_OUT), 'Pia');
	const make = async (entity: string, body: unknown) =>
		(await apiCall(page, 'POST', `/workspaces/${workspace.id}/${entity}`, body)).body.id as string;
	const project = await make('projects', { name: 'Shared' });
	const status = await make('statuses', { project_id: project, name: 'To do', category: 'todo' });
	const task = await make('tasks', { project_id: project, status_id: status, title: 'Plan' });
	const url = `/projects/${project}?ws=${workspace.id}&task=${task}`;
	const me = (await apiCall(page, 'GET', '/me')).body.name as string;

	await page.goto(url);
	await pia.goto(url);
	const panel = (p: Page) => p.getByRole('complementary', { name: 'Task details' });
	await expect(panel(pia).getByText(`${me} is here`)).toBeVisible();
	await expect(panel(page).getByText('Pia is here')).toBeVisible();

	// Pia's cursor shows in the notes with her name.
	await typeAtEnd(pia, 'Pia was here.');
	await expect(notes(page)).toContainText('Pia was here.');
	await expect(panel(page).locator('.peer-name')).toHaveText('Pia');

	// When she closes the task, she is gone.
	await pia.goto(`/projects/${project}?ws=${workspace.id}`);
	await expect(panel(page).getByText('Pia is here')).toHaveCount(0);
	await expect(panel(page).locator('.peer-name')).toHaveCount(0);
	await context.close();
});

/**
 * A row of a task's notes holding a paragraph of as many empty attributes:
 * that many parts and one, which nothing shows and no merge takes away.
 */
function heavyRow(client: number, attributes: number): string {
	const doc = new Y.Doc();
	doc.clientID = client;
	const paragraph = new Y.XmlElement('paragraph');
	doc.getXmlFragment('default').insert(0, [paragraph]);
	for (let i = 0; i < attributes; i++) paragraph.setAttribute(`a${i}`, '');
	return Buffer.from(Y.encodeStateAsUpdate(doc)).toString('base64');
}

test('typing in notes too large to take more is taken back and can be copied', async ({
	page,
	context,
	isMobile
}) => {
	test.skip(isMobile, 'the same on a phone');
	await context.grantPermissions(['clipboard-read', 'clipboard-write']);
	const { ws, task, url } = await seed(page);
	await page.goto(url);
	await typeAtEnd(page, 'Buy cedar boards.');
	await expect
		.poll(async () => (await apiCall(page, 'GET', `/workspaces/${ws}/tasks/${task}`)).body.notes)
		.toBe('Buy cedar boards.');

	// Another device fills the notes to their bound with rows nothing shows,
	// smaller and smaller, until not even an empty paragraph fits.
	const push = (client: number, attributes: number) =>
		page.evaluate(
			async ([ws, task, data, client]) => {
				const res = await fetch(`/api/v1/workspaces/${ws}/sync/push`, {
					method: 'POST',
					headers: { 'Content-Type': 'application/json' },
					body: JSON.stringify({
						schema: 12,
						ops: [
							{
								opId: crypto.randomUUID(),
								entity: 'doc_update',
								id: crypto.randomUUID(),
								hlc: `${String(Date.now()).padStart(13, '0')}-0000-e2e${client}`,
								fields: { task_id: task, data, deleted_at: null }
							}
						]
					})
				});
				return (await res.json()).results[0] as { status: string; code?: string };
			},
			[ws, task, heavyRow(client, attributes), client] as const
		);
	let size = 90_000;
	let refused = 0;
	for (let client = 1; client < 100; client++) {
		const res = await push(client, size);
		if (res.status === 'applied') continue;
		expect(res.code).toBe('doc_full');
		refused++;
		if (size === 0) break;
		size = Math.floor(size / 2);
	}
	expect(size).toBe(0);
	expect(refused).toBeGreaterThan(1);

	// Typing here is refused, taken back, and offered to copy.
	await typeAtEnd(page, ' Cut them to length.');
	await expect(
		page.getByText(/^Your changes could not be saved\. This task's notes are too large/)
	).toBeVisible({ timeout: 15_000 });
	await page.getByRole('button', { name: 'Copy my changes' }).click();
	await expect
		.poll(() => page.evaluate(() => navigator.clipboard.readText()))
		.toContain('Buy cedar boards. Cut them to length.');
	await expect(notes(page)).toContainText('Buy cedar boards.');
	await expect(notes(page)).not.toContainText('Cut them to length.');
});

test('typing in a row the server refuses is taken back, can be copied, and typing goes on', async ({
	browser,
	isMobile
}) => {
	test.skip(isMobile, 'the same on a phone');
	// Pushes are answered here, so the service worker must not send them past.
	const context = await browser.newContext({ storageState: OWNER, serviceWorkers: 'block' });
	await context.grantPermissions(['clipboard-read', 'clipboard-write']);
	const page = await context.newPage();
	const { ws, task, url } = await seed(page);
	const saved = () =>
		expect.poll(
			async () => (await apiCall(page, 'GET', `/workspaces/${ws}/tasks/${task}`)).body.notes
		);
	await page.goto(url);
	await typeAtEnd(page, 'Buy cedar boards.');
	await saved().toBe('Buy cedar boards.');

	// The server refuses the next row of the notes for what it holds, as it
	// refuses one building on edits it never had.
	const PUSH = '**/api/v1/workspaces/*/sync/push';
	await context.route(PUSH, async (route) => {
		const { ops } = route.request().postDataJSON() as { ops: { opId: string; entity: string }[] };
		if (!ops.some((o) => o.entity === 'doc_update')) return route.continue();
		await route.fulfill({
			json: {
				seq: 0,
				results: ops.map((o) => ({
					opId: o.opId,
					status: 'rejected',
					code: 'doc_refused',
					message: 'This change builds on edits the server does not have, so it was not saved.'
				}))
			}
		});
	});
	await typeAtEnd(page, ' Cut them to length.');
	await expect(
		page.getByText(/^Your changes could not be saved\. This change builds on edits/)
	).toBeVisible({ timeout: 15_000 });
	await page.getByRole('button', { name: 'Copy my changes' }).click();
	await expect
		.poll(() => page.evaluate(() => navigator.clipboard.readText()))
		.toContain('Buy cedar boards. Cut them to length.');
	await expect(notes(page)).not.toContainText('Cut them to length.');
	await context.unroute(PUSH);

	// The notes are built again from their rows, so what is typed next
	// builds on what the server has, and is saved.
	await typeAtEnd(page, ' Sand them.');
	await saved().toBe('Buy cedar boards. Sand them.');
	await context.close();
});
