// Files' right-click menus (a file's, a folder's in the list and the tree,
// the empty space's, several selected, from the keyboard and as a phone's
// sheet) and moving by dragging, with the project tab's and guests' limits.
import { expect, request, test, type Locator, type Page } from '@playwright/test';
import { axe } from './axe';
import { apiCall, INVITER, newPerson, SIGNED_OUT } from './helpers';

const text = (name: string, body: string) => ({
	name,
	mimeType: 'text/plain',
	buffer: Buffer.from(body)
});

/** A row of the list, by its name (on a phone the button says more after it). */
const row = (page: Page, name: string) =>
	page.getByRole('row').filter({
		has: page.getByRole('button', {
			name: new RegExp(`^${name.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}( |$)`)
		})
	});
/** A folder in the tree. */
const node = (page: Page, name: string) =>
	page.getByRole('navigation', { name: 'Folders' }).getByRole('button', { name, exact: true });
const menu = (page: Page, name: RegExp) => page.getByRole('menu', { name });

/** Uploads a file through the API to a place, and returns its ID. */
async function put(page: Page, ws: string, name: string, body: string, fields = {}) {
	return page.evaluate(
		async ({ ws, name, body, fields }) => {
			const form = new FormData();
			for (const [k, v] of Object.entries(fields)) form.append(k, v as string);
			form.append('file', new Blob([body]), name);
			const res = await fetch(`/api/v1/workspaces/${ws}/file-uploads`, {
				method: 'POST',
				body: form
			});
			return (await res.json()).file.id as string;
		},
		{ ws, name, body, fields }
	);
}

/** Drags with the mouse from one thing onto another, as a person does. */
async function dragOnto(page: Page, from: Locator, onto: Locator, check?: () => Promise<void>) {
	const a = (await from.boundingBox())!;
	await page.mouse.move(a.x + 20, a.y + a.height / 2);
	await page.mouse.down();
	await page.mouse.move(a.x + 40, a.y + a.height / 2 + 12, { steps: 4 });
	const b = (await onto.boundingBox())!;
	await page.mouse.move(b.x + 24, b.y + b.height / 2, { steps: 8 });
	await check?.();
	await page.mouse.up();
}

/** Where a file is on the server: its project and folder. */
async function whereIs(page: Page, ws: string, id: string) {
	const f = (await apiCall(page, 'GET', `/workspaces/${ws}/files/${id}`)).body;
	return { project: f.project_id as string | null, folder: f.folder_id as string | null };
}

