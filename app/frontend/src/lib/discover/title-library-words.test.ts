import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { airWords, dayWords, finaleEpisode, epTone, emptySearchKey, getAllMissingShown, nothingQueuedKey, searchQueued, showOffHint, showOwnedWords } from './title-library-words.ts';
import type { ShowInfo } from '#lib/core/types.ts';

describe('dayWords', () => {
	const zone = process.env.TZ;
	beforeEach(() => {
		process.env.TZ = 'America/New_York';
		vi.useFakeTimers();
		vi.setSystemTime(new Date('2026-11-10T15:00:00Z'));
	});
	afterEach(() => {
		vi.useRealTimers();
		if (zone === undefined) delete process.env.TZ; else process.env.TZ = zone;
	});

	it('shows an evening air time on the viewer\'s own day, like the episode row', () => {
		// 8pm in New York on Sun Nov 15 is already Mon Nov 16 in UTC.
		expect(dayWords('2026-11-16T01:00:00Z')).toBe(dayWords('2026-11-15'));
		expect(dayWords('2026-11-16T01:00:00Z')).toContain('15');
	});

	it('keeps a bare day on that day', () => {
		expect(dayWords('2026-11-15')).toContain('15');
		expect(dayWords('2026-11-15T00:00:00Z')).toContain('15');
	});
});

describe('season header next day', () => {
	const zone = process.env.TZ;
	afterEach(() => {
		vi.useRealTimers();
		if (zone === undefined) delete process.env.TZ; else process.env.TZ = zone;
	});

	it.each(['Europe/Berlin', 'Asia/Tokyo'])('matches the episode row in %s', (tz) => {
		process.env.TZ = tz;
		vi.useFakeTimers();
		vi.setSystemTime(new Date('2026-11-10T15:00:00Z'));
		const season = { next_air_date: '2026-11-16T01:30:00Z', next_air_day: '2026-11-15' };
		const header = dayWords(season.next_air_day || season.next_air_date);
		const row = dayWords('2026-11-15');
		expect(header).toBe(row);
		expect(header).toContain('15');
		expect(dayWords(season.next_air_date)).not.toBe(row);
	});
});

describe('episode row tone with a file', () => {
	it('shows a file the episode holds as have, whatever the state says', () => {
		expect(epTone('not_out_yet', true)).toBe('have');
		expect(epTone('better_wanted', true)).toBe('have');
		expect(epTone('wanted', true)).toBe('have');
		expect(epTone('not_out_yet')).toBe('missing');
		expect(epTone('searching', true)).toBe('downloading');
	});
});

describe('showOffHint', () => {
	it('shows while the show is off and a season is on, and turns nothing on', () => {
		expect(showOffHint(false, [{ keep_up_to_date: true }, { keep_up_to_date: false }])).toBe(true);
		expect(showOffHint(true, [{ keep_up_to_date: true }])).toBe(false);
		expect(showOffHint(false, [{ keep_up_to_date: false }])).toBe(false);
		expect(showOffHint(false, [])).toBe(false);
	});
});

describe('airWords: the date and "not out yet" come from the same moment', () => {
	const zone = process.env.TZ;
	afterEach(() => {
		vi.useRealTimers();
		if (zone === undefined) delete process.env.TZ; else process.env.TZ = zone;
	});

	it('a show that airs tonight in the US is not "Yesterday" for a viewer in Sydney', () => {
		process.env.TZ = 'Australia/Sydney';
		vi.useFakeTimers();
		// Fri Nov 13, 10:53 in Sydney; the US show's day was Thu Nov 12 and it airs Nov 13 02:00 UTC.
		vi.setSystemTime(new Date('2026-11-12T23:53:00Z'));
		expect(dayWords('2026-11-12')).toBe('Yesterday');
		expect(airWords('2026-11-12', '2026-11-13T02:00:00Z')).toBe('Today');
		expect(airWords('2026-11-12', '2026-11-13T00:00:00Z')).toBe('Today');
	});

	it('keeps the own day once the moment has passed, and for future days', () => {
		process.env.TZ = 'Europe/Berlin';
		vi.useFakeTimers();
		vi.setSystemTime(new Date('2026-11-13T09:53:00Z'));
		expect(airWords('2026-11-12', '2026-11-13T02:00:00Z')).toBe('Yesterday');
		expect(airWords('2026-11-20', '2026-11-21T02:00:00Z')).toBe(dayWords('2026-11-20'));
		expect(airWords(undefined, undefined)).toBe('');
	});
});

describe('getAllMissingShown', () => {
	const se = (keep: boolean, in_library: number, episodes = 10, not_out_yet = 0) => ({ keep_up_to_date: keep, in_library, episodes, not_out_yet });
	it('hides the button while the show is off', () => {
		expect(getAllMissingShown(true, false, [se(true, 2)])).toBe(false);
		expect(getAllMissingShown(true, true, [se(true, 2)])).toBe(true);
		expect(getAllMissingShown(true, true, [se(true, 10)])).toBe(false);
		expect(getAllMissingShown(false, true, [se(true, 2)])).toBe(false);
	});
	it('needs a kept season with missing aired episodes', () => {
		expect(getAllMissingShown(true, true, [se(false, 2), se(true, 10)])).toBe(false);
		expect(getAllMissingShown(true, true, [se(true, 8, 10, 2)])).toBe(false);
		expect(getAllMissingShown(true, true, [se(false, 2), se(true, 7, 10, 2)])).toBe(true);
	});
});

