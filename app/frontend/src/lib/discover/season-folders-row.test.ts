import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { render } from 'svelte/server';
import SeasonFoldersRow from './SeasonFoldersRow.svelte';
import type { ShowInfo } from '#lib/core/types.ts';

const show = (v: Partial<ShowInfo>) => ({ season_folder_name: 'Season 1', naming_season_folders: true, ...v }) as ShowInfo;

// A matched show opens the shared title page, so its own season folder choice lives on the Library tab.
describe('#1301 Season folders row', () => {
	it('names the choice and shows the folder tree it gives', () => {
		const on = render(SeasonFoldersRow, { props: { show: show({ season_folders: '' }), folder: 'Lab Show (2025)', onpick: () => {} } }).body;
		expect(on).toContain('Season folders');
		expect(on).toContain('Follow the naming setting');
		expect(on).toContain('Season 1');
		const off = render(SeasonFoldersRow, { props: { show: show({ season_folders: 'off' }), folder: 'Lab Show (2025)', onpick: () => {} } }).body;
		expect(off).toContain('Episodes straight in the show folder');
		expect(off).toContain('Lab Show (2025)');
		expect(off).not.toContain('Season 1');
	});

	it('sits in the Library tab settings and saves season_folders', () => {
		const sheet = readFileSync(new URL('./TitleLibrary.svelte', import.meta.url), 'utf8');
		expect(sheet).toMatch(/<SeasonFoldersRow show=\{o\.show\}[^\n]*putTitle\(\{ season_folders: v \}, 'folders'\)/);
	});
});
