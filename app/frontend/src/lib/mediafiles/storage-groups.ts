// Storage groups: Library folders put together so a new title with no folder of its own lands in the first group, by priority, with room.

import { t } from '#lib/core/i18n/i18n.svelte.ts';
import { ApiError, api } from '#lib/core/api.ts';
import { autoFolder, grouped } from './title-defaults.ts';
import type { LibraryFolder } from '../core/types.ts';

export type Strategy = 'most_free' | 'most_free_percent' | 'round_robin' | 'manual';
export const strategies: Strategy[] = ['most_free', 'most_free_percent', 'round_robin', 'manual'];

/** One saved group, from GET /storage-groups. */
export interface StorageGroup {
	id: number;
	name: string;
	priority: number;
	strategy: Strategy;
	min_free_space: number;
	enabled: boolean;
	library_folder_ids: number[];
}

/** Where a new title of one kind would go now, from GET /storage-groups/place. */
export interface PlaceView {
	grouped: boolean;
	library_folder?: { id: number; path: string; label: string };
	group?: string;
	choices: { id: number; path: string; label: string; free_space: number }[];
	passed: string[];
	error?: string;
}

/** GET /storage-groups: whether storage groups are turned on, and the groups, the first tried first. */
export interface StorageGroupList {
	on: boolean;
	storage_groups: StorageGroup[];
}

/** The form's fields; the free space to keep is typed in GB. The order is set on the list, not in the form. */
export interface GroupDraft {
	name: string;
	strategy: Strategy;
	minFreeGB: number;
	enabled: boolean;
	folders: number[];
}

const GB = 1024 ** 3;

export const emptyGroup = (): GroupDraft => ({ name: '', strategy: 'most_free', minFreeGB: 0, enabled: true, folders: [] });

export const draftOfGroup = (g: StorageGroup): GroupDraft => ({
	name: g.name,
	strategy: g.strategy,
	minFreeGB: Math.round((g.min_free_space / GB) * 10) / 10,
	enabled: g.enabled,
	folders: [...g.library_folder_ids]
});

/** The body POST and PUT /storage-groups/{id} take. A new group is tried after the others; its place is changed on the list. */
export const groupBody = (d: GroupDraft) => ({
	name: d.name.trim(),
	strategy: d.strategy,
	min_free_space: Math.max(0, Math.round((Number(d.minFreeGB) || 0) * GB)),
	enabled: d.enabled,
	library_folder_ids: d.folders
});

/** The group, other than the one being edited, a folder already sits in. */
export function otherGroupOf(groups: StorageGroup[], folderID: number, editing: number | null): StorageGroup | undefined {
	return groups.find((g) => g.id !== editing && g.library_folder_ids.includes(folderID));
}

/** Moves the id one place up (-1) or down (+1) in an order: a group's folders (the round robin's turns and the tie order) or the groups themselves (the order they are tried in). */
export function moveId(ids: number[], id: number, by: -1 | 1): number[] {
	const i = ids.indexOf(id);
	const j = i + by;
	if (i < 0 || j < 0 || j >= ids.length) return ids;
	const out = [...ids];
	[out[i], out[j]] = [out[j], out[i]];
	return out;
}

/** Like moveId, but steps over ids the filter leaves out, so a folder moves past the next one of its own kind while the others keep their places. */
export function moveWithin(ids: number[], id: number, by: -1 | 1, keep: (id: number) => boolean): number[] {
	const i = ids.indexOf(id);
	if (i < 0) return ids;
	let j = i + by;
	while (j >= 0 && j < ids.length && !keep(ids[j])) j += by;
	if (j < 0 || j >= ids.length) return ids;
	const out = [...ids];
	[out[i], out[j]] = [out[j], out[i]];
	return out;
}

/** kindTabs is one tab per kind of folder, each counting the folders of that kind ticked in the group. */
export function kindTabs(kinds: string[], ids: number[], kindOf: (id: number) => string, word: (kind: string) => string): { value: string; label: string }[] {
	return kinds.map((k) => {
		const n = ids.filter((id) => kindOf(id) === k).length;
		return { value: k, label: n ? `${word(k)} (${n})` : word(k) };
	});
}

