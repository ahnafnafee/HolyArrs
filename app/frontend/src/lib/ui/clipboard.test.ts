import { afterEach, describe, expect, it, vi } from 'vitest';
import { copyText } from './clipboard.ts';

// A tiny stand-in for the page: enough for the hidden text box copy.
function fakeDocument(copyWorks: boolean) {
	const added: { value: string }[] = [];
	const body = {
		appendChild: (el: { value: string }) => added.push(el)
	};
	const doc = {
		body,
		activeElement: null,
		createElement: () => ({
			value: '',
			style: { cssText: '' },
			setAttribute() {},
			select() {},
			setSelectionRange() {},
			remove() {}
		}),
		execCommand: vi.fn(() => copyWorks)
	};
	return { doc, added };
}

afterEach(() => vi.unstubAllGlobals());

describe('copyText', () => {
	it('uses the clipboard API on https and localhost', async () => {
		const writeText = vi.fn(async () => {});
		vi.stubGlobal('navigator', { clipboard: { writeText } });
		expect(await copyText('abc')).toBe(true);
		expect(writeText).toHaveBeenCalledWith('abc');
	});

	it('copies the old way on plain http over a LAN address, where there is no clipboard API', async () => {
		vi.stubGlobal('navigator', {});
		const { doc, added } = fakeDocument(true);
		vi.stubGlobal('document', doc);
		expect(await copyText('http://10.0.0.5:6262/feed')).toBe(true);
		expect(added[0].value).toBe('http://10.0.0.5:6262/feed');
		expect(doc.execCommand).toHaveBeenCalledWith('copy');
	});

	it('falls back when the clipboard API refuses', async () => {
		vi.stubGlobal('navigator', { clipboard: { writeText: vi.fn(async () => Promise.reject(new Error('denied'))) } });
		const { doc } = fakeDocument(true);
		vi.stubGlobal('document', doc);
		expect(await copyText('x')).toBe(true);
	});

	it('reports false when both ways fail', async () => {
		vi.stubGlobal('navigator', {});
		vi.stubGlobal('document', fakeDocument(false).doc);
		expect(await copyText('x')).toBe(false);
	});

	it('reports false without a page', async () => {
		vi.stubGlobal('navigator', {});
		expect(await copyText('x')).toBe(false);
	});
});
