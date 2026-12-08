import { describe, expect, it } from 'vitest';
import { checkedOutSince, freeName, heldBy, moveProblem } from './files';

// Workspace Files: Docs > Drafts > Old; and the project Garden's Plans.
const folders = new Map(
	[
		{ id: 'docs', parentId: null },
		{ id: 'drafts', parentId: 'docs' },
		{ id: 'old', parentId: 'drafts' },
		{ id: 'plans', parentId: null }
	].map((f) => [f.id, f])
);
const folderOf = (id: string) => folders.get(id);
const member = { scope: null, guest: false };

describe('moveProblem', () => {
	it('lets anything go anywhere in Workspace Files', () => {
		const items = [
			{ kind: 'file' as const, id: 'a' },
			{ kind: 'folder' as const, id: 'drafts' }
		];
		expect(moveProblem(items, { projectId: null, folderId: 'plans' }, member, folderOf)).toBe('');
		expect(moveProblem(items, { projectId: 'garden', folderId: null }, member, folderOf)).toBe('');
		expect(moveProblem(items, { projectId: null, folderId: null }, member, folderOf)).toBe('');
	});

	it('keeps a folder out of itself and what is inside it', () => {
		const drafts = [{ kind: 'folder' as const, id: 'drafts' }];
		const into = (folderId: string) =>
			moveProblem(drafts, { projectId: null, folderId }, member, folderOf);
		expect(into('drafts')).toMatch(/inside itself/);
		expect(into('old')).toMatch(/inside itself/);
		expect(into('docs')).toBe('');
		// A file may go anywhere, its own folder included.
		expect(
			moveProblem(
				[{ kind: 'file', id: 'f' }],
				{ projectId: null, folderId: 'old' },
				member,
				folderOf
			)
		).toBe('');
	});

	it("keeps moves on a project's Files tab within the project", () => {
		const tab = { scope: 'garden', guest: false };
		const file = [{ kind: 'file' as const, id: 'f' }];
		expect(moveProblem(file, { projectId: 'garden', folderId: 'plans' }, tab, folderOf)).toBe('');
		expect(moveProblem(file, { projectId: null, folderId: null }, tab, folderOf)).toMatch(
			/within the project/
		);
		expect(moveProblem(file, { projectId: 'house', folderId: null }, tab, folderOf)).toMatch(
			/within the project/
		);
	});

	it('keeps guests out of Workspace Files', () => {
		const guest = { scope: null, guest: true };
		const file = [{ kind: 'file' as const, id: 'f' }];
		expect(moveProblem(file, { projectId: null, folderId: 'docs' }, guest, folderOf)).toMatch(
			/members/
		);
		expect(moveProblem(file, { projectId: 'garden', folderId: null }, guest, folderOf)).toBe('');
	});
});

describe('freeName', () => {
	it('numbers a taken name, any case', () => {
		expect(freeName('Plan.docx', ['plan.docx'])).toBe('Plan (2).docx');
		expect(freeName('Plan.docx', ['Plan.docx', 'Plan (2).docx'])).toBe('Plan (3).docx');
		expect(freeName('Drafts', ['Other'])).toBe('Drafts');
	});
});

describe('heldBy', () => {
	it('says whose check-out a file is to the person looking', () => {
		expect(heldBy({ checkedOutBy: null }, 'u1')).toBe(null);
		expect(heldBy({ checkedOutBy: 'u1' }, 'u1')).toBe('me');
		expect(heldBy({ checkedOutBy: 'u2' }, 'u1')).toBe('other');
		expect(heldBy({ checkedOutBy: 'u2' }, undefined)).toBe('other');
	});
	it('writes since when with a weekday and a time, or nothing', () => {
		expect(checkedOutSince(null)).toBe('');
		expect(checkedOutSince('not a time')).toBe('');
		expect(checkedOutSince('2026-12-07T14:14:00Z')).toMatch(/^\w{3}, .+, \d{1,2}:\d{2}/);
	});
});
