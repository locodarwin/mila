import { expect, test, type Browser, type Locator, type Page } from '@playwright/test';
import { apiCall, newPerson, pngBuffer, SIGNED_OUT } from './helpers';

// Images put in at their own size, at the left, each with a line after it
// where the next words go; sizing one keeps it at the left; and its size and
// side, none included, come back whole from the Markdown view.

/** Someone of their own for each test: uploads are limited for each person. */
async function person(browser: Browser, name: string) {
	return newPerson(() => browser.newContext(SIGNED_OUT), name);
}

async function seed(page: Page) {
	await page.goto('/');
	const ws: string = (await apiCall(page, 'POST', '/workspaces', { name: `Lines ${Date.now()}` }))
		.body.id;
	const make = async (entity: string, body: unknown) =>
		(await apiCall(page, 'POST', `/workspaces/${ws}/${entity}`, body)).body.id as string;
	const project = await make('projects', { name: 'Garden' });
	const status = await make('statuses', { project_id: project, name: 'To do', category: 'todo' });
	const task = await make('tasks', { project_id: project, status_id: status, title: 'Plan beds' });
	return { ws, project, task };
}

/** Pastes image files into what has focus, as a screenshot pasted does. */
async function pasteImages(target: Locator, names: string[]) {
	const data = pngBuffer(40, 30).toString('base64');
	await target.evaluate(
		(el, { data, names }) => {
			const dt = new DataTransfer();
			const bytes = Uint8Array.from(atob(data), (c) => c.charCodeAt(0));
			for (const name of names) dt.items.add(new File([bytes], name, { type: 'image/png' }));
			el.dispatchEvent(
				new ClipboardEvent('paste', { clipboardData: dt, bubbles: true, cancelable: true })
			);
		},
		{ data, names }
	);
}

/** The text of each paragraph, with each image as [its alt text]. */
const lines = (where: Locator) =>
	where
		.locator('p')
		.evaluateAll((ps) =>
			ps.map((p) =>
				[...p.childNodes]
					.map((n) =>
						n instanceof HTMLElement && n.classList.contains('doc-image')
							? `[${n.querySelector('img')?.alt ?? ''}]`
							: n instanceof HTMLImageElement
								? n.classList.contains('ProseMirror-separator')
									? ''
									: `[${n.alt}]`
								: n.nodeName === 'BR'
									? ''
									: (n.textContent ?? '')
					)
					.join('')
			)
		);

/** How far an element's left edge is from its paragraph's. */
const fromLeft = (figure: Locator) =>
	figure.evaluate((el) => {
		const p = el.closest('p')!;
		const s = getComputedStyle(p);
		return (
			el.getBoundingClientRect().left - p.getBoundingClientRect().left - parseFloat(s.paddingLeft)
		);
	});

/**
 * Waits for the editor to take up a caret moved by keys: it reads the move
 * when the browser reports it, a moment after the key.
 */
const settle = (page: Page) => page.waitForTimeout(150);

/**
 * Waits for a page's words to reach the server, so that nothing it sends
 * back puts the caret where it was before keys moved it.
 */
async function saved(page: Page, ws: string, words: string) {
	await expect
		.poll(async () => (await apiCall(page, 'GET', `/workspaces/${ws}/pages`)).body.items[0]?.body)
		.toContain(words);
	await page.waitForTimeout(300);
}

const panel = (page: Page) => page.getByRole('complementary', { name: 'Task details' });
const bar = (page: Page) => page.getByRole('toolbar', { name: 'Formatting' });