describe('searchQueued', () => {
	it('is false when no job was queued', () => {
		expect(searchQueued({ job_ids: [] })).toBe(false);
		expect(searchQueued({ job_ids: null })).toBe(false);
		expect(searchQueued({ job_ids: [4] })).toBe(true);
		expect(searchQueued({ job_ids: [], subtitle_searches: 2 })).toBe(true);
		expect(searchQueued(undefined)).toBe(true);
	});
});

describe('nothingQueuedKey', () => {
	it('says turn the show on while it is off, else that nothing needed a search', () => {
		expect(nothingQueuedKey(false)).toBe('discover.titleLibrary.turnShowOnHint');
		expect(nothingQueuedKey(true)).toBe('shows.page.nothingToSearch');
	});
});

describe('emptySearchKey', () => {
	it('is silent when a search or an import started', () => {
		expect(emptySearchKey({ job_ids: [4] }, { kind: 'show', keep_up_to_date: true })).toBe('');
		expect(emptySearchKey({ job_ids: [], imports_again: 2 }, { kind: 'show', keep_up_to_date: true })).toBe('');
	});
	it('says to turn an off show on, and only a show', () => {
		expect(emptySearchKey({ job_ids: [] }, { kind: 'show', keep_up_to_date: false })).toBe('discover.titleLibrary.turnShowOnHint');
		expect(emptySearchKey({ job_ids: [] }, { kind: 'show', keep_up_to_date: true })).toBe('shows.page.nothingToSearch');
		expect(emptySearchKey({ job_ids: [] }, { kind: 'artist', keep_up_to_date: false })).toBe('shows.page.nothingToSearch');
		expect(emptySearchKey({ job_ids: [] }, undefined)).toBe('shows.page.nothingToSearch');
	});
	it('says to turn seasons on when the show is on but only off seasons miss episodes', () => {
		const se = (keep: boolean, have: number, number = 1) => ({ number, keep_up_to_date: keep, in_library: have, episodes: 10, not_out_yet: 0 });
		const show = (seasons: ReturnType<typeof se>[]) => ({ kind: 'show', keep_up_to_date: true, show: { seasons } });
		expect(emptySearchKey({ job_ids: [] }, show([se(false, 0), se(false, 3)]))).toBe('discover.titleLibrary.turnSeasonsOnHint');
		expect(emptySearchKey({ job_ids: [] }, show([se(true, 10), se(false, 3)]))).toBe('discover.titleLibrary.turnSeasonsOnHint');
		expect(emptySearchKey({ job_ids: [] }, show([se(true, 10), se(false, 10)]))).toBe('shows.page.nothingToSearch');
		expect(emptySearchKey({ job_ids: [] }, show([]))).toBe('shows.page.nothingToSearch');
		expect(emptySearchKey({ job_ids: [] }, show([se(false, 0, 0), se(true, 10)]))).toBe('shows.page.nothingToSearch');
		expect(emptySearchKey({ job_ids: [] }, { ...show([se(false, 0)]), keep_up_to_date: false })).toBe('discover.titleLibrary.turnShowOnHint');
	});
});

describe('finaleEpisode', () => {
	const eps = (...n: number[]) => n.map((episode) => ({ episode }));
	it('is the highest episode number, not the count', () => {
		expect(finaleEpisode(2, eps(1, 2, 3, 4, 6, 7, 8, 9, 10))).toBe(10);
		expect(finaleEpisode(2, [...eps(1, 2, 3), { episode: 4, dropped: true }])).toBe(3);
		expect(finaleEpisode(2, [...eps(1, 2), { episode: 30, outside_order: true }])).toBe(2);
	});
	it('marks none for specials or a one-episode season', () => {
		expect(finaleEpisode(0, eps(1, 2, 3))).toBe(0);
		expect(finaleEpisode(3, eps(1))).toBe(0);
		expect(finaleEpisode(3, [])).toBe(0);
	});
});

describe('showOwnedWords (#2358)', () => {
	const se = (episodes: number, aired: number) => ({ number: 1, name: '', keep_up_to_date: true, kept: 0, episodes, aired, in_library: 0, missing: 0, not_out_yet: episodes - aired, better_wanted: 0 });
	const sh = (in_library: number, episodes: number, aired: number) => ({ details_source: '', episode_order: '', new_seasons: '', status: 'running', seasons: [se(episodes, aired)], episodes, missing: 0, not_out_yet: episodes - aired, in_library, better_wanted: 0 }) as unknown as ShowInfo;
	it('counts listed episodes, not aired ones', () => {
		expect(showOwnedWords(sh(2, 3, 2))).toEqual({ kind: 'have', label: '2 of 3 episodes' });
		expect(showOwnedWords(sh(3, 3, 2))).toEqual({ kind: 'have', label: 'In library' });
	});
	it('never says In library for a show with nothing aired and nothing there', () => {
		expect(showOwnedWords(sh(0, 8, 0))).toEqual({ kind: 'missing', label: '0 of 8 episodes' });
		expect(showOwnedWords(sh(0, 0, 0))).toEqual({ kind: 'missing', label: 'Not downloaded yet' });
		expect(showOwnedWords(sh(1, 8, 0))).toEqual({ kind: 'have', label: '1 of 8 episodes' });
	});
});
