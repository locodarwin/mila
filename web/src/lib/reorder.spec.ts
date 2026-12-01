import { describe, expect, it } from 'vitest';
import { dropPlace, keyToPlace } from './reorder';

const list = [
	{ id: 'low', sortKey: 'a0' },
	{ id: 'med', sortKey: 'a1' },
	{ id: 'high', sortKey: 'a2' }
];

/** The ids in order once a row takes the key given. */
function after(id: string, key: string | null) {
	if (key === null) return null;
	return list
		.map((x) => (x.id === id ? { ...x, sortKey: key } : x))
		.sort((a, b) => (a.sortKey < b.sortKey ? -1 : 1))
		.map((x) => x.id);
}

describe('keyToPlace', () => {
	it('moves a row up, down, first and last', () => {
		expect(after('high', keyToPlace(list, 'high', 1))).toEqual(['low', 'high', 'med']);
		expect(after('low', keyToPlace(list, 'low', 1))).toEqual(['med', 'low', 'high']);
		expect(after('high', keyToPlace(list, 'high', 0))).toEqual(['high', 'low', 'med']);
		expect(after('low', keyToPlace(list, 'low', 2))).toEqual(['med', 'high', 'low']);
	});

	it('keeps a row past either end in its place at that end', () => {
		expect(after('med', keyToPlace(list, 'med', -1))).toEqual(['med', 'low', 'high']);
		expect(after('med', keyToPlace(list, 'med', 9))).toEqual(['low', 'high', 'med']);
	});

	it('writes nothing for a row already there, or not in the list', () => {
		expect(keyToPlace(list, 'med', 1)).toBeNull();
		expect(keyToPlace(list, 'gone', 0)).toBeNull();
	});

	it('goes after the first of two neighbors with the same key', () => {
		const tied = [
			{ id: 'a', sortKey: 'a0' },
			{ id: 'b', sortKey: 'a0' },
			{ id: 'c', sortKey: 'a1' }
		];
		const key = keyToPlace(tied, 'c', 1)!;
		expect(key > 'a0').toBe(true);
	});
});

describe('dropPlace', () => {
	it('lands before a row on its upper half and after it on its lower half', () => {
		expect(dropPlace(list, 'high', 'low', false)).toBe(0);
		expect(dropPlace(list, 'high', 'low', true)).toBe(1);
		expect(dropPlace(list, 'low', 'high', true)).toBe(2);
		expect(dropPlace(list, 'low', 'gone', true)).toBeNull();
	});
});
