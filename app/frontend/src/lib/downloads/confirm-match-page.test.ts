import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';

const src = readFileSync(new URL('./ConfirmMatch.svelte', import.meta.url), 'utf8');

describe('ConfirmMatch caps initially rendered rows', () => {
	it('renders rows in batches and resets on close', () => {
		expect(src).toContain('const PAGE = 50;');
		expect(src).toContain('findMatches(list, q)');
		expect(src).toContain('found.slice(0, shownCount)');
		expect(src).toContain('{#each visible as m (m.id)}');
		expect(src).toContain('shownCount = PAGE;');
		expect(src).toContain('data-testid="dl-match-more"');
		expect(src).toContain('downloads.cm.showMore');
	});
});
