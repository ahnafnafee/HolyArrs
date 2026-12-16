import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { amountFactor, budget, capsFor, CODE_COL, COLOURS, draw, HARD_CAP, isKind, layerOf, spawn, step, type Kind } from './particles.ts';
import { aquariumPlan, flockAquarium, spawnAquarium, stepAquarium } from './particles-aquarium.ts';
import { snowDensity, snowTile } from './snow.ts';
import { SCHEMA } from './theme-file.ts';

const KINDS = SCHEMA.effects.particles.filter((k) => k !== 'none') as Kind[];

describe('theme particles', () => {
	it('knows every kind the schema lists, and nothing else', () => {
		expect(Object.keys(COLOURS).sort()).toEqual([...KINDS].sort());
		expect(isKind('snow')).toBe(true);
		expect(isKind('none')).toBe(false);
		expect(isKind('url(x)')).toBe(false);
	});

	it('keeps the count capped on a huge screen and small on a phone', () => {
		for (const k of KINDS) {
			expect(budget(k, 7680, 4320, 2), k).toBeLessThanOrEqual(HARD_CAP);
			expect(budget(k, 375, 812, 1, capsFor({ coarse: true, width: 375 }).maxCount), k).toBeLessThanOrEqual(160);
			expect(budget(k, 1920, 1080, 0), k).toBe(0);
		}
	});

	it('moves every kind without leaving bad numbers, and respawns what left the screen', () => {
		let seed = 1;
		const rnd = () => ((seed = (seed * 16807) % 2147483647) / 2147483647);
		for (const k of KINDS) {
			const ps = Array.from({ length: budget(k, 800, 600) }, (_, i) => spawn(k, 800, 600, rnd, true, i));
			for (let f = 0; f < 600; f++) {
				for (let i = 0; i < ps.length; i++) if (!step(k, ps[i], 1 / 60, f / 60, 800, 600, rnd)) ps[i] = spawn(k, 800, 600, rnd, false, i);
			}
			for (const p of ps) expect(Number.isFinite(p.x) && Number.isFinite(p.y), k).toBe(true);
		}
	});

	it('draws with the colours it is given only', () => {
		const used = new Set<string>();
		const ctx = new Proxy({} as Record<string, unknown>, {
			get: (o, k) => (k in o ? o[k as string] : k === 'createLinearGradient' ? () => ({ addColorStop: (_: number, c: string) => used.add(c) }) : () => {}),
			set: (o, k, v) => {
				if ((k === 'fillStyle' || k === 'strokeStyle') && typeof v === 'string') used.add(v);
				o[k as string] = v;
				return true;
			}
		}) as unknown as CanvasRenderingContext2D;
		for (const k of KINDS) {
			const ps = Array.from({ length: budget(k, 400, 300) }, (_, i) => spawn(k, 400, 300, Math.random, true, i));
			for (const layer of ['back', 'front'] as const) draw(ctx, k, ps, ['#111111', '#222222', '#333333', '#444444', '#555555', '#666666', '#777777'], 0.05, 400, 300, true, { layer, dt: 0.2 });
		}
		// White is the one fixed colour: fish eyes, tank bubbles and the matrix head.
		for (const c of used) expect(['#111111', '#222222', '#333333', '#444444', '#555555', '#666666', '#777777', '#ffffff', 'transparent']).toContain(c);
	});
});

