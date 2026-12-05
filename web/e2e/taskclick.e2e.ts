import { expect, test, type Locator, type Page } from '@playwright/test';
import { apiCall, OWNER } from './helpers';

// Clicking the task whose panel is open closes it; another opens instead.
test.use({ storageState: OWNER });

const day = (n: number) => {
	const d = new Date();
	d.setDate(d.getDate() + n);
	return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
};

/** A workspace of its own with a project of two dated tasks. */
async function seed(page: Page) {
	await page.goto('/healthz');
	const ws: string = (await apiCall(page, 'POST', '/workspaces', { name: `Clicks ${Date.now()}` }))
		.body.id;
	const make = async (entity: string, body: unknown) => {
		const res = await apiCall(page, 'POST', `/workspaces/${ws}/${entity}`, body);
		expect(res.status, `${entity} ${JSON.stringify(res.body)}`).toBe(201);
		return res.body.id as string;
	};
	const project = await make('projects', { name: 'Shed' });
	const todo = await make('statuses', {
		project_id: project,
		name: 'To do',
		category: 'todo',
		sort_key: 'a0'
	});
	await make('statuses', { project_id: project, name: 'Done', category: 'done', sort_key: 'a1' });
	const task = (title: string, start: number, due: number, sort_key: string) =>
		make('tasks', {
			project_id: project,
			status_id: todo,
			title,
			start_date: day(start),
			due_date: day(due),
			sort_key
		});
	const roof = await task('Felt the roof', 0, 4, 'a0');
	const door = await task('Hang the door', 1, 6, 'a1');
	return { ws, project, ids: { roof, door } };
}

const detail = (page: Page) => page.getByRole('complementary', { name: 'Task details' });

/** Opens one, then another, then closes that one by clicking it again; a double click stays open. */
async function toggles(
	page: Page,
	first: Locator,
	second: Locator,
	ids: { roof: string; door: string }
) {
	await first.click();
	await expect(page).toHaveURL(new RegExp(`task=${ids.roof}`));
	await expect(detail(page).getByLabel('Task title')).toHaveValue('Felt the roof');
	await second.click();
	await expect(page).toHaveURL(new RegExp(`task=${ids.door}`));
	await expect(detail(page).getByLabel('Task title')).toHaveValue('Hang the door');
	// Past a double click's time, the same one again closes it.
	await page.waitForTimeout(400);
	await second.click();
	await expect(page).not.toHaveURL(/task=/);
	await expect(detail(page)).toHaveCount(0);

	// A double click opens and stays open, whether it was closed or open.
	await first.dblclick();
	await expect(page).toHaveURL(new RegExp(`task=${ids.roof}`));
	await page.waitForTimeout(500);
	await expect(page).toHaveURL(new RegExp(`task=${ids.roof}`));
	await first.dblclick();
	await page.waitForTimeout(500);
	await expect(page).toHaveURL(new RegExp(`task=${ids.roof}`));
	await expect(detail(page).getByLabel('Task title')).toHaveValue('Felt the roof');
	await page.waitForTimeout(400);
	await first.click();
	await expect(page).not.toHaveURL(/task=/);
}

test.describe('clicking an open task closes it', () => {
	test.skip(({ isMobile }) => isMobile, "a phone's task sheet covers the list");

	test('in a list, where Ctrl still selects', async ({ page }) => {
		const { ws, project, ids } = await seed(page);
		await page.goto(`/projects/${project}?ws=${ws}`);
		const list = page.getByRole('list', { name: 'Tasks' });
		const roof = list.getByRole('button', { name: 'Felt the roof', exact: true });
		const door = list.getByRole('button', { name: 'Hang the door', exact: true });
		await toggles(page, roof, door, ids);
		// The title keeps focus once the panel closes, as Escape leaves it.
		await expect(roof).toBeFocused();
		await door.click({ modifiers: ['ControlOrMeta'] });
		await expect(page.getByRole('toolbar', { name: /selected$/ })).toHaveAccessibleName(
			'1 task selected'
		);
		await expect(page).not.toHaveURL(/task=/);
	});

	test('on a board', async ({ page }) => {
		const { ws, project, ids } = await seed(page);
		await page.goto(`/projects/${project}?ws=${ws}&view=board`);
		const board = page.getByRole('group', { name: 'Board' });
		await toggles(
			page,
			board.locator(`[data-card="${ids.roof}"]`),
			board.locator(`[data-card="${ids.door}"]`),
			ids
		);
	});

	test('in a table', async ({ page }) => {
		const { ws, project, ids } = await seed(page);
		await page.goto(`/projects/${project}?ws=${ws}&view=table`);
		const grid = page.getByRole('treegrid', { name: 'Tasks' });
		await toggles(
			page,
			grid.getByRole('button', { name: 'Felt the roof', exact: true }),
			grid.getByRole('button', { name: 'Hang the door', exact: true }),
			ids
		);
	});

	test('on a timeline', async ({ page }) => {
		const { ws, project, ids } = await seed(page);
		await page.goto(`/projects/${project}?ws=${ws}&view=timeline`);
		await toggles(
			page,
			page.locator(`[data-bar="${ids.roof}"]`),
			page.locator(`[data-bar="${ids.door}"]`),
			ids
		);
	});
});
