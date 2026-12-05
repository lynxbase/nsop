// Placement and scrolling shared by the kit's drop-down menus, so a long
// menu stays inside the window and scrolls in itself.

import type { Attachment } from 'svelte/attachments';

/** Space kept between a menu and the edge of the window, in px. */
const edge = 8;

/** A menu is never made shorter than this, in px, even next to the window's edge. */
const minHeight = 240;

/**
 * Where a menu of the given natural height opens: under its button, or
 * over it when it does not fit under and there is more room above. Its
 * height is capped by the room on that side.
 */
export function placeMenu(button: DOMRect, height: number): { up: boolean; maxHeight: number } {
	const below = window.innerHeight - button.bottom - edge;
	const above = button.top - edge;
	const up = height > below && above > below;
	return { up, maxHeight: Math.max(minHeight, Math.floor(up ? above : below)) };
}

/**
 * Keeps the wheel over a scrolling menu to the menu: at its ends, and when
 * it has nothing to scroll, the page does not scroll in its place.
 */
export const containWheel: Attachment<HTMLElement> = (el) => {
	function onwheel(e: WheelEvent) {
		const atTop = el.scrollTop <= 0;
		const atBottom = el.scrollTop + el.clientHeight >= el.scrollHeight - 1;
		if ((e.deltaY < 0 && atTop) || (e.deltaY > 0 && atBottom)) e.preventDefault();
	}
	el.addEventListener('wheel', onwheel, { passive: false });
	return () => el.removeEventListener('wheel', onwheel);
};
