import { describe, expect, it } from 'vitest';
import { ApiError } from '../core/api.ts';
import { detailPath, fourKOffer, fromMetadata, loadDetails, metaLine } from './title-details.ts';

describe('title details', () => {
	it('keeps the partial mark a plugin-filled page carries', () => {
		expect(fromMetadata('movie', '1', { name: 'Dune', partial: true }).partial).toBe(true);
		expect(fromMetadata('movie', '1', { name: 'Dune' }).partial).toBeUndefined();
	});

	it('keeps the age ratings by language', () => {
		expect(fromMetadata('movie', '1', { rating: 'R', ratings: { es: '18' } }).ratings).toEqual({ es: '18' });
		expect(fromMetadata('movie', '1', { rating: 'R' }).ratings).toBeUndefined();
	});

	it('keeps the tagline and counts regular seasons with episodes', () => {
		const d = fromMetadata('show', '1', { name: 'S', tagline: ' Hi ', seasons: [{ number: 0, episode_count: 3 }, { number: 1, episode_count: 10 }, { number: 2, episode_count: 0 }, { number: 3, episode_count: 8 }] });
		expect(d.tagline).toBe('Hi');
		expect(d.seasonCount).toBe(2);
		expect(fromMetadata('show', '1', { name: 'S' }).seasonCount).toBeUndefined();
	});

	it('builds the detail path', () => {
		expect(detailPath('movie', '438631')).toBe('/title/movie/438631');
	});

	it('reads a metadata answer and skips what is missing', () => {
		const d = fromMetadata('movie', '1', {
			title: 'Dune',
			year: 2021,
			genres: [{ name: 'Science Fiction' }, 'Drama'],
			vote_average: 7.84,
			vote_count: 900,
			cast: [{ name: 'Zendaya', character: 'Chani' }, { character: 'nobody' }],
			similar: [{ id: 2, title: 'Arrival', year: 2016 }, { name: 'no id' }]
		});
		expect(d.name).toBe('Dune');
		expect(d.genres).toEqual(['Science Fiction', 'Drama']);
		expect(d.rating).toBe('7.8/10');
		expect(fromMetadata('movie', '1', { title: 'Few', vote_average: 9.1, vote_count: 24 }).rating).toBeUndefined();
		expect(d.cast).toEqual([{ name: 'Zendaya', role: 'Chani', image: undefined, id: undefined }]);
		expect(d.similar).toEqual([{ kind: 'movie', tmdb: '2', name: 'Arrival', year: 2016, poster: undefined }]);
	});

	it('a failing title load asks a bounded number of times, then gives up', async () => {
		const asked: string[] = [];
		const get = async <T,>(path: string): Promise<T> => {
			asked.push(path);
			if (path.startsWith('/metadata/')) throw new ApiError('bad gateway', 502);
			return { movies: [] } as T;
		};
		await expect(loadDetails(get, 'movie', '900006', undefined, undefined, 1)).rejects.toMatchObject({ status: 502 });
		// One retry of the details and one lookup, then the page shows Could not load this title with Retry.
		expect(asked.filter((p) => p.startsWith('/metadata/'))).toHaveLength(2);
		expect(asked).toHaveLength(3);
	});

	it('a 404 or a 403 is never asked again', async () => {
		for (const status of [404, 403]) {
			let meta = 0;
			const get = async <T,>(path: string): Promise<T> => {
				if (path.startsWith('/metadata/')) {
					meta++;
					throw new ApiError('no', status);
				}
				return { movies: [] } as T;
			};
			await loadDetails(get, 'movie', '1', undefined, undefined, 1).catch(() => {});
			expect(meta, String(status)).toBe(1);
		}
	});

	it('a details read that fails once loads on the retry', async () => {
		let meta = 0;
		const get = async <T,>(path: string): Promise<T> => {
			if (path.startsWith('/metadata/')) {
				if (++meta === 1) throw new ApiError('bad gateway', 502);
				return { title: 'Ember Road', year: 2019 } as T;
			}
			return { movies: [] } as T;
		};
		expect((await loadDetails(get, 'movie', '900006', undefined, undefined, 1))?.name).toBe('Ember Road');
		expect(meta).toBe(2);
	});

	it('falls back to the lookup when the metadata endpoint is missing', async () => {
		const get = async <T,>(path: string): Promise<T> => {
			if (path.startsWith('/metadata/')) throw new ApiError('not found', 404);
			expect(path).toBe('/titles/lookup?term=tmdb%3A438631');
			return { movies: [{ name: 'Dune', year: 2021, overview: 'Sand.', original_language: 'en', ids: { tmdb: '438631' }, never_add: false, title_id: 7 }] } as T;
		};
		const d = await loadDetails(get, 'movie', '438631');
		expect(d?.name).toBe('Dune');
		expect(d?.titleId).toBe(7);
		expect(d?.movie?.ids.tmdb).toBe('438631');
	});

	it('never takes another title from the lookup when the id does not match', async () => {
		const get = async <T,>(path: string): Promise<T> => {
			if (path.startsWith('/metadata/')) throw new ApiError('not found', 404);
			return (path.startsWith('/titles/') ? { movies: [{ name: 'The Cabin in the Woods', year: 2011, ids: { tmdb: '22970' }, title_id: 3 }] } : { shows: [{ source: 'tmdb', name: 'Other', ids: { tmdb: '9' }, title_id: 4 }] }) as T;
		};
		expect(await loadDetails(get, 'movie', '1')).toBeNull();
		expect(await loadDetails(get, 'show', '2')).toBeNull();
	});

	it('keeps the lookup Library facts over the metadata answer', async () => {
		const get = async <T,>(path: string): Promise<T> =>
			(path.startsWith('/metadata/') ? { name: 'Fargo', backdrop: 'https://x/b.jpg', genres: ['Crime'] } : { shows: [{ source: 'tmdb', name: 'Fargo', status: 'running', ids: { tmdb: '60622' }, title_id: 160 }] }) as T;
		const d = await loadDetails(get, 'show', '60622');
		expect(d?.backdrop).toBe('https://x/b.jpg');
		expect(d?.titleId).toBe(160);
		expect(d?.show?.name).toBe('Fargo');
	});

	it('asks the show lookup for TMDB so a TheTVDB default cannot hide the page', async () => {
		const asked: string[] = [];
		const get = async <T,>(path: string): Promise<T> => {
			asked.push(path);
			if (path.startsWith('/metadata/')) return { name: 'Fargo', genres: [] } as T;
			return { shows: [{ name: 'Fargo', ids: { tmdb: '60622' }, never_add: false, title_id: 0 }] } as T;
		};
		const d = await loadDetails(get, 'show', '60622');
		expect(asked).toContain('/shows/lookup?term=tmdb%3A60622&source=tmdb');
		expect(d?.show?.name).toBe('Fargo');
	});

	it('asks the metadata and the lookup at once and hands the metadata answer over first', async () => {
		const asked: string[] = [];
		let answerLookup: (v: unknown) => void = () => {};
		const get = <T,>(path: string): Promise<T> => {
			asked.push(path);
			if (path.startsWith('/metadata/')) return Promise.resolve({ name: 'Dune', backdrop: 'https://x/b.jpg', genres: [] } as T);
			return new Promise<T>((r) => (answerLookup = r as (v: unknown) => void));
		};
		const early: string[] = [];
		const d = loadDetails(get, 'movie', '438631', undefined, (m) => early.push(m.name));
		expect(asked).toEqual(['/metadata/movie/438631', '/titles/lookup?term=tmdb%3A438631']);
		await new Promise((r) => setTimeout(r, 0));
		expect(early).toEqual(['Dune']);
		answerLookup({ movies: [{ name: 'Dune', ids: { tmdb: '438631' }, never_add: false, title_id: 7 }] });
		expect((await d)?.titleId).toBe(7);
	});

	it('shows the metadata answer when the lookup fails, and fails when both do', async () => {
		const get = async <T,>(path: string): Promise<T> => {
			if (path.startsWith('/metadata/')) return { name: 'Dune', genres: [] } as T;
			throw new ApiError('busy', 503);
		};
		expect((await loadDetails(get, 'movie', '1'))?.name).toBe('Dune');
		const none = async <T,>(path: string): Promise<T> => {
			throw new ApiError(path.startsWith('/metadata/') ? 'not found' : 'busy', path.startsWith('/metadata/') ? 404 : 503);
		};
		await expect(loadDetails(none, 'movie', '1')).rejects.toThrow('busy');
	});

	it('says year, kind, runtime and genres', () => {
		expect(metaLine({ kind: 'movie', year: 2021, runtime: 155, genres: ['Drama'] })).toEqual(['2021', 'Movie', '2h 35m', 'Drama']);
		expect(metaLine({ kind: 'show', genres: [], network: 'FX' })).toEqual(['TV show', 'FX']);
	});

	it('keeps the lookup 4K ask facts over the metadata answer', async () => {
		const ask4k = { id: 9, state: 'asked' as const, state_label: 'Asked', mine: true, people: 1 };
		const get = async <T,>(path: string): Promise<T> =>
			(path.startsWith('/metadata/') ? { name: 'Dune', genres: [] } : { movies: [{ name: 'Dune', ids: { tmdb: '438631' }, never_add: false, title_id: 7, ask_4k: ask4k, has_4k: false }] }) as T;
		const d = await loadDetails(get, 'movie', '438631');
		expect(d?.ask4k).toEqual(ask4k);
		expect(d?.has4k).toBe(false);
	});

	it('offers a separate 4K ask after my plain ask or on a movie in the Library without 4K', () => {
		const mine = { id: 1, state: 'asked' as const, state_label: 'Asked', mine: true, people: 1 };
		const theirs = { ...mine, mine: false };
		expect(fourKOffer({ kind: 'movie' })).toBeNull();
		expect(fourKOffer({ kind: 'movie', ask: theirs })).toBeNull();
		expect(fourKOffer({ kind: 'movie', ask: mine })).toBe('ask');
		expect(fourKOffer({ kind: 'movie', titleId: 7 })).toBe('ask');
		expect(fourKOffer({ kind: 'movie', titleId: 7, ask4k: theirs })).toBe('ask');
		expect(fourKOffer({ kind: 'movie', titleId: 7, ask4k: mine })).toBe('asked');
		expect(fourKOffer({ kind: 'movie', titleId: 7, has4k: true })).toBeNull();
		expect(fourKOffer({ kind: 'movie', titleId: 7, neverAdd: true })).toBeNull();
		expect(fourKOffer({ kind: 'show', titleId: 7, ask: mine })).toBeNull();
	});
});

