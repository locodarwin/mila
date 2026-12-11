// Made-up documents for the Files tests: a PDF of a few pages, a Word
// document, an Excel workbook (monday.ts's writer), a PowerPoint deck, a PNG.
import { xlsx } from './monday';
import { zip } from './zip';
import { pngBuffer } from '../helpers';

/** A PDF of plain pages, each with a line of text, its offsets worked out. */
export function pdf(pages: string[]): Buffer {
	const objects: string[] = [];
	const add = (body: string) => objects.push(body) && objects.length;
	const catalog = add('');
	const pagesObj = add('');
	const font = add('<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>');
	const kids: number[] = [];
	for (const text of pages) {
		const stream = `BT /F1 24 Tf 72 700 Td (${text.replace(/[()\\]/g, '')}) Tj ET`;
		const content = add(`<< /Length ${stream.length} >>\nstream\n${stream}\nendstream`);
		kids.push(
			add(
				`<< /Type /Page /Parent ${pagesObj} 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 ${font} 0 R >> >> /Contents ${content} 0 R >>`
			)
		);
	}
	objects[catalog - 1] = `<< /Type /Catalog /Pages ${pagesObj} 0 R >>`;
	objects[pagesObj - 1] =
		`<< /Type /Pages /Kids [${kids.map((k) => `${k} 0 R`).join(' ')}] /Count ${kids.length} >>`;
	let out = '%PDF-1.4\n';
	const offsets: number[] = [];
	objects.forEach((body, i) => {
		offsets.push(out.length);
		out += `${i + 1} 0 obj\n${body}\nendobj\n`;
	});
	const xref = out.length;
	out += `xref\n0 ${objects.length + 1}\n0000000000 65535 f \n`;
	for (const o of offsets) out += `${String(o).padStart(10, '0')} 00000 n \n`;
	out += `trailer\n<< /Size ${objects.length + 1} /Root ${catalog} 0 R >>\nstartxref\n${xref}\n%%EOF\n`;
	return Buffer.from(out, 'latin1');
}

const XML = '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>';
const escape = (s: string) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');

/**
 * A Word document: a heading, then paragraphs, then a table of the rows
 * given. `styles` is more of styles.xml, after the heading's style, and
 * `links` are paragraphs that each link their words to an address.
 */
export function docx(
	heading: string,
	paragraphs: string[],
	table: string[][] = [],
	{ styles = '', links = [] }: { styles?: string; links?: [string, string][] } = {}
): Buffer {
	const p = (text: string, style?: string) =>
		`<w:p>${style ? `<w:pPr><w:pStyle w:val="${style}"/></w:pPr>` : ''}<w:r><w:t xml:space="preserve">${escape(text)}</w:t></w:r></w:p>`;
	const tbl = table.length
		? `<w:tbl><w:tblPr><w:tblStyle w:val="TableGrid"/></w:tblPr>${table
				.map((row) => `<w:tr>${row.map((c) => `<w:tc>${p(c)}</w:tc>`).join('')}</w:tr>`)
				.join('')}</w:tbl>`
		: '';
	const attr = (s: string) => escape(s).replace(/"/g, '&quot;');
	const linked = links
		.map(
			([text], i) =>
				`<w:p><w:hyperlink r:id="rLink${i}"><w:r><w:t xml:space="preserve">${escape(text)}</w:t></w:r></w:hyperlink></w:p>`
		)
		.join('');
	const linkRels = links
		.map(
			([, url], i) =>
				`<Relationship Id="rLink${i}" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink" Target="${attr(url)}" TargetMode="External"/>`
		)
		.join('');
	const body = `${p(heading, 'Heading1')}${paragraphs.map((t) => p(t)).join('')}${linked}${tbl}<w:sectPr><w:pgSz w:w="12240" w:h="15840"/><w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440"/></w:sectPr>`;
	return Buffer.from(
		zip({
			'[Content_Types].xml': `${XML}<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/><Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/></Types>`,
			'_rels/.rels': `${XML}<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`,
			'word/_rels/document.xml.rels': `${XML}<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>${linkRels}</Relationships>`,
			'word/styles.xml': `${XML}<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:style w:type="paragraph" w:styleId="Heading1"><w:name w:val="heading 1"/><w:rPr><w:b/><w:sz w:val="36"/></w:rPr></w:style>${styles}</w:styles>`,
			'word/document.xml': `${XML}<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><w:body>${body}</w:body></w:document>`
		})
	);
}

/** An Excel workbook of these sheets, as monday.ts writes them. */
export function workbook(sheets: { name: string; rows: (string | number | null)[][] }[]): Buffer {
	return Buffer.from(xlsx(sheets, { shared: true }));
}

/** A PowerPoint deck with nothing in it: Files shows it can't be drawn. */
export function pptx(): Buffer {
	return Buffer.from(
		zip({
			'[Content_Types].xml': `${XML}<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
			'ppt/presentation.xml': `${XML}<p:presentation xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"/>`
		})
	);
}

export { pngBuffer as png };
