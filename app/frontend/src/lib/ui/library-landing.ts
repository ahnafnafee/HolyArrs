import { afterNavigate } from '$app/navigation';

// Register while the page is created, then wait for its asynchronously loaded
// Library controls to mount. History navigation keeps its restored position.
// The page below keeps growing for a moment (files, history, settings load
// after the tabs), so the controls are kept in view until it settles or the
// person scrolls, taps or types themselves.
export function createLibraryLanding(always: () => boolean = () => false) {
	let restoring = false;
	afterNavigate(({ type }) => { restoring = type === 'popstate'; });
	return (node: HTMLElement) => {
		if (location.hash !== '#h-library' && !always()) return;
		const land = () => node.scrollIntoView({ block: 'start', behavior: 'instant' });
		// One scroll per frame, outside the observer's own callback.
		let queued = 0;
		const grow = new ResizeObserver(() => { cancelAnimationFrame(queued); queued = requestAnimationFrame(land); });
		const stop = () => {
			grow.disconnect();
			cancelAnimationFrame(queued);
			clearTimeout(settle);
			for (const e of ['wheel', 'touchstart', 'keydown', 'pointerdown']) removeEventListener(e, stop);
		};
		const settle = setTimeout(stop, 3000);
		const frame = requestAnimationFrame(() => {
			if (restoring) return stop();
			land();
			grow.observe(document.body);
			for (const e of ['wheel', 'touchstart', 'keydown', 'pointerdown']) addEventListener(e, stop, { passive: true });
		});
		return { destroy: () => { cancelAnimationFrame(frame); stop(); } };
	};
}
