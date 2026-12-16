// The plugin pages this person may open, shared by the sidebar and the Add-ons page so a pin shows at once.
import { api } from '#lib/core/api.ts';
import type { PluginPageEntry } from './plugin-cards.ts';

export const pagesNow = $state<{ list: PluginPageEntry[] }>({ list: [] });
let asked = 0;
let saving = 0;
let queue: Promise<unknown> = Promise.resolve();

/** The app's own sidebar rows as the owner sees them, for picking a spot (set by the frame). */
export const SIDEBAR_ROWS = Symbol('sidebar rows');
export type SidebarRows = () => { id: string; label: string | null; items: { href: string; label: string }[] }[];

/** Only the newest read counts. A failed one keeps the last list, so a short outage doesn't empty the sidebar. */
export async function refreshPluginPages(): Promise<void> {
	const mine = ++asked;
	const r = await api.get<{ pages?: PluginPageEntry[] }>('/plugin-pages').catch(() => null);
	if (r && mine === asked && !saving) pagesNow.list = r.pages ?? [];
}

/**
 * Saves the owner's choices one at a time, so the last one made is the one that stays. The list is already changed on
 * screen: no read replaces it until the last save is done. False when this save failed and none came after it.
 */
export async function savePluginPage(p: PluginPageEntry, body: object): Promise<boolean> {
	saving++;
	const put = queue.then(() => api.put(`/plugins/${encodeURIComponent(p.plugin)}/pages/${encodeURIComponent(p.id)}`, body));
	queue = put.catch(() => {});
	const ok = await put.then(() => true, () => false);
	if (--saving) return true;
	void refreshPluginPages();
	return ok;
}

/** At sign-out: nothing stays, and an answer still on its way is dropped. */
export function forgetPluginPages(): void {
	asked++;
	pagesNow.list = [];
}
