import { expect, test, type Page } from '@playwright/test';
import {
	apiCall,
	DATA_PAGES,
	newPerson,
	OWNER,
	pngBuffer,
	SIGNED_OUT,
	WORKSPACE_SETTINGS
} from './helpers';

test.use({ storageState: OWNER });
test.skip(({ isMobile }) => isMobile, 'a phone has nothing to hover with');

/** What on the page can be clicked and says nothing when the pointer reaches it. */
function silent(page: Page) {
	return page.evaluate(() => {
		const clickable =
			'a[href], button, summary, select, [role="button"], [role="tab"], [role="menuitem"], ' +
			'[role="menuitemradio"], [role="option"], [role="treeitem"], ' +
			'input[type="checkbox"], input[type="radio"], input[type="file"], input[type="date"], ' +
			'input[type="time"], input[type="range"], input[type="color"], [data-task-id]';
		return [...document.querySelectorAll<HTMLElement>(clickable)]
			.filter((el) => el.checkVisibility() && !el.closest('[inert]'))
			.filter((el) => {
				// A box drawn over its input is hovered at the label that holds it.
				const at = (el.closest('label') as HTMLElement | null) ?? el;
				at.dispatchEvent(new PointerEvent('pointerover', { bubbles: true, pointerType: 'mouse' }));
				return !el.title && !at.title;
			})
			.map((el) => el.outerHTML.slice(0, 160));
	});
}

