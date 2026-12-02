// Where the editor's menus at the caret go (the `/` menu, `[[` links, `@`
// mentions): under the caret, or over it when there is more room there,
// inside what can be seen of the page, scrolling inside themselves when
// even that is too little. Loaded with the editor's tools.

export interface Box {
	top: number;
	bottom: number;
	left: number;
	right: number;
}

/**
 * A menu's place beside the caret, in the window's coordinates. `area` is
 * what can be seen of the page around it; `menu` the menu's whole size,
 * all its items showing. The menu is never taller than `tallest`, nor than
 * the room on its side, and scrolls inside itself for the rest.
 */
export function placeMenu(
	caret: Box,
	area: Box,
	menu: { width: number; height: number },
	{ gap = 4, margin = 8, tallest = 280 }: { gap?: number; margin?: number; tallest?: number } = {}
): { top: number; left: number; maxHeight: number; above: boolean } {
	const want = Math.min(menu.height, tallest);
	const below = area.bottom - margin - (caret.bottom + gap);
	const over = caret.top - gap - (area.top + margin);
	// Under the caret while it fits there, else on the side with more room.
	const above = want > below && over > below;
	const maxHeight = Math.max(0, Math.min(tallest, above ? over : below));
	const height = Math.min(want, maxHeight);
	let top = above ? caret.top - gap - height : caret.bottom + gap;
	top = Math.max(area.top + margin, Math.min(top, area.bottom - margin - height));
	const left = Math.max(area.left + margin, Math.min(caret.left, area.right - margin - menu.width));
	return { top, left, maxHeight, above };
}

/**
 * What can be seen of the page around an element: the window (the part not
 * under a phone's keyboard), less whatever its scrolling or clipping
 * ancestors cut off.
 */
export function visibleArea(el: Element): Box {
	const view = window.visualViewport;
	const box: Box = view
		? {
				top: view.offsetTop,
				left: view.offsetLeft,
				bottom: view.offsetTop + view.height,
				right: view.offsetLeft + view.width
			}
		: { top: 0, left: 0, bottom: innerHeight, right: innerWidth };
	for (let at: Element | null = el; at; at = at.parentElement) {
		const style = getComputedStyle(at);
		if (style.overflowX === 'visible' && style.overflowY === 'visible') continue;
		const r = at.getBoundingClientRect();
		box.top = Math.max(box.top, r.top);
		box.left = Math.max(box.left, r.left);
		box.bottom = Math.min(box.bottom, r.bottom);
		box.right = Math.min(box.right, r.right);
	}
	return box;
}
