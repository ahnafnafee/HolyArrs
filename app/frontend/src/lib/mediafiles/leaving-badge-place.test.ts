import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';

// #1349: the Keep switch and "Leaves on" badge belong under the banner, in the
// title header's status line, on every page a library movie or show opens on.
const read = (path: string) => readFileSync(new URL(path, import.meta.url), 'utf8');
const route = read('../../routes/library/[id]/+page.svelte');
const pages = {
	'shared title page': read('../discover/TitlePage.svelte'),
	'show page': read('../shows/ShowPage.svelte'),
	'movie page (library route)': route
};
/** The text of the hero's byline snippet, which renders under the banner. */
const byline = (src: string) => src.match(/\{#snippet byline\(\)\}([\s\S]*?)\{\/snippet\}/)?.[1] ?? '';

describe('Keep switch sits under the banner', () => {
	it('the library route renders nothing above the title page', () => {
		const top = route.slice(route.indexOf('{#if title}'), route.indexOf('{#if shared(title)}'));
		expect(top).not.toContain('LeavingBadge');
	});
	it.each(Object.entries(pages))('%s puts it in the hero status line', (_, src) => {
		expect(byline(src)).toContain('<LeavingBadge titleId=');
		expect(src.match(/<LeavingBadge\b/g)).toHaveLength(1);
	});
	it('the shared title page asks only for titles in the library', () => {
		expect(byline(pages['shared title page'])).toMatch(/\{(#|:else )if owned\}[\s\S]*<LeavingBadge titleId=\{owned\.id\}/);
	});
});
