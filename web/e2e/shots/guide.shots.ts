import { expect, test, type Page } from '@playwright/test';
import { mkdirSync } from 'node:fs';
import { join } from 'node:path';
import { appCode } from '../fixtures/totp';
import {
	another,
	api,
	dropTheme,
	GUEST_STATE,
	PROJECT,
	selectWords,
	STATE,
	takeAll,
	TASK,
	THEME,
	type Seed,
	type Shot
} from './shots';

// The user guide's pictures (docs/guide/images): the whole window, sidebar and
// all, since the guide is read on a wide page. Unlike help's, these may show
// keys: the guide names the keys as they come.

const OUT = join(import.meta.dirname, '../../../docs/guide/images');

test.use({ storageState: STATE });

/** The Word file's text, in the frame the viewer draws it in. */
const terms = (page: Page) =>
	page.frameLocator('iframe[title="Wholesale terms.docx"]').getByText('Orders over 300 kg');
const body = (page: Page) => page.locator('body');
/** Goes to an address and waits for its page to be drawn. */
const at = async (page: Page, url: string) => {
	await page.goto(url);
	await expect(page.getByRole('heading', { level: 1 }).first()).toBeAttached();
	await page.waitForLoadState('networkidle');
};
const whole = (url: (s: Seed) => string) => async (page: Page, s: Seed) => {
	await at(page, url(s));
	return body(page);
};
const project = (s: Seed, query: string, name = PROJECT) =>
	`/projects/${s.projects[name]}?${query}`;
/** A row of a task list, by its task's title. */
const row = (page: Page, title: string) => page.getByRole('button', { name: title, exact: true });
const details = (page: Page) => page.getByRole('complementary', { name: 'Task details' });
/** A task open in its project, its panel scrolled to a section. */
const taskAt = async (page: Page, s: Seed, title: string, section?: RegExp) => {
	await at(page, project(s, `tab=tasks&task=${s.tasks[title]}`));
	await expect(details(page)).toBeVisible();
	if (section) {
		const heading = details(page).getByRole('heading', { name: section }).first();
		await heading.evaluate((h) => h.scrollIntoView({ block: 'start' }));
	}
	return details(page);
};
/** Puts away the browsers `another` made for a picture. */
const putAway = async (page: Page) => {
	for (const other of page.context().browser()!.contexts())
		if (other !== page.context()) await other.close();
};
/** A page being edited shows its edge in the accent; the pictures leave it out. */
const EDITING = '.doc-body { box-shadow: none !important; border-color: transparent !important; }';
/** Takes the focus off whatever has it, so no focus ring shows. */
const blur = (page: Page) =>
	page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur());
const wiki = (s: Seed, title: string) => `/wiki?page=${s.pages[title]}`;
/** The text of a wiki page. */
const pageText = (page: Page) => page.locator('.wiki .doc-body');
/** A comment box in the open task's panel, with some words typed in it. */
const commentBox = async (page: Page, s: Seed, words: string) => {
	await at(page, `/?task=${s.tasks['Northgate: contract and credit check']}`);
	const box = details(page).getByLabel('New comment');
	await box.scrollIntoViewIfNeeded();
	await box.click();
	await page.keyboard.type(words);
	return box;
};
/** Empties the open task's comment box, so no draft is left. */
const emptyComment = async (page: Page) => {
	const box = details(page).getByLabel('New comment');
	await box.click();
	await page.keyboard.press('ControlOrMeta+a');
	await page.keyboard.press('Delete');
};
/** A small CSV file, as a spreadsheet would write it. */
const CSV = [
	'Task,Project,Due,Priority,Tags,Owner',
	'Call Tidewater about the March order,Clients,2026-12-10,High,"wholesale, follow up",Beth Alvarez',
	'Order 40 kg of Guji,Roastery,2026-12-14,Medium,quality,Arjun Mehta',
	'Reprint the 1 kg bag labels,Orders,2026-12-16,Low,,Beth Alvarez',
	'Send the December invoices,Bookkeeping,2026-12-31,High,cash,Tomasz Wolny',
	'Photograph the holiday box,Marketing,2026-12-12,Medium,holiday,Imani Reyes',
	'Book the grinder service,Roastery,,Low,equipment,'
].join('\n');

