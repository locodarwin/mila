import { describe, expect, it } from 'vitest';
import { bridgeName, editorUrl, officeAppOf, readEditors, readMessage, saveKind } from './office';

describe('officeAppOf', () => {
	it('edits Word in WordCraft and Excel in GridCraft, nothing else', () => {
		expect(officeAppOf('word')).toBe('wordcraft');
		expect(officeAppOf('excel')).toBe('gridcraft');
		expect(officeAppOf('powerpoint')).toBeNull();
		expect(officeAppOf('pdf')).toBeNull();
	});
});

describe('editorUrl', () => {
	it('frames the relay on the editors’ origin, signed with the person', () => {
		expect(editorUrl('https://office.mila.example', 'wordcraft', ' Ada Lovelace ')).toBe(
			'https://office.mila.example/relay.html?app=wordcraft&author=Ada+Lovelace'
		);
		expect(editorUrl('http://192.168.1.37:8081', 'gridcraft', '')).toBe(
			'http://192.168.1.37:8081/relay.html?app=gridcraft'
		);
		expect(editorUrl('https://o.example', 'wordcraft', 'A&B=C')).toBe(
			'https://o.example/relay.html?app=wordcraft&author=A%26B%3DC'
		);
	});
});

describe('readEditors', () => {
	const MILA = 'https://mila.example';
	it('reads the editors a server offers', () => {
		expect(
			readEditors(
				{
					name: 'Mila',
					office: {
						origin: 'https://office.mila.example',
						apps: { wordcraft: '0.20.1', other: '1', gridcraft: 2 }
					}
				},
				MILA
			)
		).toEqual({ origin: 'https://office.mila.example', apps: { wordcraft: '0.20.1' } });
		expect(
			readEditors({ office: { origin: 'http://192.168.1.37:8081', apps: {} } }, MILA)?.origin
		).toBe('http://192.168.1.37:8081');
	});
	it('takes none when off, malformed, or not an origin of its own', () => {
		expect(readEditors({ name: 'Mila', version: '3.5.0' }, MILA)).toBeNull();
		expect(readEditors(null, MILA)).toBeNull();
		expect(readEditors({ office: { apps: {} } }, MILA)).toBeNull();
		expect(
			readEditors({ office: { origin: 'https://o.example/relay', apps: {} } }, MILA)
		).toBeNull();
		expect(readEditors({ office: { origin: 'javascript:alert(1)', apps: {} } }, MILA)).toBeNull();
		expect(readEditors({ office: { origin: MILA, apps: {} } }, MILA)).toBeNull();
	});
});

describe('readMessage', () => {
	const bytes = new ArrayBuffer(3);
	it('reads the app’s own messages', () => {
		expect(readMessage('wordcraft', { type: 'wordcraft:ready', version: '1' })).toEqual({
			kind: 'ready'
		});
		expect(readMessage('wordcraft', { type: 'wordcraft:dirty', dirty: true })).toEqual({
			kind: 'dirty',
			dirty: true
		});
		expect(readMessage('gridcraft', { type: 'gridcraft:failed', error: 'no WebGL2' })).toEqual({
			kind: 'failed',
			error: 'no WebGL2'
		});
		expect(
			readMessage('wordcraft', { type: 'wordcraft:save', name: 'a.docx', bytes, saveAs: false })
		).toEqual({ kind: 'save', name: 'a.docx', bytes, saveAs: false, export: false });
		expect(
			readMessage('gridcraft', {
				type: 'gridcraft:save',
				name: 'a.pdf',
				bytes,
				saveAs: false,
				export: true
			})
		).toEqual({ kind: 'save', name: 'a.pdf', bytes, saveAs: false, export: true });
	});
	it('ignores another app’s, malformed ones and kinds it does not act on', () => {
		expect(readMessage('wordcraft', { type: 'gridcraft:ready' })).toBeNull();
		expect(readMessage('wordcraft', 'wordcraft:ready')).toBeNull();
		expect(readMessage('wordcraft', null)).toBeNull();
		expect(readMessage('wordcraft', { type: 'wordcraft:save', name: 'a.docx' })).toBeNull();
		expect(
			readMessage('wordcraft', { type: 'wordcraft:save', name: 'a.docx', bytes: 'x' })
		).toBeNull();
		expect(readMessage('wordcraft', { type: 'wordcraft:dirty', dirty: 'yes' })).toBeNull();
		expect(readMessage('wordcraft', { type: 'wordcraft:handoff', name: 'a.xlsx' })).toBeNull();
	});
});

describe('saveKind', () => {
	const save = (name: string, saveAs = false, exported = false) => ({
		name,
		saveAs,
		export: exported
	});
	it('makes a Save of the opened file a new version', () => {
		expect(saveKind('wordcraft', save('Report.docx'), 'Report.docx')).toBe('version');
		expect(saveKind('gridcraft', save('Budget.xlsx'), 'Budget.xlsx')).toBe('version');
		expect(saveKind('gridcraft', save('Budget.XLSX'), 'Budget.XLSX')).toBe('version');
	});
	it('makes Save As, exports and other names copies', () => {
		expect(saveKind('wordcraft', save('Report.docx', true), 'Report.docx')).toBe('copy');
		expect(saveKind('wordcraft', save('Copy.docx', true), 'Report.docx')).toBe('copy');
		// The Save after a Save As carries the new name.
		expect(saveKind('wordcraft', save('Copy.docx'), 'Report.docx')).toBe('copy');
		expect(saveKind('wordcraft', save('Report.pdf'), 'Report.docx')).toBe('copy');
		expect(saveKind('wordcraft', save('Report.md'), 'Report.docx')).toBe('copy');
		expect(saveKind('gridcraft', save('Budget.pdf', false, true), 'Budget.xlsx')).toBe('copy');
		expect(saveKind('gridcraft', save('Budget.xlsx', false, true), 'Budget.xlsx')).toBe('copy');
		expect(saveKind('gridcraft', save('Other.xlsx'), 'Budget.xlsx')).toBe('copy');
		// Each editor's own format only.
		expect(saveKind('gridcraft', save('Budget.docx'), 'Budget.docx')).toBe('copy');
	});
	it('compares names as the bridge cleans them', () => {
		expect(saveKind('wordcraft', save('Plan.docx'), ' Plan.docx ')).toBe('version');
		const long = 'x'.repeat(300) + '.docx';
		expect(saveKind('wordcraft', save(bridgeName(long)), long)).toBe('copy');
	});
});

describe('bridgeName', () => {
	it('keeps the last part, drops control characters, trims and cuts', () => {
		expect(bridgeName('a/b\\c.docx')).toBe('c.docx');
		expect(bridgeName(' \u0007Plan.docx\n')).toBe('Plan.docx');
		expect(Array.from(bridgeName('é'.repeat(300))).length).toBe(255);
	});
});
