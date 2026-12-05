import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { arrowPill, copyMissing, pickedOnMain, tapPill, manyQualities, memberRow, ownerRow, qualityName, qualityTag } from './quality-row.ts';
import type { QualityChoice } from './types.ts';

const std: QualityChoice = { id: 'standard', name: '', extra: false, pick_rules_id: 0 };
const uhd: QualityChoice = { id: '4k', name: '', extra: true, pick_rules_id: 9 };

describe('the Quality row on a request sheet', () => {
	it('shows Standard and 4K in the owner order, the first one picked', () => {
		const r = memberRow([std, uhd]);
		expect(r.shown).toBe(true);
		expect(r.pills.map((p) => [p.label, p.disabled])).toEqual([['Standard', false], ['4K', false]]);
		expect(r.selected).toBe('standard');
	});

	it('is hidden when there is only one choice (4K not set up, hidden, or a Kid)', () => {
		const r = memberRow([std]);
		expect(r.shown).toBe(false);
		expect(r.selected).toBe('standard');
	});

	it('uses the owner names', () => {
		expect(memberRow([{ ...std, name: 'HD' }, { ...uhd, name: 'UHD' }]).pills.map((p) => p.label)).toEqual(['HD', 'UHD']);
	});

	it('turns off a line whose copy is in the Library and picks the next one', () => {
		const r = memberRow([std, uhd], { inLibrary: true });
		expect(r.pills[0]).toMatchObject({ disabled: true, note: 'In library' });
		expect(r.pills[1].disabled).toBe(false);
		expect(r.selected).toBe('4k');
		const both = memberRow([std, uhd], { inLibrary: true, has4k: true });
		expect(both.pills.every((p) => p.disabled)).toBe(true);
		expect(both.selected).toBe('');
	});

	it('turns off a line the person asked for already', () => {
		const r = memberRow([std, uhd], { mine: ['standard'] });
		expect(r.pills[0]).toMatchObject({ disabled: true, note: 'Requested' });
		expect(r.selected).toBe('4k');
	});

	it('starts on a line someone else asked for, so asking joins their request', () => {
		expect(memberRow([std, uhd], { open: ['4k'] }).selected).toBe('4k');
		expect(memberRow([std, uhd], { open: ['standard', '4k'] }).selected).toBe('standard');
	});

	it('starts on the preferred line when it can be asked', () => {
		expect(memberRow([std, uhd], { prefer: '4k' }).selected).toBe('4k');
		expect(memberRow([std, uhd], { prefer: '4k', has4k: true }).selected).toBe('standard');
	});
});

describe('the + on an Explore card for a member', () => {
	const own: QualityChoice = { id: 'own-hd', name: 'HD', extra: false, pick_rules_id: 3 };

	it('opens the request sheet when the person may pick from more than one quality', () => {
		expect(manyQualities([std, uhd])).toBe(true);
		expect(manyQualities([std, own])).toBe(true);
	});

	it('asks in one tap with one quality or none (4K not allowed for this person, a Kid, or the lines could not be read)', () => {
		expect(manyQualities([std])).toBe(false);
		expect(manyQualities([uhd])).toBe(false);
		expect(manyQualities([])).toBe(false);
	});

	it('decides as the sheet decides to show its Quality row', () => {
		for (const lines of [[], [std], [std, uhd], [std, own, uhd]]) expect(manyQualities(lines)).toBe(memberRow(lines).shown);
	});

	it('reads the lines this person may use for the card kind before it sends anything', () => {
		const src = readFileSync(new URL('./QuickAsk.svelte', import.meta.url), 'utf8');
		const at = src.indexOf('export async function askNow(');
		const fn = src.slice(at, src.indexOf('\n\t}\n', at));
		expect(fn).toContain('if (manyQualities((await askQualities())[c.kind])) {');
		expect(fn).toContain("return open(c, 'ask');");
		expect(fn.indexOf('manyQualities(')).toBeLessThan(fn.indexOf('api.post'));
	});
});

describe('the Quality row when approving', () => {
	const rules = [
		{ id: 3, name: 'Lite' },
		{ id: 9, name: '4K' },
		{ id: 5, name: 'Best' }
	];

	it('lists the main lines, the other rules, then the extra copy, with what was asked picked', () => {
		const r = ownerRow([std, uhd], rules, { quality: '4k', four_k: true });
		expect(r.pills.map((p) => p.label)).toEqual(['Standard', 'Lite', 'Best', '4K']);
		expect(r.asked).toBe('4k');
		expect(r.pills.find((p) => p.label === 'Lite')).toMatchObject({ quality: 'standard', rulesId: 3 });
		expect(r.pills.find((p) => p.label === '4K')).toMatchObject({ quality: '4k', rulesId: 0 });
	});

	it('has no Default button and does not show the Standard rules twice', () => {
		const r = ownerRow([{ ...std, pick_rules_id: 3 }, uhd], rules, { quality: 'standard' });
		expect(r.pills.map((p) => p.label)).toEqual(['Standard', 'Best', '4K']);
	});

	it('shows a rule named like a line once', () => {
		const r = ownerRow([std, uhd], [{ id: 1, name: 'Standard' }, ...rules], { quality: 'standard' });
		expect(r.pills.map((p) => p.label)).toEqual(['Standard', 'Lite', 'Best', '4K']);
	});

	it('keeps the asked line when it is hidden now, and reads older answers by four_k', () => {
		const r = ownerRow([std], [], { four_k: true });
		expect(r.asked).toBe('4k');
		expect(r.pills.map((p) => p.label)).toEqual(['Standard', '4K']);
	});
});

