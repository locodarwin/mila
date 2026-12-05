import { expect, test, type Browser, type Locator, type Page } from '@playwright/test';
import { axe } from './axe';
import { apiCall, newPerson, OWNER, pngBuffer, SIGNED_OUT } from './helpers';
import { IMAGE_SITE } from '../playwright.config';

// Images put in other than by uploading in Insert an image: pasted or dropped
// in notes, a page or a comment, picked from Files, or from another site's
// address, which Mila's server fetches once.

test.use({ storageState: OWNER });
test.skip(({ isMobile }) => isMobile, 'pasting and dropping are a computer’s');

/**
 * Someone of their own for each test: uploads and fetches are limited for
 * each person, and the shared owner's are everyone's.
 */
async function person(browser: Browser, name: string) {
	return newPerson(() => browser.newContext(SIGNED_OUT), name);
}

async function seed(page: Page) {
	await page.goto('/');
	const ws: string = (await apiCall(page, 'POST', '/workspaces', { name: `Images ${Date.now()}` }))
		.body.id;
	const make = async (entity: string, body: unknown) =>
		(await apiCall(page, 'POST', `/workspaces/${ws}/${entity}`, body)).body.id as string;
	const project = await make('projects', { name: 'Marsh' });
	const status = await make('statuses', { project_id: project, name: 'To do', category: 'todo' });
	const task = await make('tasks', {
		project_id: project,
		status_id: status,
		title: 'Count birds'
	});
	return { ws, project, task };
}

const panel = (page: Page) => page.getByRole('complementary', { name: 'Task details' });
const notes = (page: Page) => panel(page).getByLabel('Notes', { exact: true });
// An attachment's address, whole (as pictures in the text draw it) or from the path.
const ATTACHMENT = /^(https?:\/\/[^/]+)?\/api\/v1\/workspaces\/[^/]+\/attachments\/[^/]+\/file$/;

/** Pastes an image file into what has focus, as a screenshot pasted does. */
async function pasteImage(target: Locator, name = 'shot.png') {
	const data = pngBuffer(40, 30).toString('base64');
	await target.evaluate(
		(el, { data, name }) => {
			const dt = new DataTransfer();
			const bytes = Uint8Array.from(atob(data), (c) => c.charCodeAt(0));
			dt.items.add(new File([bytes], name, { type: 'image/png' }));
			el.dispatchEvent(new ClipboardEvent('paste', { clipboardData: dt, bubbles: true }));
		},
		{ data, name }
	);
}

/** Pastes words, as copying an address and pasting it does. */
async function pasteText(target: Locator, text: string) {
	await target.evaluate((el, text) => {
		const dt = new DataTransfer();
		dt.setData('text/plain', text);
		el.dispatchEvent(new ClipboardEvent('paste', { clipboardData: dt, bubbles: true }));
	}, text);
}

/** The images in an element, as their addresses. */
const sources = (where: Locator) =>
	pictures(where).evaluateAll((all) => all.map((i) => i.getAttribute('src') ?? ''));

/** The pictures in an element, leaving out the editor's own spacers. */
const pictures = (where: Locator) => where.locator('img:not(.ProseMirror-separator)');

