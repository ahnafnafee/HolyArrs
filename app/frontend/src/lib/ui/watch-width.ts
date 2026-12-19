// One shared ResizeObserver for many cards: widths are read from the observer
// entries, so mounting a whole row never forces a layout per card.
const subs = new Map<Element, (width: number) => void>();
let ro: ResizeObserver | undefined;

export function watchWidth(el: Element, set: (width: number) => void): () => void {
	ro ??= new ResizeObserver((entries) => {
		for (const e of entries) subs.get(e.target)?.(Math.round(e.borderBoxSize?.[0]?.inlineSize ?? e.contentRect.width));
	});
	subs.set(el, set);
	ro.observe(el);
	return () => {
		subs.delete(el);
		ro?.unobserve(el);
	};
}
