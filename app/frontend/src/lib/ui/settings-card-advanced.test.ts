import { globSync, readFileSync } from 'node:fs';
import { createRawSnippet } from 'svelte';
import { render } from 'svelte/server';
import { describe, expect, it } from 'vitest';
import SettingsCard from './SettingsCard.svelte';

const advanced = createRawSnippet(() => ({ render: () => '<i>inside</i>' }));
const summary = (advancedName?: string) =>
	render(SettingsCard, { props: { title: 'Card', advanced, advancedName } }).body.match(/<summary[^>]*>.*?<span[^>]*>(.*?)<\/span><\/summary>/s)?.[1];

describe('SettingsCard Advanced', () => {
	it('says what is inside when it has a name', () => {
		expect(summary('search timing')).toBe('Advanced: search timing');
	});
	it('stays plain without one', () => {
		expect(summary()).toBe('Advanced');
	});
	// A new card with an Advanced part and no name would show plain "Advanced" again; counted per page so the markup can be laid out freely.
	it('gives every Advanced part on a settings page its own name', () => {
		for (const page of globSync('src/routes/settings/**/*.svelte')) {
			const src = readFileSync(page, 'utf8');
			const parts = src.match(/\{#snippet advanced\(\)\}/g)?.length ?? 0;
			const names = [...src.matchAll(/advancedName=\{t\('([^']+)'\)\}/g)].map((m) => m[1]);
			expect(names.length, page).toBe(parts);
			expect(new Set(names).size, page).toBe(names.length);
		}
	});
});