test.describe('images put in', () => {
	test.skip(({ isMobile }) => isMobile, 'pasting is a computer’s');

	test('a page: a pasted image goes in as it is, at the left, with the next words on a line after it', async ({
		browser
	}) => {
		const { page } = await person(browser, 'Juniper');
		const { ws, project } = await seed(page);
		await page.goto(`/projects/${project}?ws=${ws}&tab=wiki`);
		const body = page.getByLabel('Page', { exact: true });
		await body.click();
		await page.keyboard.type('Before after');
		await saved(page, ws, 'Before after');
		for (let i = 0; i < 'after'.length; i++) await page.keyboard.press('ArrowLeft');
		await settle(page);

		// Mid-line: the image stays on the line, and what followed it moves down.
		await pasteImages(body, ['shot.png']);
		const shot = body
			.locator('.doc-image')
			.filter({ has: page.getByRole('img', { name: 'shot' }) });
		await expect(shot).toBeVisible();
		await expect(shot).not.toHaveAttribute('data-size');
		await expect(shot).not.toHaveAttribute('data-side');
		await expect.poll(() => lines(body)).toEqual(['Before [shot]', 'after']);
		// The caret is at the start of that line.
		await page.keyboard.type('Then ');
		await expect.poll(() => lines(body)).toEqual(['Before [shot]', 'Then after']);
		await saved(page, ws, 'Then after');

		// Two at once: each on a line of its own, the caret on the line after them.
		await page.keyboard.press('ControlOrMeta+End');
		await settle(page);
		await page.keyboard.press('Enter');
		await pasteImages(body, ['east.png', 'west.png']);
		await expect(body.getByRole('img', { name: 'west' })).toBeVisible();
		await page.keyboard.type('Last');
		await expect
			.poll(() => lines(body))
			.toEqual(['Before [shot]', 'Then after', '[east]', '[west]', 'Last']);
		await expect
			.poll(async () => (await apiCall(page, 'GET', `/workspaces/${ws}/pages`)).body.items[0].body)
			.toMatch(
				/^Before !\[shot\]\([^)]+\)\n\nThen after\n\n!\[east\]\([^)]+\)\n\n!\[west\]\([^)]+\)\n\nLast$/
			);

		// Sized with the keys, it stays at the left, with no side.
		const east = body
			.locator('.doc-image')
			.filter({ has: page.getByRole('img', { name: 'east' }) });
		await east.getByRole('img').click();
		await page.keyboard.press('ControlOrMeta+Shift+Period');
		await expect(east).toHaveAttribute('data-size', /^\d+$/);
		const size = await east.getAttribute('data-size');
		await expect(east).not.toHaveAttribute('data-side');
		expect(Math.abs(await fromLeft(east))).toBeLessThan(2);
		// Put in the middle "as it is", the other keeps its own size.
		const west = body
			.locator('.doc-image')
			.filter({ has: page.getByRole('img', { name: 'west' }) });
		await west.getByRole('img').click();
		await bar(page).getByRole('button', { name: 'Where it sits' }).click();
		await bar(page).getByRole('button', { name: 'In the middle' }).click();
		await expect(west).toHaveAttribute('data-side', 'center');
		await expect(west).not.toHaveAttribute('data-size');
		expect(await fromLeft(west)).toBeGreaterThan(20);
		await expect
			.poll(async () => (await apiCall(page, 'GET', `/workspaces/${ws}/pages`)).body.items[0].body)
			.toMatch(
				new RegExp(
					`!\\[east\\]\\([^)]+\\)<!-- mila:image ${size} -->\\n\\n!\\[west\\]\\([^)]+\\)<!-- mila:image auto center -->`
				)
			);

		// Through the Markdown view, edited there, both come back as they were.
		await page.getByRole('button', { name: 'Markdown' }).click();
		const md = page.getByLabel('Page as Markdown');
		await expect(md).toHaveValue(new RegExp(`<!-- mila:image ${size} -->`));
		await md.press('ControlOrMeta+End');
		await md.pressSequentially(' too');
		await page.getByRole('button', { name: 'Markdown' }).click();
		await expect(body.getByText('Last too')).toBeVisible();
		await expect(east).toHaveAttribute('data-size', size!);
		await expect(east).not.toHaveAttribute('data-side');
		await expect(west).toHaveAttribute('data-side', 'center');
		await expect(west).not.toHaveAttribute('data-size');
		await expect(shot).not.toHaveAttribute('data-size');
		await expect(shot).not.toHaveAttribute('data-side');
	});

	test('a comment: a pasted image goes in as it is, with the next words on a line after it', async ({
		browser
	}) => {
		const { page } = await person(browser, 'Sorrel');
		const { ws, project, task } = await seed(page);
		await page.goto(`/projects/${project}?ws=${ws}&task=${task}`);
		const box = panel(page).getByLabel('New comment');
		await box.click();
		await page.keyboard.type('Look here');
		for (let i = 0; i < 'here'.length; i++) await page.keyboard.press('ArrowLeft');
		await settle(page);
		await pasteImages(box, ['heron.png']);
		const heron = box
			.locator('.doc-image')
			.filter({ has: page.getByRole('img', { name: 'heron' }) });
		await expect(heron).toBeVisible();
		await expect(heron).not.toHaveAttribute('data-size');
		await expect.poll(() => lines(box)).toEqual(['Look [heron]', 'here']);
		await page.keyboard.type('and ');
		await expect.poll(() => lines(box)).toEqual(['Look [heron]', 'and here']);

		// Two at once, each on its own line.
		await page.keyboard.press('ControlOrMeta+End');
		await settle(page);
		await page.keyboard.press('Enter');
		await pasteImages(box, ['egret.png', 'stork.png']);
		await expect(box.getByRole('img', { name: 'stork' })).toBeVisible();
		await page.keyboard.type('Done');
		await expect
			.poll(() => lines(box))
			.toEqual(['Look [heron]', 'and here', '[egret]', '[stork]', 'Done']);

		// Sized with the keys, it keeps to the left; the size alone is written.
		await box.getByRole('img', { name: 'heron' }).click();
		await page.keyboard.press('ControlOrMeta+Shift+Period');
		await expect(heron).toHaveAttribute('data-size', /^\d+$/);
		const size = await heron.getAttribute('data-size');
		await page.keyboard.press('ControlOrMeta+Enter');
		await expect
			.poll(
				async () =>
					(await apiCall(page, 'GET', `/workspaces/${ws}/comments?task_id=${task}`)).body.items[0]
						?.body
			)
			.toMatch(
				new RegExp(
					`^Look !\\[heron\\]\\([^)]+\\)<!-- mila:image ${size} -->\\n\\nand here\\n\\n!\\[egret\\]\\([^)]+\\)\\n\\n!\\[stork\\]\\([^)]+\\)\\n\\nDone$`
				)
			);
		const shown = panel(page)
			.getByRole('list', { name: 'Comments' })
			.getByRole('img', { name: 'heron' });
		await expect(shown).toHaveAttribute('data-size', size!);
	});

	test('Insert an image: the caret waits on the line after the image', async ({ browser }) => {
		const { page } = await person(browser, 'Bracken');
		const { ws, project, task } = await seed(page);
		await page.goto(`/projects/${project}?ws=${ws}&task=${task}`);
		const notes = panel(page).getByLabel('Notes', { exact: true });
		await notes.click();
		await page.keyboard.type('/ima');
		await page.keyboard.press('Enter');
		// Two dropped on it at once.
		const picker = page.getByRole('dialog', { name: 'Insert an image' });
		const two = await page.evaluateHandle(
			(list) => {
				const dt = new DataTransfer();
				for (const f of list) {
					const bytes = Uint8Array.from(atob(f.data), (c) => c.charCodeAt(0));
					dt.items.add(new File([bytes], f.name, { type: 'image/png' }));
				}
				return dt;
			},
			[
				{ name: 'north.png', data: pngBuffer(60, 40).toString('base64') },
				{ name: 'south.png', data: pngBuffer(40, 60).toString('base64') }
			]
		);
		await picker.dispatchEvent('dragenter', { dataTransfer: two });
		await picker.dispatchEvent('drop', { dataTransfer: two });
		await expect(notes.getByRole('img', { name: 'south' })).toBeVisible();
		await page.waitForTimeout(700);
		await page.keyboard.type('Beds');
		await expect.poll(() => lines(notes)).toEqual(['[north]', '[south]', 'Beds']);
		// One step to undo takes both images and their lines.
		await page.waitForTimeout(700);
		await page.keyboard.press('ControlOrMeta+z');
		await expect.poll(() => lines(notes)).toEqual(['[north]', '[south]', '']);
		await page.keyboard.press('ControlOrMeta+z');
		await expect(notes.getByRole('img')).toHaveCount(0);
	});
});

