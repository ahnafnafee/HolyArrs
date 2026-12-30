import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';

const read = (f: string) => readFileSync(new URL(f, import.meta.url), 'utf8');

describe('the kept bell in the Library views', () => {
	const list = read('./LibraryList.svelte');
	it('is one component in every view, and the Kept column is gone', () => {
		expect(list.match(/<KeepBell look=\{keepLook\(t\)\} label=\{keepWords\(t\)\}/g)).toHaveLength(3);
		expect(list).not.toMatch(/c\.id === 'kept'/);
		expect(read('./table.ts')).not.toMatch(/col\('kept'/);
		expect(read('./LibraryPoster.svelte')).toMatch(/<KeepBell look=\{keep\} size=\{15\} bare \/>/);
	});
	it('has its own column in Rows, after the title, with a slim end', () => {
		expect(list).toMatch(/\.lh, \.lr \{ display: grid; grid-template-columns: 52px minmax\(var\(--row-title, 190px\), 1fr\) 26px var\(--facts, 150px\) var\(--acts-w, 12px\);/);
		expect(list).toMatch(/<span class="lk"><KeepBell look=\{keepLook\(t\)\} label=\{keepWords\(t\)\} href=\{keepHref\(t\)\} \/><\/span>\{#if !rowCols\.length\}/);
		// A show's bell opens its Library settings.
		expect(list).toMatch(/const keepHref = \(t: TitleView\) => \(t\.kind === 'show' \? openLink\(t\)\.replace\('&tab=overview', '&tab=library'\) : undefined\);/);
		expect(list).toMatch(/const actsW = \$derived\(12 \+ \(touchActs \? 48 : 0\)\);/);
	});
	it('draws kept as a solid bell with the tick cut out', () => {
		const bell = read('./KeepBell.svelte');
		// One shape with a tick-shaped hole, not an SVG mask (masks in every row left menu ghosts in Chromium browsers).
		expect(bell).toMatch(/<path d="M[^"]*ZM[^"]*Z" fill="currentColor" fill-rule="evenodd" \/>/);
		expect(bell).not.toMatch(/<mask|mask=/);
		expect(bell).toMatch(/<Icon name=\{look === 'part' \? 'bellOn' : 'bell'\} \{size\} \/>/);
	});
});

describe('the Kept filter chip', () => {
	const sf = readFileSync(new URL('./LibrarySortFilter.svelte', import.meta.url), 'utf8');
	it('has a green bell; Not kept keeps the plain one', () => {
		expect(sf).toMatch(/<span class="sf-kept"><Chip label=\{t\('mediafiles\.sortFilter\.kept'\)\} icon="bellOn"[^\n]*\/><\/span>/);
		expect(sf).toMatch(/\.sf-kept :global\(\.main svg\) \{ color: var\(--ok, #2fa36b\); \}/);
		expect(sf).toMatch(/\t\t\t<Chip label=\{t\('mediafiles\.state\.notKept'\)\} icon="bell"/);
	});
});