/** openTab is the tab the editor shows: the current one while that kind still has folders, else the first kind the group holds, else the first kind. */
export function openTab(kinds: string[], ids: number[], kindOf: (id: number) => string, current?: string): string {
	if (current && kinds.includes(current)) return current;
	return kinds.find((k) => ids.some((id) => kindOf(id) === k)) ?? kinds[0] ?? 'movie';
}

export const strategyWord = (s: Strategy) => t(`mediafiles.storage.strategy.${s}`);

/** What the strategy does, shown under the choice. */
export const strategyHint = (s: Strategy) => t(`mediafiles.storage.strategyHint.${s}`);

/** Where a new title of the kind would go now under the Pick rules (0 for each folder's own), asked without moving a round robin on; null when it cannot be read. */
export async function placeOf(kind: string, rulesId = 0): Promise<PlaceView | null> {
	try {
		return await api.get<PlaceView>(`/storage-groups/place?kind=${kind}${rulesId ? `&pick_rules_id=${rulesId}` : ''}`);
	} catch {
		return null;
	}
}

/** The place in an add's 409 when a manual storage group leaves the folder to the person; null for any other error. */
export function placeFromConflict(err: unknown): PlaceView | null {
	if (!(err instanceof ApiError) || err.status !== 409 || !Array.isArray(err.body?.choices) || !err.body.choices.length) return null;
	return { grouped: true, group: String(err.body.storage_group ?? ''), choices: err.body.choices as PlaceView['choices'], passed: [] };
}

/**
 * The folder choice after a new preview from the storage groups. A folder the person chose stays; Automatic, or a folder the
 * preview chose (byPlace), follows the preview: a manual group's first folder, else Automatic again. A null preview changes nothing.
 */
export function followPlace(place: PlaceView | null, folderId: number, byPlace: boolean): { folderId: number; byPlace: boolean } {
	if (!place || (folderId !== autoFolder && !byPlace)) return { folderId, byPlace };
	if (place.choices.length) return { folderId: place.choices[0].id, byPlace: true };
	return { folderId: autoFolder, byPlace: false };
}

/**
 * Sends an add with the folder choice. A folder only the preview chose goes as Automatic, so the storage groups judge again
 * now; when a manual group still offers that same folder, the add goes again with it (the person saw it chosen and added).
 * Any other answer, a 409 with other folders included, is thrown for the box to show.
 */
export async function sendPlaced<T>(send: (folderId: number) => Promise<T>, folderId: number, byPlace: boolean): Promise<T> {
	if (!byPlace) return send(folderId);
	try {
		return await send(autoFolder);
	} catch (err) {
		if (placeFromConflict(err)?.choices.some((c) => c.id === folderId)) return send(folderId);
		throw err;
	}
}

/** The folder choice after an add's 409: the folder shown when the group still offers it, else the group's first; the person picks from here. */
export const chooseAfterConflict = (place: PlaceView, folderId: number) => (place.choices.some((c) => c.id === folderId) ? folderId : place.choices[0].id);

/** Whether the add boxes offer Automatic: a group holds a folder of the kind and does not leave the pick to the person. */
export const offersAuto = (folders: LibraryFolder[], kind: string, place: PlaceView | null) => grouped(folders, kind) && !place?.choices.length;

/** The line under the folder choice: where Automatic puts the title, or which group asks the person to pick. Null for nothing to say. */
export function placeNote(place: PlaceView | null, folderId: number): string | null {
	if (!place?.grouped) return null;
	if (place.choices.length) return place.choices.some((c) => c.id === folderId) ? t('requests.add.pickInGroup', { group: place.group ?? '' }) : null;
	if (folderId !== autoFolder) return null;
	if (place.library_folder) return t('requests.add.autoGoes', { folder: place.library_folder.label || place.library_folder.path, group: place.group ?? '' });
	return t('requests.add.autoNone');
}
