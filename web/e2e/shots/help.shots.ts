import { expect, test, type Locator, type Page } from '@playwright/test';
import { mkdirSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { appCode } from '../fixtures/totp';
import { drag } from '../helpers';
import {
	api,
	dropTheme,
	PROJECT,
	selectWords,
	sizesJson,
	STATE,
	takeAll,
	TASK,
	THEME,
	type Seed,
	type Shot
} from './shots';

// The pictures in the help topics, in light and dark, in the theme THEME names.
// Each crops away the sidebar and anything showing a key, since a picture can't
// follow a person's own keys.

const OUT = join(import.meta.dirname, '../../static/help-images');
const SIZES = join(import.meta.dirname, '../../src/lib/help/shots.json');

test.use({ storageState: STATE });

/** The Word file's text, in the frame the viewer draws it in. */
const terms = (page: Page) =>
	page.frameLocator('iframe[title="Wholesale terms.docx"]').getByText('Orders over 300 kg');
const main = (page: Page) => page.locator('main');
/** The page beside Settings' list, with its own margins. */
const content = (page: Page) => page.locator('.content');
const settled = async (page: Page) => {
	await expect(page.getByRole('heading', { level: 1 }).first()).toBeAttached();
	await page.waitForLoadState('networkidle');
};
const at = async (page: Page, url: string) => {
	await page.goto(url);
	await settled(page);
};
const screen = (url: (s: Seed) => string) => async (page: Page, s: Seed) => {
	await at(page, url(s));
	return main(page);
};
const settings = (url: (s: Seed) => string) => async (page: Page, s: Seed) => {
	await at(page, url(s));
	return content(page);
};
const project = (s: Seed, query: string, name = PROJECT) =>
	`/projects/${s.projects[name]}?${query}`;
const details = (page: Page) => page.getByRole('complementary', { name: 'Task details' });
const panel = async (page: Page, s: Seed) => {
	await page.goto(project(s, `tab=tasks&task=${s.tasks[TASK]}`));
	await expect(details(page)).toBeVisible();
	return details(page);
};
/** A section of a page or panel, by its heading. */
const section = (within: Page | Locator, heading: string | RegExp) => {
	const page = 'page' in within ? within.page() : within;
	return within
		.locator('section')
		.filter({ has: page.getByRole('heading', { name: heading }) })
		.last();
};
/** A task's panel, in its project, with one section of it in view. */
const box = async (page: Page, s: Seed, title: string, heading: string, name = PROJECT) => {
	await at(page, project(s, `tab=tasks&task=${s.tasks[title]}`, name));
	const part = section(details(page), new RegExp(`^${heading}`));
	await part.evaluate((e) => e.scrollIntoView({ block: 'start' }));
	return part;
};
const wiki = (s: Seed, title: string) => `/wiki?page=${s.pages[title]}`;
const pageText = (page: Page) => page.locator('.wiki .doc-body');
/** A small CSV file, as a spreadsheet would write it. */
const CSV = [
	'Title,Project,Due,Priority,Labels',
	'Order 40 kg of Guji,Roastery,2026-12-10,high,quality',
	'Reprint the 1 kg bag labels,Orders,2026-12-16,low,',
	'Call Tidewater about the March order,Clients,2026-12-11,high,"wholesale, follow up"',
	'Send the December invoices,Bookkeeping,2026-12-31,medium,cash',
	'Book the grinder service,Roastery,,low,equipment'
].join('\n');
/** A page being edited shows its edge in the accent; the pictures leave it out. */
const EDITING = '.doc-body { box-shadow: none !important; border-color: transparent !important; }';
/** Takes the focus off whatever has it, so no focus ring shows. */
const blur = (page: Page) =>
	page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur());
/** Keys, which help's pictures never show. */
const NO_KEYS = '.hint, .end .combo, .menu kbd, kbd { display: none !important; }';

