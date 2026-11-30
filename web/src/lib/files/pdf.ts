// PDFs, read with pdf.js (pdfjs-dist, Apache-2.0), which loads only when a
// PDF opens in Files (PdfView.svelte). Its worker comes from this Mila like
// the rest of the app, and it runs nothing a document holds: no scripts, no
// forms, no WebAssembly (the app's policy allows none), and no fonts from
// elsewhere.
import {
	getDocument,
	GlobalWorkerOptions,
	TextLayer,
	type PDFDocumentLoadingTask,
	type PDFDocumentProxy
} from 'pdfjs-dist';
import worker from 'pdfjs-dist/build/pdf.worker.min.mjs?url';

GlobalWorkerOptions.workerSrc = worker;

export { TextLayer };
export type { PDFDocumentLoadingTask, PDFDocumentProxy };

/** A PDF's bytes, opening: its promise is the document, and destroy lets it go. */
export function openPdf(data: ArrayBuffer): PDFDocumentLoadingTask {
	return getDocument({ data, useWasm: false, enableXfa: false, useSystemFonts: true });
}