test('everything that can be clicked says what it is', async ({ page }) => {
	test.slow();
	await page.goto('/');
	const name = `Hover ${Date.now()}`;
	const ws: string = (await apiCall(page, 'POST', '/workspaces', { name })).body.id;
	const make = async (entity: string, body: unknown) =>
		(await apiCall(page, 'POST', `/workspaces/${ws}/${entity}`, body)).body.id as string;
	const project = await make('projects', { name: 'Porch' });
	const status = await make('statuses', { project_id: project, name: 'To do', category: 'todo' });
	const task = await make('tasks', {
		title: 'Repaint',
		project_id: project,
		status_id: status,
		sort_key: 'a0'
	});
	await make('saved-views', { name: 'Porch list', type: 'list', config: { filter: {} } });
	// A bot in it, for its page and its badge. The admin's switch may be off
	// for a moment in another test.
	let bot = '';
	await expect
		.poll(async () => {
			const made = await apiCall(page, 'POST', '/bots', {
				name: 'Hover bot',
				workspaces: [{ workspaceId: ws, role: 'member' }]
			});
			bot = made.body?.bot?.id ?? '';
			return made.status;
		})
		.toBe(201);
	await page.goto(`/?ws=${ws}`);
	await expect(page.getByRole('button', { name: 'New task' }).first()).toBeVisible();

	const screens = [
		'/',
		'/today',
		'/upcoming',
		'/projects',
		'/browse',
		`/projects/${project}`,
		// The task views are ?view=, the project's tabs ?tab=.
		`/projects/${project}?view=board`,
		`/projects/${project}?view=calendar`,
		`/projects/${project}?view=table`,
		`/projects/${project}?view=timeline`,
		`/projects/${project}?tab=wiki`,
		`/projects/${project}?tab=files`,
		`/projects/${project}?tab=time`,
		`/projects/${project}?task=${task}`,
		'/wiki',
		'/files',
		'/time',
		'/reports',
		'/trash',
		'/help',
		'/settings',
		'/settings/profile',
		'/settings/appearance',
		'/settings/preferences',
		'/settings/keyboard',
		'/settings/notifications',
		'/settings/security',
		'/settings/tokens',
		'/settings/bots',
		`/settings/bots/${bot}`,
		'/settings/admin',
		'/settings/admin/sign-in',
		'/settings/admin/email',
		'/settings/admin/editing',
		'/settings/admin/bots',
		...DATA_PAGES,
		...WORKSPACE_SETTINGS.map((p) => `/settings/w/${ws}/${p}`)
	];
	const found: Record<string, string[]> = {};
	for (const screen of screens) {
		await page.goto(screen);
		await expect(page.getByRole('heading', { level: 1 }).first()).toBeAttached();
		await page.waitForLoadState('networkidle').catch(() => {});
		const quiet = await silent(page);
		if (quiet.length) found[screen] = quiet;
	}

	// Inbox, My Day and Upcoming as boards, with their resize edges.
	for (const path of ['/', '/today', '/upcoming']) {
		await page.goto(path);
		await page
			.getByRole('group', { name: 'Show as' })
			.getByRole('button', { name: 'Board' })
			.click();
		await expect(page.getByRole('group', { name: 'Board' })).toBeVisible();
		const quiet = await silent(page);
		if (quiet.length) found[`${path} as a board`] = quiet;
	}

	// Browse with its New project sheet open.
	await page.goto('/browse');
	await page.locator('#main').getByRole('button', { name: 'New project', exact: true }).click();
	await expect(page.getByRole('dialog', { name: 'New project', exact: true })).toBeVisible();
	let quiet = await silent(page);
	if (quiet.length) found['/browse, a new project'] = quiet;

	// A wiki page's comments, with a thread on the whole page begun, and Insert
	// an image with its Files.
	await page.goto(`/projects/${project}?tab=wiki`);
	await page.getByRole('button', { name: /^Comments on this page/ }).click();
	await page.getByRole('button', { name: 'Comment on the page' }).first().click();
	await expect(page.getByLabel('Your comment on the page')).toBeVisible();
	quiet = await silent(page);
	if (quiet.length) found['wiki comments'] = quiet;
	await page.getByLabel('Page', { exact: true }).click();
	await page.keyboard.type('/ima');
	await page.keyboard.press('Enter');
	const picker = page.getByRole('dialog', { name: 'Insert an image' });
	await picker.getByRole('button', { name: 'Files', exact: true }).click();
	await expect(picker.getByLabel('Find an image in Files')).toBeVisible();
	quiet = await silent(page);
	if (quiet.length) found['insert an image'] = quiet;
	await page.keyboard.press('Escape');
	// An image put in and selected, with its handles, and its sizes with the Size field.
	await page.getByLabel('Page', { exact: true }).click();
	await page.keyboard.type('/ima');
	await page.keyboard.press('Enter');
	await picker
		.getByLabel('Upload an image')
		.setInputFiles({ name: 'porch.png', mimeType: 'image/png', buffer: pngBuffer(60, 40) });
	const image = page.getByLabel('Page', { exact: true }).getByRole('img', { name: 'porch' });
	await image.click();
	const formatting = page.getByRole('toolbar', { name: 'Formatting' });
	await formatting.getByRole('button', { name: 'Image size' }).click();
	await expect(formatting.getByLabel('Size in percent')).toBeVisible();
	quiet = await silent(page);
	if (quiet.length) found['image sizes'] = quiet;
	const handles = await page
		.locator('.doc-image-handle')
		.evaluateAll((all) => all.filter((h) => !(h as HTMLElement).title).length);
	if (handles) found['image handles'] = [`${handles} without a title`];
	await page.keyboard.press('Escape');

	// A locked page, with its comments and its tree's lock.
	await page.goto(`/projects/${project}?tab=wiki`);
	await page.getByRole('button', { name: 'Lock this page' }).click();
	await expect(page.getByText(/^Locked by /)).toBeVisible();
	quiet = await silent(page);
	if (quiet.length) found['a locked wiki page'] = quiet;
	await page.getByRole('button', { name: 'Lock this page' }).click();
	await expect(page.getByText(/^Locked by /)).toHaveCount(0);

	// A file checked out, open, then its Check in dialog.
	const file = await page.evaluate(
		async ({ ws, project }) => {
			const form = new FormData();
			form.append('project_id', project);
			form.append('file', new Blob(['PK']), 'Porch plan.docx');
			const res = await fetch(`/api/v1/workspaces/${ws}/file-uploads`, {
				method: 'POST',
				body: form
			});
			return (await res.json()).file.id as string;
		},
		{ ws, project }
	);
	expect(
		(await apiCall(page, 'POST', `/workspaces/${ws}/actions/check-out-file`, { file })).status
	).toBe(200);
	await page.goto(`/projects/${project}?tab=files`);
	await expect(page.getByTitle(/^You have this checked out since /)).toBeVisible();
	await page.goto(`/projects/${project}?tab=files&file=${file}`);
	await expect(page.getByText('You have this checked out')).toBeVisible();
	quiet = await silent(page);
	if (quiet.length) found['a file checked out'] = quiet;
	await page.getByRole('button', { name: 'Check in' }).first().click();
	await expect(page.getByRole('dialog', { name: 'Check in Porch plan.docx' })).toBeVisible();
	quiet = await silent(page);
	if (quiet.length) found['check in'] = quiet;
	await page.keyboard.press('Escape');

	// The Time page with Log time open, then by week with its chart.
	await page.goto('/time');
	await page.getByRole('button', { name: 'Log time', exact: true }).click();
	const log = page.getByRole('form', { name: 'Log time to a project' });
	await log.getByLabel('Project').selectOption({ label: 'Porch' });
	await log.getByLabel('Time spent').fill('2h');
	quiet = await silent(page);
	if (quiet.length) found['/time, logging'] = quiet;
	await log.getByRole('button', { name: 'Log it' }).click();
	await expect(log).toHaveCount(0);
	await page
		.getByRole('combobox', { name: 'Period', exact: true })
		.selectOption({ label: 'Last 8 weeks' });
	await expect(page.getByRole('group', { name: /^Hours logged each week by/ })).toBeVisible();
	quiet = await silent(page);
	if (quiet.length) found['/time by week'] = quiet;
	expect(found).toEqual({});
});

