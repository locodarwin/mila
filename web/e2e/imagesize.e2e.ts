import { expect, test, type Browser, type Locator, type Page } from '@playwright/test';
import { axe } from './axe';
import { apiCall, newPerson, pngBuffer, SIGNED_OUT } from './helpers';

// Images resized freely: dragged by their handles, given a size in the bar's
// Size field or with the keys, in task notes, wiki pages and both kinds of
// comments, and kept in the Markdown as the marker after the image.

/** Someone of their own for each test: uploads are limited for each person. */
async function person(browser: Browser, name: string) {
	return newPerson(() => browser.newContext(SIGNED_OUT), name);
}

/** Uploads a picture to a task's or page's files, and gives its address in the text. */
async function upload(page: Page, ws: string, to: string, name: string) {
	const id = await page.evaluate(
		async ({ to, name, data }) => {
			const form = new FormData();
			const bytes = Uint8Array.from(atob(data), (c) => c.charCodeAt(0));
			form.append('file', new Blob([bytes], { type: 'image/png' }), name);
			const res = await fetch(`/api/v1${to}/attachments`, { method: 'POST', body: form });
			return (await res.json()).id as string;
		},
		{ to: `/workspaces/${ws}/${to}`, name, data: pngBuffer(80, 50).toString('base64') }
	);
	return `/api/v1/workspaces/${ws}/attachments/${id}/file`;
}

async function seed(page: Page) {
	await page.goto('/');
	const ws: string = (await apiCall(page, 'POST', '/workspaces', { name: `Sizes ${Date.now()}` }))
		.body.id;
	const make = async (entity: string, body: unknown) =>
		(await apiCall(page, 'POST', `/workspaces/${ws}/${entity}`, body)).body.id as string;
	const project = await make('projects', { name: 'Garden' });
	const status = await make('statuses', { project_id: project, name: 'To do', category: 'todo' });
	const task = await make('tasks', { project_id: project, status_id: status, title: 'Plan beds' });
	return { ws, project, task, make };
}

const panel = (page: Page) => page.getByRole('complementary', { name: 'Task details' });
const notes = (page: Page) => panel(page).getByLabel('Notes', { exact: true });
const pageBody = (page: Page) => page.getByLabel('Page', { exact: true });
const bar = (page: Page) => page.getByRole('toolbar', { name: 'Formatting' });
const handle = (where: Locator, at: string) => where.locator(`.doc-image-handle[data-at="${at}"]`);

/** How wide the image is, as a percent of the block it sits in. */
const shownPercent = (figure: Locator) =>
	figure.evaluate((el) => {
		let p = el.parentElement!;
		while (getComputedStyle(p).display.startsWith('inline')) p = p.parentElement!;
		const s = getComputedStyle(p);
		const inner = p.clientWidth - parseFloat(s.paddingLeft) - parseFloat(s.paddingRight);
		return (el.getBoundingClientRect().width / inner) * 100;
	});

/** The width of the block the image sits in. */
const columnWidth = (figure: Locator) =>
	figure.evaluate((el) => {
		let p = el.parentElement!;
		while (getComputedStyle(p).display.startsWith('inline')) p = p.parentElement!;
		const s = getComputedStyle(p);
		return p.clientWidth - parseFloat(s.paddingLeft) - parseFloat(s.paddingRight);
	});

/**
 * Drags a handle across by dx, in steps; the size shows beside the image
 * part way through, and nothing is written until the pointer lets go.
 */
async function drag(page: Page, figure: Locator, at: string, dx: number) {
	await handle(figure, at).scrollIntoViewIfNeeded();
	const box = (await handle(figure, at).boundingBox())!;
	const x = box.x + box.width / 2;
	const y = box.y + box.height / 2;
	await page.mouse.move(x, y);
	await page.mouse.down();
	await page.mouse.move(x + dx / 2, y + 3, { steps: 6 });
	await expect(figure.locator('.doc-image-percent')).toBeVisible();
	await expect(figure.locator('.doc-image-percent')).toHaveText(/^\d{2,3}%$/);
	await page.mouse.move(x + dx, y, { steps: 6 });
	await page.mouse.up();
	await expect(figure.locator('.doc-image-percent')).toBeHidden();
}

/** The wiki's main page, once the visit that makes it has reached the server. */
async function mainPage(page: Page, ws: string) {
	let id = '';
	await expect
		.poll(async () => {
			id = (await apiCall(page, 'GET', `/workspaces/${ws}/pages`)).body.items[0]?.id ?? '';
			return id;
		})
		.not.toBe('');
	return id;
}

const sizeOf = async (figure: Locator) => Number(await figure.getAttribute('data-size'));

