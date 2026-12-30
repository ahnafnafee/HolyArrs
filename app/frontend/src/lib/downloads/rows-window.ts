// Which rows of a long list to draw, when rows are not all one height.

/** Where each row starts below the first, by its height as last drawn; a row not drawn yet counts as `estimate`. The last entry is the height of them all. */
export function rowTops(ids: number[], heights: ReadonlyMap<number, number>, estimate: number): number[] {
	const tops = [0];
	for (const id of ids) tops.push(tops[tops.length - 1] + (heights.get(id) ?? estimate));
	return tops;
}

/** The first row that starts at or below `y`, or the number of rows. */
function startsFrom(tops: number[], y: number): number {
	let lo = 0;
	let hi = tops.length - 1;
	while (lo < hi) {
		const mid = (lo + hi) >> 1;
		if (tops[mid] < y) lo = mid + 1;
		else hi = mid;
	}
	return lo;
}

/** The row that covers `y`; the first one above the list. */
export function rowAt(tops: number[], y: number): number {
	return Math.max(0, startsFrom(tops, Math.floor(y) + 1) - 1);
}

/** Rows a up to b: the ones in view from `off` for `view` pixels, plus `over` on each side. `a` is even, so the striped rows keep their colours. */
export function rowSpan(tops: number[], off: number, view: number, over: number): { a: number; b: number } {
	const n = tops.length - 1;
	const b = Math.min(n, startsFrom(tops, off + view) + over);
	let a = Math.min(Math.max(0, rowAt(tops, off) - over), Math.max(0, b - 1));
	a -= a % 2;
	return { a, b };
}
