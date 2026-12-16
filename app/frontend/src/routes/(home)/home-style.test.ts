import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { compile } from 'svelte/compiler';

// Home's phone and High Contrast rules, read from the compiled styles of the page and its overview.
const css = ['+page.svelte', 'HomeOverview.svelte']
	.map((file) => compile(readFileSync(new URL(`./${file}`, import.meta.url), 'utf8'), { filename: file, css: 'external' }).css?.code.replace(/:where\(\.svelte-[\w-]+\)|\.svelte-[\w-]+/g, '') ?? '')
	.join('\n');
/** The rules inside one @media or @container block (its braces matched). */
function media(query: string, kind = '@media'): string {
	const at = css.indexOf(`${kind} ${query}`);
	if (at < 0) return '';
	let depth = 0;
	for (let i = css.indexOf('{', at); i < css.length; i++) {
		if (css[i] === '{') depth++;
		else if (css[i] === '}' && --depth === 0) return css.slice(at, i + 1);
	}
	return '';
}

describe('Home page styles', () => {
	it('draws a system outline for focus in forced colors', () => {
		expect(media('(forced-colors: active)')).toMatch(/:focus-visible\s*\{[^}]*outline:\s*2px solid Highlight !important/);
	});
	it('puts Search and Explore as round buttons beside the switch in a narrow window, the note under them', () => {
		const narrow = media('home (max-width: 760px)', '@container');
		expect(narrow).toMatch(/\.wide-only\s*\{[^}]*display:\s*none/);
		expect(narrow).toMatch(/\.phone-only\s*\{[^}]*display:\s*flex/);
		expect(narrow).toMatch(/\.note\s*\{[^}]*flex-basis:\s*100%/);
		expect(media('(max-width: 767px)')).toMatch(/\.note\s*\{[^}]*flex-basis:\s*100%/);
	});
	it('makes the Home | System switch a 44px tap on phones', () => {
		expect(media('(max-width: 767px)')).toMatch(/.top-row .ui-seg button\s*\{[^}]*min-height:\s*44px/);
	});
	it('lifts the hidden grid out of the flow, so the page is only as tall as the grid on screen', () => {
		expect(css).toMatch(/\.bento\.gone\s*\{[^}]*position:\s*absolute/);
	});
});

// The picture tiles are drawn by the page and handed to the grid, so sizes scoped to the grid's own tiles miss them:
// the big picture shrank to one place and left a hole in the last row.
describe('Home tile sizes', () => {
	it('come from the grid, so they reach the picture tiles too', () => {
		const grid = readFileSync(new URL('./HomeOverview.svelte', import.meta.url), 'utf8');
		expect(grid).toMatch(/\.bento > :global\(\.big\) \{ grid-column: span 2; grid-row: span 2; \}/);
		for (const size of ['tall', 'wide', 'banner', 'fill']) expect(grid).toContain(`.bento > :global(.${size})`);
	});
});
