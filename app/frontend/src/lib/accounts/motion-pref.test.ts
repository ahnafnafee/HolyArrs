import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

// Tests run in node: a small stand-in for <html> and localStorage.
beforeEach(() => {
	const store: Record<string, string> = {};
	vi.stubGlobal('document', { documentElement: { dataset: {} as Record<string, string> }, addEventListener: () => {} });
	vi.stubGlobal('localStorage', { getItem: (k: string) => store[k] ?? null, setItem: (k: string, v: string) => (store[k] = v), removeItem: (k: string) => delete store[k] });
	vi.resetModules();
});
afterEach(() => vi.unstubAllGlobals());

const off = { matchMedia: () => ({ matches: false }) };

describe('reduce motion switch', () => {
	it('marks the page, saves it and is read by reducedMotion()', async () => {
		const { setMotionPref, motionPref } = await import('./motion-pref.svelte.ts');
		const { reducedMotion } = await import('../core/motion.ts');
		expect(reducedMotion(off)).toBe(false);
		setMotionPref('reduce');
		expect(document.documentElement.dataset.motion).toBe('reduce');
		expect(localStorage.getItem('holyarrs-motion')).toBe('reduce');
		expect(motionPref.value).toBe('reduce');
		expect(reducedMotion(off)).toBe(true);
	});
	it('goes back to following the device', async () => {
		const { setMotionPref } = await import('./motion-pref.svelte.ts');
		const { reducedMotion } = await import('../core/motion.ts');
		setMotionPref('reduce');
		setMotionPref('system');
		expect(document.documentElement.dataset.motion).toBeUndefined();
		expect(localStorage.getItem('holyarrs-motion')).toBeNull();
		expect(reducedMotion(off)).toBe(false);
	});
});