test('a pasted or dropped image goes into notes and a page as their own file', async ({
	browser
}) => {
	const { page } = await person(browser, 'Pip');
	const { ws, project, task } = await seed(page);
	await page.goto(`/projects/${project}?ws=${ws}&task=${task}`);
	await notes(page).click();
	await page.keyboard.type('Before ');
	await pasteImage(notes(page));
	await expect(notes(page).getByRole('img', { name: 'shot' })).toBeVisible();
	expect((await sources(notes(page)))[0]).toMatch(ATTACHMENT);
	const files = (await apiCall(page, 'GET', `/workspaces/${ws}/attachments?task_id=${task}`)).body
		.items as { filename: string; id: string }[];
	expect(files.map((f) => f.filename)).toEqual(['shot.png']);
	await expect
		.poll(async () => (await apiCall(page, 'GET', `/workspaces/${ws}/tasks/${task}`)).body.notes)
		.toContain(`Before ![shot](/api/v1/workspaces/${ws}/attachments/${files[0].id}/file)`);

	// Dropped files: the images go in, and anything else is said to be left out.
	const dropped = await page.evaluateHandle((data) => {
		const dt = new DataTransfer();
		const bytes = Uint8Array.from(atob(data), (c) => c.charCodeAt(0));
		dt.items.add(new File([bytes], 'nest.png', { type: 'image/png' }));
		dt.items.add(new File(['hello'], 'notes.txt', { type: 'text/plain' }));
		return dt;
	}, pngBuffer(20, 20).toString('base64'));
	// Where it is dropped: on the text.
	const box = (await notes(page).boundingBox())!;
	await notes(page).dispatchEvent('drop', {
		dataTransfer: dropped,
		clientX: box.x + 20,
		clientY: box.y + 10
	});
	await expect(notes(page).getByRole('img', { name: 'nest' })).toBeVisible();
	await expect(page.getByText('Only the images went in')).toBeVisible();

	// A wiki page takes them as its own.
	await page.goto(`/projects/${project}?ws=${ws}&tab=wiki`);
	const body = page.getByLabel('Page', { exact: true });
	await body.click();
	await page.keyboard.type('Plan: ');
	await pasteImage(body, 'map.png');
	await expect(body.getByRole('img', { name: 'map' })).toBeVisible();
	const pageFiles = (await apiCall(page, 'GET', `/workspaces/${ws}/page-attachments`)).body.items;
	expect(pageFiles.map((f: { filename: string }) => f.filename)).toEqual(['map.png']);
});

test('offline, a pasted image says so and leaves the text', async ({ browser }) => {
	const { page, context } = await person(browser, 'Tern');
	const { ws, project, task } = await seed(page);
	await page.goto(`/projects/${project}?ws=${ws}&task=${task}`);
	await notes(page).click();
	await page.keyboard.type('Kept as typed');
	await context.setOffline(true);
	await pasteImage(notes(page));
	await expect(page.getByText('Adding an image needs a connection.')).toBeVisible();
	await expect(pictures(notes(page))).toHaveCount(0);
	await expect(notes(page)).toHaveText('Kept as typed');
	await context.setOffline(false);
});

test('a comment, a task’s or a page’s, shows an image pasted in', async ({ browser }) => {
	const { page } = await person(browser, 'Wren');
	const { ws, project, task } = await seed(page);
	await page.goto(`/projects/${project}?ws=${ws}&task=${task}`);
	const box = panel(page).getByLabel('New comment');
	await box.click();
	await page.keyboard.type('The heron: ');
	await pasteImage(box, 'heron.png');
	await expect(box.getByRole('img', { name: 'heron' })).toBeVisible();
	await page.keyboard.press('ControlOrMeta+Enter');
	const comments = panel(page).getByRole('list', { name: 'Comments' });
	await expect(comments.getByRole('img', { name: 'heron' })).toBeVisible();
	expect((await sources(comments))[0]).toMatch(ATTACHMENT);
	// It is the task's own file, and its Markdown says so.
	await expect
		.poll(
			async () =>
				(await apiCall(page, 'GET', `/workspaces/${ws}/comments?task_id=${task}`)).body.items[0]
					?.body
		)
		.toMatch(/^The heron: !\[heron\]\(\/api\/v1\/workspaces\/.+\/file\)$/);

	// An image that is not the task's own shows as the words written.
	await apiCall(page, 'POST', `/workspaces/${ws}/comments`, {
		task_id: task,
		body: `Elsewhere ![a bird](${IMAGE_SITE}/heron.png) and ![ours](/api/v1/workspaces/${ws}/attachments/0192f0a0-0000-7000-8000-000000000001/file)`
	});
	await expect(comments).toContainText(`![a bird](${IMAGE_SITE}/heron.png)`);
	await expect(pictures(comments)).toHaveCount(1);

	// A page's comment takes its image as the page's own.
	await page.goto(`/projects/${project}?ws=${ws}&tab=wiki`);
	await page.getByRole('button', { name: /^Comments on this page/ }).click();
	await page.getByRole('button', { name: 'Comment on the page' }).first().click();
	const pageBox = page.getByLabel('Your comment on the page');
	await expect(pageBox).toBeFocused();
	await pasteImage(pageBox, 'reeds.png');
	await expect(pageBox.getByRole('img', { name: 'reeds' })).toBeVisible();
	await page.keyboard.press('ControlOrMeta+Enter');
	const thread = page.getByRole('article', { name: 'Comments on the page' });
	await expect(thread.getByRole('img', { name: 'reeds' })).toBeVisible();
	const pageFiles = (await apiCall(page, 'GET', `/workspaces/${ws}/page-attachments`)).body.items;
	expect(pageFiles.map((f: { filename: string }) => f.filename)).toEqual(['reeds.png']);
});