test('on a narrow column, a sized image with no side stays at the left; one on a side goes in the middle', async ({
	browser
}) => {
	const { page } = await person(browser, 'Tansy');
	const { ws, project } = await seed(page);
	await page.setViewportSize({ width: 420, height: 800 });
	await page.goto(`/projects/${project}?ws=${ws}&tab=wiki`);
	const body = page.getByLabel('Page', { exact: true });
	await expect(body).toBeVisible();
	let main = '';
	await expect
		.poll(async () => {
			main = (await apiCall(page, 'GET', `/workspaces/${ws}/pages`)).body.items[0]?.id ?? '';
			return main;
		})
		.not.toBe('');
	const src = (name: string) =>
		page.evaluate(
			async ({ to, name, data }) => {
				const form = new FormData();
				const bytes = Uint8Array.from(atob(data), (c) => c.charCodeAt(0));
				form.append('file', new Blob([bytes], { type: 'image/png' }), name);
				const res = await fetch(`/api/v1${to}/attachments`, { method: 'POST', body: form });
				return `/api/v1${to.replace(/\/pages\/.*/, '')}/attachments/${(await res.json()).id}/file`;
			},
			{ to: `/workspaces/${ws}/pages/${main}`, name, data: pngBuffer(80, 50).toString('base64') }
		);
	const plain = await src('plain.png');
	const floated = await src('floated.png');
	await apiCall(page, 'PATCH', `/workspaces/${ws}/pages/${main}`, {
		body: `![plain](${plain})<!-- mila:image 40 -->\n\n![floated](${floated})<!-- mila:image 40 left -->\n\nWords`
	});
	const figure = (name: string) =>
		body.locator('.doc-image').filter({ has: page.getByRole('img', { name }) });
	await expect(figure('plain')).toHaveAttribute('data-size', '40');
	await expect(figure('floated')).toHaveAttribute('data-side', 'left');
	expect(Math.abs(await fromLeft(figure('plain')))).toBeLessThan(2);
	expect(await fromLeft(figure('floated'))).toBeGreaterThan(20);
});
