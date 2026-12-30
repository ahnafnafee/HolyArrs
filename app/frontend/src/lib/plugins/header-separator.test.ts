import { describe, expect, it } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { render } from 'svelte/server';
import PluginSettings from './PluginSettings.svelte';
import type { Plugin } from './types.ts';

// Svelte 5 drops whitespace at the start and end of a {#if}/{:else} block, so a separator such as " · " written there
// loses its space ("1.0.0· Ann"). Write it as an expression, {' · '}, which Svelte keeps (#2533).
describe('block-edge spaces', () => {
	it('shows a space on both sides of the dot between version and author', () => {
		const p = { id: 'demo', version: '2.1.0-dev.5a872ed', author: 'mandopatriot', installed: true, enabled: true, access: {}, grants: {} } as unknown as Plugin;
		const { body } = render(PluginSettings, { props: { p, onback: () => {} } });
		const text = body.replace(/<!--[^>]*-->/g, '');
		expect(text).toContain('2.1.0-dev.5a872ed · mandopatriot');
	});

	it('no page writes text with a bare space at a block edge', () => {
		const src = fileURLToPath(new URL('../..', import.meta.url));
		// A margin on the next element stands in for the space here.
		const allowed = new Set(['routes/library/copies/+page.svelte']);
		const bad: string[] = [];
		const walk = (dir: string) => {
			for (const e of readdirSync(dir, { withFileTypes: true })) {
				const p = join(dir, e.name);
				if (e.isDirectory()) walk(p);
				else if (e.name.endsWith('.svelte')) {
					const rel = p.slice(src.length).replace(/\\/g, '/');
					if (allowed.has(rel)) continue;
					readFileSync(p, 'utf8').split('\n').forEach((line, i) => {
						if (/\{(#if|:else)[^}]*\} +[^\s{]|[^\s>}] +\{(\/if|:else)/.test(line)) bad.push(`${rel}:${i + 1}`);
					});
				}
			}
		};
		walk(src);
		expect(bad).toEqual([]);
	});
});
