import { describe, expect, it } from 'vitest';
import { HELP } from './index';
import { searchHelp, SHORTCUTS } from './search';

describe('searchHelp', () => {
	it('finds the topic first for a word it is about', () => {
		const hits = searchHelp('repeat');
		expect(hits[0].topic).toBe('recurrence');
		expect(hits[0].section).toBeUndefined();
		expect(hits.some((h) => h.topic === 'quick-add' && h.section === 'repeats')).toBe(true);
	});

	it('finds keyboard commands, which lead to the shortcuts', () => {
		const hit = searchHelp('complete').find((h) => h.command === 'task.complete');
		expect(hit).toMatchObject({
			topic: SHORTCUTS,
			section: 'keys-list',
			title: 'Complete or reopen'
		});
	});

	it('finds a section by words from its title and keywords together', () => {
		expect(searchHelp('project tag')[0]).toMatchObject({ topic: 'quick-add', section: 'project' });
	});

	it('finds what people call things, not only the titles', () => {
		const first = (q: string) => searchHelp(q)[0];
		expect(first('group by')).toMatchObject({ topic: 'views-and-filters', section: 'display' });
		expect(first('board columns')).toMatchObject({
			topic: 'views-and-filters',
			section: 'display'
		});
		expect(first('dark mode')).toMatchObject({ topic: 'themes' });
		expect(first('density')).toMatchObject({ topic: 'themes', section: 'choosing' });
		expect(first('font size')).toMatchObject({ topic: 'themes', section: 'choosing' });
		expect(first('theme editor')).toMatchObject({ topic: 'themes' });
		expect(searchHelp('theme editor').some((h) => h.section === 'editing')).toBe(true);
		for (const q of ['change shortcut', 'remap', 'keyboard'])
			expect(first(q)).toMatchObject({ topic: SHORTCUTS, title: 'Keyboard shortcuts' });
		expect(first('remap').command).toBeUndefined();
	});

	it('puts a topic first for its own name', () => {
		for (const t of HELP) {
			const [hit] = searchHelp(t.title);
			expect(hit, t.title).toMatchObject({ topic: t.slug, title: t.title });
			expect(hit.section, t.title).toBeUndefined();
		}
		// And for what the sidebar calls its page, whatever says where that is on a phone.
		for (const [q, topic] of [
			['workspace wiki', 'wiki'],
			['workspace files', 'files'],
			['time page', 'time-tracking'],
			['reports', 'reports']
		]) {
			expect(searchHelp(q)[0], q).toMatchObject({ topic });
			expect(searchHelp(q)[0].section, q).toBeUndefined();
			expect(
				searchHelp(q).some((h) => h.section === 'getting-around'),
				q
			).toBe(false);
		}
	});

	it('still finds a lost phone, and Touch gestures for search', () => {
		// The palette shows the first five.
		const five = (q: string) =>
			searchHelp(q)
				.slice(0, 5)
				.map((h) => `${h.topic}#${h.section ?? ''}`);
		expect(five('phone')).toContain('signing-in#lost');
		expect(five('search')).toContain('touch-gestures#search');
	});

	it('says where saved views and the rest are on a phone', () => {
		// The palette shows the first five.
		const sections = (q: string) =>
			searchHelp(q)
				.slice(0, 5)
				.map((h) => h.section);
		expect(searchHelp('views')[0]).toMatchObject({
			topic: 'views-and-filters',
			section: 'saved-views'
		});
		for (const q of ['views', 'browse', 'phone', 'phone views', 'tabs', 'sidebar'])
			expect(sections(q), q).toContain('getting-around');
	});

	it('finds nothing for nothing', () => {
		expect(searchHelp('')).toEqual([]);
		expect(searchHelp('   ')).toEqual([]);
		expect(searchHelp('zzzzqx')).toEqual([]);
	});

	it('keeps the order of the index on ties, and stops at 20', () => {
		const hits = searchHelp('a');
		expect(hits.length).toBeLessThanOrEqual(20);
		for (let i = 1; i < hits.length; i++) expect(hits[i - 1].s).toBeGreaterThanOrEqual(hits[i].s);
		const gestures = searchHelp('swipe').filter((h) => h.topic === 'touch-gestures');
		const order = gestures.map((h) => h.section ?? '');
		expect(order[0]).toBe('');
		expect(order.indexOf('complete')).toBeLessThan(order.indexOf('schedule'));
	});
});
