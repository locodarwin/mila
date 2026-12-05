import { describe, expect, it } from 'vitest';
import { botTitle, ownersWord, peopleThenBots, sayName } from './bots';

describe('bots', () => {
	it('words an owner', () => {
		expect(ownersWord('Shawn')).toBe("Shawn's");
		expect(ownersWord('Gus')).toBe("Gus'");
		expect(ownersWord(' ')).toBe('');
		expect(ownersWord(undefined)).toBe('');
	});
	it('titles a badge', () => {
		expect(botTitle('Shawn')).toBe('A bot, owned by Shawn');
		expect(botTitle(undefined)).toBe('A bot');
	});
	it('says a name', () => {
		expect(sayName({ name: 'Larry', bot: true })).toBe('Larry (bot)');
		expect(sayName({ name: 'Julie' })).toBe('Julie');
	});
	it('puts bots after people, keeping order', () => {
		const list = [
			{ name: 'Larry', bot: true },
			{ name: 'Shawn' },
			{ name: 'Checker', bot: true },
			{ name: 'Julie', bot: false }
		];
		const { people, bots } = peopleThenBots(list);
		expect(people.map((p) => p.name)).toEqual(['Shawn', 'Julie']);
		expect(bots.map((p) => p.name)).toEqual(['Larry', 'Checker']);
	});
});
