import { describe, expect, it } from 'vitest';
import { pageWords, wordsIn } from '../../../../scripts/page-words.mjs';

const found = (code: string, svelte = true) => wordsIn(code, svelte).map((w: { text: string }) => w.text);

describe('page text comes from the language files (#2637)', () => {
	it('finds no English typed straight into a page', () => {
		expect(pageWords()).toEqual([]);
	}, 120_000);

	it('sees text between tags, in labels, in choices and in options', () => {
		expect(found('<span>new titles</span>')).toEqual(['new titles']);
		expect(found('<button aria-label="Previous"></button>')).toEqual(['Previous']);
		expect(found("<i>{n === 1 ? 'indexer' : 'indexers'}</i>")).toEqual(['indexer', 'indexers']);
		expect(found('<i>{n} failing</i>')).toEqual(['failing']);
		expect(found("<Seg label=\"History view\" options={[{ value: 'a', label: 'History' }]} />")).toEqual(['History view', 'History']);
		expect(found("<script>const s = [{ value: 'any', label: 'Out now' }]; toasts.push(`${a} is back`, 'ok');</script>")).toEqual(['Out now', 'is back']);
		expect(found("export const s = { label: 'Out now' };", false)).toEqual(['Out now']);
	});

	it('leaves names, codes, sizes and translated lines alone', () => {
		expect(found("<title>{t('home.title')} · HolyArrs</title><b style:width=\"{w}px\">{t('a.b')}</b><i>{w}px</i><input placeholder=\"/data/movies\" /><Shelf placeholder=\"wide\" title={x} />")).toEqual([]);
	});
});
