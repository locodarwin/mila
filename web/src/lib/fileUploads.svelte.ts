// Uploads to Files, as a queue the Uploads panel shows: files dropped or
// picked go up two at a time, folders keeping their contents. A file whose
// name is taken where it goes waits for an answer (a new version of the
// one there, both kept, or skipped), which can stand for the rest of the
// batch. Each upload is pulled in once it lands, so it shows at once.

import { freeName, sameName, sizeWords, type Picked } from './files';
import { engine } from './sync/engine.svelte';
import type { StoredFile } from './sync/entities';
import {
	FilesError,
	uploadToFiles,
	uploadVersion,
	filesUsage,
	type FilesPlace
} from './sync/files';
import { onSignOut } from './forgetting';

export type UploadState = 'waiting' | 'sending' | 'done' | 'taken' | 'failed' | 'skipped';
export type Answer = 'version' | 'both' | 'skip';

export interface UploadJob {
	id: number;
	ws: string;
	place: FilesPlace;
	file: File;
	/** The folders below the place it goes in, as dropped. */
	dirs: string[];
	name: string;
	state: UploadState;
	progress: number;
	message: string;
	/** The file it became a version of, or was made as. */
	fileId?: string;
	/** A new version of this file, asked for by name (its menu's Upload a new version). */
	versionOf?: string;
}

/** A name taken, waiting for an answer. */
export interface Question {
	job: UploadJob;
	existing: StoredFile;
}

let next = 1;
const AT_ONCE = 2;

class Uploads {
	jobs = $state<UploadJob[]>([]);
	/** The panel is folded away; it opens again with the next upload. */
	hidden = $state(false);
	question = $state<Question | null>(null);
	/** An answer that stands for the rest of the batch. */
	#always: Answer | null = null;
	#controllers = new Map<number, AbortController>();
	#answer: ((a: Answer | 'cancel') => void) | null = null;
	#running = 0;
	#pulled = false;

	/** The files still to go or going. */
	get pending() {
		return this.jobs.filter((j) => j.state === 'waiting' || j.state === 'sending').length;
	}

	/** Puts files on the queue for a place in a workspace's Files, and starts them. */
	add(ws: string, place: FilesPlace, picked: Picked[]) {
		if (!picked.length) return;
		if (!this.pending) this.#always = null;
		this.hidden = false;
		for (const p of picked) {
			this.jobs.push({
				id: next++,
				ws,
				place,
				file: p.file,
				dirs: p.dirs,
				name: p.file.name,
				state: 'waiting',
				progress: 0,
				message: '',
				fileId: undefined
			});
		}
		void this.#pump();
	}

	/** Puts a new version of a file on the queue: the file keeps its name. */
	addVersion(ws: string, of: StoredFile, file: File) {
		if (!this.pending) this.#always = null;
		this.hidden = false;
		this.jobs.push({
			id: next++,
			ws,
			place: { projectId: of.projectId, folderId: of.folderId },
			file,
			dirs: [],
			name: of.name,
			state: 'waiting',
			progress: 0,
			message: '',
			fileId: undefined,
			versionOf: of.id
		});
		void this.#pump();
	}

	/** Answers the question shown: what to do with a file whose name is taken. */
	answer(a: Answer | 'cancel', always = false) {
		if (always && a !== 'cancel') this.#always = a;
		const done = this.#answer;
		this.#answer = null;
		this.question = null;
		done?.(a);
	}

