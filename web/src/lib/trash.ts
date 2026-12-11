// When something in the trash was deleted, for its line there. deleted_at
// is whatever the deleting device or script sent, which a wrong clock can
// put years ahead; the server's own time of taking it (trashedAt) is never
// earlier than a true deletion. So the earlier of the two, and never after
// now: an offline device's deletion keeps its own time, and a time to come
// reads as the server's.
export function deletedWhen(
	deletedAt: unknown,
	trashedAt: string | undefined,
	now: Date = new Date()
): Date {
	const times = [now.getTime()];
	const device = typeof deletedAt === 'string' ? Date.parse(deletedAt) : NaN;
	if (Number.isFinite(device)) times.push(device);
	const server = trashedAt ? Date.parse(trashedAt) : NaN;
	if (Number.isFinite(server)) times.push(server);
	return new Date(Math.min(...times));
}