test('everything in the theme editor says what it is', async ({ browser }) => {
	// A theme is a person's own: someone new, so the owner keeps none of it.
	const { page: own, context } = await newPerson(() => browser.newContext(SIGNED_OUT), 'Hova');
	const found: Record<string, string[]> = {};
	const look = async (name: string) => {
		await own.waitForLoadState('networkidle').catch(() => {});
		const quiet = await silent(own);
		if (quiet.length) found[name] = quiet;
	};
	await own.goto('/settings/themes');
	await expect(own.getByRole('heading', { name: 'Your themes' })).toBeVisible();
	await look('manager');
	await own.getByRole('button', { name: 'New theme', exact: true }).click();
	await expect(own.getByLabel('Theme name')).toBeVisible();
	await look('editor');
	// A row open in place, with its color's controls.
	await own.getByRole('button', { name: /^Page:/ }).click();
	await expect(own.getByLabel('Hex', { exact: true })).toBeVisible();
	await look('a color open');
	await own.keyboard.press('Escape');
	// A search across the parts, and the whole app in the preview.
	await own.getByLabel('Find a setting').fill('heading');
	await expect(own.getByRole('button', { name: /^Heading 1:/ })).toBeVisible();
	await look('search');
	await own.getByLabel('Find a setting').fill('');
	await own.getByText('Whole app', { exact: true }).click();
	await look('whole app');
	// The contrast button's problems and goal.
	await own.getByRole('button', { name: /at AA/ }).click();
	await expect(own.getByRole('heading', { name: 'Contrast', exact: true })).toBeVisible();
	await look('contrast');
	expect(found).toEqual({});
	await context.close();
});

test('a name shows on hover, and a title of its own stays', async ({ page }) => {
	await page.goto('/settings/labels');
	const add = page.getByRole('button', { name: 'Add label' });
	// Nothing until hovered, so a screen reader does not hear it twice.
	await expect(add).not.toHaveAttribute('title');
	await add.hover();
	await expect(add).toHaveAttribute('title', 'Add label');

	// Settings' list on a phone, Profile beside the rail elsewhere: the picker is in the rail.
	await page.goto('/settings');
	const picker = page.getByLabel('Workspace', { exact: true });
	await picker.hover();
	await expect(picker).toHaveAttribute('title', 'The workspace whose settings show under it');
});
