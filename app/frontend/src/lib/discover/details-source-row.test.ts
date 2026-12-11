import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { render } from 'svelte/server';
import DetailsSourceRow from './DetailsSourceRow.svelte';

// The show's settings must offer its details source.
describe('#1617 Details from', () => {
	it('names the row and the source the show follows', () => {
		const { body } = render(DetailsSourceRow, { props: { value: 'tvmaze', onpick: () => {} } });
		expect(body).toContain('Details from');
		expect(body).toContain('TVMaze');
		expect(body).toContain('Episodes and files stay.');
	});

	it('sits in the Library tab settings and saves details_source', () => {
		const sheet = readFileSync(new URL('./TitleLibrary.svelte', import.meta.url), 'utf8');
		expect(sheet).toMatch(/<DetailsSourceRow value=\{o\.show\.details_source\}[^\n]*putTitle\(\{ details_source: v \}, 'source'\)/);
	});
});
