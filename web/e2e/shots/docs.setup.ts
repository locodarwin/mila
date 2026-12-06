import {
	expect,
	test as setup,
	type APIRequestContext,
	type Browser,
	type Page
} from '@playwright/test';
import { readFileSync, readdirSync, renameSync, writeFileSync } from 'node:fs';
import { execFileSync } from 'node:child_process';
import { join } from 'node:path';
import { inflateRawSync } from 'node:zlib';
import { api, DATA, GUEST_STATE, SAMPLE, SEED, SHOTS_SERVER, STATE } from './shots';

// The workspace the documentation's pictures show: scripts/sample-data.py's
// small business, a coffee roaster, imported as its owner, Imani Reyes. An
// import keeps one person (syncer/restore.go), so the others are invited here
// and given back what the import credited to Imani: their comments and their
// time, written again by each of them, and work of their own to do.

interface Row {
	entity: string;
	id: string;
	fields: Record<string, unknown>;
}
interface Person {
	id: string;
	name: string;
	email: string;
	role: string;
}

/** The export's workspace.json, read from its zip with only what Node has. */
function readSample(): { rows: Row[]; people: Person[] } {
	const zip = readFileSync(SAMPLE);
	// The central directory's end, then the entry named workspace.json.
	const end = zip.lastIndexOf(Buffer.from([0x50, 0x4b, 0x05, 0x06]));
	let at = zip.readUInt32LE(end + 16);
	for (let n = zip.readUInt16LE(end + 10); n > 0; n--) {
		const nameLength = zip.readUInt16LE(at + 28);
		const skip = nameLength + zip.readUInt16LE(at + 30) + zip.readUInt16LE(at + 32);
		const name = zip.toString('utf8', at + 46, at + 46 + nameLength);
		if (name === 'workspace.json') {
			const local = zip.readUInt32LE(at + 42);
			const method = zip.readUInt16LE(at + 10);
			const size = zip.readUInt32LE(at + 20);
			const start = local + 30 + zip.readUInt16LE(local + 26) + zip.readUInt16LE(local + 28);
			const data = zip.subarray(start, start + size);
			return JSON.parse((method === 8 ? inflateRawSync(data) : data).toString('utf8'));
		}
		at += 46 + skip;
	}
	throw new Error('the sample has no workspace.json');
}

/** The newest sign-in or invite link emailed to an address. */
async function linkTo(email: string) {
	let link = '';
	await expect
		.poll(
			() => {
				const dir = join(DATA, 'mail');
				for (const f of readdirSync(dir).sort().reverse()) {
					const text = readFileSync(join(dir, f), 'utf8');
					const found = text.match(/https?:\/\/\S+token=[\w-]+/)?.[0];
					if (text.includes(`To: ${email}\r\n`) && found) return (link = found);
				}
				return '';
			},
			{ message: `an invitation to ${email}` }
		)
		.not.toBe('');
	return link;
}

/** A person invited into the workspace, who joins in a browser of their own. */
async function joins(browser: Browser, owner: Page, ws: string, p: Person) {
	await api(owner, 'POST', `/workspaces/${ws}/invites`, { email: p.email, role: p.role });
	const context = await browser.newContext({ storageState: { cookies: [], origins: [] } });
	const page = await context.newPage();
	await page.goto(await linkTo(p.email));
	await page.getByLabel('Your name').fill(p.name);
	await page.getByRole('button', { name: /^Join/ }).click();
	const arrives = p.role === 'guest' ? 'Projects' : 'Inbox';
	await expect(page.getByRole('heading', { level: 1, name: arrives, exact: true })).toBeVisible();
	return page;
}

/** A small, steady stream of numbers, so the same run makes the same work. */
function numbers(seed: number) {
	let x = seed;
	return () => {
		x = (x * 1103515245 + 12345) % 2147483648;
		return x / 2147483648;
	};
}

const day = (d: Date) => d.toISOString().slice(0, 10);

