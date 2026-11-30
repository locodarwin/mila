import { describe, expect, it } from 'vitest';
import { guessTargets } from './csvimport';
import { isMilaCsv, MILA_CSV, projectOf, readMilaCsv } from './milacsvimport';

const HEAD = [
	'ID',
	'Title',
	'Status',
	'Status category',
	'Priority',
	'Start date',
	'Due date',
	'Due time',
	'Completed',
	'Repeat',
	'Parent ID',
	'Parent',
	'Blocked by',
	'Labels',
	'Assignees',
	'Created by',
	'Estimate (minutes)',
	'Logged (minutes)',
	'Notes'
];
const row = (id: string, title: string, rest: Record<string, string> = {}) =>
	HEAD.map((h) => (h === 'ID' ? id : h === 'Title' ? title : (rest[h] ?? '')));

describe('a Mila CSV export', () => {
	it('is told apart by its headings', () => {
		expect(isMilaCsv(HEAD)).toBe(true);
		expect(isMilaCsv(['\uFEFFID', ...HEAD.slice(1)])).toBe(true);
		expect(isMilaCsv(['Title', 'Status'])).toBe(false);
	});

	it('names each project by its file, and the Inbox by none', () => {
		expect(projectOf('Garden.csv')).toBe('Garden');
		expect(projectOf('mila-home/Inbox.csv')).toBe('');
	});

	it('makes one table of its projects, a field of one project its own column', () => {
		const t = readMilaCsv([
			{
				name: 'Garden.csv',
				rows: [
					[...HEAD, 'Size'],
					[...row('a', 'Plant beans'), 'Large']
				]
			},
			{ name: 'Inbox.csv', rows: [HEAD, row('b', 'Call the bank', { 'Parent ID': '' })] },
			{
				name: 'Time logged.csv',
				rows: [
					['Day', 'Person', 'Minutes'],
					['2026-11-01', 'Ada', '30']
				]
			}
		])!;
		expect(t.rows[0]).toEqual([...HEAD, 'Size', 'Project']);
		expect(t.rows[1].at(-1)).toBe('Garden');
		expect(t.rows[1].at(-2)).toBe('Large');
		expect(t.rows[2].at(-1)).toBe('');
		expect(t.rows[2].at(-2)).toBe('');
		expect(t.where.slice(2)).toEqual(['Garden.csv, row 2', 'Inbox.csv, row 2']);
		expect(t.left[0].reason).toMatch(/Time logged.csv/);
	});

	it("matches Mila's own columns", () => {
		const targets = guessTargets([...HEAD, 'Project'], [], MILA_CSV);
		const of = (h: string) => targets[[...HEAD, 'Project'].indexOf(h)];
		expect(of('ID')).toBe('key');
		expect(of('Parent ID')).toBe('parent');
		expect(of('Parent')).toBe('skip');
		expect(of('Blocked by')).toBe('blockedBy');
		expect(of('Estimate (minutes)')).toBe('estimate');
		expect(of('Completed')).toBe('completed');
		expect(of('Project')).toBe('project');
		expect(of('Labels')).toBe('labels');
		expect(MILA_CSV.names('urgent; home, garden')).toEqual(['urgent', 'home, garden']);
		expect(MILA_CSV.estimate('90')).toBe(90);
	});

	it('is not anything else', () => {
		expect(readMilaCsv([{ name: 'list.csv', rows: [['Title'], ['x']] }])).toBeNull();
	});
});