test('Insert an image picks from Files, copying the file as it is now', async ({ browser }) => {
	const { page } = await person(browser, 'Egret');
	const { ws, project, task } = await seed(page);
	// One image in the project's Files, in a folder; one in Workspace Files; and a text file.
	const upload = (name: string, data: string, type: string, fields: Record<string, string>) =>
		page.evaluate(
			async ({ ws, name, data, type, fields }) => {
				const form = new FormData();
				for (const [k, v] of Object.entries(fields)) form.append(k, v);
				const bytes = Uint8Array.from(atob(data), (c) => c.charCodeAt(0));
				form.append('file', new Blob([bytes], { type }), name);
				const res = await fetch(`/api/v1/workspaces/${ws}/file-uploads`, {
					method: 'POST',
					body: form
				});
				return (await res.json()).file.id as string;
			},
			{ ws, name, data, type, fields }
		);
	const png = pngBuffer(50, 30).toString('base64');
	const file = await upload('egret.png', png, 'image/png', {
		project_id: project,
		path: 'Birds/egret.png'
	});
	await upload('logo.png', png, 'image/png', {});
	await upload('notes.txt', btoa('words'), 'text/plain', { project_id: project });

	await page.goto(`/projects/${project}?ws=${ws}&task=${task}`);
	await notes(page).click();
	await page.keyboard.type('/ima');
	await page.keyboard.press('Enter');
	const picker = page.getByRole('dialog', { name: 'Insert an image' });
	await picker.getByRole('button', { name: 'Files', exact: true }).click();
	const grid = picker.getByRole('list', { name: 'Folders and images' });
	// The project's Files first, with only folders and images.
	await expect(grid.getByRole('button')).toHaveText(['Birds']);
	await picker.getByRole('button', { name: 'Workspace Files' }).click();
	await expect(grid.getByRole('button')).toHaveText(['logo.png']);
	await picker.getByRole('button', { name: 'Marsh' }).click();
	await grid.getByRole('button', { name: 'Birds' }).click();
	await expect(grid.getByRole('button')).toHaveText(['egret.png']);
	// A search looks through both.
	await picker.getByLabel('Find an image in Files').fill('o');
	await expect(
		picker.getByRole('list', { name: 'Images found in Files' }).getByRole('button')
	).toHaveText(['logo.png']);
	await picker.getByLabel('Find an image in Files').fill('');
	await axe(page);

	await grid.getByRole('button', { name: 'egret.png' }).click();
	await expect(picker).toBeHidden();
	await expect(notes(page).getByRole('img', { name: 'egret' })).toBeVisible();
	// A copy, the task's own: a later version of the file leaves it as it was.
	const files = (await apiCall(page, 'GET', `/workspaces/${ws}/attachments?task_id=${task}`)).body
		.items as { filename: string; id: string }[];
	expect(files.map((f) => f.filename)).toEqual(['egret.png']);
	expect((await sources(notes(page)))[0]).toMatch(
		new RegExp(`/api/v1/workspaces/${ws}/attachments/${files[0].id}/file$`)
	);
	expect(file).toBeTruthy();
});