describe('particle amount and devices', () => {
	it('hits the target counts at amount 50 on a 1920×1080 screen and scales with the amount', () => {
		expect(budget('rain', 1920, 1080)).toBe(260);
		expect(budget('stars', 1920, 1080)).toBe(260);
		expect(budget('fireflies', 1920, 1080)).toBe(45);
		expect(budget('code', 1920, 1080)).toBe(Math.round(Math.ceil(1920 / CODE_COL) * 0.75));
		expect(budget('rain', 1920, 1080, 0.5)).toBe(130);
		expect(budget('rain', 1920, 1080, 2)).toBeLessThanOrEqual(HARD_CAP);
	});

	it('maps theme and person amounts to one factor, capped at 2 and by the device', () => {
		expect(amountFactor(50, 100)).toBe(1);
		expect(amountFactor(100, 200)).toBe(2);
		expect(amountFactor(50, 0)).toBe(0);
		expect(amountFactor(100, 200, 1)).toBe(1);
		expect(capsFor({ coarse: true, width: 375 })).toEqual({ maxA: 1, maxCount: 160, dpr: 1.5 });
		expect(capsFor({ coarse: false, width: 1920, cores: 4 }).maxA).toBe(0.8);
		expect(capsFor({ coarse: false, width: 1920, saveData: true }).maxA).toBe(0.5);
	});

	it('keeps the far/mid/near mix at about 50/35/15', () => {
		const n = Array.from({ length: 1000 }, (_, i) => layerOf(i));
		expect(n.filter((z) => z === 0).length).toBeGreaterThan(450);
		expect(n.filter((z) => z === 2).length).toBeGreaterThan(110);
	});

	it('fills the tank with 1-30 fish on a desktop and up to 14 on a phone, about 10 and 5 at the theme amount', () => {
		const desk = aquariumPlan(1920, 1080, 1), phone = aquariumPlan(375, 812, 1);
		expect(desk.fish).toBe(10);
		expect(phone.fish).toBe(5);
		expect(aquariumPlan(1920, 1080, 2).fish).toBe(30);
		expect(aquariumPlan(1920, 1080, 0.05).fish).toBe(1);
		expect(aquariumPlan(375, 812, 2).fish).toBe(14);
		expect(aquariumPlan(1920, 1080, 0).total).toBe(0);
	});

	it('schools the neon tetras 5-9 at a time, only when the tank has room', () => {
		expect(aquariumPlan(1920, 1080, 1).school).toBe(5);
		expect(aquariumPlan(1920, 1080, 2).school).toBe(9);
		expect(aquariumPlan(375, 812, 1).school).toBe(0);
		expect(aquariumPlan(375, 812, 2).school).toBe(6);
	});

	it('keeps every fish in the swim band and turning smoothly over a long swim', () => {
		const w = 1440, h = 900, plan = aquariumPlan(w, h, 1);
		let seed = 7;
		const rnd = () => ((seed = (seed * 16807) % 2147483647) / 2147483647);
		const base = { x: 0, y: 0, vx: 0, vy: 0, r: 0, ph: 0, rot: 0, vr: 0, c: 0, z: 0 };
		const ps = Array.from({ length: plan.fish }, (_, i) => spawnAquarium({ ...base }, w, h, rnd, true, i, 1));
		let maxJump = 0;
		for (let n = 0; n < 60 * 120; n++) {
			flockAquarium(ps);
			for (const p of ps) {
				const f = p.f ?? 0;
				stepAquarium(p, 1 / 60, n / 60, w, h, rnd);
				maxJump = Math.max(maxJump, Math.abs((p.f ?? 0) - f));
			}
		}
		for (const p of ps) {
			expect(p.x).toBeGreaterThan(-p.r);
			expect(p.x).toBeLessThan(w + p.r);
			expect(p.y).toBeGreaterThan(h * 0.02);
			expect(p.y).toBeLessThan(h * 0.85);
		}
		// Never an instant mirror: facing moves at most 5/s.
		expect(maxJump).toBeLessThanOrEqual(5 / 60 + 1e-9);
	});
});

