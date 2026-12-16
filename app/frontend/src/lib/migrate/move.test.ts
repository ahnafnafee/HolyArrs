import { describe, expect, it } from 'vitest';
import { appName, browsable, progressWords, hostOf, instanceKey, latestPerInstance, asStep, buckets, chooseHint, cleanPath, cleanRules, countWord, countWords, doneLook, extraProblems, folderOutcome, folderProblem, LEAVE, leaveFolders, moveCounts, moveStateWord, moveTotal, needsGroups, noFolderCount, OTHER, placeholderFor, resultWords, ruleProblem, rulesFrom, running, seasonsShows, setChoice, sharedTargets, stepGate, summary, tone, unseenFolder, usedByMoves, type Plan, type Report } from './move.ts';

describe('seasonsShows', () => {
	it("lists every show found only by the old app's TMDB number, by its name here with the old name beside it", () => {
		const lines = [
			{ group: 'titles', key: 'a', name: 'Cunk on Earth (2022)', result: 'adopted', attention: 'seasons' as const, title_id: 7, here: 'Cunk on...' },
			{ group: 'titles', key: 'b', name: 'Severance (2022)', result: 'adopted' },
			{ group: 'titles', key: 'c', name: 'Lost (2004)', result: 'created', attention: 'unreachable' as const },
			// Its old folder is not here: it still needs a look.
			{ group: 'titles', key: 'd', name: 'Other Show (2020)', result: 'created', attention: 'unreachable' as const, title_id: 9, here: 'Something Else' }
		];
		expect(seasonsShows(lines)).toEqual([
			{ name: 'Cunk on... (Cunk on Earth)', id: 7, key: 'a' },
			{ name: 'Something Else (Other Show)', id: 9, key: 'd' }
		]);
	});

	it('says on the Done headline when a show still needs checking, and never reads as all clear then', () => {
		expect(doneLook(0, 0)).toEqual({ tone: 'ok', status: 'ready', check: false });
		expect(doneLook(0, 1)).toEqual({ tone: 'wait', status: 'pending', check: true });
		expect(doneLook(2, 1)).toEqual({ tone: 'bad', status: 'failed', check: true });
	});
});

