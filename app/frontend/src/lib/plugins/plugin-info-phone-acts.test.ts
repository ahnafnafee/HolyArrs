import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';

// #2537: on a phone the details actions must start from their own width so the row wraps;
// `flex: 1` (basis 0) with min-width 0 squeezed six buttons into "R…" and a vertical label.
describe('PluginInfo phone action buttons', () => {
	const css = readFileSync(new URL('./PluginInfo.svelte', import.meta.url), 'utf8');
	const rule = css.match(/\.dhead > \.acts :global\(\.ui-btn\) \{([^}]*)\}/);
	it('has the phone button rule', () => expect(rule).not.toBeNull());
	it('grows from its own width, not from zero', () => {
		expect(rule![1]).toMatch(/flex:\s*1 1 auto/);
		expect(rule![1]).not.toMatch(/flex:\s*1;/);
	});
});