test('notes: an image is dragged to any size, snaps, undoes in one step, and reaches another tab', async ({
	browser,
	isMobile
}) => {
	const { page, context } = await person(browser, 'Hazel');
	const { ws, project, task } = await seed(page);
	const src = await upload(page, ws, `tasks/${task}`, 'beds.png');
	await apiCall(page, 'PATCH', `/workspaces/${ws}/tasks/${task}`, {
		notes: `The beds:\n\n![beds](${src})`
	});
	// Each write of the notes, counted from here.
	let pushes = 0;
	page.on('request', (r) => {
		if (r.url().includes('/sync/push')) pushes++;
	});
	await page.goto(`/projects/${project}?ws=${ws}&task=${task}`);
	const img = notes(page).getByRole('img', { name: 'beds' });
	await expect(img).toBeVisible();
	const figure = notes(page).locator('.doc-image');
	await img.click();
	await expect(handle(figure, 'edge')).toBeVisible();
	if (isMobile) {
		// A finger gets the whole touch target.
		const box = (await handle(figure, 'se').boundingBox())!;
		expect(box.width).toBeGreaterThanOrEqual(44);
		expect(box.height).toBeGreaterThanOrEqual(44);
	}

	// Never sized: dragged, it takes a size, in the middle, from what it showed.
	const column = await columnWidth(figure);
	const before = await shownPercent(figure);
	await drag(page, figure, 'edge', column * 0.05);
	const first = await sizeOf(figure);
	expect(Math.abs(first - (before + 10))).toBeLessThanOrEqual(1.5);
	await expect(figure).toHaveAttribute('data-side', 'center');
	expect(Math.abs((await shownPercent(figure)) - first)).toBeLessThan(1);
	await expect(handle(figure, 'edge')).toBeVisible();

	// Close to a quick size, it takes it.
	await page.waitForTimeout(700);
	const toHalf = ((50 - first - 1) / 2 / 100) * column;
	await drag(page, figure, 'edge', toHalf);
	await expect(figure).toHaveAttribute('data-size', '50');
	await expect
		.poll(async () => (await apiCall(page, 'GET', `/workspaces/${ws}/tasks/${task}`)).body.notes)
		.toContain(`![beds](${src})<!-- mila:image 50 center -->`);

	// Another tab of the same person sees it.
	const other = await context.newPage();
	await other.goto(`/projects/${project}?ws=${ws}&task=${task}`);
	await expect(notes(other).locator('.doc-image')).toHaveAttribute('data-size', '50');

	// One drag is one step to undo, and one write.
	await page.waitForTimeout(700);
	const sent = pushes;
	await img.click();
	await drag(page, figure, 'se', column * 0.07);
	const dragged = await sizeOf(figure);
	expect(Math.abs(dragged - 64)).toBeLessThanOrEqual(1);
	await expect(notes(other).locator('.doc-image')).toHaveAttribute('data-size', String(dragged));
	expect(pushes - sent).toBe(1);
	await page.keyboard.press('ControlOrMeta+z');
	await expect(figure).toHaveAttribute('data-size', '50');
	await expect(notes(other).locator('.doc-image')).toHaveAttribute('data-size', '50');
	await other.close();
});

test('a page: a corner drags, the Size field takes any size, and the keys step it', async ({
	browser
}) => {
	const { page } = await person(browser, 'Rowan');
	const { ws, project } = await seed(page);
	await page.goto(`/projects/${project}?ws=${ws}&tab=wiki`);
	await expect(pageBody(page)).toBeVisible();
	const main = await mainPage(page, ws);
	const src = await upload(page, ws, `pages/${main}`, 'plot.png');
	await apiCall(page, 'PATCH', `/workspaces/${ws}/pages/${main}`, {
		body: `The plot:\n\n![plot](${src})<!-- mila:image 40 right -->`
	});
	const figure = pageBody(page).locator('.doc-image');
	await expect(figure).toHaveAttribute('data-size', '40');
	await expect(figure).toHaveAttribute('data-side', 'right');
	const img = pageBody(page).getByRole('img', { name: 'plot' });
	await img.click();
	// On the right, the edge's handle is on its left, and grows it leftward.
	const edge = (await handle(figure, 'edge').boundingBox())!;
	const left = (await figure.boundingBox())!.x;
	expect(Math.abs(edge.x + edge.width / 2 - left)).toBeLessThan(2);
	const column = await columnWidth(figure);
	await drag(page, figure, 'sw', -column * 0.13);
	expect(Math.abs((await sizeOf(figure)) - 53)).toBeLessThanOrEqual(1);
	await expect(figure).toHaveAttribute('data-side', 'right');

	// The Size field: any whole percent. The image's tools pass axe, handles showing.
	await img.click();
	await bar(page).getByRole('button', { name: 'Image size' }).click();
	const field = bar(page).getByLabel('Size in percent');
	await expect(field).toHaveValue('53');
	await expect(handle(figure, 'se')).toBeVisible();
	await axe(page);
	await field.fill('37');
	await bar(page).getByRole('button', { name: 'Set' }).click();
	await expect(figure).toHaveAttribute('data-size', '37');
	await expect
		.poll(
			async () =>
				(await apiCall(page, 'GET', `/workspaces/${ws}/pages/${main}`)).body.body as string
		)
		.toContain(`![plot](${src})<!-- mila:image 37 right -->`);

	// The keys: 5 points bigger, then smaller, while it stays selected.
	await img.click();
	await page.keyboard.press('ControlOrMeta+Shift+Period');
	await expect(figure).toHaveAttribute('data-size', '42');
	await page.keyboard.press('ControlOrMeta+Shift+Period');
	await expect(figure).toHaveAttribute('data-size', '47');
	await page.keyboard.press('ControlOrMeta+Shift+Comma');
	await expect(figure).toHaveAttribute('data-size', '42');
	await expect
		.poll(
			async () =>
				(await apiCall(page, 'GET', `/workspaces/${ws}/pages/${main}`)).body.body as string
		)
		.toContain(`<!-- mila:image 42 right -->`);
});

