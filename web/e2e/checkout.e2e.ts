import { expect, request, test, type Page } from '@playwright/test';
import { axeViolations } from './axe';
import { docx } from './fixtures/documents';
import { INVITER, newPerson, SIGNED_OUT } from './helpers';

// Checking a file out and in, on the desktop path: Check out and download
// for Word, the file held from everyone else, and Check in with the copy
// edited; then someone else's check-out, as the one who doesn't have it.

/**
 * axe on a page showing a Word file. The Word viewer draws Word's heading
 * styles as styled paragraphs, which axe's p-as-heading flags; that is the
 * viewer's, and this test is about what surrounds it.
 */
async function axeAroundWord(page: Page) {
	const found = await axeViolations(page);
	expect(found.filter((v) => !v.startsWith('p-as-heading: .docx_'))).toEqual([]);
}

/** A file's row in the list, by its name (the button says more after it). */
const row = (page: Page, name: string) =>
	page.getByRole('row').filter({
		has: page.getByRole('button', {
			name: new RegExp(`^${name.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}( |$)`)
		})
	});

test('a Word file is checked out, held, and checked in with the copy edited', async ({
	browser,
	isMobile
}) => {
	test.skip(isMobile, 'the same on a phone, where the viewer’s buttons are under About');
	test.slow();
	const { page, workspace } = await newPerson(() => browser.newContext(SIGNED_OUT), 'Wren');
	const ws = workspace.id;
	// The workspace's owner, who works only through the API here.
	const baseURL = test.info().project.use.baseURL!;
	const owner = await request.newContext({
		baseURL,
		storageState: INVITER,
		extraHTTPHeaders: { Origin: baseURL }
	});
	const ownerName = ((await (await owner.get('/api/v1/me')).json()) as { name: string }).name;

	await page.goto(`/files?ws=${ws}`);
	await page.locator('input[type="file"][multiple]').setInputFiles({
		name: 'Proposal.docx',
		mimeType: 'application/vnd.openxmlformats-officedocument.wordprocessingml.document',
		buffer: docx('Proposal', ['Version one.'])
	});
	await expect(row(page, 'Proposal.docx')).toBeVisible();
	await expect(page.getByRole('region', { name: 'Uploads' })).toContainText('Done');

	// Check out and download, from the file's menu.
	await row(page, 'Proposal.docx').click({ button: 'right' });
	const downloading = page.waitForEvent('download');
	await page.getByRole('menuitem', { name: 'Check out and download' }).click();
	const download = await downloading;
	expect(download.suggestedFilename()).toBe('Proposal.docx');
	await expect(page.getByText('Checked out Proposal.docx and downloaded it.')).toBeVisible();
	await expect(
		row(page, 'Proposal.docx').getByTitle(/^You have this checked out since /)
	).toBeVisible();

	// Nobody else can add a version or take it.
	const file = (await (await owner.get(`/api/v1/workspaces/${ws}/files`)).json()) as {
		items: { id: string; name: string }[];
	};
	const id = file.items.find((f) => f.name === 'Proposal.docx')!.id;
	const theirs = await owner.post(`/api/v1/workspaces/${ws}/files/${id}/versions`, {
		multipart: {
			file: {
				name: 'Proposal.docx',
				mimeType: 'application/octet-stream',
				buffer: Buffer.from('PK')
			}
		}
	});
	expect(theirs.status()).toBe(409);
	expect(((await theirs.json()) as { error: string }).error).toBe('file_checked_out');
	const taken = await owner.post(`/api/v1/workspaces/${ws}/actions/check-out-file`, {
		data: { file: id }
	});
	expect(taken.status()).toBe(409);
	expect(((await taken.json()) as { message: string }).message).toMatch(
		/^Wren has this file checked out since /
	);

	// Open, it says so at the top and in its details.
	await row(page, 'Proposal.docx').getByRole('button', { name: 'Proposal.docx' }).click();
	await expect(page.getByRole('heading', { level: 1, name: 'Proposal.docx' })).toBeVisible();
	await expect(page.getByText(/ · checked out by you$/)).toBeVisible();
	const status = page.getByRole('status').filter({ hasText: 'You have this checked out' });
	await expect(status).toContainText("can't save over it until you check it in");
	await expect(page.getByRole('definition').filter({ hasText: /^By you, / })).toBeVisible();
	await axeAroundWord(page);

	// Check in with the copy edited in Word: it becomes version 2.
	await status.getByRole('button', { name: 'Check in' }).click();
	const dialog = page.getByRole('dialog', { name: 'Check in Proposal.docx' });
	await expect(dialog).toContainText('when version 1 was current');
	await expect(dialog.getByRole('radio', { name: /Upload the copy I edited/ })).toBeChecked();
	await axeAroundWord(page);
	await dialog.getByLabel('The copy you edited').setInputFiles({
		name: 'Proposal.docx',
		mimeType: 'application/vnd.openxmlformats-officedocument.wordprocessingml.document',
		buffer: docx('Proposal', ['Version two, from Word.'])
	});
	await expect(dialog).toContainText('from this computer');
	await dialog.getByRole('button', { name: 'Check in' }).click();
	await expect(dialog).toBeHidden();
	await expect(page.getByText('Checked in Proposal.docx as version 2')).toBeVisible();
	await expect(page.getByText('You have this checked out')).toBeHidden();
	await expect(page.getByText('Version two, from Word.')).toBeVisible();

	// Checked out by someone else: it says who, and new versions wait.
	const held = await owner.post(`/api/v1/workspaces/${ws}/actions/check-out-file`, {
		data: { file: id }
	});
	expect(held.status()).toBe(200);
	const theirStatus = page
		.getByRole('status')
		.filter({ hasText: `${ownerName} has this checked out` });
	await expect(theirStatus).toContainText("Editing and new versions wait until it's checked in.");
	await expect(theirStatus.getByRole('button', { name: 'Release…' })).toHaveCount(0);
	await expect(page.getByRole('button', { name: 'Check out and download' })).toHaveCount(0);
	await expect(
		page.getByText(`Checked out by ${ownerName}. A new version can be added once it's checked in.`)
	).toBeVisible();
	await expect(page.getByRole('button', { name: /^Delete version/ })).toHaveCount(0);
	await axeAroundWord(page);

	// Checked in again, it's free, and Check in without changes leaves the version.
	await owner.post(`/api/v1/workspaces/${ws}/actions/check-in-file`, { data: { file: id } });
	await expect(theirStatus).toBeHidden();
	await page.getByRole('button', { name: 'Check out and download' }).first().click();
	await expect(page.getByText('You have this checked out')).toBeVisible();
	await page.getByRole('button', { name: 'Check in' }).first().click();
	await page.getByRole('radio', { name: /Check in without changes/ }).check();
	await page.getByRole('dialog').getByRole('button', { name: 'Check in' }).click();
	await expect(page.getByText('Checked in Proposal.docx', { exact: true })).toBeVisible();
	await expect(page.getByText('You have this checked out')).toBeHidden();
	await owner.dispose();
});