/** Wholesale terms as a Word document, from scripts/sample_files.py. */
const TERMS = `
import sys
sys.path.insert(0, 'scripts')
import sample_files as sf
sys.stdout.buffer.write(sf.docx('Wholesale terms', 'Imani Reyes', [
    ('title', 'Wholesale terms'),
    ('p', ['For cafes, hotels and grocers buying ', ('10 kg a month or more', 'b'), '.']),
    ('h1', 'Prices'),
    ('table', [['Blend', 'per kg', 'Over 100 kg'], ['Foundry House', '17.20', '16.40'],
               ['Daybreak', '17.90', '17.10'], ['Night Shift', '18.10', '17.30'],
               ['Ethiopia Guji', '24.50', '23.20']]),
    ('h1', 'Paying'),
    ('bullet', 'New accounts prepay for three months, then Net 15.'),
    ('bullet', 'Hotels and grocers get Net 30 after a credit check.'),
    ('bullet', 'Orders over 300 kg are invoiced half up front.'),
    ('h1', 'Delivery'),
    ('p', 'We roast on Tuesdays and Fridays and ship the same day. Orders in by noon Monday go out that week.'),
]))
`;

interface Made {
	w: string;
	ws: string;
	rows: (entity: string) => Row[];
	projects: Map<string, string>;
	pages: Map<string, Page>;
	byName: Map<string, string>;
	userOf: Map<string, string>;
}

/** Selects some words of the open wiki page, as a drag would. */
async function selectWords(page: Page, words: string) {
	await page.evaluate((w) => {
		const root = document.querySelector('.wiki .doc-body')!;
		const walk = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
		for (let n = walk.nextNode(); n; n = walk.nextNode()) {
			const at = (n.textContent ?? '').indexOf(w);
			if (at < 0) continue;
			const range = document.createRange();
			range.setStart(n, at);
			range.setEnd(n, at + w.length);
			getSelection()!.removeAllRanges();
			getSelection()!.addRange(range);
			return;
		}
		throw new Error(`no such words: ${w}`);
	}, words);
}

/**
 * The rest of what the pictures show that the sample has no room for: page
 * history, comments on a page and a locked page, rules and their runs, a
 * bot, tokens, a webhook, calendar feeds, email servers and email to task,
 * a backup, and a second workspace whose notifications are off.
 */
