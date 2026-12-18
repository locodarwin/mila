// Phone review of Files: the list, its header and sheets, selecting, an open
// file in each viewer, About and the dialogs, written to PHONE_OUT/<project>/
// as phone.shots.ts writes the rest. Not part of `make shots`.
import { test, type Page } from '@playwright/test';
import { mkdirSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { prefer, seed, STATE } from './shots';

const OUT = process.env.PHONE_OUT ?? '/tmp/phone-shots';
test.use({ storageState: STATE });

type Step = [name: string, run: (page: Page) => Promise<void>];

async function snap(page: Page, dir: string, name: string) {
	await page.waitForTimeout(600);
	await page.screenshot({ path: join(dir, `${name}.png`) });
	try {
		writeFileSync(join(dir, `${name}.aria.txt`), await page.locator('body').ariaSnapshot());
	} catch {
		/* none */
	}
}

const go = (url: string) => async (page: Page) => {
	await page.goto(url, { timeout: 30_000 });
	await page
		.getByRole('heading', { level: 1 })
		.first()
		.waitFor({ state: 'attached', timeout: 20_000 })
		.catch(() => {});
	await page.waitForTimeout(1500);
};

test('phone files', async ({ page }, info) => {
	test.setTimeout(600_000);
	const dir = join(OUT, info.project.name);
	mkdirSync(dir, { recursive: true });
	const s = seed();
	await prefer(page, {
		theme: 'standard',
		customTheme: null,
		scheme: process.env.PHONE_SCHEME ?? 'light'
	});
	const proj = s.projects['Roastery'];
	const then =
		(...fs: ((page: Page) => Promise<void>)[]) =>
		async (page: Page) => {
			for (const f of fs) await f(page);
		};
	const tap =
		(name: string | RegExp, role: 'button' | 'menuitem' | 'link' = 'button') =>
		async (page: Page) => {
			await page
				.getByRole(role, { name, exact: typeof name === 'string' })
				.first()
				.click({
					timeout: 10_000
				});
			await page.waitForTimeout(900);
		};
	const openFile = (name: RegExp) => async (page: Page) => {
		await page.getByRole('button', { name }).first().click();
		await page.waitForTimeout(2500);
	};
	const steps: Step[] = [
		['30-files', go('/files')],
		['31-files-folder', then(go('/files'), openFile(/^Brand /))],
		['32-files-projects', then(go('/files'), openFile(/^Projects /))],
		['32b-files-project-folder', then(go('/files?folder=projects'), openFile(/^Roastery /))],
		['33-files-pdf', then(go('/files'), openFile(/^Supplier agreement\.pdf/))],
		[
			'33b-files-pdf-more',
			then(go('/files'), openFile(/^Supplier agreement\.pdf/), tap('More for this file'))
		],
		[
			'33c-files-pdf-about',
			then(
				go('/files'),
				openFile(/^Supplier agreement\.pdf/),
				tap('More for this file'),
				tap('Versions and details', 'menuitem')
			)
		],
		['34-files-docx', then(go('/files'), openFile(/^Wholesale terms\.docx/))],
		[
			'34b-files-docx-pages',
			then(go('/files'), openFile(/^Wholesale terms\.docx/), tap('Page view'))
		],
		['35-files-csv', then(go('/files'), openFile(/^Wholesale price list\.csv/))],
		['36-files-image', then(go(`/projects/${proj}?tab=files`), openFile(/^Floor plan\.png/))],
		['37-files-upload-menu', then(go('/files'), tap('Upload'))],
		['37b-files-more', then(go('/files'), tap('More for Workspace Files'))],
		[
			'37c-files-search',
			then(go('/files'), tap('Search files'), async (p) => {
				await p.keyboard.type('whole');
				await p.waitForTimeout(600);
			})
		],
		['38-files-hold-menu', then(go('/files'), tap('More for Supplier agreement.pdf'))],
		[
			'39-files-selected',
			then(
				go('/files'),
				tap('More for Workspace Files'),
				tap('Select', 'menuitem'),
				openFile(/^Supplier agreement\.pdf/),
				openFile(/^Wholesale terms\.docx/)
			)
		],
		['39b-project-files', go(`/projects/${proj}?tab=files`)],
		['39c-project-files-folder', then(go(`/projects/${proj}?tab=files`), openFile(/^Specs /))],
		[
			'39d-files-new-folder',
			then(go('/files'), tap('More for Workspace Files'), tap('New folder…', 'menuitem'))
		],
		[
			'39e-files-move',
			then(go('/files'), tap('More for Supplier agreement.pdf'), tap('Move to…', 'menuitem'))
		],
		[
			'39f-files-delete-in-use',
			// A file a task uses asks first, so nothing is deleted for the
			// other phones' pictures, which share the server.
			then(
				go(`/projects/${proj}?tab=files`),
				openFile(/^Specs /),
				tap('More for Afterburner service checklist.md'),
				tap('Delete', 'menuitem')
			)
		]
	];
	for (const [name, run] of steps) {
		try {
			await run(page);
			await snap(page, dir, name);
		} catch (e) {
			writeFileSync(join(dir, `${name}.error.txt`), String(e));
		}
	}
});
