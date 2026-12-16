import { describe, expect, it } from 'vitest';
import { checkedLook, type PageLook } from './plugin-theme.ts';

const look: PageLook = { mode: 'dark', name: 'Ocean', custom: true, colors: { bg: 'rgb(1, 2, 3)', accent: 'color(srgb 0.5 0.2 0.1 / 0.8)' }, radius: '12px', font: "'Geist Variable', system-ui", titleFont: "'Anton', sans-serif" };

describe('checkedLook', () => {
	it('keeps plain colours, sizes and font names', () => {
		expect(checkedLook(look)).toEqual(look);
	});
	it('drops anything that could carry CSS or an address', () => {
		const out = checkedLook({
			...look,
			colors: { bg: 'url(https://x.test/a)', accent: 'red;}body{display:none', text: 'rgb(0 0 0) url(x)', secret: 'rgb(0, 0, 0)' },
			radius: 'calc(1px)',
			font: 'x; background: url(y)',
			titleFont: 'a{}'
		});
		expect(out).toMatchObject({ colors: {}, radius: '', font: '', titleFont: '' });
	});
});
