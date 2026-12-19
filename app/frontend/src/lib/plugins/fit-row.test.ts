import { describe, it, expect, vi, afterEach } from 'vitest';
import { fitRow } from './fit-row.ts';

// A row whose filter groups only fit as dropdowns: wider than the row until step 3.
function row(width: number, kids: number[]) {
	const node = {
		dataset: {} as Record<string, string>,
		clientWidth: width,
		getBoundingClientRect: () => ({ left: 0, right: width, top: 0, width }),
		children: kids.map((w) => ({
			getBoundingClientRect: () => {
				const step = Number(node.dataset.fit ?? 0);
				const real = step === 3 ? width / kids.length : w;
				const left = kids.slice(0, kids.indexOf(w)).reduce((a, b) => a + (step === 3 ? width / kids.length : b), 0);
				return { left, right: left + real, top: 0, width: real };
			}
		}))
	};
	return node;
}

afterEach(() => vi.unstubAllGlobals());

describe('fitRow', () => {
	it('fits the row when it starts, before any resize call', () => {
		// No resize or change calls at all, as in a page that is not drawn yet.
		vi.stubGlobal('ResizeObserver', class { observe() {} disconnect() {} });
		vi.stubGlobal('MutationObserver', class { observe() {} disconnect() {} });
		const node = row(343, [206, 366]);
		fitRow(node as unknown as HTMLElement);
		expect(node.dataset.fit).toBe('3');
	});
	it('keeps full names when they fit', () => {
		vi.stubGlobal('ResizeObserver', class { observe() {} disconnect() {} });
		vi.stubGlobal('MutationObserver', class { observe() {} disconnect() {} });
		const node = row(1200, [206, 366]);
		fitRow(node as unknown as HTMLElement);
		expect(node.dataset.fit).toBe('0');
	});
});
