import { describe, expect, it } from 'vitest';
import { render } from 'svelte/server';
import LibraryDialogs from './LibraryDialogs.svelte';

const none = () => {};
const props = (better: boolean, n: number) => ({ deleteDialog: null, copyDialog: null, missingDialog: null, saveDialog: null, copyPreview: null, saveName: '', deleteIds: [], deleteWord: '', busy: false, missingCount: n, better, searchingAll: false, confirmDelete: none, findCopies: none, searchAllMissing: none, saveCurrent: none, renameDialog: null, renameIds: [], renamed: none, audioDialog: null, audioCodes: '', audioCount: 0, setAudio: none });

describe('Search all confirm', () => {
	it('asks about better copies on the Better copy list', () => {
		expect(render(LibraryDialogs, { props: props(true, 12) }).body).toContain('Search for better copies of 12 titles?');
		expect(render(LibraryDialogs, { props: props(true, 1) }).body).toContain('Search for a better copy of 1 title?');
	});
	it('still asks about missing titles on the Missing list', () => {
		const { body } = render(LibraryDialogs, { props: props(false, 3) });
		expect(body).toContain('Search for 3 missing titles?');
		expect(body).not.toContain('better cop');
	});
});
