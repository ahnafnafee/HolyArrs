import { afterEach, describe, expect, it, vi } from 'vitest';
import { modalOpen } from './trailer.ts';

// A page with one open dialog holding `inside`, or none.
const inside = {} as Node;
const page = (open: boolean) => vi.stubGlobal('document', { querySelectorAll: (s: string) => (open && s === 'dialog[open]' ? [{ contains: (n: Node) => n === inside }] : []) });

describe('modalOpen', () => {
	afterEach(() => vi.unstubAllGlobals());

	it('is false with no page or no open dialog', () => {
		expect(modalOpen()).toBe(false);
		page(false);
		expect(modalOpen()).toBe(false);
	});

	it('is true while a dialog is open, so hover previews stay shut', () => {
		page(true);
		expect(modalOpen()).toBe(true);
	});

	it('lets a card inside the open dialog grow, but not one behind it (#756)', () => {
		page(true);
		expect(modalOpen(inside)).toBe(false);
		expect(modalOpen({} as Node)).toBe(true);
	});

	it('keeps a card quiet while its own dialog closes or is closed (#756)', () => {
		page(true);
		const card = (open: boolean, closing: boolean) => ({ closest: () => ({ open, classList: { contains: () => closing } }) }) as unknown as Node;
		expect(modalOpen(card(true, true))).toBe(true);
		expect(modalOpen(card(false, false))).toBe(true);
	});
});