describe('holyarrs.com snow', () => {
	// The site's own tiles at its 2% density, as they shipped.
	const SITE_F = `url("data:image/svg+xml;utf8,%3Csvg%20xmlns%3D'http%3A%2F%2Fwww.w3.org%2F2000%2Fsvg'%20viewBox%3D'0%200%20200%20200'%20width%3D'200'%20height%3D'200'%3E%3Cdefs%3E%3Cfilter%20id%3D'b'%20x%3D'-50%25'%20y%3D'-50%25'%20width%3D'200%25'%20height%3D'200%25'%3E%3CfeGaussianBlur%20stdDeviation%3D'0.35'%2F%3E%3C%2Ffilter%3E%3C%2Fdefs%3E%3Cg%20filter%3D'url(%23b)'%3E%3C%2Fg%3E%3Ccircle%20cx%3D'130.0'%20cy%3D'180.9'%20r%3D'0.61'%20fill%3D'%23fff'%20fill-opacity%3D'0.50'%2F%3E%3Ccircle%20cx%3D'92.0'%20cy%3D'167.1'%20r%3D'0.59'%20fill%3D'%23fff'%20fill-opacity%3D'0.40'%2F%3E%3Ccircle%20cx%3D'14.1'%20cy%3D'49.5'%20r%3D'0.87'%20fill%3D'%23fff'%20fill-opacity%3D'0.68'%2F%3E%3Ccircle%20cx%3D'114.4'%20cy%3D'66.8'%20r%3D'0.52'%20fill%3D'%23fff'%20fill-opacity%3D'0.69'%2F%3E%3C%2Fsvg%3E")`;
	const SITE_N = `url("data:image/svg+xml;utf8,%3Csvg%20xmlns%3D'http%3A%2F%2Fwww.w3.org%2F2000%2Fsvg'%20viewBox%3D'0%200%20380%20380'%20width%3D'380'%20height%3D'380'%3E%3Cdefs%3E%3Cfilter%20id%3D'b'%20x%3D'-50%25'%20y%3D'-50%25'%20width%3D'200%25'%20height%3D'200%25'%3E%3CfeGaussianBlur%20stdDeviation%3D'1.3'%2F%3E%3C%2Ffilter%3E%3C%2Fdefs%3E%3Cg%20filter%3D'url(%23b)'%3E%3C%2Fg%3E%3Ccircle%20cx%3D'260.9'%20cy%3D'242.5'%20r%3D'3.11'%20fill%3D'%23fff'%20fill-opacity%3D'0.94'%2F%3E%3C%2Fsvg%3E")`;

	it('is exactly the site snow at amount 50', () => {
		expect(snowTile('f', 50)).toBe(SITE_F);
		expect(snowTile('n', 50)).toBe(SITE_N);
	});

	it('thins from about 1% to 8% density, like the site', () => {
		expect(snowDensity(1)).toBeCloseTo(0.01);
		expect(snowDensity(50)).toBeCloseTo(0.02);
		expect(snowDensity(100)).toBeCloseTo(0.08);
		const dots = (s: string) => s.split('circle').length - 1;
		expect(dots(snowTile('f', 1))).toBe(2);
		expect(dots(snowTile('f', 100))).toBe(16);
	});
});

describe('show particles switch', () => {
	beforeEach(() => {
		const store: Record<string, string> = {};
		vi.stubGlobal('document', { documentElement: { dataset: {} as Record<string, string> } });
		vi.stubGlobal('localStorage', { getItem: (k: string) => store[k] ?? null, setItem: (k: string, v: string) => (store[k] = v), removeItem: (k: string) => delete store[k] });
		vi.resetModules();
	});
	afterEach(() => vi.unstubAllGlobals());

	it('is on by default, and off is kept and marked on the page', async () => {
		const p = await import('./particles-pref.svelte.ts');
		expect(p.particlesPref.on).toBe(true);
		p.setParticlesPref(false);
		expect(localStorage.getItem('holyarrs-particles')).toBe('off');
		expect(document.documentElement.dataset.particlesOff).toBe('');
		vi.resetModules();
		expect((await import('./particles-pref.svelte.ts')).particlesPref.on).toBe(false);
		p.setParticlesPref(true);
		expect(document.documentElement.dataset.particlesOff).toBeUndefined();
		expect(p.particlesPref.amount).toBe(50);
		p.setParticlesAmount(130);
		expect(p.particlesPref.amount).toBe(100);
		expect(localStorage.getItem('holyarrs-particles-amount')).toBe('100');
		p.setParticlesAmount(50);
		expect(localStorage.getItem('holyarrs-particles-amount')).toBeNull();
	});
});