test("comments, a task's and a page's: images are resized in the box and shown at that size", async ({
	browser
}) => {
	const { page } = await person(browser, 'Alder');
	const { ws, project, task } = await seed(page);
	const src = await upload(page, ws, `tasks/${task}`, 'shed.png');
	await apiCall(page, 'POST', `/workspaces/${ws}/comments`, {
		task_id: task,
		body: `The shed: ![shed](${src})`
	});
	await page.goto(`/projects/${project}?ws=${ws}&task=${task}`);
	const comments = panel(page).getByRole('list', { name: 'Comments' });
	await comments.getByRole('img', { name: 'shed' }).scrollIntoViewIfNeeded();
	await expect(comments.getByRole('img', { name: 'shed' })).toBeVisible();
	await comments.getByRole('button', { name: 'Edit' }).click();
	const box = panel(page).getByLabel('Edit comment');
	const figure = box.locator('.doc-image');
	await box.getByRole('img', { name: 'shed' }).click();
	await expect(handle(figure, 'edge')).toBeVisible();
	// A comment's image has a size alone: the bar offers only that.
	await expect(bar(page).getByRole('button')).toHaveCount(1);
	await drag(page, figure, 'edge', 40);
	const size = await sizeOf(figure);
	expect(size).toBeGreaterThan(10);
	await panel(page).getByRole('button', { name: 'Save', exact: true }).click();
	const shown = comments.getByRole('img', { name: 'shed' });
	await expect(shown).toHaveAttribute('data-size', String(size));
	await expect(shown).toHaveAttribute('style', new RegExp(`^width: ${size}%;?$`));
	await expect
		.poll(
			async () =>
				(await apiCall(page, 'GET', `/workspaces/${ws}/comments?task_id=${task}`)).body.items[0]
					?.body
		)
		.toBe(`The shed: ![shed](${src})<!-- mila:image ${size} center -->`);

	// A page's comment, sized from the bar.
	await page.goto(`/projects/${project}?ws=${ws}&tab=wiki`);
	await expect(pageBody(page)).toBeVisible();
	const main = await mainPage(page, ws);
	const pageSrc = await upload(page, ws, `pages/${main}`, 'reeds.png');
	const thread = (
		await apiCall(page, 'POST', `/workspaces/${ws}/page-threads`, {
			page_id: main,
			quote: '',
			anchor: ''
		})
	).body.id as string;
	await apiCall(page, 'POST', `/workspaces/${ws}/page-comments`, {
		page_id: main,
		thread_id: thread,
		body: `![reeds](${pageSrc})`
	});
	await page.getByRole('button', { name: /^Comments on this page/ }).click();
	const article = page.getByRole('article', { name: 'Comments on the page' });
	await expect(article.getByRole('img', { name: 'reeds' })).toBeVisible();
	await article.getByRole('button', { name: 'Edit' }).click();
	const edit = article.getByLabel('Edit comment');
	await edit.getByRole('img', { name: 'reeds' }).click();
	await bar(page).getByRole('button', { name: 'Image size' }).click();
	await bar(page).getByRole('button', { name: 'Half' }).click();
	await expect(edit.locator('.doc-image')).toHaveAttribute('data-size', '50');
	await article.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(article.getByRole('img', { name: 'reeds' })).toHaveAttribute(
		'style',
		/^width: 50%;?$/
	);
	await expect
		.poll(
			async () =>
				(await apiCall(page, 'GET', `/workspaces/${ws}/page-comments`)).body.items[0]?.body
		)
		.toBe(`![reeds](${pageSrc})<!-- mila:image 50 center -->`);
});
