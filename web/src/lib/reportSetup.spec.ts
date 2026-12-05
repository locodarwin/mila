import { describe, expect, it } from 'vitest';
import { PERIOD_KINDS } from './reportKinds';
import { readSetup, viewReport } from './reportSetup.svelte';

describe('report setup', () => {
	it('reads every period it knows', () => {
		for (const period of PERIOD_KINDS)
			expect(readSetup(JSON.stringify({ period })).period).toBe(period);
	});

	it('takes a period from a newer app as the page comes', () => {
		expect(readSetup(JSON.stringify({ period: 'fortnight' })).period).toBe('weeks6');
		const view = { projectId: null, filter: {}, display: { report: { period: 'quarter' } } };
		expect(viewReport(view).period).toBe('weeks6');
	});
});