const SHOTS: Shot[] = [
	// First, while nothing has been deleted for a picture: the pictures after
	// it that make something put it in the trash when they are done.
	{ name: 'trash', take: whole(() => '/trash') },
	{
		// Early too, so its deliveries are the setup's changes, not the pictures'.
		name: 'webhooks',
		take: async (page, s) => {
			await at(page, `/settings/w/${s.ws}/webhooks`);
			await page.getByText('https://hooks.example.com/mila').click();
			await page.waitForLoadState('networkidle');
			return body(page);
		}
	},
	{
		name: 'app',
		take: whole((s) => project(s, `tab=tasks&task=${s.tasks[TASK]}`))
	},
	{ name: 'settings', take: whole((s) => `/settings/w/${s.ws}/general`) },
	{
		name: 'workspace-menu',
		take: async (page, s) => {
			await at(page, project(s, 'tab=tasks'));
			await page.getByRole('button', { name: /^Switch workspace/ }).click();
			await expect(page.locator('#workspace-menu')).toBeVisible();
			return body(page);
		}
	},
	{
		// Made for the picture, then deleted.
		name: 'new-project',
		take: async (page) => {
			await at(page, '/projects');
			await page.getByRole('textbox', { name: 'Name a new project' }).fill('Paint the bedroom');
			await page.keyboard.press('Enter');
			await expect(page).toHaveURL(/\/projects\/[\w-]+/);
			await expect(page.getByRole('heading', { name: 'No tasks yet' })).toBeVisible();
			return body(page);
		},
		after: async (page, s) => {
			const id = new URL(page.url()).pathname.split('/').pop()!;
			await api(page, 'DELETE', `/workspaces/${s.ws}/projects/${id}`);
		}
	},
	{ name: 'projects', take: whole(() => '/projects') },
	{
		name: 'statuses',
		take: async (page, s) => {
			await at(page, project(s, 'tab=tasks'));
			await page.getByRole('button', { name: 'Edit statuses' }).click();
			await expect(page.locator('#status-editor')).toBeVisible();
			return body(page);
		}
	},
	{
		// The panel alone, in a taller window, so every line shows below Schedule and Notes.
		name: 'task-summary',
		preferences: { taskPanel: 'summary' },
		viewport: { width: 1280, height: 1180 },
		take: async (page, s) => taskAt(page, s, TASK)
	},
	{
		name: 'task-subtasks',
		take: async (page, s) => {
			await taskAt(page, s, 'Food safety audit', /^Subtasks/);
			return body(page);
		}
	},
	{
		name: 'schedule-picker',
		take: async (page, s) => {
			await at(page, project(s, 'tab=tasks'));
			await page.locator(`[data-schedule="${s.tasks['Fix the leaking skylight']}"]`).click();
			await expect(page.locator('.schedule[popover]')).toBeVisible();
			return body(page);
		}
	},
	{
		// A custom repeat set for the picture, then taken off again.
		name: 'repeat-custom',
		take: async (page, s) => {
			const panel = await taskAt(page, s, 'Decide on the second shift', /^Schedule/);
			await panel.getByRole('combobox', { name: 'Repeat', exact: true }).selectOption('custom');
			await panel.getByLabel('Repeat every').fill('2');
			await panel.getByLabel('Repeat every').press('Tab');
			await panel.getByRole('combobox', { name: 'Repeat unit' }).selectOption('WEEKLY');
			const days = panel.getByRole('group', { name: 'Repeat on these days' });
			for (const day of [
				'Monday',
				'Tuesday',
				'Wednesday',
				'Thursday',
				'Friday',
				'Saturday',
				'Sunday'
			]) {
				const button = days.getByRole('button', { name: day });
				const want = day === 'Monday' || day === 'Thursday';
				if ((await button.getAttribute('aria-pressed')) !== String(want)) await button.click();
				await expect(button).toHaveAttribute('aria-pressed', String(want));
			}
			const until = new Date(new Date(s.now).getTime() + 91 * 86_400_000);
			await panel.getByLabel('Repeat until').fill(until.toISOString().slice(0, 10));
			await blur(page);
			const schedule = panel.getByRole('heading', { name: /^Schedule/ }).first();
			await schedule.evaluate((h) => h.scrollIntoView({ block: 'start' }));
			return body(page);
		},
		after: async (page, s) => {
			const panel = await taskAt(page, s, 'Decide on the second shift');
			await panel.getByRole('combobox', { name: 'Repeat', exact: true }).selectOption('none');
			await page.waitForLoadState('networkidle');
		}
	},
	{
		name: 'filter-panel',
		take: async (page, s) => {
			await at(page, `/views/${s.views['Urgent and estimated']}`);
			await page.getByRole('button', { name: /^Filter/ }).click();
			await expect(page.getByRole('group', { name: 'Filter' })).toBeVisible();
			return body(page);
		}
	},
	{
		name: 'display-panel',
		take: async (page, s) => {
			await at(page, `/views/${s.views['Urgent and estimated']}`);
			await page.getByRole('button', { name: /^Display/ }).click();
			await expect(page.getByRole('group', { name: 'Display' })).toBeVisible();
			return body(page);
		}
	},
	{ name: 'board-by-field', take: whole((s) => `/views/${s.views['By account owner']}`) },
	{ name: 'my-day', take: whole(() => '/today') },
	{ name: 'upcoming', take: whole(() => '/upcoming') },
	{ name: 'inbox', take: whole(() => '/') },
	{
		// Shown as a board, kept on the device, then back to the list.
		name: 'upcoming-board',
		take: async (page) => {
			await at(page, '/upcoming');
			await page
				.getByRole('group', { name: 'Show as' })
				.getByRole('button', { name: 'Board' })
				.click();
			await expect(page.locator('.board').first()).toBeVisible();
			return body(page);
		},
		after: async (page) => {
			await page
				.getByRole('group', { name: 'Show as' })
				.getByRole('button', { name: 'List' })
				.click();
		}
	},
	{ name: 'list', take: whole((s) => project(s, 'tab=tasks')) },
	{ name: 'board', take: whole((s) => project(s, 'tab=tasks&view=board')) },
	{ name: 'calendar', take: whole((s) => project(s, 'tab=tasks&view=calendar')) },
	{ name: 'table', take: whole((s) => project(s, 'tab=tasks&view=table')) },
	{ name: 'timeline', take: whole((s) => project(s, 'tab=tasks&view=timeline')) },
	{
		name: 'quick-add',
		take: async (page, s) => {
			await at(page, project(s, 'tab=tasks'));
			await page.getByRole('button', { name: /^New task/ }).click();
			const box = page.getByRole('dialog', { name: 'Add a task' });
			await box.getByLabel('Quick add').fill('Order more 1 kg bags friday #orders !high');
			return body(page);
		}
	},
	{
		name: 'quick-add-syntax',
		take: async (page, s) => {
			await at(page, project(s, 'tab=tasks'));
			await page.getByRole('button', { name: /^New task/ }).click();
			const box = page.getByRole('dialog', { name: 'Add a task' });
			await box.getByLabel('Quick add').fill('Clean the grinders every fri remind 1h before');
			await box.getByText('Syntax').click();
			return body(page);
		}
	},
	{ name: 'saved-view', take: whole((s) => `/views/${s.views['Pipeline']}`) },
	{
		name: 'task-time',
		take: async (page, s) => {
			await taskAt(page, s, 'Decide on the second shift', /^Time/);
			return body(page);
		}
	},
	{
		name: 'dependencies',
		take: async (page, s) => {
			await taskAt(page, s, 'Hire for the second shift', /^Dependencies/);
			return body(page);
		}
	},
	{
		name: 'new-from-template',
		take: async (page) => {
			await at(page, '/projects');
			await page.getByRole('button', { name: 'From a template', exact: true }).click();
			const dialog = page.getByRole('dialog').first();
			await expect(dialog).toBeVisible();
			await dialog.getByText('Seasonal blend launch').first().click();
			return body(page);
		}
	},
	{ name: 'wiki', take: whole((s) => wiki(s, 'Roast profiles')) },
	{
		name: 'wiki-page-menu',
		take: async (page, s) => {
			await at(page, wiki(s, 'Roast profiles'));
			await page.getByRole('button', { name: 'More for this page' }).click();
			await expect(page.getByRole('button', { name: 'History' })).toBeVisible();
			return body(page);
		}
	},
	{ name: 'wiki-locked', take: whole((s) => wiki(s, 'Food safety')) },
	{
		// The tree hidden for it, so the comments sit beside the page, then shown again.
		name: 'wiki-comments',
		style: EDITING,
		take: async (page, s) => {
			await at(page, wiki(s, 'Price list'));
			await page.getByRole('button', { name: 'Hide pages' }).click();
			await page.getByRole('button', { name: 'Comments on this page' }).click();
			await page.locator('.wiki .doc-body .comment-mark').first().click();
			await expect(page.getByRole('article', { name: 'Comments on: then Net 15' })).toBeVisible();
			return body(page);
		},
		after: async (page, s) => {
			await at(page, wiki(s, 'Price list'));
			await page.getByRole('button', { name: 'Show pages' }).click();
		}
	},
	{
		name: 'wiki-history',
		take: async (page, s) => {
			await at(page, wiki(s, 'Roast profiles'));
			await page.getByRole('button', { name: 'More for this page' }).click();
			await page.getByRole('button', { name: 'History' }).click();
			await expect(page.getByRole('dialog').first()).toBeVisible();
			await page.waitForTimeout(300);
			return body(page);
		}
	},
	{
		name: 'formatting-bar',
		style: EDITING,
		take: async (page, s) => {
			await at(page, wiki(s, 'Roast profiles'));
			await expect(pageText(page)).toContainText('runs full at 10 kg');
			const bar = page.getByRole('toolbar', { name: 'Formatting' });
			await expect(async () => {
				await selectWords(page, '.wiki .doc-body', 'runs full at 10 kg');
				await expect(bar).toBeVisible({ timeout: 1000 });
			}).toPass({ timeout: 10_000 });
			return body(page);
		}
	},
	{
		name: 'wiki-toolbar',
		style: EDITING,
		take: async (page, s) => {
			await at(page, wiki(s, 'Receiving green coffee'));
			await pageText(page).locator('p').first().click();
			return body(page);
		}
	},
	{
		// On a page made for the picture, then deleted.
		name: 'slash-menu',
		style: EDITING,
		take: async (page, s) => {
			await page.goto('/');
			const made = await api(page, 'POST', `/workspaces/${s.ws}/pages`, {
				title: 'Cupping notes',
				parent_id: s.pages['Procedures'],
				body: 'Cupping on Fridays at 3, in the roastery.\n\nSpoons and cups are on the shelf by the sink.\n'
			});
			await at(page, `/wiki?page=${made.id}`);
			await pageText(page).getByText('Spoons and cups').click();
			await page.keyboard.press('End');
			await page.keyboard.press('Enter');
			await page.keyboard.type('/');
			await expect(page.getByRole('listbox').first()).toBeVisible();
			return body(page);
		},
		after: async (page, s) => {
			const id = new URL(page.url()).searchParams.get('page')!;
			await api(page, 'DELETE', `/workspaces/${s.ws}/pages/${id}`);
		}
	},
	{
		name: 'image-resize',
		style: EDITING,
		take: async (page, s) => {
			await at(page, wiki(s, 'Roast profiles'));
			const image = pageText(page).locator('img:not(.ProseMirror-separator)').first();
			await image.evaluate((i) => i.scrollIntoView({ block: 'center' }));
			await image.click();
			await page.getByRole('button', { name: /^Image size/ }).click();
			return body(page);
		}
	},
	{
		name: 'comments',
		take: async (page, s) => {
			await at(page, `/?task=${s.tasks['Northgate: contract and credit check']}`);
			const panel = details(page);
			const comments = panel.getByRole('heading', { name: /^Comments/ }).first();
			await comments.scrollIntoViewIfNeeded();
			// The comments draw once the editor's parts load, and the box with them.
			await expect(panel.getByRole('checkbox', { name: "Dario's signature" })).toBeVisible();
			await expect(panel.getByLabel('New comment')).toBeVisible();
			return body(page);
		}
	},
	{
		name: 'comment-formatting',
		take: async (page, s) => {
			await commentBox(page, s, 'Before we sign: check the credit limit and the delivery days');
			const bar = details(page).getByRole('toolbar', { name: 'Formatting' });
			await selectWords(page, '[aria-label="New comment"]', 'check the credit limit');
			await expect(bar).toBeVisible();
			return body(page);
		},
		after: emptyComment
	},
	{
		name: 'comment-mention',
		take: async (page, s) => {
			await commentBox(page, s, 'Thanks @');
			await expect(page.getByRole('listbox').first()).toBeVisible();
			return body(page);
		},
		after: emptyComment
	},
	{ name: 'files', take: whole(() => '/files') },
	{ name: 'project-files', take: whole((s) => project(s, 'tab=files')) },
	{
		name: 'files-menu',
		take: async (page) => {
			await at(page, '/files');
			await page
				.getByRole('row')
				.filter({ has: page.getByRole('button', { name: 'Supplier agreement.pdf' }) })
				.click({ button: 'right' });
			await expect(page.getByRole('menu').first()).toBeVisible();
			return body(page);
		}
	},
	{
		name: 'file-viewer',
		take: async (page) => {
			await at(page, '/files');
			await page.getByRole('button', { name: 'Supplier agreement.pdf' }).click();
			await expect(page.locator('canvas').first()).toBeVisible();
			await page.waitForTimeout(500);
			return body(page);
		}
	},
	{
		name: 'file-versions',
		take: async (page) => {
			await at(page, '/files');
			await page.getByRole('button', { name: 'Brand', exact: true }).first().click();
			await page.getByRole('button', { name: 'Brand colors.md' }).click();
			await expect(page.getByRole('heading', { name: 'Versions' })).toBeVisible();
			await page.waitForTimeout(500);
			return body(page);
		}
	},
	{
		name: 'file-checked-out',
		take: async (page, s) => {
			await at(page, '/files');
			await page.getByRole('button', { name: 'Wholesale terms.docx' }).click();
			await expect(terms(page)).toBeVisible();
			const id = new URL(page.url()).searchParams.get('file');
			await api(page, 'POST', `/workspaces/${s.ws}/actions/check-out-file`, { file: id });
			await expect(page.getByText('You have this checked out')).toBeVisible();
			await page.waitForTimeout(500);
			return body(page);
		},
		after: async (page, s) => {
			const id = new URL(page.url()).searchParams.get('file');
			await api(page, 'POST', `/workspaces/${s.ws}/actions/check-in-file`, { file: id });
			await expect(page.getByText('You have this checked out')).toBeHidden();
		}
	},
	{
		name: 'file-attach',
		take: async (page) => {
			await at(page, '/files');
			await page
				.getByRole('row')
				.filter({ has: page.getByRole('button', { name: 'Wholesale price list.csv' }) })
				.click({ button: 'right' });
			await page.getByRole('menuitem', { name: /^Attach to a task or page/ }).click();
			await page.getByRole('searchbox', { name: 'Find a task or page' }).fill('price');
			await page.waitForTimeout(300);
			return body(page);
		}
	},
	{
		name: 'time',
		take: async (page) => {
			await at(page, '/time');
			// Weeks show the chart by week above the table.
			await page
				.getByRole('combobox', { name: 'Period', exact: true })
				.selectOption({ label: 'Last 8 weeks' });
			return body(page);
		}
	},
	{ name: 'project-time', take: whole((s) => project(s, 'tab=time')) },
	{ name: 'reports', take: whole(() => '/reports?tab=status') },
	{
		name: 'report-period',
		take: async (page) => {
			await at(page, '/reports?tab=status');
			await page.getByRole('button', { name: /^Period/ }).click();
			await expect(page.getByRole('menu', { name: 'Period' })).toBeVisible();
			return body(page);
		}
	},
	{ name: 'throughput', take: whole(() => '/reports?tab=flow') },
	{ name: 'workload', take: whole(() => '/reports?tab=workload') },
	{ name: 'templates', take: whole((s) => `/settings/w/${s.ws}/templates`) },
	{ name: 'calendar-feeds', take: whole((s) => `/settings/w/${s.ws}/calendar`) },
	{ name: 'keyboard', take: whole(() => '/settings/keyboard') },
	{ name: 'themes', take: whole(() => '/settings/appearance') },
	{
		// A theme of her own, made for the picture, then deleted.
		name: 'theme-editor',
		take: async (page) => {
			await at(page, '/settings/appearance');
			await page.getByLabel('Start from').selectOption({ label: 'Catppuccin' });
			await page.getByRole('button', { name: 'New theme' }).click();
			await expect(page).toHaveURL(/\/settings\/themes\/[\w-]+/);
			await page
				.getByRole('navigation', { name: 'Parts of the theme' })
				.getByRole('button', { name: /^Pages/ })
				.click();
			await page.waitForLoadState('networkidle');
			return body(page);
		},
		after: async (page) => {
			await dropTheme(page, new URL(page.url()).pathname.split('/').pop()!);
		}
	},
	{ name: 'workspace-themes', take: whole((s) => `/settings/w/${s.ws}/themes`) },
	{ name: 'people', take: whole((s) => `/settings/w/${s.ws}/people`) },
	{
		name: 'admin-general',
		take: whole(() => '/settings/admin')
	},
	{
		name: 'admin-backups',
		take: async (page) => {
			await at(page, '/settings/admin');
			await page
				.getByRole('heading', { name: 'Backups' })
				.evaluate((h) => h.scrollIntoView({ block: 'start' }));
			return body(page);
		}
	},
	{
		name: 'share-project',
		take: async (page, s) => {
			await at(page, project(s, 'tab=tasks', 'Marketing'));
			await page.getByRole('button', { name: /^Share .* with guests$/ }).click();
			await expect(page.getByRole('dialog').first()).toBeVisible();
			return body(page);
		}
	},
	{
		// Lena Hart, a guest, in a browser of her own.
		name: 'guest-projects',
		take: async (page, s) => {
			const guest = await another(page, s, { storage: GUEST_STATE });
			await at(guest, `/projects?ws=${s.ws}`);
			return body(guest);
		},
		after: putAway
	},
	{ name: 'import-apps', take: whole((s) => `/settings/data/apps?workspace=${s.ws}`) },
	{
		name: 'export',
		take: async (page) => {
			await at(page, '/settings/data/export');
			await page.getByRole('radio', { name: /^JSON/ }).check();
			return body(page);
		}
	},
	{
		name: 'csv-import',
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
			await columns.evaluate((h) => h.scrollIntoView({ block: 'start' }));
			return body(page);
		}
	},
	{
		// A taller window, so the whole page shows with the check at its foot.
		name: 'copy-workspaces',
		viewport: { width: 1280, height: 1640 },
		take: async (page) => {
			await at(page, '/settings/data/copy');
			await page.getByRole('checkbox', { name: 'Everything' }).uncheck();
			await page.getByRole('checkbox', { name: /^Marketing/ }).check();
			await page.getByRole('button', { name: 'Check the copy' }).click();
			await page.waitForLoadState('networkidle');
			await expect(page.getByRole('heading', { name: 'The check' })).toBeVisible();
			await page.waitForTimeout(500);
			return body(page);
		}
	},
	{ name: 'archived-project', take: whole((s) => project(s, 'tab=tasks', 'Holiday box 2025')) },
	{
		name: 'palette',
		take: async (page, s) => {
			await at(page, project(s, 'tab=tasks'));
			await page.keyboard.press('Control+k');
			const palette = page.getByRole('dialog').first();
			await expect(palette).toBeVisible();
			await page.keyboard.type('roast');
			await page.waitForTimeout(300);
			return body(page);
		}
	},
	{
		name: 'palette-commands',
		take: async (page, s) => {
			await at(page, project(s, 'tab=tasks'));
			await page.keyboard.press('Control+k');
			await expect(page.getByRole('dialog').first()).toBeVisible();
			await page.waitForTimeout(300);
			return body(page);
		}
	},
	{
		name: 'context-menu',
		take: async (page, s) => {
			await at(page, project(s, 'tab=tasks'));
			await row(page, 'Decide on the second shift').click({ button: 'right' });
			await expect(page.getByRole('menu').first()).toBeVisible();
			return body(page);
		}
	},
	{
		name: 'project-menu',
		take: async (page, s) => {
			await at(page, project(s, 'tab=tasks'));
			await page
				.getByRole('navigation', { name: 'Main' })
				.getByRole('link', { name: PROJECT, exact: true })
				.click({ button: 'right' });
			await expect(page.getByRole('menu').first()).toBeVisible();
			return body(page);
		}
	},
	{
		name: 'selecting',
		take: async (page, s) => {
			await at(page, project(s, 'tab=tasks'));
			for (const title of [
				'Decide on the second shift',
				"Clean the roaster's chaff collector",
				'Food safety audit'
			])
				await row(page, title).click({ modifiers: ['ControlOrMeta'] });
			await expect(page.getByRole('toolbar', { name: /selected$/ })).toBeVisible();
			return body(page);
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
			return body(page);
		}
	},
	{ name: 'notification-settings', take: whole(() => '/settings/notifications') },
	{ name: 'preferences', take: whole(() => '/settings/preferences') },
	{
		name: 'delete-account',
		take: async (page) => {
			await at(page, '/settings/profile');
			await page.getByRole('button', { name: 'Delete my account…' }).click();
			await page.getByRole('button', { name: 'Keep it' }).scrollIntoViewIfNeeded();
			await blur(page);
			return body(page);
		}
	},
	{
		// Filled in, not saved: the shots' server has no provider to try.
		name: 'org-sign-in',
		take: async (page) => {
			await at(page, '/settings/admin/sign-in');
			await page.getByLabel('Button says').fill('Sign in with Okta');
			await page.getByLabel('Issuer').fill('https://roastery.okta.com');
			await page.getByLabel('Client ID').fill('0oa9x2mila7q4cw1d5d7');
			await page.getByLabel('Client secret').fill('a client secret');
			await page.getByLabel('Email addresses at').fill('roastery.example');
			await blur(page);
			// Below the second step's parts on the same tab.
			await page
				.getByRole('heading', { name: 'Sign in with your organization' })
				.evaluate((h) => h.scrollIntoView({ block: 'start' }));
			return body(page);
		}
	},
	{
		name: 'phone',
		viewport: { width: 390, height: 780 },
		take: whole(() => '/upcoming')
	},
	{
		// An authenticator app, added once (a later pass finds it there).
		name: 'second-step',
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
			await expect(page.getByText('10 of 10 left')).toBeVisible();
			return body(page);
		}
	},
	{
		// The page after an email link, for someone with an app, a passkey and
		// recovery codes; what it asks the server is answered here.
		name: 'second-step-code',
		take: async (page) => {
			const me = await api(page, 'GET', '/me');
			await page.route('**/api/v1/auth/second-step', (route) =>
				route.fulfill({ json: { email: me.email, methods: ['app', 'passkey', 'recovery'] } })
			);
			await at(page, '/auth/step');
			await expect(page.getByRole('button', { name: 'Use a passkey instead' })).toBeVisible();
			return body(page);
		},
		after: async (page) => {
			await page.unroute('**/api/v1/auth/second-step');
		}
	},
	{
		// Signed out in a browser of its own, after the second step above.
		name: 'sign-in',
		take: async (page, s) => {
			const out = await another(page, s, { signedOut: true });
			await at(out, '/login');
			const me = await api(page, 'GET', '/me');
			await out.getByLabel(/email/i).first().fill(me.email);
			await blur(out);
			return body(out);
		},
		after: putAway
	},
	{
		name: 'security-devices',
		take: async (page) => {
			await at(page, '/settings/security');
			await page
				.getByRole('heading', { name: /^Signed-in devices/ })
				.evaluate((h) => h.scrollIntoView({ block: 'start' }));
			return body(page);
		}
	},
	{
		name: 'admin-sign-in',
		take: async (page) => {
			await at(page, '/settings/admin/sign-in');
			await page.getByText('Required for everyone').click();
			await expect(page.getByRole('list', { name: "People's second steps" })).toBeVisible();
			return body(page);
		}
	},
	{
		// Three tasks completed offline, in a browser of its own that is put
		// away before they are sent.
		name: 'sync-offline',
		take: async (page, s) => {
			const off = await another(page, s);
			await at(off, project(s, 'tab=tasks'));
			await expect(off.locator('.sync.synced').first()).toBeAttached();
			await off.context().setOffline(true);
			for (const title of [
				'Fix the leaking skylight',
				'Receive the Guji container',
				'Second roaster, 15 kg'
			])
				await off.getByRole('checkbox', { name: title, exact: true }).locator('..').click();
			const dot = off.locator('.sync').first();
			await expect(dot).toContainText(/Offline · \d+ pending/);
			await dot.evaluate((d) => d.scrollIntoView({ block: 'end' }));
			await off.waitForTimeout(500);
			return body(off);
		},
		after: putAway
	},
	{
		name: 'automation-builder',
		take: async (page, s) => {
			await at(page, `/settings/w/${s.ws}/automations`);
			await page.getByRole('button', { name: 'New automation' }).click();
			const builder = page.locator('section.builder');
			await builder.getByLabel('Name', { exact: true }).fill('Clear assignees when shipped');
			await builder.getByRole('combobox', { name: 'In', exact: true }).selectOption({
				label: 'Orders'
			});
			await builder.getByRole('combobox', { name: 'When', exact: true }).selectOption('status');
			await builder
				.getByRole('combobox', { name: 'Which', exact: true })
				.selectOption({ label: 'Shipped' });
			await builder
				.getByRole('combobox', { name: 'Change 1', exact: true })
				.selectOption('unassign');
			await blur(page);
			await builder.evaluate((e) => e.scrollIntoView({ block: 'start' }));
			await page.waitForTimeout(500);
			return body(page);
		}
	},
	{ name: 'automations', take: whole((s) => `/settings/w/${s.ws}/automations`) },
	{ name: 'api-tokens', take: whole(() => '/settings/tokens') },
	{ name: 'email-to-task', take: whole((s) => `/settings/w/${s.ws}/email`) },
	{
		// The page the desktop app opens in the browser, here without the app.
		name: 'desktop-sign-in',
		idle: false,
		take: async (page) => {
			// Its theme comes from what the app's own pages keep on the device.
			await at(page, '/');
			await page.goto(`/desktop?port=45678&state=shotsstateabcdefgh&challenge=${'a'.repeat(43)}`);
			await expect(page.getByRole('heading', { name: 'Sign in to the Mila app?' })).toBeVisible();
			return body(page);
		}
	},
	{ name: 'admin-email', take: whole(() => '/settings/admin/email') },
	// With no editor, as the shots' server runs.
	{ name: 'admin-editing', take: whole(() => '/settings/admin/editing') },
	{ name: 'bots', take: whole(() => '/settings/bots') },
	{
		name: 'bot-page',
		take: async (page) => {
			const { bots } = await api(page, 'GET', '/bots');
			await at(page, `/settings/bots/${bots[0].id}`);
			return body(page);
		}
	},
	{ name: 'admin-bots', take: whole(() => '/settings/admin/bots') }
];

test('the pictures in the guide', async ({ page }) => {
	mkdirSync(OUT, { recursive: true });
	await takeAll(page, SHOTS, OUT, {
		viewport: { width: 1280, height: 800 },
		quality: 0.85,
		theme: THEME
	});
});
