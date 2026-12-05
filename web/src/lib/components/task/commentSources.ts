// What a comment box offers after / and how a reference shows, whether the comment
// is on a task or on a wiki page.
import { linkChoices } from '../../docs/mentions';
import { headingsIn, slugOf } from '../../mentions';
import { attachmentOf } from '../../attachmentUrl';
import type { DocTarget } from '../../sync/docs';
import { engine } from '../../sync/engine.svelte';
import { pageTitle } from '../../wiki';

/** Something `/task` or `/wiki` can refer to. */
export interface ReferenceChoice {
	id: string;
	title: string;
	href: string;
	where: string;
}

/** Where a comment box finds what slash commands refer to. */
export interface ReferenceSource {
	tasks: (query: string) => ReferenceChoice[];
	pages: (query: string) => ReferenceChoice[];
	sections: (pageId: string) => string[];
}

/** The tasks and pages a comment can refer to; taskId leaves out the task it is on. */
export function referenceSource(ws: string, taskId = ''): ReferenceSource {
	const replica = () => engine.replica(ws);
	const projectOf = (id: string | null) => (id ? replica()?.project(id) : undefined);
	return {
		tasks: (query: string) =>
			linkChoices(ws, query, [], replica()?.allTasks() ?? [], projectOf, taskId),
		pages: (query: string) =>
			linkChoices(ws, query, replica()?.allPages() ?? [], [], projectOf, ''),
		sections: (pageId: string) => headingsIn(replica()?.page(pageId)?.body)
	};
}

/** What a reference shows now, or undefined for what this person cannot open. */
export function referenceTitle(ws: string) {
	return (target: { kind: 'page' | 'task'; id: string }): string | undefined => {
		const replica = engine.replica(ws);
		if (target.kind === 'task') return replica?.task(target.id)?.title;
		const p = replica?.page(target.id);
		return p && pageTitle(ws, p, p.projectId ? replica?.project(p.projectId) : undefined);
	};
}

/** A page's heading now, by the slug a link to a section of it ends with. */
export function referenceSection(ws: string) {
	return (pageId: string, slug: string): string | undefined =>
		headingsIn(engine.replica(ws)?.page(pageId)?.body).find((h) => slugOf(h) === slug);
}

/**
 * Which images a comment on a task or page shows: those of that task's or
 * page's own files, in this workspace. Any other stays the words written.
 */
export function imageShows(ws: string, target: DocTarget) {
	return (src: string): boolean => {
		const a = attachmentOf(src);
		if (!a || a.ws !== ws) return false;
		const r = engine.replica(ws);
		const files =
			target.kind === 'task' ? r?.attachments(target.id) : r?.pageAttachments(target.id);
		return !!files?.some((f) => f.id === a.id);
	};
}
