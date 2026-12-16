import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

// WCAG 3.2.1: tabbing onto the top search box must not open the Search page.
describe('Top search box does not navigate on focus', () => {
	it('has no focus handler that opens Search', () => {
		const src = readFileSync(join(import.meta.dirname, 'SearchField.svelte'), 'utf8');
		expect(src).not.toMatch(/onfocus=\{focused\}/);
	});
});
