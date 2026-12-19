// Starts the first request of New & Popular or Explore while the pointer rests on its sidebar link, so the page finds the answer already on its way.
import { api } from '#lib/core/api.ts';
import { defaultRegion } from '#lib/ui/region.ts';
import { newPath } from './popular.ts';
import { headPath } from './explore-server.ts';
import { readServices, serviceRegion, SERVICES_KEY } from './explore-services.ts';
import { parseType } from './explore-type.ts';

const KEEP = 30_000;
const DELAY = 80;

/** The address the page asks first for this link, or null when the link has none. */
function firstPath(href: string): string | null {
	const path = href.split(/[?#]/)[0];
	if (path === '/popular') return newPath('all', 0);
	if (path !== '/explore') return null;
	try {
		const region = serviceRegion(defaultRegion());
		const type = parseType(localStorage.getItem('holyarrs.explore.type'), true);
		if (type === 'music') return null;
		const tz = Intl.DateTimeFormat().resolvedOptions().timeZone || undefined;
		return headPath({ type, services: readServices(region, localStorage.getItem(SERVICES_KEY)) ?? [], region, tz });
	} catch {
		return null;
	}
}

/** Asks for the page's first answer now; the answer is kept for a short while for the page to reuse. */
export function warmNow(href: string): void {
	const p = firstPath(href);
	if (p) api.warm(p, KEEP, true).catch(() => {});
}

let timer: ReturnType<typeof setTimeout> | undefined;

/** Pointer rests on a link: ask after a short pause. */
export function warmHover(href: string): void {
	clearTimeout(timer);
	timer = setTimeout(() => warmNow(href), DELAY);
}

export function warmCancel(): void {
	clearTimeout(timer);
}