describe('move helpers', () => {
	it('names apps, with what they bring and their usual port', () => {
		expect(appName('qbittorrent')).toBe('qBittorrent');
		expect(appName('other')).toBe('other');
		expect(placeholderFor('radarr')).toMatch(/:7878$/);
		expect(placeholderFor('sonarr')).toMatch(/:8989$/);
		expect(placeholderFor('lidarr')).toMatch(/:8686$/);
		expect(placeholderFor('prowlarr')).toMatch(/:9696$/);
		expect(placeholderFor('bazarr')).toMatch(/:6767$/);
		expect(placeholderFor('overseerr')).toMatch(/:5055$/);
		expect(placeholderFor('qbittorrent')).toMatch(/:8080$/);
	});

	it('checks path rules', () => {
		expect(ruleProblem({ from: '/movies', to: '/data/movies' })).toBe('');
		expect(ruleProblem({ from: 'D:\\TV', to: '/tv' })).toBe('');
		expect(ruleProblem({ from: '/movies', to: '' })).toMatch(/both/);
		expect(ruleProblem({ from: 'movies', to: '/x' })).toMatch(/full paths/);
		expect(ruleProblem({ from: '/a/../b', to: '/x' })).toMatch(/\.\./);
		expect(cleanRules([{ from: ' /a ', to: '/b' }, { from: '', to: '' }])).toEqual([{ from: '/a', to: '/b' }]);
		// A rule for one app keeps its app (#1257: a 4K Radarr that also calls its folder /movies).
		expect(cleanRules([{ from: '/movies', to: '/movies4k', app: 'http://radarr4k:7878' }])).toEqual([{ from: '/movies', to: '/movies4k', app: 'http://radarr4k:7878' }]);
		expect(rulesFrom({ '/movies': '/movies' }, {}, [{ from: '/movies', to: '/movies4k', app: 'http://radarr4k:7878' }])).toEqual([
			{ from: '/movies', to: '/movies' },
			{ from: '/movies', to: '/movies4k', app: 'http://radarr4k:7878' }
		]);
	});

	it('keys folder rows by old path and checks free rules row by row', () => {
		expect(extraProblems([{ from: '', to: '' }, { from: '/a', to: '' }])).toEqual(['', 'Fill in both paths.']);
		expect(folderProblem('/old/movies', '', '')).toBe('');
		expect(folderProblem('/old/movies', '/data/movies', '')).toBe('');
		expect(folderProblem('/old/movies', OTHER, '')).toMatch(/Type the path/);
		expect(folderProblem('/old/movies', OTHER, 'movies')).toMatch(/full paths/);
		const rules = rulesFrom({ '/old/movies': '/data/movies', '/old/tv': '', '/old/x': OTHER }, { '/old/x': ' /mnt/x ' }, [
			{ from: '/old/movies', to: '/ignored' },
			{ from: ' /c ', to: '/d' },
			{ from: '', to: '' }
		]);
		expect(rules).toEqual([
			{ from: '/old/movies', to: '/data/movies' },
			{ from: '/old/x', to: '/mnt/x' },
			{ from: '/c', to: '/d' }
		]);
	});

	it('says results in plain words, before and after the move', () => {
		expect(resultWords('create')).toBe('Will be added');
		expect(resultWords('create', true)).toBe('Added');
		expect(resultWords('created')).toBe('Added');
		expect(resultWords('adopt')).toBe('Will use the one here');
		expect(resultWords('adopted', true)).toBe('Using the one here');
		expect(resultWords('change')).toBe('Will be updated');
		expect(resultWords('matched', true)).toBe('Matched');
		expect(resultWords('not_found')).toBe('No folder here');
		expect(resultWords('failed')).toBe("Won't work");
		expect(resultWords('failed', true)).toBe('Failed');
		expect(resultWords('failed', true, true)).toBe('Not removed');
		expect(resultWords('removed', true, true)).toBe('Removed');
		expect(resultWords('kept', true, true)).toBe('Kept');
		expect(resultWords('odd_new')).toBe('odd new');
		expect(tone('failed')).toBe('bad');
		expect(tone('not_found')).toBe('warn');
		expect(tone('adopted')).toBe('ok');
		expect(tone('removed')).toBe('ok');
		expect(tone('kept')).toBe('warn');
		expect(tone('skipped')).toBe('quiet');
		expect(summary({ create: 2, already: 1, failed: 0 })).toBe('2 will be added · 1 already here');
		expect(summary({ created: 840, not_found: 4, failed: 2 }, true)).toBe('840 added · 4 no folder here · 2 failed');
		expect(moveTotal({ create: 3, adopt: 1, already: 5, skipped: 2 })).toBe(4);
	});

	it('sorts a report into buckets in one pass, with the people who need a choice', () => {
		const rep: Report = {
			dry: true,
			apps: ['radarr'],
			at: '',
			counts: {},
			not_moved: [],
			needs_input: [],
			next: [],
			lines: [
				{ group: 'titles', key: 'a', name: 'A', result: 'adopt' },
				{ group: 'people', key: 'p', name: 'Pia', result: 'skipped', choose: 'numeric_id' },
				{ group: 'titles', key: 'c', name: 'C', result: 'already' }
			]
		};
		const b = buckets(rep);
		expect(b.groups.map((x) => x.group)).toEqual(['titles', 'people']);
		expect(b.groups[0].label).toBe('Titles');
		expect(b.groups[0].counts).toEqual({ adopt: 1, already: 1 });
		expect(b.groups[0].lines.map((l) => l.key)).toEqual(['a', 'c']);
		expect(b.choose.map((l) => l.key)).toEqual(['p']);
		expect(b.total).toBe(3);
		expect(buckets(null).groups).toEqual([]);
		expect(chooseHint('numeric_id')).toMatch(/can't tell/);
		expect(chooseHint('merge_gone')).toMatch(/no longer here/);
		expect(chooseHint('same_name')).toMatch(/same name/);
	});

	it('groups keys to type again by what comes before the first quote or colon', () => {
		const g = needsGroups(['radarr: indexer "Old": api key', 'Indexers "Old": your key', 'radarr: notification "Disc": url', 'just words']);
		expect(g.map((x) => x.label)).toEqual(['Radarr', 'Indexers', 'Other']);
		expect(g[0].items).toEqual(['indexer "Old": api key', 'notification "Disc": url']);
		expect(g[1].items).toEqual(['"Old": your key']);
		expect(g[2].items).toEqual(['just words']);
	});

	it('says read counts in our words: no raw keys, no zeros, right plurals', () => {
		expect(countWord('download_clients', 1)).toBe('1 Downloader');
		expect(countWord('indexers', 4)).toBe('4 Indexers');
		expect(countWord('quality_profiles', 2)).toBe('2 sets of Pick rules');
		expect(countWord('needs_reentry', 3)).toBe('3 keys to type again');
		expect(countWord('tags', 0)).toBe('');
		expect(countWord('mystery_thing', 5)).toBe('');
		const w = countWords('radarr', { titles: 812, indexers: 4, download_clients: 1, tags: 0, custom_formats: 0, mystery: 9 });
		expect(w).toBe('812 titles, 4 Indexers, 1 Downloader');
		expect(w).not.toMatch(/_|0 |mystery/);
		expect(countWords('seerr', { users: 2, requests: 40, tags: 3, notifications: 1, app_links: 2 })).toBe('2 people, 40 requests, 3 tags and 3 more');
		expect(countWords('radarr', {})).toBe('');
	});

	it('says move states in plain words', () => {
		const m = { state: 'done' as const };
		expect(moveStateWord({ state: 'queued' })).toEqual({ word: 'Waiting', tone: 'wait' });
		expect(moveStateWord({ state: 'running' })).toEqual({ word: 'Importing', tone: 'info' });
		expect(moveStateWord(m).word).toBe('Imported');
		expect(moveStateWord({ state: 'failed' }).word).toBe('Stopped with errors');
		expect(moveStateWord({ state: 'undone' }).word).toBe('Undone');
		expect(moveStateWord({ state: 'done', undo_state: 'running' }).word).toBe('Undoing');
		expect(moveStateWord({ state: 'done', undo_state: 'failed' }).word).toBe('Undo failed');
		expect(moveCounts({ state: 'undone', report: { dry: false, apps: [], at: '', lines: [], counts: { removed: 836, kept: 4 }, not_moved: [], needs_input: [], next: [], undo: true } })).toBe(
			'836 removed · 4 kept'
		);
	});

	it('gates each step', () => {
		expect(stepGate({ step: 'read', picked: 0 })).toEqual({ ok: false, reason: 'Turn on at least one read.' });
		expect(stepGate({ step: 'read', picked: 1 }).ok).toBe(true);
		expect(stepGate({ step: 'choose', picked: 1, planning: true, planned: false })).toEqual({ ok: false, reason: 'Updating…' });
		// A replan running keeps the button on, so a click while a field loses focus is not lost.
		expect(stepGate({ step: 'choose', picked: 1, planning: true, planned: true, groupsOn: 1, groupsWithItems: 1 })).toEqual({ ok: true, reason: 'Updating…' });
		expect(stepGate({ step: 'choose', picked: 1, planning: true, planned: true, ruleErrors: 1, groupsOn: 1, groupsWithItems: 1 }).ok).toBe(false);
		expect(stepGate({ step: 'choose', picked: 1, planned: true, folderErrors: 1, groupsOn: 2, groupsWithItems: 2 }).reason).toBe('Fix the folder marked above.');
		expect(stepGate({ step: 'choose', picked: 1, planned: true, ruleErrors: 1, groupsOn: 2, groupsWithItems: 2 }).reason).toBe('Fix the path rule marked above.');
		expect(stepGate({ step: 'choose', picked: 1, planned: true, groupsOn: 0, groupsWithItems: 2 }).reason).toBe('Turn on at least one group.');
		expect(stepGate({ step: 'choose', picked: 1, planned: true, groupsOn: 0, groupsWithItems: 0 }).ok).toBe(false);
		expect(stepGate({ step: 'choose', picked: 1, planned: true, groupsOn: 1, groupsWithItems: 1 }).ok).toBe(true);
		expect(stepGate({ step: 'move', picked: 1, tried: true, stale: true }).ok).toBe(false);
		expect(stepGate({ step: 'move', picked: 1, tried: true, stale: true }).ok).toBe(false);
		expect(stepGate({ step: 'move', picked: 1, tried: false }).ok).toBe(false);
		expect(stepGate({ step: 'move', picked: 1, tried: true, trying: true }).reason).toBe('Updating…');
		expect(stepGate({ step: 'move', picked: 1, tried: true, openChoices: 3 })).toEqual({ ok: true, reason: '3 still need a choice. They stay behind if you import now.' });
		expect(stepGate({ step: 'move', picked: 1, tried: true, openChoices: 1 }).reason).toBe('1 still needs a choice. It stays behind if you import now.');
		expect(stepGate({ step: 'move', picked: 1, tried: false, failed: true })).toEqual({ ok: false, reason: 'The test run failed.' });
		expect(stepGate({ step: 'move', picked: 1, tried: true, failed: true }).ok).toBe(false);
		expect(stepGate({ step: 'move', picked: 1, tried: true, safeMode: true }).ok).toBe(false);
		expect(stepGate({ step: 'move', picked: 1, tried: true, moving: true }).ok).toBe(false);
		expect(stepGate({ step: 'move', picked: 1, tried: true }).ok).toBe(true);
		expect(asStep('try')).toBe('choose');
		expect(asStep('move')).toBe('move');
		expect(asStep('nope')).toBeNull();
	});

	it('knows a running undo and per-person choices', () => {
		const m = { id: 1, created_at: '', snapshots: [], state: 'done' as const };
		expect(running(m)).toBe(false);
		expect(running({ ...m, undo_state: 'running' })).toBe(true);
		expect(running({ ...m, undo_state: 'failed' })).toBe(false);
		expect(running({ ...m, state: 'queued' })).toBe(true);
		const c = setChoice({}, 'person:seerr:2', 'merge');
		expect(c).toEqual({ 'person:seerr:2': 'merge' });
		expect(setChoice(c, 'person:seerr:2', 'skip')).toEqual({ 'person:seerr:2': 'skip' });
		expect(setChoice(c, 'person:seerr:2', null)).toEqual({});
	});
});

describe('reads per copy of an app', () => {
	it('keeps one row per kind and address, newest first', () => {
		const reads = [
			{ id: 4, kind: 'sonarr', address: 'http://sonarr-hd:8989' },
			{ id: 3, kind: 'sonarr', address: 'http://sonarr-4k:8989' },
			{ id: 2, kind: 'sonarr', address: 'http://sonarr-hd:8989' },
			{ id: 1, kind: 'radarr', address: 'http://sonarr-hd:8989' }
		];
		expect(latestPerInstance(reads).map((s) => s.id)).toEqual([4, 3, 1]);
		expect(instanceKey({ kind: 'sonarr' })).toBe(instanceKey({ kind: 'sonarr', address: '' }));
		expect(hostOf('http://sonarr-4k:8989')).toBe('sonarr-4k:8989');
		expect(hostOf('not an address')).toBe('not an address');
	});

	it('lists the other old folders that point at the same new folder', () => {
		const picks = { '/mnt/78/Movies': OTHER, '/mnt/78/4K Movies': OTHER, '/tv': '/data/tv', '/off': '' };
		const others = { '/mnt/78/Movies': '/data/movies ', '/mnt/78/4K Movies': '/data/movies' };
		expect(sharedTargets(picks, others)).toEqual({ '/mnt/78/Movies': ['/mnt/78/4K Movies'], '/mnt/78/4K Movies': ['/mnt/78/Movies'] });
		expect(sharedTargets({ '/a': '/x', '/b': '/y' }, {})).toEqual({});
		expect(sharedTargets({ '/a': OTHER, '/b': OTHER }, { '/a': '/data/movies/', '/b': '/data//movies' })).toEqual({ '/a': ['/b'], '/b': ['/a'] });
	});

	it('cleans a path the way the server does before comparing', () => {
		expect(cleanPath('/data/movies/')).toBe('/data/movies');
		expect(cleanPath('D:\\Media\\Movies')).toBe('D:/Media/Movies');
		expect(cleanPath('/data//movies')).toBe('/data/movies');
		expect(cleanPath('/')).toBe('/');
		expect(cleanPath('')).toBe('');
	});
});

describe('folderOutcome', () => {
	it('splits titles into came over, need attention and left out', () => {
		const o = folderOutcome([
			{ group: 'titles', key: 'a', name: 'A', result: 'adopted' },
			{ group: 'titles', key: 'b', name: 'B', result: 'created', attention: 'unreachable', folder: '/old' },
			{ group: 'titles', key: 'c', name: 'C', result: 'skipped', attention: 'unchecked', folder: '/data/movies' },
			{ group: 'titles', key: 'd', name: 'D', result: 'skipped', attention: 'unchecked', folder: '/data/movies' },
			{ group: 'folders', key: 'f', name: 'F', result: 'created' },
			{ group: 'folders', key: 'g', name: 'G', result: 'skipped', attention: 'unchecked', folder: '/data/tv-extra' }
		]);
		expect(o).toEqual({ came: 1, attention: 1, attentionFolders: ['/old'], unchecked: 2, uncheckedFolders: ['/data/movies', '/data/tv-extra'] });
	});
});

describe('noFolderCount', () => {
	it('counts only what really has no folder here', () => {
		const lines = [
			// The old Library folder is not here, but its titles came over as wanted.
			{ group: 'folders', key: 'folder:/old', name: 'old', result: 'not_found' },
			{ group: 'titles', key: 'b', name: 'B', result: 'created', attention: 'unreachable' as const, folder: '/old' },
			{ group: 'pick_rules', key: 'r', name: 'R', result: 'not_found' }
		];
		expect(noFolderCount(lines)).toBe(0);
		expect(noFolderCount([...lines, { group: 'folders', key: 'folder:/gone', name: 'gone', result: 'not_found' }])).toBe(1);
	});
});

describe('folders this server cannot see', () => {
	const plan = {
		snapshots: [1],
		apps: ['sonarr'],
		old_paths: ['/old/tv', '/old/movies', '/tv-here', '/data/media/tv'],
		groups: [
			{
				name: 'folders',
				label: 'Library folders',
				skipped: false,
				items: [
					{ key: 'folder:/old/tv', name: 'tv', from: 'sonarr', folder: { old_path: '/old/tv', path: '/old/tv', kind: 'show', label: 'tv', unseen: true } },
					{ key: 'folder:/old/movies', name: 'movies', from: 'radarr', folder: { old_path: '/old/movies', path: '/old/movies', kind: 'movie', label: 'movies', unseen: true } },
					{ key: 'folder:/tv-here', name: 'tv-here', from: 'sonarr', folder: { old_path: '/tv-here', path: '/tv-here', kind: 'show', label: 'tv-here' } }
				]
			}
		],
		not_moved: [],
		needs_input: []
	} as unknown as Plan;
	const here = [{ path: '/data/media/tv' }];

	it('leave out only what is set to "Don\'t bring them"', () => {
		expect(unseenFolder(plan, '/old/tv')).toBe(true);
		expect(unseenFolder(plan, '/tv-here')).toBe(false);
		// Defaults: a folder it cannot see comes over (needs attention); one it sees stays behind.
		expect(leaveFolders(plan, here, {})).toEqual(['/tv-here']);
		// "Don't bring them" on a folder it cannot see leaves it out; a picked folder is not left out.
		expect(leaveFolders(plan, here, { '/old/tv': LEAVE, '/old/movies': '/data/media/movies', '/tv-here': '/data/media/tv' })).toEqual(['/old/tv']);
	});

	it('never turn "Don\'t bring them" into a path rule or a problem', () => {
		expect(folderProblem('/old/tv', LEAVE, undefined)).toBe('');
		expect(rulesFrom({ '/old/tv': LEAVE, '/old/movies': '/data/media/movies' }, {}, [])).toEqual([{ from: '/old/movies', to: '/data/media/movies' }]);
		expect(sharedTargets({ '/old/tv': LEAVE, '/old/movies': LEAVE }, {})).toEqual({});
	});
});

describe('usedByMoves', () => {
	it('never labels a read made after the import with that import', () => {
		const snap = (id: number, created_at: string) => ({ id, created_at }) as Parameters<typeof usedByMoves>[1][number];
		const move = (id: number, created_at: string, snapshots: number[]) => ({ id, created_at, state: 'done', snapshots }) as Parameters<typeof usedByMoves>[0][number];
		const moves = [move(4, '2026-11-12T10:00:00Z', [7, 8])];
		// Read 8 was removed after Import 4 and its number given to a new read.
		const m = usedByMoves(moves, [snap(7, '2026-11-12T09:00:00Z'), snap(8, '2026-11-13T08:00:00Z')]);
		expect([m.get(7), m.get(8)]).toEqual([4, undefined]);
	});
});

describe('usableHits', () => {
	it('keeps only network hits for apps this dialog can add, so Use never fills an address under another app', async () => {
		const { usableHits } = await import('./move.ts');
		const hits = [{ kind: 'radarr', address: 'http://a:7878' }, { kind: 'bazarr', address: 'http://b:6767' }];
		expect(usableHits(hits, ['radarr', 'sonarr'])).toEqual([hits[0]]);
	});
});

describe('listNames', () => {
	it('joins names the way the language does', async () => {
		const { listNames } = await import('./move.ts');
		expect(listNames(['Sonarr', 'Radarr', 'Plex'], 'en')).toBe('Sonarr, Radarr, and Plex');
		expect(listNames(['Sonarr', 'Radarr'], 'de')).toBe('Sonarr und Radarr');
	});
});

describe('splitHits', () => {
	const hits = [
		{ kind: 'lidarr', address: 'http://l:8686' },
		{ kind: 'radarr', address: 'http://r:7878' },
		{ kind: 'sonarr', address: 'http://s:8989' }
	];
	it('lists the picked app first and folds the rest', async () => {
		const { splitHits } = await import('./move.ts');
		expect(splitHits(hits, 'radarr')).toEqual({ mine: [hits[1]], others: [hits[0], hits[2]] });
	});
	it('re-sorts for a new pick without a new search', async () => {
		const { splitHits } = await import('./move.ts');
		expect(splitHits(hits, 'sonarr').mine).toEqual([hits[2]]);
	});
	it('leaves mine empty when the picked app did not answer', async () => {
		const { splitHits } = await import('./move.ts');
		expect(splitHits(hits, 'prowlarr')).toEqual({ mine: [], others: hits });
	});
});

describe('progressWords', () => {
	it.each([
		['120 of 1550 imported', '120 of 1550'],
		['120 of 1550 imported wait 600 1', '120 of 1550 The metadata server is busy. HolyArrs tries the last 1 again in 10 min.'],
		['3 of 3 imported wait 0 0', '3 of 3'],
		['Reading Sonarr', 'Reading Sonarr']
	])('%s', (note, want) => {
		expect(progressWords(note)).toBe(want);
	});
});

describe('browsable', () => {
	it('links a key page only for a host a browser can open, never a bare Docker name', () => {
		expect(['10.10.25.25', 'radarr.example.lan', 'localhost', '[::1]'].map(browsable)).toEqual([true, true, true, true]);
		expect(['radarr', 'seerr', ''].map(browsable)).toEqual([false, false, false]);
	});
});
