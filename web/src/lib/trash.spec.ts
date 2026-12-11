import { describe, expect, it } from 'vitest';
import { deletedWhen } from './trash';

describe('when something in the trash was deleted', () => {
	const now = new Date('2026-12-10T12:00:00Z');
	const took = '2026-12-08T09:00:00Z';

	it('is the time the device sent, when the server took it then or later', () => {
		expect(deletedWhen('2026-12-08T09:00:00Z', took, now).toISOString()).toBe(
			'2026-12-08T09:00:00.000Z'
		);
		// Deleted offline, sent days later.
		expect(deletedWhen('2026-12-05T18:30:00Z', took, now).toISOString()).toBe(
			'2026-12-05T18:30:00.000Z'
		);
	});

	it("is the server's time when the device's is still to come", () => {
		expect(deletedWhen('2999-01-01T00:00:00Z', took, now).toISOString()).toBe(
			'2026-12-08T09:00:00.000Z'
		);
	});

	it('is never after now, whatever it was sent', () => {
		expect(deletedWhen('2999-01-01T00:00:00Z', undefined, now)).toEqual(now);
		expect(deletedWhen('not a time', undefined, now)).toEqual(now);
		expect(deletedWhen(null, took, now).toISOString()).toBe('2026-12-08T09:00:00.000Z');
	});
});
