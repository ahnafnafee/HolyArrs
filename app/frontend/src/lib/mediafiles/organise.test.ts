import { describe, expect, it } from 'vitest';
import {
	sureName,
	airDateChoices,
	multiEpisodeChoices,
	episodeExampleRows,
	showWords,
	canAdopt,
	choices,
	deleteSummary,
	deletedChoice,
	withDeletedChoice,
	fileName,
	finished,
	followJob,
	scanCount,
	waitOf,
	groupPlan,
	score,
	splitSteps,
	startPicks,
	type AdoptCandidate,
	type FileRules,
	type JobView,
	type RemovePlan
} from './organise.ts';

const cand = (folder: string, status: AdoptCandidate['status'], tmdb = ''): AdoptCandidate => ({
	folder,
	parsed_name: folder,
	videos: [],
	others: [],
	status,
	why: '',
	match: tmdb ? { tmdb_id: tmdb, name: folder, year: 2020, score: 0.95 } : undefined
});

describe('rename preview', () => {
	it('splits changes, skips and files already named right', () => {
		const r = splitSteps([
			{ file_id: 1, title_id: 1, title_name: 'A', origin: 'imported', from: 'a/x.mkv', to: 'a/A (2020).mkv' },
			{ file_id: 2, title_id: 1, title_name: 'A', origin: 'found', from: 'a/y.mkv', skip: 'found files are never renamed' },
			{ file_id: 3, title_id: 2, title_name: 'B', origin: 'adopted', from: 'b/B.mkv', to: 'b/B.mkv' }
		]);
		expect(r.change.map((s) => s.file_id)).toEqual([1]);
		expect(r.skipped.map((s) => s.file_id)).toEqual([2]);
		expect(r.same).toBe(1);
	});
	it('takes the file name from a path', () => {
		expect(fileName('a/b/c.mkv')).toBe('c.mkv');
		expect(fileName('a\\c.mkv')).toBe('c.mkv');
		expect(fileName('c.mkv')).toBe('c.mkv');
	});
});

describe('adopt plan', () => {
	const folders = [cand('M1', 'matched', '1'), cand('U1', 'unsure', '2'), cand('X', 'unmatched'), cand('L', 'in_library'), cand('N', 'no_video')];
	it('groups in a fixed order and leaves out empty groups', () => {
		expect(groupPlan(folders).map((g) => g.status)).toEqual(['matched', 'unsure', 'unmatched', 'in_library', 'no_video']);
	});
	it('only offers folders that can be adopted', () => {
		expect(folders.filter(canAdopt).map((f) => f.folder)).toEqual(['M1', 'U1', 'X']);
	});
	it('ticks only the matched folders at first', () => {
		expect(startPicks(folders)).toEqual({ M1: '1' });
	});
	it('drops picks without a movie', () => {
		expect(choices({ M1: '1', X: '' })).toEqual([{ folder: 'M1', tmdb_id: '1' }]);
	});
	it('shows a score as a percent', () => {
		expect(score(0.856)).toBe('86%');
		expect(score(2)).toBe('100%');
	});
});

describe('delete plan', () => {
	const base: RemovePlan = { title_id: 1, name: 'A', choice: { delete_files: false, never_add: false }, applied: false, held: [], kept: [], holding_days: 7, active_downloads: 0 };
	it('says files stay by default', () => {
		const s = deleteSummary({ ...base, kept: [{ file_id: 1, origin: 'imported', path: 'a.mkv', why: 'delete files is off' }] });
		expect(s.join(' ')).toContain('1 file stays on disk');
		expect(s.join(' ')).not.toContain('holding');
	});
	it('says held files go after the holding days', () => {
		const held = [1, 2].map((i) => ({ file_id: i, origin: 'imported', path: `${i}.mkv`, why: '' }));
		const s = deleteSummary({ ...base, choice: { delete_files: true, never_add: true }, held, active_downloads: 1 }).join(' ');
		expect(s).toContain('2 files to the holding folder for 7 days');
		expect(s).toContain('Lists never add it again');
		expect(s).toContain('1 download keep running');
	});
	it('says when holding days is 0', () => {
		const s = deleteSummary({ ...base, holding_days: 0, held: [{ file_id: 1, origin: 'adopted', path: 'a', why: '' }] }).join(' ');
		expect(s).toContain('1 file to the holding folder');
	});
	it('says when there is nothing on disk', () => {
		expect(deleteSummary(base).join(' ')).toContain('No files on disk');
	});
});

