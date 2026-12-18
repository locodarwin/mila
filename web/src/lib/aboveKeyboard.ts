// A sheet along the bottom of a phone, kept above its on-screen keyboard:
// the keyboard covers the page without making the window shorter, so the
// sheet is lifted by what it covers and kept to what is left.

/** An action for a sheet with its bottom margin free: lifts it over the keyboard. */
export function aboveKeyboard(node: HTMLElement) {
	const vv = window.visualViewport;
	if (!vv) return;
	const place = () => {
		const lift = Math.max(0, innerHeight - vv.height - vv.offsetTop);
		node.style.marginBottom = lift ? `${lift}px` : '';
		node.style.maxHeight = lift ? `${vv.height - 8}px` : '';
	};
	place();
	vv.addEventListener('resize', place);
	vv.addEventListener('scroll', place);
	return {
		destroy() {
			vv.removeEventListener('resize', place);
			vv.removeEventListener('scroll', place);
		}
	};
}
