import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';

const list = readFileSync(new URL('./LibraryList.svelte', import.meta.url), 'utf8');
const rule = (sel: string) => new RegExp(`^\\t${sel.replace(/\./g, '\\.')} \\{([^\\n]*)\\}$`, 'm').exec(list)?.[1] ?? '';

// A source pin like keep-bell.test.ts: it keeps the rules from being put back, it does not lay anything out.
describe('the column headings of the Library list', () => {
	it('may wrap, so a long translated label stays inside its column', () => {
		const h = rule('.h');
		expect(h).toContain('white-space: normal');
		expect(h).toContain('overflow-wrap: break-word');
		expect(h).toContain('hyphens: auto');
	});
	it('let the Rows header grow when a heading takes more lines', () => {
		expect(rule('.lh')).toContain('min-height: 40px');
		expect(rule('.lh')).not.toMatch(/(^|[ ;])height: 40px/);
	});
});