const WIDE = { width: 1180, height: 720 };
const SHOTS: Shot[] = [
	{
		name: 'quick-add',
		// Its last lines show keys.
		style: '.syntax, .foot { display: none !important; }',
		take: async (page) => {
			await page.goto('/');
			await page.getByRole('button', { name: /^New task/ }).click();
			const add = page.getByRole('dialog', { name: 'Add a task' });
			await add.getByLabel('Quick add').fill('Call the broker tomorrow 3pm #orders !high');
			await expect(add).toBeVisible();
			return add;
		}
	},
	{ name: 'list', height: 470, take: screen((s) => project(s, 'tab=tasks')) },
	{
		name: 'board',
		viewport: WIDE,
		height: 510,
		take: screen((s) => project(s, 'tab=tasks&view=board'))
	},
	{ name: 'calendar', take: screen((s) => project(s, 'tab=tasks&view=calendar')) },
	{
		name: 'table',
		viewport: WIDE,
		height: 570,
		take: screen((s) => project(s, 'tab=tasks&view=table'))
	},
	{ name: 'timeline', take: screen((s) => project(s, 'tab=tasks&view=timeline')) },
	{
		name: 'display-panel',
		take: async (page, s) => {
			await at(page, `/views/${s.views['Roastery by area']}`);
			await page.getByRole('button', { name: /^Display/ }).click();
			const display = page.getByRole('group', { name: 'Display' });
			await expect(display).toBeVisible();
			return display;
		}
	},
	{
		name: 'filter-panel',
		viewport: { width: 1000, height: 960 },
		take: async (page, s) => {
			await at(page, `/views/${s.views['Everything by label']}`);
			await page.getByRole('button', { name: /^Filter/ }).click();
			const filter = page.getByRole('group', { name: 'Filter' });
			await expect(filter).toBeVisible();
			return filter;
		}
	},
	{ name: 'upcoming', height: 640, take: screen(() => '/upcoming') },
	{ name: 'my-day', height: 640, take: screen(() => '/today') },
	{
		name: 'phone-schedule',
		viewport: { width: 390, height: 844 },
		take: async (page) => {
			await at(page, '/upcoming');
			// As the topic says: a finger swiping the first task to the left.
			await drag(main(page).locator('[data-task-id]').first(), -220);
			await expect(page.locator('.schedule[popover]')).toBeVisible();
			await page.waitForTimeout(400);
			return page.locator('body');
		}
	},
	{ name: 'task-boxes', height: 560, preferences: { taskPanel: 'boxes' }, take: panel },
	{ name: 'task-summary', height: 560, preferences: { taskPanel: 'summary' }, take: panel },
	{
		name: 'repeat-schedule',
		take: (page, s) => box(page, s, TASK, 'Schedule')
	},
	{
		name: 'dependencies',
		take: (page, s) => box(page, s, 'Holiday box: print run', 'Dependencies', 'Marketing')
	},
	{
		name: 'time-section',
		take: (page, s) => box(page, s, 'Food safety audit', 'Time')
	},
	{
		// Typed, not sent: the draft is emptied after.
		name: 'task-comments',
		style: NO_KEYS,
		take: async (page, s) => {
			const part = await box(page, s, 'Holiday box: packaging design', 'Comments', 'Marketing');
			const write = details(page).getByLabel('New comment');
			await expect(write).toBeVisible();
			await write.click();
			await page.keyboard.type('Fold fixed, sending to the printer');
			await selectWords(page, '[aria-label="New comment"]', 'sending to the printer');
			await expect(details(page).getByRole('toolbar', { name: 'Formatting' })).toBeVisible();
			await part.evaluate((e) => e.scrollIntoView({ block: 'center' }));
			return details(page);
		},
		after: async (page) => {
			const write = details(page).getByLabel('New comment');
			if (await write.isVisible()) {
				await write.click();
				await page.keyboard.press('ControlOrMeta+a');
				await page.keyboard.press('Delete');
			}
		}
	},
	{
		name: 'selection-bar',
		take: async (page, s) => {
			await at(page, project(s, 'tab=tasks'));
			for (const title of [
				'Hire for the second shift',
				'Second roaster, 15 kg',
				'Decide on the second shift'
			])
				await page
					.getByRole('button', { name: title, exact: true })
					.click({ modifiers: ['ControlOrMeta'] });
			await expect(page.getByRole('toolbar', { name: /selected$/ })).toBeVisible();
			return main(page);
		}
	},
	{
		name: 'task-menu',
		style: NO_KEYS,
		viewport: { width: 1000, height: 900 },
		take: async (page, s) => {
			await at(page, project(s, 'tab=tasks'));
			await page.getByRole('button', { name: TASK, exact: true }).click({ button: 'right' });
			await expect(page.getByRole('menu').first()).toBeVisible();
			return main(page);
		}
	},
	{
		name: 'time-page',
		viewport: WIDE,
		height: 640,
		take: async (page) => {
			await at(page, '/time');
			await page
				.getByRole('combobox', { name: 'Period', exact: true })
				.selectOption({ label: 'Last 8 weeks' });
			return main(page);
		}
	},
	{
		name: 'reports-status',
		viewport: WIDE,
		height: 600,
		take: screen(() => '/reports?tab=status')
	},
	{
		name: 'reports-period',
		viewport: WIDE,
		height: 420,
		take: async (page) => {
			await at(page, '/reports?tab=status');
			await page.getByRole('button', { name: /^Period/ }).click();
			await expect(page.getByRole('menu', { name: 'Period' })).toBeVisible();
			return main(page);
		}
	},
	{
		name: 'reports-flow',
		viewport: WIDE,
		height: 590,
		take: screen(() => '/reports?tab=flow')
	},
	{
		name: 'template-manager',
		viewport: WIDE,
		take: async (page, s) => {
			await at(page, `/settings/w/${s.ws}/templates`);
			await page.getByText('Seasonal blend launch').first().click();
			return content(page);
		}
	},
	{ name: 'wiki', take: screen((s) => wiki(s, 'Roast profiles')) },
	{
		name: 'page-toolbar',
		viewport: { width: 1400, height: 720 },
		height: 360,
		style: EDITING,
		// The tree hidden for it, so the toolbar has room for all it holds, then shown again.
		take: async (page, s) => {
			await at(page, wiki(s, 'Roast profiles'));
			await page.getByRole('button', { name: 'Hide pages' }).click();
			await pageText(page).getByRole('heading', { name: 'Batch sizes' }).click();
			await page.keyboard.press('Home');
			return page.getByRole('region', { name: 'Roast profiles' });
		},
		after: async (page, s) => {
			await at(page, wiki(s, 'Roast profiles'));
			await page.getByRole('button', { name: 'Show pages' }).click();
		}
	},
	{
		name: 'insert-image',
		take: async (page, s) => {
			await at(page, wiki(s, 'Roast profiles'));
			await pageText(page).getByRole('heading', { name: 'Batch sizes' }).click();
			await page.getByRole('button', { name: 'Insert' }).click();
			await page
				.getByRole('menuitem', { name: /^Image/ })
				.first()
				.click();
			const dialog = page
				.getByRole('dialog')
				.filter({ has: page.getByRole('heading', { name: 'Insert an image' }) });
			await dialog
				.getByRole('group', { name: 'Where the image comes from' })
				.getByRole('button', { name: 'Files', exact: true })
				.click();
			await dialog.getByRole('button', { name: /^Brand/ }).click();
			await expect(dialog.getByRole('button', { name: /logo\.png/ })).toBeVisible();
			await page.waitForLoadState('networkidle');
			return dialog;
		}
	},
	{
		name: 'image-resize',
		viewport: WIDE,
		top: 160,
		height: 420,
		style: EDITING,
		take: async (page, s) => {
			await at(page, wiki(s, 'Roast profiles'));
			const image = pageText(page).locator('img:not(.ProseMirror-separator)').first();
			await image.evaluate((i) => i.scrollIntoView({ block: 'center' }));
			await image.click();
			await expect(page.getByRole('button', { name: /^Image size/ })).toBeVisible();
			return page.getByRole('region', { name: 'Roast profiles' });
		}
	},
	{
		// The tree hidden for it, then shown again.
		name: 'wiki-comments',
		viewport: { width: 1400, height: 720 },
		style: NO_KEYS + EDITING,
		take: async (page, s) => {
			await at(page, wiki(s, 'Price list'));
			await page.getByRole('button', { name: 'Hide pages' }).click();
			await page.getByRole('button', { name: 'Comments on this page' }).click();
			await page.locator('.wiki .doc-body .comment-mark').first().click();
			await expect(page.getByRole('article', { name: 'Comments on: then Net 15' })).toBeVisible();
			return main(page);
		},
		after: async (page, s) => {
			await at(page, wiki(s, 'Price list'));
			await page.getByRole('button', { name: 'Show pages' }).click();
		}
	},
	{
		name: 'wiki-locked',
		height: 480,
		take: screen((s) => wiki(s, 'Food safety'))
	},
	{ name: 'files', viewport: WIDE, height: 520, take: screen(() => '/files') },
	{
		name: 'files-menu',
		viewport: WIDE,
		height: 560,
		style: NO_KEYS,
		take: async (page) => {
			await at(page, '/files');
			await page
				.getByRole('row')
				.filter({ has: page.getByRole('button', { name: 'Supplier agreement.pdf' }) })
				.click({ button: 'right' });
			await expect(page.getByRole('menu').first()).toBeVisible();
			return main(page);
		}
	},
	{
		name: 'file-viewer',
		viewport: WIDE,
		take: async (page) => {
			await at(page, '/files');
			await page.getByRole('button', { name: 'Wholesale terms.docx' }).click();
			await expect(terms(page)).toBeVisible();
			await page.waitForTimeout(500);
			return main(page);
		}
	},
	{
		name: 'file-checked-out',
		viewport: WIDE,
		take: async (page, s) => {
			await at(page, '/files');
			await page.getByRole('button', { name: 'Wholesale terms.docx' }).click();
			await expect(terms(page)).toBeVisible();
			const id = new URL(page.url()).searchParams.get('file');
			await api(page, 'POST', `/workspaces/${s.ws}/actions/check-out-file`, { file: id });
			await expect(page.getByText('You have this checked out')).toBeVisible();
			await page.waitForTimeout(500);
			return main(page);
		},
		after: async (page, s) => {
			const id = new URL(page.url()).searchParams.get('file');
			await api(page, 'POST', `/workspaces/${s.ws}/actions/check-in-file`, { file: id });
			await expect(page.getByText('You have this checked out')).toBeHidden();
		}
	},
	{
		name: 'import-dry-run',
		viewport: { width: 1180, height: 960 },
		take: async (page, s) => {
			await at(page, `/settings/data/apps?workspace=${s.ws}`);
			await page.getByRole('button', { name: /^A CSV file/ }).click();
			await page
				.locator('input[type=file]')
				.first()
				.setInputFiles({
					name: 'Roastery jobs.csv',
					mimeType: 'text/csv',
					buffer: Buffer.from(CSV)
				});
			const columns = page.getByRole('heading', { name: /^Columns/ }).first();
			await expect(columns).toBeVisible();
			await page.getByRole('button', { name: 'Check the import' }).click();
			await page.waitForLoadState('networkidle');
			await page.waitForTimeout(300);
			await columns.evaluate((h) => h.scrollIntoView({ block: 'start' }));
			return content(page);
		}
	},
	{
		name: 'copy-between',
		viewport: { width: 1400, height: 900 },
		take: async (page) => {
			await at(page, '/settings/data/copy');
			await page.getByRole('checkbox', { name: 'Everything' }).uncheck();
			await page.getByRole('checkbox', { name: /^Roastery/ }).check();
			await page.getByRole('checkbox', { name: /^Workspace wiki/ }).check();
			return content(page);
		}
	},
	{
		name: 'email-to-task',
		viewport: WIDE,
		take: settings((s) => `/settings/w/${s.ws}/email`)
	},
	{
		name: 'email-servers',
		viewport: { width: 1180, height: 1100 },
		take: settings(() => '/settings/admin/email')
	},
	{
		// Filled in, not saved.
		name: 'email-server-form',
		viewport: WIDE,
		take: async (page) => {
			await at(page, '/settings/admin/email');
			await page.getByRole('button', { name: 'Add a sending profile' }).click();
			const form = page.locator('form.form').first();
			await form.getByLabel('Profile name').fill('Postmark');
			await form.getByLabel('Host').fill('smtp.postmarkapp.com');
			await form.getByLabel('Security').selectOption('starttls');
			await form.getByLabel('Port').fill('587');
			await form.getByLabel('User name').fill('a-made-up-server-token');
			await form.getByLabel('Password').fill('a-made-up-server-token');
			await form.getByLabel('From').fill('Bright Anvil <hello@brightanvil.example>');
			await blur(page);
			return form;
		}
	},
	{
		// The shots' server runs with no editor: which to choose, and the lines to set.
		name: 'word-and-excel-editors',
		viewport: WIDE,
		take: settings(() => '/settings/admin/editing')
	},
	{
		// Made, not saved.
		name: 'automations',
		viewport: { width: 1180, height: 1000 },
		take: async (page, s) => {
			await at(page, `/settings/w/${s.ws}/automations`);
			await page.getByRole('button', { name: 'New automation' }).click();
			const builder = page.locator('section.builder');
			await builder.getByLabel('Name', { exact: true }).fill('Ready orders go to Tomasz');
			await builder.getByRole('combobox', { name: 'In', exact: true }).selectOption({
				label: 'Orders'
			});
			await builder.getByRole('combobox', { name: 'When', exact: true }).selectOption('status');
			await builder
				.getByRole('combobox', { name: 'Which', exact: true })
				.selectOption({ label: 'Ready' });
			await builder.getByRole('combobox', { name: 'Change 1', exact: true }).selectOption('assign');
			await builder
				.getByRole('combobox', { name: 'Change 1, which' })
				.selectOption({ label: 'Tomasz Wolny' });
			await blur(page);
			await page.waitForTimeout(500);
			return builder;
		}
	},
	{
		name: 'notification-settings',
		viewport: WIDE,
		take: async (page) => {
			await at(page, '/settings/notifications');
			return section(page, 'What reaches you');
		}
	},
	{
		name: 'notifications',
		take: async (page, s) => {
			await at(page, project(s, 'tab=tasks'));
			await page
				.getByRole('button', { name: /^Notifications/ })
				.first()
				.click();
			const list = page.locator('#notifications');
			await expect(list).toBeVisible();
			return list;
		}
	},
	{
		name: 'notifications-by-workspace',
		viewport: WIDE,
		take: async (page) => {
			await at(page, '/settings/notifications');
			const part = section(page, 'By workspace');
			await part.scrollIntoViewIfNeeded();
			return part;
		}
	},
	{
		name: 'workspace-menu',
		take: async (page, s) => {
			await at(page, project(s, 'tab=tasks'));
			await page.getByRole('button', { name: /^Switch workspace/ }).click();
			const menu = page.locator('#workspace-menu');
			await expect(menu).toBeVisible();
			return menu;
		}
	},
	{
		name: 'theme-picker',
		viewport: WIDE,
		height: 345,
		take: settings(() => '/settings/appearance')
	},
	{
		// A theme of her own, made for the picture, then deleted.
		name: 'theme-editor',
		viewport: WIDE,
		take: async (page) => {
			await at(page, '/settings/appearance');
			await page.getByLabel('Start from').selectOption({ label: 'Catppuccin' });
			await page.getByRole('button', { name: 'New theme' }).click();
			await expect(page).toHaveURL(/\/settings\/themes\/[\w-]+/);
			await page
				.getByRole('navigation', { name: 'Parts of the theme' })
				.getByRole('button', { name: /^Accent/ })
				.click();
			// The accent set by hand, so each color has a row; the first one open.
			await page.getByRole('radio', { name: /^Set by hand/ }).check();
			await page
				.locator('section.settings')
				.getByRole('button', { name: /^Accent\b/ })
				.first()
				.click();
			await page.waitForLoadState('networkidle');
			return page.locator('body');
		},
		after: async (page) => {
			await dropTheme(page, new URL(page.url()).pathname.split('/').pop()!);
		}
	},
	{
		name: 'workspace-themes',
		viewport: WIDE,
		take: settings((s) => `/settings/w/${s.ws}/themes`)
	},
	{
		name: 'api-tokens',
		viewport: { width: 1180, height: 900 },
		take: settings(() => '/settings/tokens')
	},
	{ name: 'bots', viewport: { width: 1180, height: 900 }, take: settings(() => '/settings/bots') },
	{
		name: 'bot-page',
		viewport: { width: 1180, height: 900 },
		take: async (page) => {
			await page.goto('/');
			const { bots } = await api(page, 'GET', '/bots');
			await at(page, `/settings/bots/${bots[0].id}`);
			return content(page);
		}
	},
	{
		// An authenticator app, added once (the guide's pictures may have).
		name: 'second-step',
		viewport: WIDE,
		take: async (page) => {
			await at(page, '/settings/security');
			const now = await api(page, 'GET', '/me/second-step');
			if (!now.steps.length) {
				const setup = await api(page, 'POST', '/me/second-step/apps');
				await api(page, 'POST', `/me/second-step/apps/${setup.setupId}`, {
					code: appCode(setup.secret),
					name: 'Phone'
				});
				await at(page, '/settings/security');
			}
			return section(page, 'Second step');
		}
	},
	{
		// Filled in, not saved: the shots' server has no provider to try.
		name: 'org-sign-in',
		viewport: WIDE,
		take: async (page) => {
			await at(page, '/settings/admin/sign-in');
			const part = section(page, 'Sign in with your organization');
			await part.getByLabel('Provider').selectOption({ label: 'Okta' });
			await part.getByLabel('Button says').fill('Sign in with Okta');
			await part.getByLabel('Issuer').fill('https://brightanvil.okta.com');
			await part.getByLabel('Client ID').fill('0oa1brightanvil');
			await part.getByLabel('Client secret').fill('a client secret');
			await part.getByLabel('Email addresses at').fill('brightanvil.example');
			await blur(page);
			await part.scrollIntoViewIfNeeded();
			return part;
		}
	}
];

test('the pictures in help', async ({ page }) => {
	mkdirSync(OUT, { recursive: true });
	const sizes = await takeAll(page, SHOTS, OUT, {
		viewport: { width: 1000, height: 720 },
		theme: THEME
	});
	writeFileSync(SIZES, sizesJson(sizes));
});