test.describe('Files menus and moving', () => {
	test.skip(({ isMobile }) => isMobile, 'the phone has its own test below');

	test("a file's, a folder's and the empty space's menus", async ({ browser }) => {
		test.slow();
		const { page, workspace } = await newPerson(() => browser.newContext(SIGNED_OUT), 'Mena');
		const ws = workspace.id;
		await page.goto(`/files?ws=${ws}`);
		const notes = await put(page, ws, 'notes.txt', 'first');
		await put(page, ws, 'a.txt', 'in docs', { path: 'Docs/a.txt' });
		await page.reload();

		// A file's menu.
		await row(page, 'notes.txt').click({ button: 'right' });
		const fileMenu = menu(page, /^notes\.txt, file actions/);
		await expect(fileMenu).toBeVisible();
		await expect(fileMenu.getByRole('menuitem')).toHaveText([
			'Open',
			'Check out and download',
			'Download',
			'Copy link',
			'Attach to a task or page…',
			'Upload a new version…',
			'Rename…',
			'Move to…',
			'Delete'
		]);
		await axe(page);
		if (process.env.LOOK) await page.screenshot({ path: `${process.env.LOOK}/file-menu.png` });
		const chooser = page.waitForEvent('filechooser');
		await fileMenu.getByRole('menuitem', { name: 'Upload a new version…' }).click();
		await (await chooser).setFiles(text('whatever.txt', 'second'));
		await expect(page.getByRole('region', { name: 'Uploads' })).toContainText('New version');
		await expect
			.poll(
				async () =>
					(await apiCall(page, 'GET', `/workspaces/${ws}/file-versions?file_id=${notes}`)).body
						.items.length
			)
			.toBe(2);
		await expect(row(page, 'notes.txt')).toBeVisible();

		// A folder's menu: a folder inside it, and an upload into it.
		await row(page, 'Docs').click({ button: 'right' });
		const folderMenu = menu(page, /^Docs, folder actions/);
		await expect(folderMenu.getByRole('menuitem')).toHaveText([
			'Open',
			'New folder inside…',
			'Upload here',
			'Rename…',
			'Move to…',
			'Delete'
		]);
		await folderMenu.getByRole('menuitem', { name: 'New folder inside…' }).click();
		const naming = page.getByRole('dialog', { name: 'New folder' });
		await naming.getByLabel('Folder name').fill('Inner');
		await naming.getByRole('button', { name: 'Make folder' }).click();
		await expect(page.getByText('Made Inner')).toBeVisible();
		await row(page, 'Docs').click({ button: 'right' });
		await folderMenu.getByRole('menuitem', { name: 'Upload here' }).click();
		const here = page.waitForEvent('filechooser');
		await folderMenu.getByRole('menuitem', { name: 'Files…' }).click();
		await (await here).setFiles(text('b.txt', 'also in docs'));
		await expect(page.getByRole('region', { name: 'Uploads' })).toContainText('Done');
		await expect(row(page, 'b.txt')).toHaveCount(0);
		await row(page, 'Docs').getByRole('button', { name: 'Docs' }).click();
		await expect(row(page, 'Inner')).toBeVisible();
		await expect(row(page, 'b.txt')).toBeVisible();
		await expect(row(page, 'a.txt')).toBeVisible();

		// The empty space: a folder or an upload where you are.
		await page.getByText(/^Drop files or folders anywhere/).click({ button: 'right' });
		const hereMenu = menu(page, /^Docs, folder actions/);
		await expect(hereMenu.getByRole('menuitem')).toHaveText(['New folder…', 'Upload']);
		await page.keyboard.press('Escape');

		// The tree's folders have the same menu: rename one there.
		await node(page, 'Docs').click({ button: 'right' });
		await menu(page, /^Docs, folder actions/)
			.getByRole('menuitem', { name: 'Rename…' })
			.click();
		const rename = page.getByRole('dialog', { name: 'Rename Docs' });
		await rename.getByLabel('Folder name').fill('Papers');
		await rename.getByRole('button', { name: 'Rename' }).click();
		await expect(node(page, 'Papers')).toBeVisible();
		await node(page, 'Projects').click({ button: 'right' });
		await expect(menu(page, /^Projects, folder actions/).getByRole('menuitem')).toHaveText([
			'Open'
		]);
		await page.close();
	});

	test('several selected share a menu, and the keyboard opens menus', async ({ browser }) => {
		const { page, workspace } = await newPerson(() => browser.newContext(SIGNED_OUT), 'Sela');
		const ws = workspace.id;
		await page.goto(`/files?ws=${ws}`);
		const one = await put(page, ws, 'one.txt', '1');
		const two = await put(page, ws, 'two.txt', '2');
		await put(page, ws, 'k.txt', 'k', { path: 'Keep/k.txt' });
		await page.reload();

		await row(page, 'one.txt').getByRole('checkbox').check();
		await row(page, 'two.txt').getByRole('checkbox').check();
		await row(page, 'two.txt').click({ button: 'right' });
		const many = menu(page, /^2 selected, selection actions/);
		await expect(many.getByRole('menuitem')).toHaveText([
			'Download',
			'Copy links',
			'Attach to a task or page…',
			'Move to…',
			'Delete'
		]);
		await many.getByRole('menuitem', { name: 'Move to…' }).click();
		const move = page.getByRole('dialog', { name: 'Move 2 items' });
		await move.getByText('Keep', { exact: true }).click();
		await move.getByRole('button', { name: 'Move here' }).click();
		await expect(page.getByText('Moved 2 items to Keep')).toBeVisible();
		await expect(row(page, 'one.txt')).toHaveCount(0);
		await expect.poll(async () => (await whereIs(page, ws, one)).folder).not.toBeNull();
		const keep = (await whereIs(page, ws, one)).folder;
		await expect.poll(async () => (await whereIs(page, ws, two)).folder).toBe(keep);

		// Shift+F10 and the Menu key, from a row and from the tree; Escape goes back.
		const open = row(page, 'Keep').getByRole('button', { name: 'Keep' });
		await open.focus();
		await page.keyboard.press('Shift+F10');
		const actions = menu(page, /^Keep, folder actions/);
		await expect(actions.getByRole('menuitem', { name: 'Open' })).toBeFocused();
		await page.keyboard.press('ArrowDown');
		await expect(actions.getByRole('menuitem', { name: 'New folder inside…' })).toBeFocused();
		await page.keyboard.press('Escape');
		await expect(actions).toBeHidden();
		await expect(open).toBeFocused();
		await node(page, 'Keep').focus();
		await page.keyboard.press('ContextMenu');
		await expect(actions).toBeVisible();
		await page.keyboard.press('ArrowDown');
		await page.keyboard.press('ArrowDown');
		await page.keyboard.press('ArrowRight');
		await expect(actions.getByRole('menuitem', { name: 'Files…' })).toBeVisible();
		await page.keyboard.press('Escape');
		await page.close();
	});

	test('dragging moves files and folders onto a folder in the list or the tree', async ({
		browser
	}) => {
		test.slow();
		const { page, workspace } = await newPerson(() => browser.newContext(SIGNED_OUT), 'Dara');
		const ws = workspace.id;
		await page.goto(`/files?ws=${ws}`);
		const project = (await apiCall(page, 'POST', `/workspaces/${ws}/projects`, { name: 'Garden' }))
			.body.id as string;
		const plan = await put(page, ws, 'plan.md', '# Plan');
		const list = await put(page, ws, 'list.txt', 'seeds');
		const beds = await put(page, ws, 'beds.txt', 'beds');
		await put(page, ws, 'x.txt', 'x', { path: 'Archive/Old/x.txt' });
		await put(page, ws, 'y.txt', 'y', { path: 'Drafts/y.txt' });
		await page.reload();

		// Onto a folder in the list: it is outlined and the note says where.
		await dragOnto(
			page,
			row(page, 'plan.md').getByRole('button', { name: 'plan.md' }),
			row(page, 'Drafts'),
			async () => {
				await expect(row(page, 'Drafts')).toHaveClass(/target/);
				await expect(page.locator('.drag-note')).toContainText('Move to Drafts');
				if (process.env.LOOK) await page.screenshot({ path: `${process.env.LOOK}/drag.png` });
				// A drag inside Mila is no upload.
				await expect(page.getByText('Drop to upload to')).toHaveCount(0);
			}
		);
		await expect(page.getByText('Moved plan.md to Drafts')).toBeVisible();
		await expect(row(page, 'plan.md')).toHaveCount(0);
		await expect.poll(async () => (await whereIs(page, ws, plan)).folder).not.toBeNull();
		const drafts = (await whereIs(page, ws, plan)).folder;
		expect(drafts).not.toBeNull();
		await expect(page.getByRole('heading', { level: 1, name: 'Workspace Files' })).toBeVisible();

		// Onto a project's folder in the tree: anything can go anywhere from Workspace Files.
		await dragOnto(
			page,
			row(page, 'list.txt').getByRole('button', { name: 'list.txt' }),
			node(page, 'Garden')
		);
		await expect(page.getByText('Moved list.txt to Garden')).toBeVisible();
		await expect.poll(() => whereIs(page, ws, list)).toEqual({ project, folder: null });

		// A folder with what is in it, into the project; then back, undone.
		await dragOnto(
			page,
			row(page, 'Archive').getByRole('button', { name: 'Archive' }),
			node(page, 'Garden')
		);
		await expect(page.getByText('Moved Archive to Garden')).toBeVisible();
		await expect
			.poll(
				async () =>
					(await apiCall(page, 'GET', `/workspaces/${ws}/files`)).body.items.find(
						(f: { name: string }) => f.name === 'x.txt'
					).project_id
			)
			.toBe(project);
		await page
			.locator('.toaster .item')
			.filter({ hasText: 'Moved Archive to Garden' })
			.getByRole('button', { name: 'Undo' })
			.click();
		await expect(row(page, 'Archive')).toBeVisible();
		// The undo goes up too: each folder back before what was in it.
		await expect
			.poll(
				async () =>
					(await apiCall(page, 'GET', `/workspaces/${ws}/files`)).body.items.find(
						(f: { name: string }) => f.name === 'x.txt'
					).project_id
			)
			.toBeNull();
		await expect(page.getByText(/could not be saved/)).toHaveCount(0);
		await node(page, 'Archive').click();
		await page.getByRole('button', { name: 'Show the folders in Archive' }).click();
		await expect(node(page, 'Old')).toBeVisible();
		await node(page, 'Old').click();
		await expect(row(page, 'x.txt')).toBeVisible();
		await page
			.getByRole('navigation', { name: 'Where in Files' })
			.getByRole('button', { name: 'Workspace Files' })
			.click();

		// A selection goes together.
		await row(page, 'beds.txt').getByRole('checkbox').check();
		await row(page, 'Drafts').getByRole('checkbox').check();
		await dragOnto(
			page,
			row(page, 'beds.txt').getByRole('button', { name: 'beds.txt' }),
			node(page, 'Archive')
		);
		await expect(page.getByText('Moved 2 items to Archive')).toBeVisible();
		await expect.poll(async () => (await whereIs(page, ws, beds)).folder).not.toBeNull();
		const archive = (await whereIs(page, ws, beds)).folder;
		expect((await whereIs(page, ws, plan)).folder).toBe(drafts);
		await expect
			.poll(
				async () =>
					(await apiCall(page, 'GET', `/workspaces/${ws}/folders/${drafts}`)).body.parent_id
			)
			.toBe(archive);

		// Refused: a folder into one inside it, and onto Projects. Nothing moves.
		await expect(node(page, 'Old')).toBeVisible();
		await dragOnto(
			page,
			row(page, 'Archive').getByRole('button', { name: 'Archive' }),
			node(page, 'Old'),
			async () => {
				await expect(page.locator('.drag-note')).toContainText('can’t go inside itself');
				if (process.env.LOOK) await page.screenshot({ path: `${process.env.LOOK}/refused.png` });
			}
		);
		await expect(page.getByText('A folder can’t go inside itself.')).toBeVisible();
		await dragOnto(
			page,
			row(page, 'Archive').getByRole('button', { name: 'Archive' }),
			node(page, 'Projects')
		);
		await expect(page.getByText(/Projects holds a folder for each project/)).toBeVisible();
		await expect(row(page, 'Archive')).toBeVisible();

		// Up a level by the path above the list.
		await node(page, 'Archive').click();
		await dragOnto(
			page,
			row(page, 'beds.txt').getByRole('button', { name: 'beds.txt' }),
			page
				.getByRole('navigation', { name: 'Where in Files' })
				.getByRole('button', { name: 'Workspace Files' })
		);
		await expect(page.getByText('Moved beds.txt to Workspace Files')).toBeVisible();
		await expect.poll(() => whereIs(page, ws, beds)).toEqual({ project: null, folder: null });
		await page.close();
	});

	test("on a project's Files tab, moves stay in the project", async ({ browser }) => {
		const { page, workspace } = await newPerson(() => browser.newContext(SIGNED_OUT), 'Pola');
		const ws = workspace.id;
		await page.goto(`/files?ws=${ws}`);
		const project = (await apiCall(page, 'POST', `/workspaces/${ws}/projects`, { name: 'Garden' }))
			.body.id as string;
		await apiCall(page, 'POST', `/workspaces/${ws}/projects`, { name: 'House' });
		const seeds = await put(page, ws, 'seeds.txt', 'tomatoes', { project_id: project });
		await put(page, ws, 'w.txt', 'w', { project_id: project, path: 'Beds/w.txt' });
		await put(page, ws, 'own.txt', 'own', { path: 'Mine/own.txt' });
		await page.goto(`/projects/${project}?ws=${ws}&tab=files`);

		// Move to lists the project's folders alone.
		await row(page, 'seeds.txt').click({ button: 'right' });
		await menu(page, /^seeds\.txt/)
			.getByRole('menuitem', { name: 'Move to…' })
			.click();
		const move = page.getByRole('dialog', { name: 'Move seeds.txt' });
		await expect(move.getByRole('radio')).toHaveCount(2);
		await expect(move.getByText('Garden', { exact: true })).toBeVisible();
		await expect(move.getByText('Beds', { exact: true })).toBeVisible();
		await expect(move.getByText('Workspace Files')).toHaveCount(0);
		await expect(move.getByText('House')).toHaveCount(0);
		await expect(move.getByText('Mine')).toHaveCount(0);
		await move.getByRole('button', { name: 'Cancel' }).click();

		// A drag onto a folder of the project moves it; the tab's top is Files.
		await dragOnto(
			page,
			row(page, 'seeds.txt').getByRole('button', { name: 'seeds.txt' }),
			row(page, 'Beds')
		);
		await expect(page.getByText('Moved seeds.txt to Beds')).toBeVisible();
		await expect.poll(async () => (await whereIs(page, ws, seeds)).folder).not.toBeNull();
		expect((await whereIs(page, ws, seeds)).project).toBe(project);
		await row(page, 'Beds').getByRole('button', { name: 'Beds' }).click();
		await dragOnto(
			page,
			row(page, 'seeds.txt').getByRole('button', { name: 'seeds.txt' }),
			page
				.getByRole('navigation', { name: 'Where in Files' })
				.getByRole('button', { name: 'Files' })
		);
		await expect(page.getByText('Moved seeds.txt to Files')).toBeVisible();
		await expect.poll(() => whereIs(page, ws, seeds)).toEqual({ project, folder: null });
		await page.close();
	});

	test('a moved file stays attached to its tasks and pages, and its links still open it', async ({
		browser
	}) => {
		const { page, workspace } = await newPerson(() => browser.newContext(SIGNED_OUT), 'Atla');
		const ws = workspace.id;
		await page.goto(`/files?ws=${ws}`);
		const project = (await apiCall(page, 'POST', `/workspaces/${ws}/projects`, { name: 'Garden' }))
			.body.id as string;
		const brief = await put(page, ws, 'brief.md', '# Brief\n\nSow in spring.\n');
		const task = (
			await apiCall(page, 'POST', `/workspaces/${ws}/tasks`, { title: 'Read the brief' })
		).body.id as string;
		// The workspace wiki's main page, made when the wiki is first opened.
		await page.goto(`/wiki?ws=${ws}`);
		let pageId = '';
		await expect
			.poll(async () => {
				pageId = (await apiCall(page, 'GET', `/workspaces/${ws}/pages`)).body.items[0]?.id ?? '';
				return pageId;
			})
			.not.toBe('');
		await page.goto(`/files?ws=${ws}`);
		for (const [kind, body] of [
			['task-files', { task_id: task, file_id: brief }],
			['page-files', { page_id: pageId, file_id: brief }]
		] as const) {
			const res = await apiCall(page, 'POST', `/workspaces/${ws}/${kind}`, body);
			expect(res.status, JSON.stringify(res.body)).toBe(201);
		}
		// A link copied before the move.
		const before = `/files?ws=${ws}&file=${brief}`;
		await page.reload();

		await dragOnto(
			page,
			row(page, 'brief.md').getByRole('button', { name: 'brief.md' }),
			node(page, 'Garden')
		);
		await expect(page.getByText('Moved brief.md to Garden')).toBeVisible();

		await page.goto(`/?ws=${ws}&task=${task}`);
		const fromFiles = page
			.getByRole('list', { name: 'From Files' })
			.getByRole('link', { name: 'brief.md' });
		await expect(fromFiles).toHaveAttribute(
			'href',
			new RegExp(`/projects/${project}\\?tab=files&file=${brief}`)
		);
		await page.goto(`/wiki?ws=${ws}&page=${pageId}`);
		const onPage = page
			.getByRole('region', { name: 'Files' })
			.getByRole('link', { name: 'brief.md' });
		await expect(onPage).toHaveAttribute(
			'href',
			new RegExp(`/projects/${project}\\?tab=files&file=${brief}`)
		);
		await onPage.click();
		await expect(page.getByText('Sow in spring.')).toBeVisible();
		await page.goto(before);
		await expect(page.getByText('Sow in spring.')).toBeVisible();
		await page.close();
	});

	test('a move made offline goes up when back online', async ({ browser }) => {
		const { page, context, workspace } = await newPerson(
			() => browser.newContext(SIGNED_OUT),
			'Offa'
		);
		const ws = workspace.id;
		await page.goto(`/files?ws=${ws}`);
		const note = await put(page, ws, 'note.txt', 'n');
		await put(page, ws, 'z.txt', 'z', { path: 'Later/z.txt' });
		await page.reload();
		await expect(row(page, 'note.txt')).toBeVisible();
		await context.setOffline(true);
		await dragOnto(
			page,
			row(page, 'note.txt').getByRole('button', { name: 'note.txt' }),
			row(page, 'Later')
		);
		await expect(page.getByText('Moved note.txt to Later')).toBeVisible();
		await expect(row(page, 'note.txt')).toHaveCount(0);
		await context.setOffline(false);
		await expect.poll(async () => (await whereIs(page, ws, note)).folder).not.toBeNull();
		await page.close();
	});

	test('files dropped in from the computer still upload', async ({ browser }) => {
		const { page, workspace } = await newPerson(() => browser.newContext(SIGNED_OUT), 'Upta');
		await page.goto(`/files?ws=${workspace.id}`);
		await expect(page.getByRole('heading', { level: 1, name: 'Workspace Files' })).toBeVisible();
		const files = page.getByRole('region', { name: 'Workspace Files' });
		const transfer = await page.evaluateHandle(() => {
			const dt = new DataTransfer();
			dt.items.add(new File(['dropped'], 'dropped.txt', { type: 'text/plain' }));
			return dt;
		});
		await files.dispatchEvent('dragenter', { dataTransfer: transfer });
		await expect(page.getByText('Drop to upload to Workspace Files')).toBeVisible();
		await files.dispatchEvent('drop', { dataTransfer: transfer });
		await expect(row(page, 'dropped.txt')).toBeVisible();
		await page.close();
	});
});