test('an image from another site is fetched once by Mila, or stays a link', async ({ browser }) => {
	const { page } = await person(browser, 'Lark');
	const { ws, project, task } = await seed(page);
	await page.goto(`/projects/${project}?ws=${ws}&task=${task}`);
	await notes(page).click();
	await page.keyboard.type('/ima');
	await page.keyboard.press('Enter');
	const picker = page.getByRole('dialog', { name: 'Insert an image' });
	const link = picker.getByLabel('From a link');

	// An address inside the server's network is refused, and said why.
	await link.fill('http://127.0.0.1:1/heron.png');
	await picker.getByRole('button', { name: 'Put in' }).click();
	await expect(picker.locator('p[role="alert"]')).toHaveText(
		"Mila can't fetch images from that address. It fetches them from web sites on the internet."
	);
	// So is a page dressed as a picture.
	await link.fill(`${IMAGE_SITE}/page.png`);
	await picker.getByRole('button', { name: 'Put in' }).click();
	await expect(picker.locator('p[role="alert"]')).toContainText("isn't an image");
	await axe(page);

	// The site inside the network the server is allowed to reach is reached only
	// by its own address, never by a redirect, even its own.
	await link.fill(`${IMAGE_SITE}/moved.png`);
	await picker.getByRole('button', { name: 'Put in' }).click();
	await expect(picker.locator('p[role="alert"]')).toHaveText(
		"Mila couldn't fetch an image from that address."
	);
	await link.fill(`${IMAGE_SITE}/heron.png`);
	await picker.getByRole('button', { name: 'Put in' }).click();
	await expect(picker).toBeHidden();
	const img = notes(page).getByRole('img', { name: 'heron' });
	await expect(img).toBeVisible();
	await expect.poll(() => img.evaluate((i: HTMLImageElement) => i.naturalWidth)).toBe(60);
	expect((await sources(notes(page)))[0]).toMatch(ATTACHMENT);

	// An image's address pasted goes in the same way.
	await page.keyboard.press('End');
	await pasteText(notes(page), `${IMAGE_SITE}/heron.png`);
	await expect(pictures(notes(page))).toHaveCount(2);
	for (const src of await sources(notes(page))) expect(src).toMatch(ATTACHMENT);

	// Written as Markdown, in the Markdown view, it is fetched too; one that
	// can't be stays a link with its words.
	await apiCall(page, 'PATCH', `/workspaces/${ws}/tasks/${task}`, { notes: 'Start' });
	await page.goto(`/projects/${project}?ws=${ws}&tab=wiki`);
	const body = page.getByLabel('Page', { exact: true });
	await body.click();
	await page.keyboard.type('Birds.');
	await page.getByRole('button', { name: 'Markdown', exact: true }).click();
	const source = page.getByLabel('Page as Markdown');
	await source.fill(
		`Birds.\n\n![marsh](${IMAGE_SITE}/photos/marsh) and ![gone](http://10.9.9.9/a.png)`
	);
	await page.getByRole('button', { name: 'Markdown', exact: true }).click();
	await expect(body.getByRole('img', { name: 'marsh' })).toBeVisible();
	expect((await sources(body))[0]).toMatch(ATTACHMENT);
	await expect(body.getByRole('link', { name: 'gone' })).toHaveAttribute(
		'href',
		'http://10.9.9.9/a.png'
	);
	await expect(page.getByText(/The image stays a link\./)).toBeVisible();
	const pageFiles = (await apiCall(page, 'GET', `/workspaces/${ws}/page-attachments`)).body.items;
	expect(pageFiles.map((f: { filename: string }) => f.filename)).toEqual(['marsh.png']);
});

test('an image from another site already in a page shows as a link, never loaded', async ({
	page
}) => {
	const { ws, project } = await seed(page);
	const loads: string[] = [];
	page.on('request', (r) => {
		if (r.url().startsWith(IMAGE_SITE)) loads.push(r.url());
	});
	await page.goto(`/projects/${project}?ws=${ws}&tab=wiki`);
	// The wiki's main page, made on its first visit.
	let pages: { id: string }[] = [];
	await expect
		.poll(async () => {
			pages = (await apiCall(page, 'GET', `/workspaces/${ws}/pages`)).body.items;
			return pages.length;
		})
		.toBe(1);
	await apiCall(page, 'PATCH', `/workspaces/${ws}/pages/${pages[0].id}`, {
		body: `Imported.\n\n![the old logo](${IMAGE_SITE}/heron.png)`
	});
	const body = page.getByLabel('Page', { exact: true });
	const link = body.getByRole('link', { name: 'the old logo' });
	await expect(link).toBeVisible();
	await expect(link).toHaveAttribute('href', `${IMAGE_SITE}/heron.png`);
	await expect(pictures(body)).toHaveCount(0);
	expect(loads).toEqual([]);
	// Nothing was fetched for it either.
	expect((await apiCall(page, 'GET', `/workspaces/${ws}/page-attachments`)).body.items).toEqual([]);
});