async function more(owner: Page, request: APIRequestContext, m: Made) {
	const { w, ws } = m;
	const person = (name: string) => m.userOf.get(m.byName.get(name)!)!;
	const pageOf = (name: string) => m.pages.get(m.byName.get(name)!)!;
	const idOf = (entity: string, field: string, value: string) =>
		m.rows(entity).find((r) => r.fields[field] === value && !r.fields.deleted_at)!.id;
	const me = person('Imani Reyes');
	const orders = m.projects.get('Orders')!;

	// Roast profiles edited since the import, by Arjun and then Imani, so its
	// history has versions to compare.
	const roast = idOf('page', 'title', 'Roast profiles');
	const edit = async (as: Page, changes: [string, string][]) => {
		const now = await api(as, 'GET', `${w}/pages/${roast}`);
		let body: string = now.body;
		for (const [from, to] of changes) {
			expect(body).toContain(from);
			body = body.replace(from, to);
		}
		await api(as, 'PATCH', `${w}/pages/${roast}`, { body });
	};
	await edit(pageOf('Arjun Mehta'), [
		[
			'The 12 kg roaster runs full at 10 kg.',
			'The 12 kg roaster runs full at 10 kg, and at 9 kg for the darker roasts.'
		]
	]);
	await edit(owner, [
		['is working from.', 'is planning around.'],
		['| Decaf Swiss Water | 185 C', '| Decaf Swiss Water | 188 C']
	]);

	// Comments on the Price list: one on some of its words, answered by
	// Tomasz, and one on the whole page from Beth.
	const prices = idOf('page', 'title', 'Price list');
	await owner.goto(`/wiki?ws=${ws}&page=${prices}`);
	await expect(owner.locator('.wiki .doc-body')).toContainText('then Net 15');
	const comment = owner
		.getByRole('toolbar', { name: 'Formatting' })
		.getByRole('button', { name: 'Comment' });
	await expect(async () => {
		await selectWords(owner, 'then Net 15');
		await expect(comment).toBeVisible({ timeout: 1000 });
	}).toPass({ timeout: 20_000 });
	await comment.click();
	await owner
		.getByLabel('Your comment on the selected words')
		.fill('Should hotels prepay too, or go straight to Net 30?');
	await owner
		.getByRole('form', { name: 'New comment' })
		.getByRole('button', { name: 'Comment' })
		.click();
	await expect(owner.getByRole('article', { name: 'Comments on: then Net 15' })).toBeVisible();
	let thread = '';
	await expect
		.poll(async () => {
			const threads = (await api(owner, 'GET', `${w}/page-threads?page_id=${prices}`)).items as {
				id: string;
				quote: string;
			}[];
			thread = threads.find((t) => t.quote === 'then Net 15')?.id ?? '';
			return thread;
		})
		.not.toBe('');
	const tomasz = pageOf('Tomasz Wolny');
	await api(tomasz, 'POST', `${w}/page-comments`, {
		page_id: prices,
		thread_id: thread,
		author_id: person('Tomasz Wolny'),
		body: 'Straight to Net 30 once the credit check clears.'
	});
	const beth = pageOf('Beth Alvarez');
	const whole = await api(beth, 'POST', `${w}/page-threads`, {
		page_id: prices,
		created_by: person('Beth Alvarez'),
		quote: '',
		anchor: ''
	});
	await api(beth, 'POST', `${w}/page-comments`, {
		page_id: prices,
		thread_id: whole.id,
		author_id: person('Beth Alvarez'),
		body: 'Can we add the decaf prices here too?'
	});

	// Accounts owned by the people who look after Clients and the orders,
	// not all by Imani, whom the import credited with them.
	const ownerField = idOf('custom_field', 'name', 'Account owner');
	const owned = m
		.rows('custom_field_value')
		.filter((v) => v.fields.field_id === ownerField && !v.fields.deleted_at);
	for (const [i, v] of owned.entries())
		if (i % 3)
			await api(owner, 'PATCH', `${w}/custom-field-values/${v.id}`, {
				value: person(i % 3 === 1 ? 'Tomasz Wolny' : 'Beth Alvarez')
			});

	// Food safety, locked against accidents.
	await api(owner, 'PATCH', `${w}/pages/${idOf('page', 'title', 'Food safety')}`, {
		locked_by: me
	});

	// A webhook, before the changes below, so its log has deliveries.
	await api(owner, 'POST', `${w}/webhooks`, {
		url: 'https://hooks.example.com/mila',
		events: ['task']
	});

	// Two rules, and the label one started once.
	const label = (name: string) => idOf('label', 'name', name);
	await api(owner, 'POST', `${w}/automations`, {
		name: 'Rush orders go to Beth',
		project_id: orders,
		enabled: true,
		made_by: me,
		rule: {
			when: { on: 'label', value: label('rush') },
			then: [
				{ do: 'assign', value: person('Beth Alvarez') },
				{ do: 'priority', value: 'urgent' }
			]
		}
	});
	await api(owner, 'POST', `${w}/automations`, {
		name: 'Email gets a follow up',
		enabled: true,
		made_by: me,
		rule: { when: { on: 'email' }, then: [{ do: 'add_label', value: label('follow up') }] }
	});
	const rushed = m
		.rows('task')
		.find(
			(t) =>
				t.fields.project_id === orders &&
				!t.fields.completed_at &&
				!t.fields.deleted_at &&
				!t.fields.parent_id &&
				!m
					.rows('task_label')
					.some((l) => l.fields.task_id === t.id && l.fields.label_id === label('rush'))
		)!;
	await api(owner, 'POST', `${w}/task-labels`, { task_id: rushed.id, label_id: label('rush') });

	// Email to task: an address for Orders that takes mail from a shared
	// address too, and a message that came to it.
	const address = await api(owner, 'POST', `${w}/email-to-task/addresses`, {
		projectId: orders,
		assignToMe: false
	});
	await api(owner, 'PATCH', `${w}/email-to-task/addresses/${address.id}`, {
		projectId: orders,
		assignToMe: false,
		senders: ['orders@brightanvil.example']
	});
	const mail = [
		'From: Imani Reyes <imani@example.com>',
		`To: ${address.address}`,
		'Subject: Tidewater: 300 kg for March',
		`Message-ID: <${Date.now()}@example.com>`,
		`Date: ${new Date().toUTCString().replace('GMT', '+0000')}`,
		'',
		'Tidewater would like 300 kg of Foundry House in March, in 5 kg bags.',
		''
	].join('\r\n');
	writeFileSync(join(DATA, 'inbox', 'tidewater.tmp'), mail);
	renameSync(join(DATA, 'inbox', 'tidewater.tmp'), join(DATA, 'inbox', 'tidewater.eml'));
	await expect
		.poll(async () => (await api(owner, 'GET', `${w}/email-to-task`)).recent.length, {
			timeout: 20_000
		})
		.toBeGreaterThan(0);

	// A bot, with a task of its own and two tokens, the first used once.
	const made = await api(owner, 'POST', '/bots', {
		name: 'Roast planner',
		workspaces: [{ workspaceId: ws, role: 'member' }],
		token: { name: 'Planner', canWrite: true }
	});
	await api(owner, 'POST', `/bots/${made.bot.id}/tokens`, {
		name: 'Laptop',
		canWrite: false,
		expiresInDays: 30
	});
	await api(owner, 'POST', `${w}/task-assignees`, {
		task_id: idOf('task', 'title', "Clean the roaster's chaff collector"),
		user_id: made.bot.id
	});
	const used = await request.get(`/api/v1${w}/projects`, {
		headers: { Authorization: `Bearer ${made.token.secret}` }
	});
	expect(used.status(), await used.text()).toBe(200);

	// Tokens of Imani's own.
	await api(owner, 'POST', '/me/tokens', {
		name: 'Roast log sync',
		canWrite: true,
		workspaceIds: [ws],
		expiresInDays: 90
	});
	await api(owner, 'POST', '/me/tokens', {
		name: 'Inventory sheet',
		canWrite: false,
		expiresInDays: 365
	});

	// Calendar feeds: her own tasks, and the Orders project's.
	await api(owner, 'POST', `${w}/calendar-feeds`, { scope: 'me' });
	await api(owner, 'POST', `${w}/calendar-feeds`, { scope: 'project', targetId: orders });

	// Email servers beside the server's own: two to send through, one to read.
	const from = 'Bright Anvil <hello@brightanvil.example>';
	await api(owner, 'POST', '/admin/email-servers', {
		kind: 'sending',
		name: 'Postmark',
		settings: {
			transport: 'smtp',
			host: 'smtp.postmarkapp.com',
			port: 587,
			security: 'starttls',
			usernameSecret: true,
			from
		},
		password: 'a-made-up-server-token'
	});
	await api(owner, 'POST', '/admin/email-servers', {
		kind: 'sending',
		name: 'Office relay',
		settings: {
			transport: 'smtp',
			host: 'relay.brightanvil.example',
			port: 25,
			security: 'starttls',
			from
		}
	});
	await api(owner, 'POST', '/admin/email-servers', {
		kind: 'receiving',
		name: 'Tasks mailbox',
		settings: {
			transport: 'imap',
			host: 'imap.brightanvil.example',
			port: 993,
			security: 'tls',
			username: 'tasks@brightanvil.example',
			auth: 'password',
			mailbox: 'INBOX',
			address: 'tasks+{token}@brightanvil.example',
			poll: 60,
			after: 'keep'
		},
		password: 'a made-up password'
	});

	// A Word document in Files, written by the sample's own file maker.
	const terms = execFileSync('python3', ['-I', '-c', TERMS], { cwd: join(DATA, '../..') });
	const uploaded = await owner.request.post(`/api/v1${w}/file-uploads`, {
		headers: { Origin: SHOTS_SERVER },
		multipart: {
			path: 'Wholesale terms.docx',
			file: {
				name: 'Wholesale terms.docx',
				mimeType: 'application/vnd.openxmlformats-officedocument.wordprocessingml.document',
				buffer: terms
			}
		}
	});
	expect(uploaded.status(), await uploaded.text()).toBeLessThan(300);

	// A backup, so Settings, Admin lists one.
	await api(owner, 'POST', '/admin/backups');

	// Imani's Personal workspace tells her nothing.
	const workspaces = (await api(owner, 'GET', '/workspaces')) as { id: string; name: string }[];
	const personal = workspaces.find((x) => x.id !== ws)!.id;
	const settings = await api(owner, 'GET', '/me/settings/notifications');
	await api(owner, 'PUT', '/me/settings/notifications', {
		kinds: settings.kinds,
		digest: settings.digest,
		weekly: settings.weekly,
		bots: settings.bots,
		workspaces: { ...settings.workspaces, [personal]: 'off' }
	});

	// Some of her notifications read, some not.
	const list = await api(owner, 'GET', '/me/notifications');
	const items = (Array.isArray(list) ? list : list.items) as { id: string }[];
	for (const n of items.filter((_, i) => i % 3 === 2))
		await api(owner, 'POST', `/me/notifications/${n.id}/read`);
}