test('guests move only within the projects shared with them', async ({ browser, isMobile }) => {
	test.skip(isMobile, 'guests are the same on a phone');
	const { page: guest, workspace } = await newPerson(
		() => browser.newContext(SIGNED_OUT),
		'Gita',
		'guest'
	);
	const ws = workspace.id;
	const baseURL = test.info().project.use.baseURL!;
	const api = await request.newContext({
		baseURL,
		storageState: INVITER,
		extraHTTPHeaders: { Origin: baseURL }
	});
	const made = async (name: string) =>
		(await (await api.post(`/api/v1/workspaces/${ws}/projects`, { data: { name } })).json())
			.id as string;
	const garden = await made('Garden');
	const house = await made('House');
	await made('Private');
	const me = (await apiCall(guest, 'GET', '/me')).body.id as string;
	for (const p of [garden, house])
		expect(
			(await api.put(`/api/v1/workspaces/${ws}/projects/${p}/guests/${me}`)).status()
		).toBeLessThan(300);
	const up = await api.post(`/api/v1/workspaces/${ws}/file-uploads`, {
		multipart: {
			project_id: garden,
			file: { name: 'seeds.txt', mimeType: 'text/plain', buffer: Buffer.from('tomatoes') }
		}
	});
	const seeds = (await up.json()).file.id as string;
	await api.dispose();

	await guest.goto(`/files?ws=${ws}`);
	await expect(guest.getByRole('heading', { level: 1, name: 'Projects' })).toBeVisible();
	// A project's folder: open, a folder inside, an upload; never renamed or deleted here.
	await row(guest, 'Garden').click({ button: 'right' });
	await expect(menu(guest, /^Garden, folder actions/).getByRole('menuitem')).toHaveText([
		'Open',
		'New folder inside…',
		'Upload here'
	]);
	await guest.keyboard.press('Escape');
	await row(guest, 'Garden').getByRole('button', { name: 'Garden' }).click();
	await expect(row(guest, 'seeds.txt')).toBeVisible();

	// Move to has their projects, no Workspace Files.
	await row(guest, 'seeds.txt').click({ button: 'right' });
	await menu(guest, /^seeds\.txt/)
		.getByRole('menuitem', { name: 'Move to…' })
		.click();
	const move = guest.getByRole('dialog', { name: 'Move seeds.txt' });
	await expect(move.getByText('Garden', { exact: true })).toBeVisible();
	await expect(move.getByText('House', { exact: true })).toBeVisible();
	await expect(move.getByText('Workspace Files')).toHaveCount(0);
	await expect(move.getByText('Private')).toHaveCount(0);
	await move.getByRole('button', { name: 'Cancel' }).click();

	// Onto Projects is refused; onto their other project, it goes.
	await dragOnto(
		guest,
		row(guest, 'seeds.txt').getByRole('button', { name: 'seeds.txt' }),
		node(guest, 'Projects')
	);
	await expect(guest.getByText(/Projects holds a folder for each project/)).toBeVisible();
	await dragOnto(
		guest,
		row(guest, 'seeds.txt').getByRole('button', { name: 'seeds.txt' }),
		node(guest, 'House')
	);
	await expect(guest.getByText('Moved seeds.txt to House')).toBeVisible();
	await expect.poll(async () => (await whereIs(guest, ws, seeds)).project).toBe(house);
	await guest.close();
});

