// The Downloads list's row transitions.
import { slide, fade, type TransitionConfig } from 'svelte/transition';
import { reducedMotion } from '../core/motion.ts';
import { DUR, easeIn, easeOut } from '../core/transitions.ts';

export function xIn(node: Element): TransitionConfig {
	return reducedMotion() ? fade(node, { duration: DUR.fast }) : slide(node, { duration: DUR.base, easing: easeOut });
}
// The open row's poster grows from the row's small one into the details (FLIP).
export function grow(node: Element, opts: { from: () => Element | null | undefined; dur: number; ease: (t: number) => number }): TransitionConfig {
	const a = opts.from()?.getBoundingClientRect();
	const b = node.getBoundingClientRect();
	if (!a || !b.width || reducedMotion()) return { duration: reducedMotion() ? DUR.fast : 0, css: (t) => `opacity: ${t}` };
	const dx = a.left - b.left, dy = a.top - b.top, sx = a.width / b.width, sy = a.height / b.height;
	return { duration: opts.dur, easing: opts.ease, css: (t, u) => `transform-origin: 0 0; transform: translate(${dx * u}px, ${dy * u}px) scale(${sx + (1 - sx) * t}, ${sy + (1 - sy) * t})` };
}
export function xOut(node: Element): TransitionConfig {
	return reducedMotion() ? fade(node, { duration: DUR.fast }) : slide(node, { duration: DUR.fast, easing: easeIn });
}