setup('make the workspace the documentation shows', async ({ page, browser, request }) => {
	setup.setTimeout(240_000);
	const sample = readSample();
	const exporter = sample.people[0];

	// The first account, from the one-time link the server logs.
	let link = '';
	await expect
		.poll(() => {
			const log = readFileSync(join(DATA, 'server.log'), 'utf8');
			link = log.match(/http:\/\/localhost:4177\/setup\?token=[\w-]+/)?.[0] ?? '';
			return link;
		})
		.not.toBe('');
	await page.goto(link);
	await page.getByLabel('Name').fill(exporter.name);
	await page.getByLabel('Email').fill(exporter.email);
	await page.getByRole('button', { name: 'Create account' }).click();
	await page.getByRole('button', { name: 'Skip for now' }).click();
	await expect(page.getByRole('heading', { name: 'Inbox', exact: true })).toBeVisible();

	// The sample, under its own IDs, so the rows below can be found by theirs.
	const upload = await page.request.post('/api/v1/imports', {
		headers: { Origin: SHOTS_SERVER },
		multipart: {
			ids: 'keep',
			file: { name: 'sample.zip', mimeType: 'application/zip', buffer: readFileSync(SAMPLE) }
		}
	});
	expect(upload.status(), await upload.text()).toBe(202);
	let ws = '';
	await expect
		.poll(
			async () => {
				const list = (await api(page, 'GET', '/me/imports')) as {
					status: string;
					workspaceId?: string;
					error?: string;
				}[];
				expect(list[0].status, list[0].error).not.toBe('failed');
				ws = list[0].status === 'ready' ? (list[0].workspaceId ?? '') : '';
				return ws;
			},
			{ timeout: 60_000 }
		)
		.not.toBe('');
	const w = `/workspaces/${ws}`;

	// Everyone else joins.
	const pages = new Map<string, Page>([[exporter.id, page]]);
	for (const p of sample.people.slice(1)) pages.set(p.id, await joins(browser, page, ws, p));
	const members = (await api(page, 'GET', `${w}/members`)) as { userId: string; name: string }[];
	const userOf = new Map(
		sample.people.map((p) => [p.id, members.find((m) => m.name === p.name)!.userId])
	);

	const rows = (entity: string) => sample.rows.filter((r) => r.entity === entity);
	const tasks = new Map(rows('task').map((r) => [r.id, r]));
	const projectOf = (taskId: string) => tasks.get(taskId)?.fields.project_id as string;

	// A guest gets the projects their comments and time are in.
	const others = (r: Row, field: string) =>
		r.fields[field] !== exporter.id && pages.has(r.fields[field] as string);
	const theirs = [
		...rows('comment').filter((r) => others(r, 'author_id')),
		...rows('time_entry').filter((r) => others(r, 'user_id')),
		...rows('project_time_entry').filter((r) => others(r, 'user_id'))
	];
	for (const p of sample.people.filter((p) => p.role === 'guest')) {
		const projects = new Set(
			theirs
				.filter((r) => (r.fields.author_id ?? r.fields.user_id) === p.id)
				.map((r) => (r.fields.project_id as string) ?? projectOf(r.fields.task_id as string))
		);
		for (const project of projects)
			await api(page, 'PUT', `${w}/projects/${project}/guests/${userOf.get(p.id)}`);
	}

	// Comments and time, each written again by whoever wrote it, in the order they were.
	const comments = rows('comment')
		.filter((r) => others(r, 'author_id') && !r.fields.deleted_at)
		.toSorted((a, b) => String(a.fields.created_at).localeCompare(String(b.fields.created_at)));
	for (const c of comments) {
		await api(page, 'DELETE', `${w}/comments/${c.id}`);
		await api(pages.get(c.fields.author_id as string)!, 'POST', `${w}/comments`, {
			task_id: c.fields.task_id,
			body: c.fields.body
		});
	}
	for (const t of rows('time_entry').filter((r) => others(r, 'user_id') && !r.fields.deleted_at)) {
		await api(page, 'DELETE', `${w}/time-entries/${t.id}`);
		await api(pages.get(t.fields.user_id as string)!, 'POST', `${w}/time-entries`, {
			task_id: t.fields.task_id,
			day: t.fields.day,
			minutes: t.fields.minutes,
			note: t.fields.note ?? ''
		});
	}
	for (const t of rows('project_time_entry').filter(
		(r) => others(r, 'user_id') && !r.fields.deleted_at
	)) {
		await api(page, 'DELETE', `${w}/project-time-entries/${t.id}`);
		await api(pages.get(t.fields.user_id as string)!, 'POST', `${w}/project-time-entries`, {
			project_id: t.fields.project_id,
			day: t.fields.day,
			minutes: t.fields.minutes,
			note: t.fields.note ?? ''
		});
	}

	// Work of their own: each member looks after a project or two, with some
	// of its open tasks theirs and time logged on them over the last eight weeks.
	const projects = new Map(rows('project').map((r) => [r.fields.name as string, r.id]));
	const byName = new Map(sample.people.map((p) => [p.name, p.id]));
	const looksAfter: [string, string[]][] = [
		['Tomasz Wolny', ['Clients', 'Hiring']],
		['Beth Alvarez', ['Orders', 'Marketing']],
		['Arjun Mehta', ['Roastery']]
	];
	const assigned = new Set(rows('task_assignee').map((r) => r.fields.task_id as string));
	const random = numbers(7);
	const today = new Date();
	for (const [name, names] of looksAfter) {
		const person = byName.get(name)!;
		const mine: string[] = [];
		for (const project of names.map((n) => projects.get(n)!)) {
			const open = [...tasks.values()].filter(
				(t) =>
					t.fields.project_id === project &&
					!t.fields.completed_at &&
					!t.fields.deleted_at &&
					!assigned.has(t.id)
			);
			for (const [i, t] of open.entries()) {
				if (i % 3 === 2) continue;
				await api(page, 'POST', `${w}/task-assignees`, {
					task_id: t.id,
					user_id: userOf.get(person)
				});
				mine.push(t.id);
			}
		}
		const as = pages.get(person)!;
		for (let week = 8; week >= 0; week--) {
			for (let n = 0; n < 3 && mine.length; n++) {
				const on = new Date(today.getTime() - (week * 7 + Math.floor(random() * 5)) * 86_400_000);
				if (on > today) continue;
				await api(as, 'POST', `${w}/time-entries`, {
					task_id: mine[Math.floor(random() * mine.length)],
					day: day(on),
					minutes: 30 + 15 * Math.floor(random() * 10),
					note: ''
				});
			}
		}
	}

	// What the sample can't hold, made here so that every picture finds it as
	// the same run left it: things that need a sign-in from the last ten
	// minutes, things other people write, and things on this server only.
	await more(page, request, { w, ws, rows, projects, pages, byName, userOf });
	// A guest's own browser, for the picture of what a guest sees.
	const guest = sample.people.find((p) => p.role === 'guest')!;
	const lena = pages.get(guest.id)!;
	await lena.goto(`/projects?ws=${ws}`);
	await lena.getByRole('button', { name: 'No thanks' }).click();
	await expect(lena.getByRole('button', { name: 'No thanks' })).toBeHidden();
	await lena.context().storageState({ path: GUEST_STATE });

	// Where the pictures go, by name.
	const named = (entity: string, field: string) =>
		Object.fromEntries(
			rows(entity)
				.filter((r) => !r.fields.deleted_at)
				.map((r) => [r.fields[field] as string, r.id])
		);
	await page.goto(`/?ws=${ws}`);
	await expect(page.locator('.sync.synced').first()).toBeAttached();
	// The sample suggests a workspace theme; answered, so its notice stays out of the pictures.
	await page.getByRole('button', { name: 'No thanks' }).click();
	await expect(page.getByRole('button', { name: 'No thanks' })).toBeHidden();
	for (const other of pages.values()) if (other !== page) await other.context().close();
	writeFileSync(
		SEED,
		JSON.stringify({
			ws,
			now: new Date().toISOString(),
			projects: named('project', 'name'),
			tasks: named('task', 'title'),
			pages: named('page', 'title'),
			views: named('saved_view', 'name')
		})
	);
	await page.context().storageState({ path: STATE });
});