describe('the quality tag on request cards', () => {
	it('shows only when the line is not the first one', () => {
		expect(qualityTag({ kind: 'movie', quality: 'standard' })).toBe('');
		expect(qualityTag({ kind: 'movie', quality: '4k' })).toBe('4K');
		expect(qualityTag({ kind: 'show', quality: '4k', quality_name: 'UHD' })).toBe('UHD');
		expect(qualityTag({ kind: 'movie', four_k: true })).toBe('4K');
		expect(qualityTag({ kind: 'artist', quality: '' })).toBe('');
	});

	it('names the built-in lines', () => {
		expect(qualityName('standard')).toBe('Standard');
		expect(qualityName('4k')).toBe('4K');
		expect(qualityName('4k', 'Ultra')).toBe('Ultra');
	});
});

describe('arrow keys on the quality tiles', () => {
	const pills = [
		{ key: 'a', label: 'A' },
		{ key: 'b', label: 'B', disabled: true },
		{ key: 'c', label: 'C' }
	];
	it('moves to the next pickable tile, wrapping, and skips ones that cannot be picked', () => {
		expect(arrowPill(pills, 'a', 'ArrowRight')).toBe('c');
		expect(arrowPill(pills, 'c', 'ArrowDown')).toBe('a');
		expect(arrowPill(pills, 'a', 'ArrowLeft')).toBe('c');
		expect(arrowPill(pills, 'c', 'Home')).toBe('a');
		expect(arrowPill(pills, 'a', 'End')).toBe('c');
	});
	it('leaves other keys alone', () => {
		expect(arrowPill(pills, 'a', 'Enter')).toBeNull();
	});
});


describe('a line kept as its own copy (an owner-added dub)', () => {
	const orig: QualityChoice = { ...std, name: 'Original' };
	const dub: QualityChoice = { id: 'own-1', name: 'Dub', extra: true, pick_rules_id: 9 };


	it('is off when the movie has its dub, while the original stays free', () => {
		const r = memberRow([orig, dub], { inLibrary: true, copies: ['own-1'] });
		expect(r.pills.map((p) => [p.key, p.disabled])).toEqual([['standard', false], ['own-1', true]]);
		expect(r.selected).toBe('standard');
	});

	it('stays free on a movie that is in the Library in the original only', () => {
		const r = memberRow([orig, dub], { inLibrary: true, copies: ['main'] });
		expect(r.pills.map((p) => [p.key, p.disabled])).toEqual([['standard', true], ['own-1', false]]);
		expect(r.selected).toBe('own-1');
	});

	it('follows the 4K mark when the copies are not known', () => {
		const r = memberRow([orig, dub], { inLibrary: true });
		expect(r.pills.map((p) => p.disabled)).toEqual([true, false]);
	});


});

describe('picking more than one quality by tapping the tiles', () => {
	const orig: QualityChoice = { ...std, name: 'Original' };
	const dub: QualityChoice = { id: 'own-1', name: 'Dub', extra: true, pick_rules_id: 9 };
	const kids: QualityChoice = { id: 'own-2', name: 'Kids', extra: false, pick_rules_id: 6 };
	const pills = memberRow([orig, uhd, dub, kids]).pills;

	it('adds lines kept as their own copy to the pick, in either order', () => {
		expect(tapPill(pills, ['standard'], 'own-1')).toEqual(['standard', 'own-1']);
		expect(tapPill(pills, ['standard', 'own-1'], '4k')).toEqual(['standard', 'own-1', '4k']);
		expect(tapPill(pills, ['own-1'], 'standard')).toEqual(['standard', 'own-1']);
	});

	it('lets one main-copy line take the place of another', () => {
		expect(tapPill(pills, ['standard', 'own-1'], 'own-2')).toEqual(['own-2', 'own-1']);
	});

	it('lets a tile go, but never the last one', () => {
		expect(tapPill(pills, ['standard', 'own-1'], 'standard')).toEqual(['own-1']);
		expect(tapPill(pills, ['own-1'], 'own-1')).toEqual(['own-1']);
	});

	it('does nothing on a tile that is off', () => {
		const off = memberRow([orig, dub], { inLibrary: true, copies: ['main'] }).pills;
		expect(tapPill(off, ['own-1'], 'standard')).toEqual(['own-1']);
	});
});

describe('what can still be asked for on a title in the Library', () => {
	const lines = [
		{ id: 'standard', extra: false },
		{ id: '4k', extra: true },
		{ id: 'own-1', extra: true }
	];
	it('is any line whose copy is missing, the main copy counting for the main-copy lines', () => {
		expect(copyMissing(lines, ['main', '4k'])).toBe(true);
		expect(copyMissing(lines, ['main', '4k', 'own-1'])).toBe(false);
		expect(copyMissing([{ id: 'standard', extra: false }], ['own-1'])).toBe(true);
	});
	it('counts the main copy\'s seasons only while every picked line is on it', () => {
		expect(pickedOnMain(lines, ['standard'])).toBe(true);
		expect(pickedOnMain(lines, ['standard', 'own-1'])).toBe(false);
	});
});
