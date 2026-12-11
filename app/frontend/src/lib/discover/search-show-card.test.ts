import { describe, expect, it } from 'vitest';
import { showCard } from './search-cards.svelte.ts';
import type { LookupShow } from '#lib/core/types.ts';

const show = (ids: Record<string, string>, more: Partial<LookupShow> = {}): LookupShow => ({ source: 'tvmaze', name: 'Kitchen Undercover', year: 2026, status: 'running', ids, ...more }) as LookupShow;

// #1487: a show TMDB does not know has no title page. Its card used to link back to the same search, so a tap did nothing.
describe('search show card', () => {
	it('a show TMDB knows opens its title page', () => {
		const c = showCard(show({ tvmaze: '1', tmdb: '10377' }), 0);
		expect(c.href).toContain('/title/show/10377');
		expect(c.show).toBeUndefined();
		expect(c.ec?.ref).toBe('tmdb:10377');
	});
	it('a show TMDB does not know never links back to the search; it carries the show for Add or Ask', () => {
		for (const ids of [{ tvmaze: '92340' }, { tvdb: '366255', tvmaze: '42831' }, { imdb: 'tt1494540', tvmaze: '49531' }] as Record<string, string>[]) {
			const s = show(ids);
			const c = showCard(s, 3);
			expect(c.href).toBe('');
			expect(c.show).toBe(s);
			expect(c.ec).toBeUndefined();
			expect(c.preview).toBeUndefined();
		}
	});
	it('once in the Library it opens the Library page, with or without a TMDB id', () => {
		expect(showCard(show({ tvmaze: '92340' }, { title_id: 7 }), 0).href).toContain('/library/7');
		expect(showCard(show({ tmdb: '5' }, { title_id: 8 }), 0).href).toContain('/library/8');
	});
	it('an asked-for show reads as requested', () => {
		const c = showCard(show({ tvmaze: '92340' }, { ask: { id: 1, state: 'approved', state_label: 'Approved', mine: true, people: 1 } }), 0);
		expect(c.owned?.state).toBe('requested');
		expect(c.href).toBe('');
	});
	it('a show with no ids at all is still a plain card, not a loop', () => {
		expect(showCard(show({}), 0).href).toBe('');
	});
});
