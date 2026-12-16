import { describe, expect, it } from 'vitest';
import { emptyOf } from './status-tabs.ts';
import { AUTOMATIC, NONE, NO_LABELS, byLabels, labelOptions, labelsFrom, labelsInto } from './manage.ts';

const rows = [
	{ requested_by: 'bo', category: 'films', tags: ['4k', 'keep'], automatic: true },
	{ requested_by: 'ana', category: 'tv' },
	{ requested_by: 'ana', category: 'films', tags: ['keep'] },
	{}
];

describe('Downloads filters by person, category and tag', () => {
	it('lists what the rows hold, with counts, automatic first', () => {
		expect(labelOptions(rows, 'who').map((o) => [o.key, o.count])).toEqual([[AUTOMATIC, 1], ['=ana', 2], ['=bo', 1]]);
		expect(labelOptions(rows, 'category').map((o) => [o.label, o.count])).toEqual([['No category', 1], ['films', 2], ['tv', 1]]);
		expect(labelOptions([{}, {}], 'category')).toEqual([]);
		expect(labelOptions(rows, 'tag').map((o) => [o.label, o.count])).toEqual([['No tags', 2], ['4k', 1], ['keep', 2]]);
	});
	it('keeps only rows that pass every pick', () => {
		const left = (pick: Partial<typeof NO_LABELS>) => rows.filter((r) => byLabels(r, { ...NO_LABELS, ...pick })).length;
		expect(left({})).toBe(4);
		expect(left({ who: '=ana' })).toBe(2);
		expect(left({ who: AUTOMATIC })).toBe(1);
		expect(left({ who: '=ana', category: '=films', tag: '=keep' })).toBe(1);
		expect(left({ tag: '=gone' })).toBe(0);
		expect(left({ category: NONE })).toBe(1);
		expect(left({ tag: NONE })).toBe(2);
	});
	it('a person named like the automatic key stays a person', () => {
		expect(labelOptions([{ requested_by: AUTOMATIC }], 'who')[0].key).toBe(`=${AUTOMATIC}`);
	});
	it('says so, with a way back, when the picks hide everything', () => {
		const em = emptyOf('all', '', '', '', undefined, '', true);
		expect(em.title).toBe('Nothing matches these filters');
		expect(em.action?.act).toBe('all');
	});
	it('keeps the picks in the address and reads them back', () => {
		for (const pick of [NO_LABELS, { who: AUTOMATIC, category: '=films', tag: '' }, { who: '=ana b', category: '', tag: '=4k & keep' }, { who: '', category: NONE, tag: NONE }, { who: '', category: '=-', tag: '' }]) {
			const q = new URLSearchParams('show=done');
			labelsInto(q, pick);
			expect(labelsFrom(new URLSearchParams(q.toString()))).toEqual(pick);
			expect(q.get('show')).toBe('done');
		}
		const q = new URLSearchParams('who=ana&auto=1&cat=x&nocat=1&notag=1');
		labelsInto(q, NO_LABELS);
		expect(q.toString()).toBe('');
	});
});
