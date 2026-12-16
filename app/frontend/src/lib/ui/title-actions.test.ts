import { describe, expect, it } from 'vitest';
import { titleActions, withTitle } from './plugin-cards.ts';

const pages = [
	{ plugin: 'art', id: 'main', title: 'Art' },
	{ plugin: 'art', plugin_name: 'Postarr', id: 'pick', title: 'Choose poster', on_titles: ['movie' as const] }
];

describe('plugin actions on a title', () => {
	it('offers only pages that asked for this kind of title', () => {
		expect(titleActions(pages, 'movie', 12)).toEqual([{ plugin: 'Postarr', label: 'Choose poster', path: '/add-ons/art/pick?title_id=12&kind=movie' }]);
		expect(titleActions(pages, 'show', 12)).toEqual([]);
	});
	it('passes the title on to the page file, and nothing else', () => {
		expect(withTitle('/f/pick.html?theme=dark', new URLSearchParams('title_id=12&kind=show&x=1'))).toBe('/f/pick.html?theme=dark&title_id=12&kind=show');
		expect(withTitle('/f/pick.html', new URLSearchParams('title_id=12&kind=movie'))).toBe('/f/pick.html?title_id=12&kind=movie');
		for (const q of ['', 'title_id=0&kind=movie', 'title_id=1%26x&kind=movie', 'title_id=1&kind=album']) {
			expect(withTitle('/f/pick.html', new URLSearchParams(q))).toBe('/f/pick.html');
		}
	});
});
