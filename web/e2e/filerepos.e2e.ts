import { expect, test, type Page } from '@playwright/test';
import { mkdirSync, mkdtempSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { axe } from './axe';
import { docx, pdf, png, pptx, workbook } from './fixtures/documents';
import { apiCall, newMember, newPerson, OWNER, SIGNED_OUT } from './helpers';

test.use({ storageState: OWNER });

const text = (name: string, body: string, mimeType = 'text/plain') => ({
	name,
	mimeType,
	buffer: Buffer.from(body)
});

/** Uploads files through Upload, Files…, into the place shown. */
async function upload(page: Page, files: { name: string; mimeType: string; buffer: Buffer }[]) {
	await page.locator('input[type="file"][multiple]').setInputFiles(files);
}

/** A file's row in the list, by its name (on a phone the button says more after it). */
const row = (page: Page, name: string) =>
	page.getByRole('row').filter({
		has: page.getByRole('button', {
			name: new RegExp(`^${name.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}( |$)`)
		})
	});

/** Uploads a file straight through the API, to a place, and returns its ID. */
async function put(
	page: Page,
	ws: string,
	name: string,
	data: Buffer,
	fields: Record<string, string> = {}
): Promise<string> {
	const id = await page.evaluate(
		async ({ ws, name, data, fields }) => {
			const form = new FormData();
			for (const [k, v] of Object.entries(fields)) form.append(k, v);
			form.append('file', new Blob([new Uint8Array(data)]), name);
			const res = await fetch(`/api/v1/workspaces/${ws}/file-uploads`, {
				method: 'POST',
				body: form
			});
			return (await res.json()).file.id as string;
		},
		{ ws, name, data: [...data], fields }
	);
	return id;
}

test('files go up, into folders, as new versions, and to the trash and back', async ({
	browser,
	isMobile
}) => {
	test.skip(isMobile, 'the phone has its own test below');
	test.slow();
	const { page, workspace } = await newPerson(() => browser.newContext(SIGNED_OUT), 'Fern');
	await page.goto(`/files?ws=${workspace.id}`);
	await expect(page.getByRole('heading', { level: 1, name: 'Workspace Files' })).toBeVisible();
	await axe(page);

	await upload(page, [text('notes.txt', 'first'), text('plan.md', '# Plan\n\nWords.')]);
	await expect(row(page, 'notes.txt')).toBeVisible();
	await expect(row(page, 'plan.md')).toBeVisible();
	await expect(page.getByRole('region', { name: 'Uploads' })).toContainText('Done');

	// A folder from the computer keeps its contents.
	const dir = mkdtempSync(join(tmpdir(), 'mila-files-'));
	mkdirSync(join(dir, 'Screens', 'Phone'), { recursive: true });
	writeFileSync(join(dir, 'Screens', 'board.png'), png(40, 30));
	writeFileSync(join(dir, 'Screens', 'Phone', 'list.png'), png(30, 60));
	await page.locator('input[type="file"][webkitdirectory]').setInputFiles(join(dir, 'Screens'));
	await expect(row(page, 'Screens')).toBeVisible();
	await row(page, 'Screens').getByRole('button', { name: 'Screens' }).click();
	await expect(page.getByRole('heading', { level: 1, name: 'Screens' })).toBeVisible();
	await expect(row(page, 'board.png')).toBeVisible();
	await expect(row(page, 'Phone')).toBeVisible();
	await page
		.getByRole('navigation', { name: 'Where in Files' })
		.getByRole('button', { name: 'Workspace Files' })
		.click();
	await expect(page.getByRole('heading', { level: 1, name: 'Workspace Files' })).toBeVisible();

	// A name already here: a new version, then both kept.
	await upload(page, [text('notes.txt', 'second')]);
	const asked = page.getByRole('dialog', { name: 'notes.txt is already here' });
	await expect(asked).toBeVisible();
	await axe(page);
	await asked.getByRole('button', { name: 'Go on' }).click();
	await expect(page.getByRole('region', { name: 'Uploads' })).toContainText('New version');
	await upload(page, [text('notes.txt', 'third')]);
	await asked.getByLabel(/Keep both/).check();
	await asked.getByRole('button', { name: 'Go on' }).click();
	await expect(row(page, 'notes (2).txt')).toBeVisible();

	// The versions: the newest shows, an old one opens.
	await row(page, 'notes.txt').getByRole('button', { name: 'notes.txt' }).click();
	await expect(page.getByText('second')).toBeVisible();
	const about = page.getByRole('complementary', { name: 'About this file' });
	await expect(about.getByRole('listitem')).toHaveCount(2);
	await about.getByRole('button', { name: 'Open version 1' }).click();
	await expect(page.getByText('first', { exact: true })).toBeVisible();
	await axe(page);
	await page.getByRole('button', { name: /^Back to/ }).click();

	// Moving a file into a folder, with the selection.
	await row(page, 'plan.md').getByRole('checkbox').check();
	const bar = page.getByRole('toolbar', { name: 'Selected files' });
	await expect(bar).toContainText('1 selected');
	await bar.getByRole('button', { name: 'Move to…' }).click();
	const move = page.getByRole('dialog', { name: 'Move plan.md' });
	await move.getByText('Screens', { exact: true }).click();
	await move.getByRole('button', { name: 'Move here' }).click();
	await expect(row(page, 'plan.md')).toHaveCount(0);

	// A new folder, renamed; then deleted with what it holds, and back.
	await page.getByRole('button', { name: 'New folder' }).click();
	const naming = page.getByRole('dialog', { name: 'New folder' });
	await naming.getByLabel('Folder name').fill('Drafts');
	await naming.getByRole('button', { name: 'Make folder' }).click();
	await expect(row(page, 'Drafts')).toBeVisible();
	await row(page, 'Screens').click({ button: 'right' });
	await page.getByRole('menuitem', { name: 'Delete' }).click();
	await expect(row(page, 'Screens')).toHaveCount(0);
	await page.goto(`/trash?ws=${workspace.id}`);
	const trashed = page.getByRole('listitem').filter({ hasText: 'Screens' });
	await expect(trashed).toBeVisible();
	await expect(page.getByRole('listitem').filter({ hasText: 'board.png' })).toHaveCount(0);
	await trashed.getByRole('button', { name: 'Restore' }).click();
	await expect(page.getByText('Restored Screens')).toBeVisible();
	await expect(trashed).toHaveCount(0);
	await page.goto(`/files?ws=${workspace.id}`);
	await row(page, 'Screens').getByRole('button', { name: 'Screens' }).click();
	await expect(row(page, 'board.png')).toBeVisible();
	await expect(row(page, 'plan.md')).toBeVisible();

	// Search finds by name, anywhere in Files.
	await page.getByLabel('Search files').fill('list');
	await expect(row(page, 'list.png')).toBeVisible();
	await expect(row(page, 'list.png')).toContainText('Screens › Phone');
	await page.close();
});

test('a long list of versions scrolls inside the panel, ten rows tall', async ({
	browser,
	isMobile
}) => {
	test.skip(isMobile, 'the panel is a sheet on a phone');
	const { page, workspace } = await newPerson(() => browser.newContext(SIGNED_OUT), 'Hazel');
	const ws = workspace.id;
	await page.goto(`/files?ws=${ws}`);
	const id = await put(page, ws, 'log.txt', Buffer.from('save 1'));
	for (let n = 2; n <= 12; n++) {
		await page.evaluate(
			async ({ ws, id, n }) => {
				const form = new FormData();
				form.append('file', new Blob([`save ${n}`]), 'log.txt');
				await fetch(`/api/v1/workspaces/${ws}/files/${id}/versions`, {
					method: 'POST',
					body: form
				});
			},
			{ ws, id, n }
		);
	}
	await page.goto(`/files?ws=${ws}&file=${id}`);
	const about = page.getByRole('complementary', { name: 'About this file' });
	await expect(about.getByRole('listitem')).toHaveCount(12);
	await expect(about.getByRole('heading', { name: /Versions · 12/ })).toBeVisible();
	const box = about.locator('.versions-box');
	const fits = await box.evaluate((el) => {
		const rows = [...el.querySelectorAll('li')];
		const top = el.getBoundingClientRect();
		const inside = (li: Element) => {
			const r = li.getBoundingClientRect();
			return r.top >= top.top - 1 && r.bottom <= top.bottom + 1;
		};
		return {
			scrolls: el.scrollHeight > el.clientHeight,
			tenth: inside(rows[9]),
			eleventh: inside(rows[10])
		};
	});
	expect(fits).toEqual({ scrolls: true, tenth: true, eleventh: false });
	// The oldest is a scroll away, and opens.
	await about.getByRole('button', { name: 'Open version 1', exact: true }).click();
	await expect(page.getByText('save 1', { exact: true })).toBeVisible();
	await axe(page);
	await page.close();
});

test('several old versions are picked and deleted at once, with one undo', async ({
	browser,
	isMobile
}) => {
	test.skip(isMobile, 'the panel is a sheet on a phone');
	const { page, workspace } = await newPerson(() => browser.newContext(SIGNED_OUT), 'Ivy');
	const ws = workspace.id;
	await page.goto(`/files?ws=${ws}`);
	const id = await put(page, ws, 'notes.txt', Buffer.from('save 1'));
	for (let n = 2; n <= 8; n++) {
		await page.evaluate(
			async ({ ws, id, n }) => {
				const form = new FormData();
				form.append('file', new Blob([`save ${n}`]), 'notes.txt');
				await fetch(`/api/v1/workspaces/${ws}/files/${id}/versions`, {
					method: 'POST',
					body: form
				});
			},
			{ ws, id, n }
		);
	}
	await page.goto(`/files?ws=${ws}&file=${id}`);
	const about = page.getByRole('complementary', { name: 'About this file' });
	await expect(about.getByRole('listitem')).toHaveCount(8);
	await about.getByRole('button', { name: 'Select…' }).click();
	// The current version can't be picked.
	await expect(about.getByRole('checkbox')).toHaveCount(7);
	await expect(about.getByText('current, stays')).toBeVisible();
	const drop = about.getByRole('button', { name: /^Delete \d* ?versions?$/ });
	await expect(drop).toBeDisabled();

	await about.getByRole('button', { name: 'all but the newest 5' }).click();
	await expect(drop).toHaveText('Delete 3 versions');
	await about.getByRole('checkbox', { name: /^Version 2 / }).uncheck();
	await expect(drop).toHaveText('Delete 2 versions');
	await expect(about.getByText(/^2 selected · /)).toBeVisible();
	await axe(page);

	await drop.click();
	await expect(page.getByText('Deleted 2 versions')).toBeVisible();
	await expect(about.getByRole('listitem')).toHaveCount(6);
	// The rest keep their numbers.
	await expect(about.getByRole('button', { name: 'Open version 2', exact: true })).toBeVisible();
	await expect(about.getByRole('button', { name: 'Open version 3', exact: true })).toHaveCount(0);
	await expect(about.getByRole('button', { name: 'Select…' })).toBeVisible();

	await page.getByRole('button', { name: 'Undo' }).click();
	await expect(about.getByRole('listitem')).toHaveCount(8);
	await expect(about.getByRole('button', { name: 'Open version 1', exact: true })).toBeVisible();
	await page.close();
});

test('each kind of file opens in its viewer', async ({ browser, isMobile }) => {
	test.skip(isMobile, 'the viewers are the same on a phone');
	test.slow();
	const { page, workspace } = await newPerson(() => browser.newContext(SIGNED_OUT), 'Vera');
	const ws = workspace.id;
	await page.goto(`/files?ws=${ws}`);
	const files: [string, Buffer][] = [
		['Guide.pdf', pdf(['Install', 'On a NAS', 'Backups'])],
		[
			'Roadmap.docx',
			docx(
				'Mila roadmap',
				['MS02: File repos.'],
				[
					['Milestone', 'Tasks'],
					['MS02', '9']
				]
			)
		],
		[
			'Checklist.xlsx',
			workbook([
				{
					name: 'Steps',
					rows: [
						['Step', 'Owner'],
						['Run the nightly', 'Agent']
					]
				},
				{ name: 'Dates', rows: [['When']] }
			])
		],
		['Overview.pptx', pptx()],
		['logo.png', png(120, 80)],
		['Notes.md', Buffer.from('# Describing Mila\n\nA project manager you run yourself.\n')],
		['people.csv', Buffer.from('Name,Role\nAda,Owner\n')],
		['compose.yaml', Buffer.from('services:\n  mila:\n    image: mila\n')],
		['backup.bin', Buffer.from([0, 1, 2, 3])]
	];
	for (const [name, data] of files) await put(page, ws, name, data);
	await page.reload();
	const open = async (name: string) => {
		await page.goto(`/files?ws=${ws}`);
		await row(page, name).getByRole('button', { name }).click();
		await expect(page.getByRole('heading', { name, level: 1 })).toBeVisible();
	};

	await open('Guide.pdf');
	await expect(page.getByRole('toolbar', { name: 'Pages and zoom' })).toContainText('of 3');
	await expect(page.locator('canvas').first()).toBeVisible();
	await axe(page);

	await open('Roadmap.docx');
	const roadmap = page.frameLocator('iframe[title="Roadmap.docx"]');
	await expect(roadmap.getByText('Mila roadmap')).toBeVisible();
	await expect(roadmap.getByRole('cell', { name: 'MS02' })).toBeVisible();

	await open('Checklist.xlsx');
	await expect(page.getByRole('cell', { name: 'Run the nightly' })).toBeVisible();
	await page.getByRole('tab', { name: 'Dates' }).click();
	await expect(page.getByRole('cell', { name: 'When' })).toBeVisible();
	await axe(page);

	await open('Overview.pptx');
	await expect(page.getByText("Mila doesn't show PowerPoint decks yet")).toBeVisible();

	await open('logo.png');
	await expect(page.getByRole('img', { name: 'logo.png' })).toBeVisible();
	await expect(page.getByRole('toolbar', { name: 'Picture' })).toContainText('120 × 80');

	await open('Notes.md');
	await expect(page.getByRole('heading', { name: 'Describing Mila' })).toBeVisible();
	await axe(page);

	await open('people.csv');
	await expect(page.getByRole('cell', { name: 'Ada' })).toBeVisible();

	await open('compose.yaml');
	await expect(page.locator('.code')).toContainText('image: mila');

	await open('backup.bin');
	await expect(page.getByText("Mila can't show this kind of file")).toBeVisible();
	await expect(
		page.getByRole('region', { name: 'backup.bin' }).getByRole('button', { name: 'Download' })
	).toBeVisible();
	await page.close();
});

test("a Word document's styles stay inside its viewer", async ({ browser, isMobile }) => {
	test.skip(isMobile, 'the viewer is the same on a phone');
	const { page, workspace } = await newPerson(() => browser.newContext(SIGNED_OUT), 'Wren');
	const ws = workspace.id;
	// docx-preview writes a style's ID into its CSS as it is, so this one
	// closes its rule and adds one for the whole page, then opens another.
	const styled = docx('Styled', ['Words of a crafted document.'], [], {
		styles:
			'<w:style w:type="paragraph" w:styleId="x{}body{letter-spacing:7px}y"><w:name w:val="crafted"/><w:rPr><w:b/></w:rPr></w:style>',
		links: [
			['Mila on the web', 'https://example.com/mila'],
			['A script', 'javascript:alert(1)']
		]
	});
	await put(page, ws, 'Styled.docx', styled);
	await page.goto(`/files?ws=${ws}`);
	await row(page, 'Styled.docx').getByRole('button', { name: 'Styled.docx' }).click();
	await expect(page.getByRole('heading', { name: 'Styled.docx', level: 1 })).toBeVisible();

	const frame = page.frameLocator('iframe[title="Styled.docx"]');
	await expect(frame.getByText('Words of a crafted document.')).toBeVisible();
	// The rule reaches nothing of Mila's around the document...
	await expect(page.locator('body')).toHaveCSS('letter-spacing', 'normal');
	await expect(page.getByRole('toolbar', { name: 'Document' })).toHaveCSS(
		'letter-spacing',
		'normal'
	);
	// ...only the document's own page, which is its to style.
	await expect(frame.locator('body')).toHaveCSS('letter-spacing', '7px');
	// The app's own fonts reach the frame, so plain text reads as in the app.
	await expect
		.poll(() => frame.locator('body').evaluate((b) => b.ownerDocument.fonts.size))
		.toBeGreaterThan(0);
	// Links still go only to the web, in a tab of their own.
	const web = frame.getByRole('link', { name: 'Mila on the web' });
	await expect(web).toHaveAttribute('href', 'https://example.com/mila');
	await expect(web).toHaveAttribute('target', '_blank');
	await expect(frame.getByText('A script')).toBeVisible();
	await expect(frame.getByRole('link', { name: 'A script' })).toHaveCount(0);
	// A click opens the link in a tab of its own and leaves Mila where it is.
	await page
		.context()
		.route('https://example.com/**', (r) =>
			r.fulfill({ contentType: 'text/html', body: 'elsewhere' })
		);
	const at = page.url();
	const opened = page.context().waitForEvent('page');
	await web.click();
	await (await opened).close();
	expect(page.url()).toBe(at);
	// Keys pressed in the document still reach the app.
	await frame.getByText('Words of a crafted document.').click();
	await page.keyboard.press('?');
	const sheet = page.getByRole('dialog', { name: 'Keyboard shortcuts' });
	await expect(sheet).toBeVisible();
	await page.keyboard.press('Escape');
	await expect(sheet).toBeHidden();
	// Page view off and on draws it again in the same frame.
	await page.getByRole('button', { name: 'Page view' }).click();
	await expect(frame.getByText('Words of a crafted document.')).toBeVisible();
	await expect(page.locator('body')).toHaveCSS('letter-spacing', 'normal');
	await axe(page);
	await page.close();
});

test('text and Markdown are edited in Mila, each save a new version', async ({
	browser,
	isMobile
}) => {
	test.skip(isMobile, 'editing is the same on a phone');
	const { page, workspace } = await newPerson(() => browser.newContext(SIGNED_OUT), 'Edda');
	const ws = workspace.id;
	await page.goto(`/files?ws=${ws}`);
	const md = await put(page, ws, 'Notes.md', Buffer.from('# Notes\n\nFirst words.\n'));
	const txt = await put(page, ws, 'todo.txt', Buffer.from('one\n'));

	await page.goto(`/files?ws=${ws}&file=${md}`);
	await expect(page.getByText('First words.')).toBeVisible();
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await page.keyboard.type(' More words.');
	await page.getByRole('button', { name: 'Save as a new version' }).click();
	await expect(page.getByText('version 2')).toBeVisible();
	const saved = await apiCall(page, 'GET', `/workspaces/${ws}/file-versions?file_id=${md}`);
	expect(saved.body.items).toHaveLength(2);

	await page.goto(`/files?ws=${ws}&file=${txt}`);
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await page.getByLabel('todo.txt, editing').fill('one\ntwo\n');
	await page.getByRole('button', { name: 'Save as a new version' }).click();
	await expect(page.getByText('version 2')).toBeVisible();
	await expect(page.locator('.code')).toContainText('two');
	await page.close();
});

test("a project's Files tab is its folder in Workspace Files, and its guests see only it", async ({
	page,
	browser,
	isMobile
}) => {
	test.skip(isMobile, 'guests are the same on a phone');
	const { page: guest, workspace } = await newMember(
		page,
		() => browser.newContext(SIGNED_OUT),
		'Gale',
		'guest'
	);
	const ws = workspace.id;
	const project = (await apiCall(page, 'POST', `/workspaces/${ws}/projects`, { name: 'Garden' }))
		.body.id as string;
	await apiCall(page, 'POST', `/workspaces/${ws}/projects`, { name: 'Private' });
	await put(page, ws, 'seeds.txt', Buffer.from('tomatoes'), { project_id: project });
	await put(page, ws, 'budget.txt', Buffer.from('secret'));
	const me = (await apiCall(guest, 'GET', '/me')).body.id as string;
	expect(
		(await apiCall(page, 'PUT', `/workspaces/${ws}/projects/${project}/guests/${me}`)).status
	).toBeLessThan(300);

	// The owner: the same file in the Files tab and under Projects.
	await page.goto(`/projects/${project}?ws=${ws}&tab=files`);
	await expect(row(page, 'seeds.txt')).toBeVisible();
	await page.getByRole('link', { name: /Workspace Files › Projects › Garden/ }).click();
	await expect(page.getByRole('heading', { level: 1, name: 'Garden' })).toBeVisible();
	await expect(row(page, 'seeds.txt')).toBeVisible();

	// The guest: Projects with their one project, no Workspace Files.
	await guest.goto(`/files?ws=${ws}`);
	await expect(guest.getByRole('heading', { level: 1, name: 'Projects' })).toBeVisible();
	await expect(row(guest, 'Garden')).toBeVisible();
	await expect(row(guest, 'Private')).toHaveCount(0);
	await expect(guest.getByRole('button', { name: 'Workspace Files' })).toHaveCount(0);
	await guest.goto(`/projects/${project}?ws=${ws}&tab=files`);
	await expect(row(guest, 'seeds.txt')).toBeVisible();
	await upload(guest, [text('rows.txt', 'beds')]);
	await expect(row(guest, 'rows.txt')).toBeVisible();
	const theirs = await apiCall(guest, 'GET', `/workspaces/${ws}/files`);
	expect(theirs.body.items.map((f: { name: string }) => f.name).sort()).toEqual([
		'rows.txt',
		'seeds.txt'
	]);
	await guest.close();
});

test('a file attached to a task shows its newest version, and deleting it warns first', async ({
	browser,
	isMobile
}) => {
	test.skip(isMobile, 'attaching is the same on a phone');
	test.slow();
	const { page, workspace } = await newPerson(() => browser.newContext(SIGNED_OUT), 'Tess');
	const ws = workspace.id;
	await page.goto(`/files?ws=${ws}`);
	const task = (await apiCall(page, 'POST', `/workspaces/${ws}/tasks`, { title: 'Read the brief' }))
		.body.id as string;
	await put(page, ws, 'brief.md', Buffer.from('# Brief\n'));
	await page.reload();
	await row(page, 'brief.md').click({ button: 'right' });
	await page.getByRole('menuitem', { name: 'Attach to a task or page…' }).click();
	const attach = page.getByRole('dialog', { name: 'Attach brief.md' });
	await attach.getByLabel('Find a task or page').fill('brief');
	await attach.getByText('Read the brief').click();
	await attach.getByRole('button', { name: 'Attach' }).click();
	await expect(row(page, 'brief.md')).toContainText('1 task');

	await page.goto(`/files?ws=${ws}&task=${task}`);
	const panel = page.getByRole('list', { name: 'From Files' });
	await expect(panel.getByRole('link', { name: 'brief.md' })).toBeVisible();

	// Deleting it is asked first, naming where it is used.
	await page.goto(`/files?ws=${ws}`);
	await row(page, 'brief.md').getByRole('checkbox').check();
	await page
		.getByRole('toolbar', { name: 'Selected files' })
		.getByRole('button', { name: 'Delete' })
		.click();
	const warn = page.getByRole('dialog', { name: "Delete what's in use?" });
	await expect(warn).toContainText('brief.md is used in 1 task.');
	await warn.getByRole('button', { name: 'Delete' }).click();
	await expect(row(page, 'brief.md')).toHaveCount(0);

	// A task's own attachment goes to Files with Save to Files.
	await page.goto(`/?ws=${ws}&task=${task}`);
	await page.getByLabel('Add a file').setInputFiles(text('scan.txt', 'scanned'));
	await page.getByRole('link', { name: 'scan.txt' }).click({ button: 'right' });
	await page.getByRole('menuitem', { name: 'Save to Files' }).click();
	await expect(page.getByText('Saved scan.txt to Workspace Files')).toBeVisible();
	await page.goto(`/files?ws=${ws}`);
	await expect(row(page, 'scan.txt')).toBeVisible();
	await page.close();
});

test('folder lists show offline, and a file opened once opens offline', async ({
	browser,
	isMobile
}) => {
	test.skip(isMobile, 'offline is the same on a phone');
	const { page, context, workspace } = await newPerson(
		() => browser.newContext(SIGNED_OUT),
		'Otto'
	);
	const ws = workspace.id;
	await page.goto(`/files?ws=${ws}`);
	await page.evaluate(() => navigator.serviceWorker.ready);
	await page.reload();
	await page.waitForFunction(() => navigator.serviceWorker.controller !== null);
	const kept = await put(page, ws, 'kept.txt', Buffer.from('on this device'));
	await put(page, ws, 'never.txt', Buffer.from('not here'));
	await page.goto(`/files?ws=${ws}&file=${kept}`);
	await expect(page.locator('.code')).toContainText('on this device');
	await page.goto(`/files?ws=${ws}`);
	await expect(row(page, 'never.txt')).toBeVisible();

	await context.setOffline(true);
	await page.reload();
	await expect(row(page, 'kept.txt')).toBeVisible();
	await expect(row(page, 'never.txt')).toBeVisible();
	await row(page, 'kept.txt').getByRole('button', { name: 'kept.txt' }).click();
	await expect(page.locator('.code')).toContainText('on this device');
	await page.getByRole('button', { name: /^Back to/ }).click();
	await row(page, 'never.txt').getByRole('button', { name: 'never.txt' }).click();
	await expect(page.getByText("This file hasn't been opened on this device")).toBeVisible();
	await context.setOffline(false);
	await page.close();
});

test('Files on a phone: the list, its folders and a file', async ({ browser, isMobile }) => {
	test.skip(!isMobile, 'for the phone');
	const { page, workspace } = await newPerson(() => browser.newContext(SIGNED_OUT), 'Pia');
	const ws = workspace.id;
	await page.goto(`/files?ws=${ws}`);
	await put(page, ws, 'list.txt', Buffer.from('one'), { path: 'Notes/list.txt' });
	await page.reload();
	await expect(row(page, 'Notes')).toBeVisible();
	await row(page, 'Notes').getByRole('button', { name: 'Notes' }).click();
	await expect(row(page, 'list.txt')).toContainText('3 B');
	// The row's More button names it too: the name's button is the one starting with it.
	await row(page, 'list.txt')
		.getByRole('button', { name: /^list\.txt/ })
		.click();
	await expect(page.locator('.code')).toContainText('one');
	// The file has the whole screen: no tabs, and More holds its buttons.
	await expect(page.getByRole('navigation', { name: 'Main' })).toHaveCount(0);
	await page.getByRole('button', { name: 'More for this file' }).click();
	await page.getByRole('menuitem', { name: 'Versions and details' }).click();
	const about = page.getByRole('complementary', { name: 'About this file' });
	await expect(about).toBeVisible();
	await about.getByRole('button', { name: 'Close About this file' }).click();
	await expect(about).toBeHidden();
	// Back goes to the folder, and its back arrow to the top.
	await page.getByRole('button', { name: 'Back to Notes' }).click();
	await page.getByRole('button', { name: 'Back to Workspace Files' }).click();
	await expect(row(page, 'Notes')).toBeVisible();
	await page.close();
});

test('Files on a phone: Search, and Select with the bar at the bottom', async ({
	browser,
	isMobile
}) => {
	test.skip(!isMobile, 'for the phone');
	const { page, workspace } = await newPerson(() => browser.newContext(SIGNED_OUT), 'Sel');
	const ws = workspace.id;
	await page.goto(`/files?ws=${ws}`);
	await put(page, ws, 'one.txt', Buffer.from('1'));
	await put(page, ws, 'two.txt', Buffer.from('2'));
	await put(page, ws, 'kept.txt', Buffer.from('3'));
	await page.reload();
	await expect(row(page, 'kept.txt')).toBeVisible();
	// No boxes or column names until Select.
	await expect(page.getByRole('checkbox')).toHaveCount(0);
	await expect(page.getByRole('columnheader')).toHaveCount(0);

	// Search opens across the header.
	await page.getByRole('button', { name: 'Search files' }).click();
	await page.getByRole('searchbox', { name: 'Search files' }).fill('kept');
	await expect(row(page, 'kept.txt')).toBeVisible();
	await expect(row(page, 'one.txt')).toHaveCount(0);
	await page.getByRole('button', { name: 'Cancel' }).click();
	await expect(row(page, 'one.txt')).toBeVisible();

	// Select, from More: taps pick, the bar at the bottom acts, the tabs make way.
	await page.getByRole('button', { name: 'More for Workspace Files' }).click();
	await page.getByRole('menuitem', { name: 'Select' }).click();
	await expect(page.getByRole('navigation', { name: 'Main' })).toHaveCount(0);
	await row(page, 'one.txt')
		.getByRole('button', { name: /^one\.txt/ })
		.click();
	await row(page, 'two.txt')
		.getByRole('button', { name: /^two\.txt/ })
		.click();
	await expect(page.getByRole('checkbox', { name: 'Select one.txt' })).toBeChecked();
	await expect(page.getByText('2 selected')).toBeVisible();
	const bar = page.getByRole('toolbar', { name: 'Selected files' });
	await bar.getByRole('button', { name: 'Delete' }).click();
	await expect(page.getByText('Deleted 2 items')).toBeVisible();
	await expect(row(page, 'one.txt')).toHaveCount(0);
	await expect(bar).toHaveCount(0);
	await expect(page.getByRole('navigation', { name: 'Main' })).toBeVisible();
	await expect(row(page, 'kept.txt')).toBeVisible();
	await page.close();
});

test('an admin sets the limits on Files', async ({ page, isMobile }) => {
	test.skip(isMobile, 'limits are the same on a phone');
	// The shared owner is this Mila's admin. A limit no test comes near, put back after.
	await page.goto('/settings/admin');
	await expect(page.getByRole('heading', { name: 'Files', level: 2 })).toBeVisible();
	try {
		await page.getByLabel('Largest file, in MB').fill('5000');
		await page.getByRole('button', { name: 'Save limits' }).click();
		await expect(page.getByText('Files are limited to 4.9 GB a file')).toBeVisible();
		await page.reload();
		await expect(page.getByLabel('Largest file, in MB')).toHaveValue('5000');
		await expect(page.getByLabel("Room for each workspace's files, in MB")).toHaveValue('');
	} finally {
		await apiCall(page, 'PUT', '/admin/files', { workspace: 0, file: 0 });
	}
});
