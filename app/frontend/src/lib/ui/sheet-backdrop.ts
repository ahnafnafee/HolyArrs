/**
 * backdropPress decides when a click on a sheet's dialog box (which is what the
 * backdrop is) closes it: only when the press and the release both land there.
 * A drag that crosses the edge either way, such as selecting text in a field and
 * letting go outside, also ends as a click on the box and must leave it open.
 */
export function backdropPress(box: () => EventTarget | null | undefined) {
	let pressed = false;
	return {
		down(target: EventTarget | null) {
			pressed = !!target && target === box();
		},
		// A release elsewhere, or a cancelled pointer, ends the press.
		up(target: EventTarget | null) {
			if (target !== box()) pressed = false;
		},
		/** click says whether this click closes the sheet. */
		click(target: EventTarget | null): boolean {
			const hit = pressed && !!target && target === box();
			pressed = false;
			return hit;
		}
	};
}