describe('owned on a media server', () => {
	it('reads the servers that hold the title, and none when the list is empty', () => {
		expect(fromMetadata('movie', '603', { title: 'The Matrix', owned_on: ['Debrid Plex', 7] }).ownedOn).toEqual(['Debrid Plex']);
		expect(fromMetadata('movie', '603', { title: 'The Matrix', owned_on: [] }).ownedOn).toBeUndefined();
		expect(fromMetadata('movie', '603', { title: 'The Matrix' }).ownedOn).toBeUndefined();
		expect(fromMetadata('movie', '603', { title: 'The Matrix', server_copy: { quality: '720p · H264', upgrade: true } }).serverCopy).toEqual({ quality: '720p · H264', upgrade: true });
		expect(fromMetadata('movie', '603', { title: 'The Matrix', server_copy: { quality: '', upgrade: true } }).serverCopy).toBeUndefined();
		expect(fromMetadata('movie', '603', { title: 'The Matrix', server_copy: 'odd' }).serverCopy).toBeUndefined();
	});

	describe('the metadata server is down for a Library title', () => {
		const record = { id: 7, kind: 'movie', name: 'Ember Road', year: 2019, overview: 'A drive.', artwork: ['/p.jpg'], backdrop: '/b.jpg', genres: ['Drama'], runtime_minutes: 101, rating: 'PG' };
		const down = (status: number, lookup: 'fail' | 'empty' = 'fail') => {
			const asked: string[] = [];
			const get = async <T,>(path: string): Promise<T> => {
				asked.push(path);
				if (path.startsWith('/metadata/')) throw new ApiError('down', status);
				if (path.startsWith('/titles/7')) return record as T;
				if (lookup === 'fail') throw new ApiError('down', status);
				return { movies: [] } as T;
			};
			return { get, asked };
		};

		it.each([502, 503, 0])('opens from the stored record on a %i', async (status) => {
			const { get } = down(status);
			const d = await loadDetails(get, 'movie', '900006', undefined, undefined, 1, 7);
			expect(d).toMatchObject({ name: 'Ember Road', year: 2019, overview: 'A drive.', poster: '/p.jpg', backdrop: '/b.jpg', genres: ['Drama'], runtime: 101, titleId: 7, cast: [], similar: [], partial: true });
		});

		it('uses the lookup when it still answers', async () => {
			const get = async <T,>(path: string): Promise<T> => {
				if (path.startsWith('/metadata/')) throw new ApiError('down', 503);
				return { movies: [{ name: 'Ember Road', ids: { tmdb: '900006' }, title_id: 7 }] } as T;
			};
			const d = await loadDetails(get, 'movie', '900006', undefined, undefined, 1, 7);
			expect(d).toMatchObject({ name: 'Ember Road', titleId: 7, partial: true });
		});

		it('opens a show from its stored record too', async () => {
			const get = async <T,>(path: string): Promise<T> => {
				if (path === '/titles/160') return { id: 160, kind: 'show', name: 'Fargo', year: 2014, artwork: [], genres: [] } as T;
				throw new ApiError('down', 503);
			};
			expect(await loadDetails(get, 'show', '60622', undefined, undefined, 1, 160)).toMatchObject({ kind: 'show', name: 'Fargo', titleId: 160, poster: null, partial: true });
		});

		it('an aborted page never falls back', async () => {
			const stop = new AbortController();
			stop.abort();
			const { get } = down(503);
			await expect(loadDetails(get, 'movie', '900006', stop.signal, undefined, 1, 7)).rejects.toBeDefined();
		});

		it('still throws when the title is not in the Library', async () => {
			const { get } = down(503);
			await expect(loadDetails(get, 'movie', '900006', undefined, undefined, 1)).rejects.toMatchObject({ status: 503 });
		});

		it('a 403 is never opened from the record', async () => {
			const { get, asked } = down(403);
			await expect(loadDetails(get, 'movie', '900006', undefined, undefined, 1, 7)).rejects.toMatchObject({ status: 403 });
			expect(asked.some((p) => p.startsWith('/titles/7'))).toBe(false);
		});

		it('a server that answers is not partial', async () => {
			const get = async <T,>(path: string): Promise<T> => (path.startsWith('/metadata/') ? { title: 'Ember Road' } : { movies: [] }) as T;
			expect((await loadDetails(get, 'movie', '900006', undefined, undefined, 1, 7))?.partial).toBeUndefined();
		});

		it('fails when the stored record cannot be read either', async () => {
			const get = async <T,>(path: string): Promise<T> => {
				throw new ApiError(path.startsWith('/titles/7') ? 'gone' : 'down', path.startsWith('/titles/7') ? 404 : 503);
			};
			await expect(loadDetails(get, 'movie', '900006', undefined, undefined, 1, 7)).rejects.toMatchObject({ status: 404 });
		});
	});
});
