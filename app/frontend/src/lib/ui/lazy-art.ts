import { getContext, setContext } from 'svelte';

// Loads art only when its shelf is near the screen, with an idle fallback.

const key = Symbol('shelf-near');

// Start loading this far before the shelf scrolls in.
export const nearMargin = '600px 0px';

// ms before art loads anyway, so nothing stays blank.
export const FALLBACK_MS = 4000;

export function setShelfNear(near: () => boolean) {
	setContext(key, near);
}

// Defaults to always near when no shelf provides it.
export function shelfNear(): () => boolean {
	return getContext<(() => boolean) | undefined>(key) ?? (() => true);
}

// Waits ms, then runs on an idle moment; returns a cancel.
export function whenIdle(fn: () => void, ms = FALLBACK_MS): () => void {
	let idle = 0;
	const t = setTimeout(() => {
		if (typeof requestIdleCallback === 'function') idle = requestIdleCallback(fn, { timeout: ms });
		else fn();
	}, ms);
	return () => {
		clearTimeout(t);
		if (idle && typeof cancelIdleCallback === 'function') cancelIdleCallback(idle);
	};
}

// Runs the queued jobs one per animation frame, so a page full of rows never builds them all inside one long task.
const paced: Array<() => void> = [];
let pacedFrame = 0;
function pacedRun() {
	pacedFrame = 0;
	paced.shift()?.();
	if (paced.length) pacedFrame = requestAnimationFrame(pacedRun);
}
export function onePerFrame(fn: () => void): () => void {
	if (typeof requestAnimationFrame !== 'function') {
		fn();
		return () => {};
	}
	paced.push(fn);
	if (!pacedFrame) pacedFrame = requestAnimationFrame(pacedRun);
	return () => {
		const i = paced.indexOf(fn);
		if (i >= 0) paced.splice(i, 1);
	};
}

// Runs near once, on first sight or after the fallback.
export function nearView(node: Element, near: () => void) {
	if (typeof IntersectionObserver === 'undefined') {
		near();
		return {};
	}
	let done = false;
	const once = () => {
		if (done) return;
		done = true;
		io.disconnect();
		stop();
		near();
	};
	const io = new IntersectionObserver((es) => es.some((e) => e.isIntersecting) && once(), { rootMargin: nearMargin });
	io.observe(node);
	const stop = whenIdle(once);
	return { destroy: () => { done = true; io.disconnect(); stop(); } };
}

// One shared watcher marks loading tiles that are off screen (below the fold or out of a shelf's view) with data-off,
// so their sweep pauses: a lazy picture there may not load for a long time, and the endless sweep repaints every frame.
let offWatch: IntersectionObserver | undefined;
export function pauseOffscreen(node: Element, on: boolean) {
	const set = (watch: boolean) => {
		if (typeof IntersectionObserver === 'undefined') return;
		offWatch ??= new IntersectionObserver((es) => es.forEach((e) => e.target.toggleAttribute('data-off', !e.isIntersecting)));
		if (watch) offWatch.observe(node);
		else {
			offWatch.unobserve(node);
			node.removeAttribute('data-off');
		}
	};
	set(on);
	return { update: set, destroy: () => set(false) };
}

// Cached images are already complete and fire no load event.
export function whenLoaded(img: HTMLImageElement, done: (img?: HTMLImageElement) => void) {
	if (img.complete && img.naturalWidth > 0) {
		done(img);
		return {};
	}
	const on = () => done(img);
	img.addEventListener('load', on, { once: true });
	return { destroy: () => img.removeEventListener('load', on) };
}

// Removing an image does not stop its download; clearing its address does. A picture still on its way is dropped with
// its element, so it does not hold up the next page's requests.
export function releaseImg(img: HTMLImageElement) {
	return { destroy: () => void (img.complete || img.removeAttribute('src')) };
}
