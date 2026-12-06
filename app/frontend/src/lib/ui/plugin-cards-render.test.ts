import { render } from 'svelte/server';
import { describe, expect, it } from 'vitest';
import PluginCards from './PluginCards.svelte';
import type { PluginCard } from './plugin-cards.ts';

// A row with a value draws it large, like a Home tile's number; a row without one stays a plain line.
describe('plugin card rows', () => {
	const card = (rows: PluginCard['rows']): PluginCard[] => [{ plugin: 'p', title: 'Checks', rows }];

	it('draws a value as a figure, the whole figure the link', () => {
		const { body } = render(PluginCards, { props: { cards: card([{ value: '233', text: 'to look at', sub: '43 unsure · 190 failed', link: '/library/movies' }]) } });
		expect(body).toMatch(/<li class="stat[^"]*">/);
		expect(body).toMatch(/<a class="fig[^"]*" href="\/library\/movies">\s*<span class="num[^"]*" dir="auto">233<\/span>\s*<span class="what[^"]*" dir="auto">to look at<\/span>\s*<\/a>/);
		expect(body).toContain('43 unsure · 190 failed');
	});

	it('draws a value without a link as plain text', () => {
		const { body } = render(PluginCards, { props: { cards: card([{ value: '12 TB', text: 'on disk' }]) } });
		expect(body).not.toContain('<a');
		expect(body).toMatch(/<span class="num[^"]*" dir="auto">12 TB<\/span>/);
	});

	it('leaves a row without a value as it was', () => {
		const { body } = render(PluginCards, { props: { cards: card([{ text: 'Dune', sub: 'watched 2h ago', link: '/title/movie/12' }]) } });
		expect(body).not.toContain('class="num');
		expect(body).toMatch(/<a href="\/title\/movie\/12" dir="auto"[^>]*>Dune<\/a>/);
	});

	it('never turns a value into markup', () => {
		const { body } = render(PluginCards, { props: { cards: card([{ value: '<b>1</b>', text: 'x' }]) } });
		expect(body).toContain('&lt;b>1&lt;/b>');
		expect(body).not.toContain('<b>1</b>');
	});

	it('draws an external link in a new tab, marked with the site it opens', () => {
		const { body } = render(PluginCards, { props: { cards: card([{ value: '1', text: 'Now on', sub: 'media server', link: 'https://media.example.com/now' }]) } });
		expect(body).toMatch(/<a class="fig[^"]*" href="https:\/\/media\.example\.com\/now" target="_blank" rel="noopener noreferrer" aria-label="Now on \(opens media\.example\.com outside HolyArrs\)">/);
		expect(body).toContain('media server');
	});

	it('draws an external row link in a new tab, marked', () => {
		const { body } = render(PluginCards, { props: { cards: card([{ text: 'Open the server', link: 'http://fs.home.arpa:8191/' }]) } });
		expect(body).toMatch(/<a href="http:\/\/fs\.home\.arpa:8191\/" dir="auto" target="_blank" rel="noopener noreferrer" aria-label="Open the server \(opens fs\.home\.arpa outside HolyArrs\)" class="[^"]*">Open the server/);
	});

	it('drops a link that is neither a page nor a website, keeping the figure', () => {
		const { body } = render(PluginCards, { props: { cards: card([{ value: '1', text: 'x', link: 'javascript:alert(1)' }]) } });
		expect(body).not.toContain('javascript:');
		expect(body).toMatch(/<span class="fig[^"]*">/);
	});
});