describe('following a Job', () => {
	it('knows when a Job has ended', () => {
		expect(finished({ State: 'done' })).toBe(true);
		expect(finished({ State: 'running' })).toBe(false);
	});
	it('reads until the Job ends and reports each read', async () => {
		const states: JobView['State'][] = ['queued', 'running', 'done'];
		let i = 0;
		const seen: number[] = [];
		const j = await followJob(
			async (id) => ({ ID: id, State: states[Math.min(i++, 2)], Progress: i / 3 }),
			7,
			(x) => seen.push(x.Progress),
			{ every: 1 }
		);
		expect(j.State).toBe('done');
		expect(j.ID).toBe(7);
		expect(seen.length).toBe(3);
	});
	it('reads again at once when poked', async () => {
		let wake = () => {};
		let n = 0;
		const p = followJob(async () => ({ ID: 1, State: n++ ? 'done' : 'running', Progress: 0 }), 1, () => setTimeout(() => wake(), 0), {
			every: 60_000,
			poke: (w) => {
				wake = w;
				return () => {};
			}
		});
		expect((await p).State).toBe('done');
	});
	// A long scan that keeps moving is waited for; only one that
	// stops moving for the whole wait gives up.
	it('keeps waiting while the Job moves, gives up when it stalls', async () => {
		let n = 0;
		const moving = await followJob(async () => ({ ID: 1, State: ++n > 40 ? 'done' : 'running', Progress: n / 41 }), 1, () => {}, { every: 1, timeout: 200 });
		expect(moving.State).toBe('done');
		await expect(followJob(async () => ({ ID: 1, State: 'running', Progress: 0.5 }), 1, () => {}, { every: 1, timeout: 15 })).rejects.toThrow();
	});
	it('reads a scan note as folders read of all', () => {
		expect(scanCount('1200/3000')).toEqual({ done: 1200, total: 3000 });
		expect(scanCount('Moving files')).toBeNull();
		expect(scanCount(null)).toBeNull();
	});
});

describe('episode name examples', () => {
	it('lists the sample episodes in order with plain labels', () => {
		expect(episodeExampleRows(undefined)).toEqual([]);
		expect(episodeExampleRows({ show_folder: 'X', anime: 'a', episode: 'e', multi: 'm' })).toEqual([
			['One episode', 'e'],
			['A file holding two episodes', 'm'],
			['A show ordered by running number', 'a']
		]);
		expect(showWords).toContain('episode');
		expect(showWords).not.toContain('title');
		expect(showWords).toContain('season_padded');
	});
	it('offers every multi-episode and air day style the server takes', () => {
		expect(multiEpisodeChoices.map(([v]) => v)).toEqual(['range', 'short_range', 'each', 'each_dash']);
		expect(airDateChoices.map(([v]) => v)).toEqual(['dash', 'dot', 'space']);
	});
});

describe('an Unsure match whose name fits', () => {
	it('is told apart from a weak name match, so its pill shows no percent', () => {
		expect(sureName({ match: { id: '', tmdb: '1', name: 'Paper Harbour', year: 2023, score: 1 } as never })).toBe(true);
		expect(sureName({ match: { id: '', tmdb: '1', name: 'Paper Harbour', year: 2023, score: 0.85 } as never })).toBe(false);
		expect(sureName({ match: null as never })).toBe(false);
	});
});

describe('waitOf', () => {
	it.each([
		['12/50 wait 600 38', { min: 10, left: 38 }],
		['0/3 wait 2 3', { min: 1, left: 3 }],
		['0/3 wait 61 3', { min: 2, left: 3 }],
		['4/4 wait 0 0', null],
		['12/50', null],
		['Moving files', null],
		[null, null]
	])('%s', (note, want) => {
		expect(waitOf(note)).toEqual(want);
	});

	it('a waiting note still counts what is done', () => {
		expect(scanCount('12/50 wait 600 38')).toEqual({ done: 12, total: 50 });
	});
});

describe('deleted file choice', () => {
	const fr: FileRules = { holding_days: 7, min_free_mb: 100, skip_free_space_check: false, unkeep_deleted_movies: false, unkeep_deleted_episodes: true, look_again_deleted_movies: false, look_again_deleted_episodes: false, unkeep_deleted_tracks: false, look_again_deleted_tracks: true, id_files: 'off' };
	it('reads each kind from its two switches', () => {
		expect(deletedChoice(fr, 'movies')).toBe('leave');
		expect(deletedChoice(fr, 'episodes')).toBe('stop');
		expect(deletedChoice({ ...fr, look_again_deleted_movies: true }, 'movies')).toBe('look_again');
	});
	it('sets one kind, never both switches on', () => {
		const next = withDeletedChoice(fr, 'episodes', 'look_again');
		expect([next.unkeep_deleted_episodes, next.look_again_deleted_episodes]).toEqual([false, true]);
		expect([next.unkeep_deleted_movies, next.look_again_deleted_movies]).toEqual([false, false]);
		expect(deletedChoice(withDeletedChoice(next, 'episodes', 'leave'), 'episodes')).toBe('leave');
	});
	it('keeps tracks as their own choice, looking again by default', () => {
		expect(deletedChoice(fr, 'tracks')).toBe('look_again');
		const next = withDeletedChoice(fr, 'tracks', 'stop');
		expect([next.unkeep_deleted_tracks, next.look_again_deleted_tracks]).toEqual([true, false]);
		expect(deletedChoice(next, 'episodes')).toBe('stop');
	});
});
