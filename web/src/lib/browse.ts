// What the phone's Browse tab shows of the workspace, pure.
import type { SidebarItem } from './preferences.svelte';

const TILES = ['wiki', 'files', 'time', 'reports'] as const;

/**
 * The workspace pages Browse shows as tiles: not what the person hid from the
 * sidebar, nor the workspace's wiki for a guest, who only has their projects'.
 */
export const tilesFor = (hidden: readonly SidebarItem[], guest: boolean) =>
	TILES.filter((id) => !hidden.includes(id) && !(guest && id === 'wiki'));
