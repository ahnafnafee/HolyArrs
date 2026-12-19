// Keeps a filter row on one line: it takes the roomiest step that fits, measured from what is really in the row.
// 0 full, 1 smaller text, 2 pictures without names, 3 dropdowns. CSS reads the step from data-fit.
// With data-rows="2" the row may wrap onto a second line (data-wrap): names on two rows come before pictures alone.
const LAST = 3;

function fits(node: HTMLElement, rows: number) {
	const box = node.getBoundingClientRect();
	const tops = new Set<number>();
	for (const c of Array.from(node.children)) {
		const r = c.getBoundingClientRect();
		if (!r.width) continue;
		// Right-to-left rows stick out on the left.
		if (r.right > box.right + 0.5 || r.left < box.left - 0.5) return false;
		tops.add(Math.round(r.top));
	}
	return tops.size <= rows;
}

export function fitRow(node: HTMLElement) {
	let width = -1;
	function fit() {
		// Names first: one row, then (when allowed) two rows, before pictures alone; dropdowns last.
		const tries: [number, boolean][] = node.dataset.rows === '2' ? [[0, false], [1, false], [0, true], [1, true], [2, false], [2, true]] : [[0, false], [1, false], [2, false]];
		for (const [step, wrap] of tries) {
			node.dataset.fit = String(step);
			if (wrap) node.dataset.wrap = '';
			else delete node.dataset.wrap;
			if (fits(node, wrap ? 2 : 1)) return;
		}
		delete node.dataset.wrap;
		node.dataset.fit = String(LAST);
	}
	const size = new ResizeObserver(() => {
		if (node.clientWidth === width) return;
		width = node.clientWidth;
		fit();
	});
	// A language added or the words changing can need more room at the same width.
	const words = new MutationObserver(fit);
	size.observe(node);
	words.observe(node, { childList: true, subtree: true, characterData: true });
	// Fit once now: a page that is not drawn yet (a background tab) gets no resize call, and the row must not widen the page meanwhile.
	width = node.clientWidth;
	fit();
	return {
		destroy() {
			size.disconnect();
			words.disconnect();
		}
	};
}
