import { describe, expect, it } from 'vitest';
import { autoFolder, folderToSend, grouped, startChoices } from './title-defaults.ts';
import type { LibraryFolder } from '../core/types.ts';
import { draftOfGroup, emptyGroup, groupBody, moveId, moveWithin, offersAuto, otherGroupOf, placeFromConflict, followPlace, placeNote, sendPlaced, chooseAfterConflict, type PlaceView, type StorageGroup } from './storage-groups.ts';
import { ApiError } from '../core/api.ts';

const g = (id: number, priority: number, folders: number[]): StorageGroup => ({ id, name: `G${id}`, priority, strategy: 'most_free', min_free_space: 0, enabled: true, library_folder_ids: folders });

describe('storage groups', () => {
	it('sends the free space to keep in bytes and leaves the place in the order to the list', () => {
		const body = groupBody({ ...emptyGroup(), name: '  Main  ', minFreeGB: 1.5, folders: [3, 1] });
		expect(body).toEqual({ name: 'Main', strategy: 'most_free', min_free_space: 1.5 * 1024 ** 3, enabled: true, library_folder_ids: [3, 1] });
		expect(groupBody({ ...emptyGroup(), minFreeGB: -2 })).toMatchObject({ min_free_space: 0 });
	});

	it('reads a saved group back into the form', () => {
		const d = draftOfGroup({ ...g(1, 2, [4, 5]), min_free_space: 100 * 1024 ** 3, strategy: 'round_robin' });
		expect(d).toEqual({ name: 'G1', strategy: 'round_robin', minFreeGB: 100, enabled: true, folders: [4, 5] });
	});

	it('names the other group a folder is in, but not the one being edited', () => {
		const gs = [g(1, 1, [10]), g(2, 2, [20])];
		expect(otherGroupOf(gs, 10, null)?.id).toBe(1);
		expect(otherGroupOf(gs, 10, 1)).toBeUndefined();
		expect(otherGroupOf(gs, 30, null)).toBeUndefined();
	});

	it('moves a folder or a group up or down and stops at the ends', () => {
		expect(moveId([1, 2, 3], 2, -1)).toEqual([2, 1, 3]);
		expect(moveId([1, 2, 3], 2, 1)).toEqual([1, 3, 2]);
		expect(moveId([1, 2, 3], 1, -1)).toEqual([1, 2, 3]);
		expect(moveId([1, 2, 3], 3, 1)).toEqual([1, 2, 3]);
	});

	it('moves a folder past the next one of its own kind and leaves the other kinds in place', () => {
		const movie = (id: number) => id < 10;
		expect(moveWithin([1, 20, 2, 30], 2, -1, movie)).toEqual([2, 20, 1, 30]);
		expect(moveWithin([1, 20, 2, 30], 1, 1, movie)).toEqual([2, 20, 1, 30]);
		expect(moveWithin([1, 20, 2, 30], 1, -1, movie)).toEqual([1, 20, 2, 30]);
		expect(moveWithin([1, 20, 2, 30], 2, 1, movie)).toEqual([1, 20, 2, 30]);
	});
});

describe('add boxes with storage groups', () => {
	const f = (id: number, kind: string, storage_group = '') => ({ id, kind, path: `/m${id}`, label: '', health: 'ok', storage_group }) as unknown as LibraryFolder;
	it('let the groups pick when one holds a folder of the kind and no folder is saved', () => {
		expect(startChoices(null, [f(1, 'movie'), f(2, 'movie', 'Main')], [], 'movie').folderId).toBe(autoFolder);
		expect(startChoices(null, [f(1, 'movie'), f(2, 'show', 'Main')], [], 'movie').folderId).toBe(1);
		const saved = { movie: { library_folder_id: 1, pick_rules_id: 0, keep_up_to_date: true, search_on_add: true }, show: { library_folder_id: 0, pick_rules_id: 0, keep_up_to_date: true, search_on_add: false } };
		expect(startChoices(saved, [f(1, 'movie'), f(2, 'movie', 'Main')], [], 'movie').folderId).toBe(1);
		expect(folderToSend(autoFolder)).toBe(0);
		expect(folderToSend(5)).toBe(5);
		expect(grouped([f(1, 'music', 'Main')], 'music')).toBe(true);
	});
});

