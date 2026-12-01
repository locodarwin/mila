// Moving a task into a board's column or a table's group, and making one
// there: what the column or group stands for, written as the app's other
// edits are. Apart from data.ts, which every page loads, since only boards,
// tables and a view in a page need these.
import { groupValueChange } from '../groupValue';
import type { GroupWrite } from '../table';
import type { ColumnWrite, LabelGroupWrite } from '../viewDisplay';
import {
	createTask,
	moveTask,
	setFieldValue,
	setTaskCompleted,
	setTaskFields,
	setTaskLabel,
	setTaskStatus
} from './data';
import { engine } from './engine.svelte';
import type { Task } from './entities';

function replicaOf(ws: string) {
	const r = engine.replica(ws);
	if (!r) throw new Error('That workspace is not loaded yet.');
	return r;
}

/**
 * Moves a task into a board column: the status, priority or field value the
 * column stands for, when it does not have it already. A task whose status
 * is gone shows in the first status column, and gets that status here.
 */
export function writeColumn(ws: string, task: Task, write: ColumnWrite): Promise<unknown> {
	if ('status' in write)
		return task.statusId === write.status
			? Promise.resolve()
			: setTaskStatus(ws, task, write.status);
	if ('priority' in write)
		return task.priority === write.priority
			? Promise.resolve()
			: setTaskFields(ws, task.id, { priority: write.priority });
	// As the schedule chooser does: no date takes the time with it.
	if ('due' in write)
		return task.dueDate === write.due
			? Promise.resolve()
			: setTaskFields(
					ws,
					task.id,
					write.due ? { due_date: write.due } : { due_date: null, due_time: null }
				);
	if ('labelGroup' in write) return writeLabelGroup(ws, task.id, write, false);
	const current = replicaOf(ws).fieldValues(task.id)[write.field] ?? null;
	return current === write.value
		? Promise.resolve()
		: setFieldValue(ws, task.id, write.field, write.value);
}

/**
 * Gives a task a label group's value, as one undo: takes off its other
 * labels of the group and puts on the one (lib/groupValue.ts).
 */
function writeLabelGroup(
	ws: string,
	taskId: string,
	write: LabelGroupWrite,
	exact: boolean
): Promise<unknown> {
	const on = replicaOf(ws)
		.taskLabels(taskId)
		.map((l) => l.id);
	const change = groupValueChange(write.labels, on, write.label, exact);
	if (!change) return Promise.resolve();
	return engine.group(async () => {
		for (const id of change.off) await setTaskLabel(ws, taskId, id, false);
		if (change.add) await setTaskLabel(ws, taskId, change.add, true);
	});
}

/**
 * Puts a task in a table group (lib/table.ts, groupWrite): what the group
 * stands for, when it does not have it already. Resolves to false, writing
 * nothing, when the task cannot take it: a status category its project
 * has no status in, or one an inbox task cannot be in (it is only to do
 * or done).
 */
export async function writeGroup(ws: string, task: Task, write: GroupWrite): Promise<boolean> {
	if ('project' in write) {
		if (task.projectId !== write.project) await moveTask(ws, task, write.project);
		return true;
	}
	if ('category' in write) {
		const replica = replicaOf(ws);
		if (!task.projectId) {
			if (write.category !== 'todo' && write.category !== 'done') return false;
			const done = write.category === 'done';
			if (done !== (task.completedAt !== null)) await setTaskCompleted(ws, task, done);
			return true;
		}
		if (replica.status(task.statusId)?.category === write.category) return true;
		const status = replica.statuses(task.projectId).find((s) => s.category === write.category);
		if (!status) return false;
		await setTaskStatus(ws, task, status.id);
		return true;
	}
	if ('labelGroup' in write) await writeLabelGroup(ws, task.id, write, true);
	else await writeColumn(ws, task, write);
	return true;
}

/** Makes a task in a board column, with what the column stands for, as one edit. */
export function createTaskIn(
	ws: string,
	projectId: string | null,
	title: string,
	write: ColumnWrite
): Promise<string> {
	if ('status' in write) return createTask(ws, projectId, title, { statusId: write.status });
	if ('priority' in write)
		return createTask(ws, projectId, title, { fields: { priority: write.priority } });
	if ('due' in write) return createTask(ws, projectId, title, { fields: { due_date: write.due } });
	return engine.group(async () => {
		const id = await createTask(ws, projectId, title);
		if ('labelGroup' in write) {
			if (write.label) await setTaskLabel(ws, id, write.label, true);
		} else if (write.value !== null) await setFieldValue(ws, id, write.field, write.value);
		return id;
	});
}
