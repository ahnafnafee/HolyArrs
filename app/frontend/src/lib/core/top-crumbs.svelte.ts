// Shared top-bar state: breadcrumbs and page-owned topbar presence.
export type TopCrumb = { label: string; href: string };

export const topCrumbs = $state<{ parent: TopCrumb | null; here: string }>({ parent: null, here: '' });

export function setTopCrumbs(parent: TopCrumb | null, here = '') {
	topCrumbs.parent = parent;
	topCrumbs.here = here;
}

let pageTopbarCount = $state(0);

/** Tracks whether a page-owned topbar element is mounted so layout state matches DOM presence without :has(). */
export const pageTopbar = {
	get active(): boolean {
		return pageTopbarCount > 0;
	}
};

/** Marks a page-owned .topbar element as active while mounted and enabled. */
export function registerPageTopbar(_node: HTMLElement, active = true) {
	let registered = false;
	const sync = (next: boolean) => {
		if (next === registered) return;
		registered = next;
		pageTopbarCount += next ? 1 : -1;
	};
	sync(active);
	return {
		update(next = true) {
			sync(next);
		},
		destroy() {
			sync(false);
		}
	};
}
