import { describe, expect, it } from 'vitest';
import { zip } from '../../../e2e/fixtures/zip';
import { columnName, formatNumber, readFormat, readWorkbook, SHOWN_ROWS } from './xlsxView';

const head = '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>';
const ns = 'xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"';
const rel = 'http://schemas.openxmlformats.org/officeDocument/2006/relationships';

function book(sheets: { name: string; xml: string; state?: string }[], shared: string[] = []) {
	const files: Record<string, string> = {
		'xl/workbook.xml': `${head}<workbook ${ns} xmlns:r="${rel}"><sheets>${sheets
			.map(
				(s, i) =>
					`<sheet name="${s.name}" sheetId="${i + 1}" r:id="rId${i + 1}"${s.state ? ` state="${s.state}"` : ''}/>`
			)
			.join('')}</sheets></workbook>`,
		'xl/_rels/workbook.xml.rels': `${head}<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">${sheets
			.map(
				(_, i) =>
					`<Relationship Id="rId${i + 1}" Type="${rel}/worksheet" Target="worksheets/sheet${i + 1}.xml"/>`
			)
			.join(
				''
			)}<Relationship Id="rS" Type="${rel}/styles" Target="styles.xml"/><Relationship Id="rT" Type="${rel}/sharedStrings" Target="sharedStrings.xml"/></Relationships>`,
		// Styles: 0 plain, 1 bold, 2 a date, 3 two decimals with thousands, 4 percent.
		'xl/styles.xml': `${head}<styleSheet ${ns}><numFmts count="1"><numFmt numFmtId="164" formatCode="#,##0.00"/></numFmts><fonts count="2"><font><sz val="11"/></font><font><b/><sz val="11"/></font></fonts><cellXfs count="5"><xf numFmtId="0" fontId="0"/><xf numFmtId="0" fontId="1"/><xf numFmtId="14" fontId="0"/><xf numFmtId="164" fontId="0"/><xf numFmtId="9" fontId="0"/></cellXfs></styleSheet>`,
		'xl/sharedStrings.xml': `${head}<sst ${ns}>${shared.map((s) => `<si><t>${s}</t></si>`).join('')}</sst>`
	};
	sheets.forEach((s, i) => {
		files[`xl/worksheets/sheet${i + 1}.xml`] = `${head}<worksheet ${ns}>${s.xml}</worksheet>`;
	});
	return zip(files);
}

describe('readWorkbook', () => {
	it('shows each cell as last saved, with bold, formats, merges and widths', async () => {
		const xml =
			'<cols><col min="1" max="1" width="20" customWidth="1"/><col min="3" max="3" hidden="1"/></cols>' +
			'<sheetData>' +
			'<row r="1"><c r="A1" t="s" s="1"><v>0</v></c><c r="B1" t="s" s="1"><v>1</v></c><c r="D1" t="s"><v>2</v></c></row>' +
			'<row r="2"><c r="A2" t="str"><f>UPPER("x")</f><v>X</v></c><c r="B2" t="b"><v>1</v></c><c r="C2"><v>9</v></c><c r="D2" s="3"><v>1234.5</v></c></row>' +
			'<row r="3" hidden="1"><c r="A3"><v>1</v></c></row>' +
			'<row r="4"><c r="A4" s="2"><v>46000</v></c><c r="B4" s="4"><v>0.25</v></c><c r="D4"><v>0.1</v></c></row>' +
			'<row r="5"><c r="A5" t="inlineStr"><is><t>Merged</t></is></c></row>' +
			'</sheetData><mergeCells count="1"><mergeCell ref="A5:B6"/></mergeCells>';
		const [sheet] = await readWorkbook(
			book(
				[
					{ name: 'Checklist', xml },
					{ name: 'Secret', xml: '<sheetData/>', state: 'hidden' }
				],
				['Step', 'Owner', 'Notes']
			)
		);
		expect(sheet.name).toBe('Checklist');
		// C is hidden; A is 20 characters wide.
		expect(sheet.columns.map((c) => columnName(c.index))).toEqual(['A', 'B', 'D']);
		expect(sheet.columns[0].width).toBe(145);
		// Row 3 is hidden; 6 is part of the merge.
		expect(sheet.rows.map((r) => r.index + 1)).toEqual([1, 2, 4, 5, 6]);
		const text = sheet.rows.map((r) => r.cells.map((c) => (c ? c.text : null)));
		expect(text).toEqual([
			['Step', 'Owner', 'Notes'],
			['X', 'TRUE', '1,234.50'],
			['2025-12-09', '25%', '0.1'],
			['Merged', null, ''],
			[null, null, '']
		]);
		expect(sheet.rows[0].cells[0]).toMatchObject({ bold: true });
		expect(sheet.rows[1].cells[2]).toMatchObject({ number: true, bold: false });
		expect(sheet.rows[3].cells[0]).toMatchObject({ colspan: 2, rowspan: 2 });
		expect(sheet.totalRows).toBe(5);
		expect(sheet.totalColumns).toBe(3);
	});

	it('draws a large sheet only so far, and counts the rest', async () => {
		const rows = Array.from(
			{ length: SHOWN_ROWS + 10 },
			(_, i) => `<row r="${i + 1}"><c r="A${i + 1}"><v>${i}</v></c></row>`
		).join('');
		const [sheet] = await readWorkbook(
			book([{ name: 'Big', xml: `<sheetData>${rows}</sheetData>` }])
		);
		expect(sheet.rows.length).toBe(SHOWN_ROWS);
		expect(sheet.totalRows).toBe(SHOWN_ROWS + 10);
	});

	it('refuses what is no workbook', async () => {
		await expect(readWorkbook(zip({ 'a.txt': 'hello' }))).rejects.toThrow(/Excel workbook/);
		await expect(readWorkbook(new Uint8Array([1, 2, 3]))).rejects.toThrow();
	});
});

describe('number formats', () => {
	it('reads the parts the view shows', () => {
		expect(readFormat('yyyy-mm-dd')).toMatchObject({ date: true });
		expect(readFormat('"Total: "#,##0.000')).toMatchObject({ decimals: 3, thousands: true });
		expect(readFormat('0%')).toMatchObject({ percent: true, decimals: 0 });
		expect(readFormat('@')).toMatchObject({ decimals: null });
	});

	it('writes numbers as Excel shows them', () => {
		expect(formatNumber(0.1 + 0.2, readFormat('General'))).toBe('0.3');
		expect(formatNumber(1234567.891, readFormat('#,##0.00'))).toBe('1,234,567.89');
		expect(formatNumber(0.125, readFormat('0.0%'))).toBe('12.5%');
	});

	it('names columns as Excel does', () => {
		expect([0, 25, 26, 701, 702].map(columnName)).toEqual(['A', 'Z', 'AA', 'ZZ', 'AAA']);
	});
});