test('on a phone, holding a file brings its menu up as a sheet', async ({ browser, isMobile }) => {
	test.skip(!isMobile, 'phones only');
	const { page, workspace } = await newPerson(() => browser.newContext(SIGNED_OUT), 'Hola');
	const ws = workspace.id;
	await page.goto(`/files?ws=${ws}`);
	await put(page, ws, 'held.txt', 'held');
	await put(page, ws, 'k.txt', 'k', { path: 'Keep/k.txt' });
	await page.reload();
	const name = row(page, 'held.txt').getByRole('button', { name: /^held\.txt/ });
	await expect(name).toBeVisible();
	const box = (await name.boundingBox())!;
	await page.evaluate(
		async ([px, py]) => {
			const el = document.elementFromPoint(px, py)!;
			const opts = {
				bubbles: true,
				pointerType: 'touch',
				clientX: px,
				clientY: py,
				isPrimary: true
			};
			el.dispatchEvent(new PointerEvent('pointerdown', opts));
			await new Promise((r) => setTimeout(r, 650));
			el.dispatchEvent(new PointerEvent('pointerup', opts));
		},
		[box.x + box.width / 2, box.y + box.height / 2]
	);
	const sheet = menu(page, /^held\.txt, file actions/);
	await expect(sheet).toBeVisible();
	await expect(page.locator('.cmenu.sheet')).toBeVisible();
	await expect(page.getByRole('heading', { level: 1, name: 'held.txt' })).toHaveCount(0);
	await sheet.getByRole('menuitem', { name: 'Move to…' }).click();
	const move = page.getByRole('dialog', { name: 'Move held.txt' });
	await move.getByText('Keep', { exact: true }).click();
	await move.getByRole('button', { name: 'Move here' }).click();
	await expect(page.getByText('Moved held.txt to Keep')).toBeVisible();
	await page.close();
});