describe('add boxes and the place the groups would pick', () => {
	const f = (id: number, kind: string, storage_group = '') => ({ id, kind, path: `/m${id}`, label: '', health: 'ok', storage_group }) as unknown as LibraryFolder;
	const manual: PlaceView = { grouped: true, group: 'Archive', choices: [{ id: 7, path: '/m7', label: 'C', free_space: 1 }], passed: [] };
	const auto: PlaceView = { grouped: true, group: 'Fast', library_folder: { id: 2, path: '/m2', label: 'Movies a' }, choices: [], passed: [] };

	it('starts on a manual group\'s first folder and stops offering Automatic', () => {
		expect(followPlace(manual, autoFolder, false)).toEqual({ folderId: 7, byPlace: true });
		expect(followPlace(manual, 3, false)).toEqual({ folderId: 3, byPlace: false });
		expect(followPlace(auto, autoFolder, false)).toEqual({ folderId: autoFolder, byPlace: false });
		expect(offersAuto([f(7, 'movie', 'Archive')], 'movie', manual)).toBe(false);
		expect(offersAuto([f(2, 'movie', 'Fast')], 'movie', auto)).toBe(true);
		expect(offersAuto([f(2, 'movie', 'Fast')], 'movie', null)).toBe(true);
	});

	it('follows a new answer only while the folder is Automatic or was picked by the groups', () => {
		// Other Pick rules move the title from the manual group to an automatic one: the folder the dialog chose goes back to Automatic.
		expect(followPlace(auto, 7, true)).toEqual({ folderId: autoFolder, byPlace: false });
		// A folder the person chose never moves.
		expect(followPlace(auto, 7, false)).toEqual({ folderId: 7, byPlace: false });
		// An answer that could not be read changes nothing.
		expect(followPlace(null, 7, true)).toEqual({ folderId: 7, byPlace: true });
		expect(followPlace(null, autoFolder, false)).toEqual({ folderId: autoFolder, byPlace: false });
	});

	it('says where Automatic goes, which group asks for a pick, or that none has room', () => {
		expect(placeNote(auto, autoFolder)).toContain('Movies a');
		expect(placeNote(auto, 2)).toBeNull();
		expect(placeNote(manual, 7)).toContain('Archive');
		expect(placeNote(manual, 3)).toBeNull();
		expect(placeNote({ grouped: true, choices: [], passed: ['x'] }, autoFolder)).not.toBeNull();
		expect(placeNote({ grouped: false, choices: [], passed: [] }, autoFolder)).toBeNull();
		expect(placeNote(null, autoFolder)).toBeNull();
	});

	it('reads a manual group\'s folders from an add\'s 409, and nothing from other errors', () => {
		const p = placeFromConflict(new ApiError('pick', 409, { storage_group: 'Archive', choices: [{ id: 7, path: '/m7', label: 'C', free_space: 1 }] }));
		expect(p?.group).toBe('Archive');
		expect(p?.choices.map((c) => c.id)).toEqual([7]);
		expect(placeFromConflict(new ApiError('taken', 409, { title_id: 4 }))).toBeNull();
		expect(placeFromConflict(new ApiError('bad', 400, { choices: [{ id: 1 }] }))).toBeNull();
		expect(placeFromConflict(new Error('x'))).toBeNull();
	});
});

describe('sending an add with a folder the preview chose', () => {
	const conflict = (...ids: number[]) => new ApiError('pick', 409, { storage_group: 'Archive', choices: ids.map((id) => ({ id, path: `/m${id}`, label: '', free_space: 1 })) });
	// A fake add: answers each folder sent from a table; an Error is thrown.
	const server = (answers: Record<number, string | Error>) => {
		const sent: number[] = [];
		const send = async (fid: number) => {
			sent.push(fid);
			const a = answers[fid];
			if (a instanceof Error) throw a;
			return a;
		};
		return { sent, send };
	};

	it('sends a folder the person chose as it is', async () => {
		const s = server({ 7: 'made' });
		expect(await sendPlaced(s.send, 7, false)).toBe('made');
		expect(s.sent).toEqual([7]);
	});

	it('lets the groups judge again when only the preview chose the folder', async () => {
		// Since the preview a group of higher priority has room again: Automatic goes there, folder 7 is never sent.
		const s = server({ [autoFolder]: 'made' });
		expect(await sendPlaced(s.send, 7, true)).toBe('made');
		expect(s.sent).toEqual([autoFolder]);
	});

	it('adds to the shown folder when the manual group still offers it', async () => {
		const s = server({ [autoFolder]: conflict(7, 8), 7: 'made' });
		expect(await sendPlaced(s.send, 7, true)).toBe('made');
		expect(s.sent).toEqual([autoFolder, 7]);
	});

	it('stops for the person when the shown folder dropped out', async () => {
		// Folder 7 filled past the free space to keep since the preview: the add stops on the group's current folders.
		const s = server({ [autoFolder]: conflict(8) });
		const err = await sendPlaced(s.send, 7, true).catch((e) => e);
		expect(s.sent).toEqual([autoFolder]);
		const p = placeFromConflict(err)!;
		expect(chooseAfterConflict(p, 7)).toBe(8);
		expect(chooseAfterConflict(p, 8)).toBe(8);
	});
});