	/** Stops the batch: what waits is skipped, what is going is stopped. */
	cancel() {
		for (const j of this.jobs) if (j.state === 'waiting') this.#set(j, 'skipped', 'Canceled');
		for (const c of this.#controllers.values()) c.abort();
		if (this.#answer) this.answer('cancel');
	}

	/** Clears the finished ones from the panel. */
	clear() {
		this.jobs = this.jobs.filter((j) => j.state === 'waiting' || j.state === 'sending');
		if (!this.jobs.length) this.hidden = false;
	}

	forget() {
		this.cancel();
		this.jobs = [];
	}

	#set(job: UploadJob, state: UploadState, message = '') {
		const j = this.jobs.find((x) => x.id === job.id);
		if (!j) return;
		j.state = state;
		j.message = message;
	}

	async #pump() {
		while (this.#running < AT_ONCE) {
			const job = this.jobs.find((j) => j.state === 'waiting');
			if (!job) break;
			this.#running++;
			job.state = 'sending';
			void this.#send(job).finally(() => {
				this.#running--;
				void this.#pump();
			});
		}
		if (!this.#running && this.#pulled) {
			this.#pulled = false;
			const ws = this.jobs.at(-1)?.ws;
			if (ws) await engine.pull(ws);
		}
	}

	/** A live file of the same name where a job's file goes, if its folders are there already. */
	#taken(job: UploadJob, name = job.name): StoredFile | undefined {
		const replica = engine.replica(job.ws);
		if (!replica) return undefined;
		let folder = job.place.folderId;
		for (const dir of job.dirs) {
			const found = replica.folders(job.place.projectId, folder).find((f) => sameName(f.name, dir));
			if (!found) return undefined;
			folder = found.id;
		}
		return replica.files(job.place.projectId, folder).find((f) => sameName(f.name, name));
	}

	/** The names in the folder a job's file goes to, for keeping both. */
	#namesThere(job: UploadJob): string[] {
		const replica = engine.replica(job.ws);
		if (!replica) return [];
		let folder = job.place.folderId;
		for (const dir of job.dirs) {
			const found = replica.folders(job.place.projectId, folder).find((f) => sameName(f.name, dir));
			if (!found) return [];
			folder = found.id;
		}
		// Names already on their way there count too.
		const going = this.jobs
			.filter((j) => j !== job && j.dirs.join('/') === job.dirs.join('/') && j.state !== 'skipped')
			.map((j) => j.name);
		return [...replica.files(job.place.projectId, folder).map((f) => f.name), ...going];
	}

	async #ask(job: UploadJob, existing: StoredFile): Promise<Answer | 'cancel'> {
		if (this.#always) return this.#always;
		// One question at a time; the others wait their turn.
		while (this.question) await new Promise((ok) => setTimeout(ok, 100));
		if (this.#always) return this.#always;
		this.hidden = false;
		return new Promise((ok) => {
			this.#answer = ok;
			this.question = { job, existing };
		});
	}

	async #send(job: UploadJob) {
		const controller = new AbortController();
		this.#controllers.set(job.id, controller);
		const progress = (f: number) => {
			const j = this.jobs.find((x) => x.id === job.id);
			if (j) j.progress = f;
		};
		try {
			const usage = await filesUsage(job.ws);
			if (usage?.file_limit && job.file.size > usage.file_limit) {
				this.#set(job, 'failed', `Over the ${sizeWords(usage.file_limit)} for one file`);
				return;
			}
			if (job.versionOf) {
				await uploadVersion(job.ws, job.versionOf, job.file, job.name, progress, controller.signal);
				const j = this.jobs.find((x) => x.id === job.id);
				if (j) j.fileId = job.versionOf;
				this.#set(job, 'done', 'New version');
				this.#pulled = true;
				return;
			}
			const existing = this.#taken(job);
			if (existing) {
				this.#set(job, 'taken', 'Name is taken');
				const a = await this.#ask(job, existing);
				if (a === 'cancel') {
					this.cancel();
					this.#set(job, 'skipped', 'Canceled');
					return;
				}
				if (a === 'skip') {
					this.#set(job, 'skipped', 'Skipped');
					return;
				}
				this.#set(job, 'sending');
				if (a === 'version') {
					await uploadVersion(job.ws, existing.id, job.file, job.name, progress, controller.signal);
					const j = this.jobs.find((x) => x.id === job.id);
					if (j) j.fileId = existing.id;
					this.#set(job, 'done', 'New version');
					this.#pulled = true;
					return;
				}
				const j = this.jobs.find((x) => x.id === job.id);
				if (j) j.name = freeName(job.name, this.#namesThere(job));
			}
			const name = this.jobs.find((x) => x.id === job.id)?.name ?? job.name;
			const out = await uploadToFiles(
				job.ws,
				job.place,
				job.file,
				[...job.dirs, name].join('/'),
				progress,
				controller.signal
			);
			const j = this.jobs.find((x) => x.id === job.id);
			if (j) j.fileId = out.fileId;
			this.#set(job, 'done', 'Done');
			this.#pulled = true;
		} catch (err) {
			const message = err instanceof FilesError ? err.message : 'The upload failed.';
			this.#set(job, message === 'Canceled.' ? 'skipped' : 'failed', message.replace(/\.$/, ''));
		} finally {
			this.#controllers.delete(job.id);
			// Pull now and then on a long batch, so the list fills as it goes.
			if (this.#pulled && this.jobs.filter((j) => j.state === 'done').length % 10 === 0) {
				this.#pulled = false;
				await engine.pull(job.ws);
			}
		}
	}
}

export const uploads = new Uploads();

onSignOut(() => uploads.forget());
