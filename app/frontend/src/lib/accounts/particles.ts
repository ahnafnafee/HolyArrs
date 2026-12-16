// The theme particles: rain, stars, the matrix code, the fish tank and the rest, drawn by the app's own code. A theme only names a kind
// from the fixed list in schema.json and an amount (0-100); colours come from the theme palette. Snow is the holyarrs.com CSS snow
// (snow.ts) and the Glass orbs are CSS too (ThemeParticles.svelte); both are listed here so every kind is known in one place.
//
// What makes it read as rich without costing much: three depth layers (far = small, slow, dim; near = big, fast, bright), pre-drawn
// glow sprites blitted with drawImage instead of building paths, a shared wind, and short trails. Frame budget ~2 ms desktop, ~4 ms phone.

import { aquariumPlan, drawAquarium, spawnAquarium, stepAquarium, type FishArt } from './particles-aquarium.ts';

export type Kind =
	'snow' | 'rain' | 'stars' | 'fireflies' | 'leaves' | 'code' | 'orbs' | 'aquarium';

export interface Particle {
	x: number;
	y: number;
	vx: number;
	vy: number;
	/** Size in CSS pixels. */
	r: number;
	/** Phase for sway, twinkle and turn. */
	ph: number;
	rot: number;
	vr: number;
	/** Index into the kind's colours. */
	c: number;
	/** Depth layer: 0 far, 1 mid, 2 near. The fish tank uses it as 0..1 depth. */
	z: number;
	/** What the particle is, for kinds with more than one thing (the tank: fish, bubble, plant, speck). */
	k?: number;
	/** Fish species, or the code drop's last drawn cell. */
	s?: number;
	/** Facing, eased between -1 and 1 so a fish turns instead of flipping. */
	f?: number;
	/** Where the particle has been lately (ember trails). */
	tx?: number[];
	ty?: number[];
	/** The tank: heading (radians), tail phase, and the school's pull. */
	hd?: number;
	tp?: number;
	ax?: number;
	ay?: number;
}

/** Shared state for one running layer: the wind, the shooting star, the matrix fade. */
export interface Env {
	wind: number;
	windTo: number;
	windAt: number;
	shoot: { x: number; y: number; vx: number; vy: number; life: number } | null;
	shootAt: number;
	/** Seconds since the matrix last faded. */
	fadeDue?: number;
}

export interface DrawOpts {
	/** back: everything but the near layer of front kinds; front: only that near layer (on a canvas above the page); all: everything. */
	layer?: 'back' | 'front' | 'all';
	/** 0.7..1, from the amount: low amounts are quieter too. */
	alpha?: number;
	/** The frame's length in seconds (the matrix fade). */
	dt?: number;
	/** Pre-drawn glow sprites; none in tests, then plain circles are drawn. */
	sprite?: (colour: string) => CanvasImageSource | null;
	env?: Env;
	/** Amount as a factor (0..2). */
	a?: number;
	/** Size factor (1 = the kind's own); the code's glyphs grow with it. */
	size?: number;
	/** The tank's fish pictures (loaded by ThemeParticles while the tank shows), and the canvas pixel ratio they are cached at. */
	fish?: FishArt | null;
	dpr?: number;
}

/** Which palette colours each kind draws with (CSS custom property names without the dashes). */
export const COLOURS: Record<Kind, string[]> = {
	snow: ['info', 'text-muted'],
	rain: ['info', 'text-muted'],
	stars: ['text'],
	// Literal hex values are the kind's own palette (no theme variable); the Colour tint still replaces them.
	fireflies: ['#e9f66b', '#c9f26a', '#f4e06a'],
	leaves: ['#d9622b', '#b8321f', '#e0a526', '#8a5a2b'],
	code: ['accent', 'ok', 'text'],
	orbs: ['accent', 'info', 'ok'],
	aquarium: ['accent', 'wait', 'fail', 'info', 'ok', 'text', 'bg']
};

/** A kind's own drawing parameters, used when the theme sets none (theme particles block). */
export const KIND_PARAMS: Partial<Record<Kind, { drawMode?: 'auto' | 'dark'; pace?: number }>> = {};

/** Kinds whose near layer also draws on the front canvas, over the page (sparse and half see-through, like the snow). */
export const FRONT = new Set<Kind>(['rain', 'leaves', 'fireflies', 'aquarium', 'snow']);

// Count at amount 50 on a 1920×1080 screen; a phone gets at least a quarter of it, so small screens are not bare.
const BASE: Record<Kind, number> = { snow: 220, rain: 260, stars: 260, fireflies: 45, leaves: 45, code: 0, orbs: 0, aquarium: 0 };
const REF = 1920 * 1080;
/** Never more than this many particles, whatever the screen and amount. */
export const HARD_CAP = 400;
// Far, mid, near: share of the count, size, speed and alpha.
const LAYER = [
	{ share: 0.5, s: 0.6, v: 0.5, a: 0.5 },
	{ share: 0.35, s: 1, v: 1, a: 1 },
	{ share: 0.15, s: 1.8, v: 1.6, a: 1.1 }
];

export const CODE_COL = 15;
const GLYPHS = 'アイウエオカキクケコサシスセソタチツテトナニヌネノハヒフヘホマミムメモヤユヨラリルレロワン0123456789Z:.=*+-<>¦';
const WHITE = '#ffffff';

export function isKind(v: unknown): v is Kind {
	return typeof v === 'string' && v in COLOURS;
}

/** The amount as a factor: theme 50 with a person's 100% is 1, the most is 2. Device caps (capsFor) lower it again. */
export function amountFactor(themeAmount: number, personPct: number, maxA = 2): number {
	const t = Number.isFinite(themeAmount) ? themeAmount : 50;
	const p = Number.isFinite(personPct) ? personPct : 100;
	return Math.max(0, Math.min(maxA, 2, (t / 50) * (p / 100)));
}

export interface DeviceInfo {
	coarse: boolean;
	width: number;
	cores?: number;
	memory?: number;
	saveData?: boolean;
}

export interface Caps {
	maxA: number;
	maxCount: number;
	dpr: number;
}

/** What a device may draw: phones and small screens get less and a lower pixel ratio, slow or data-saving devices less again. */
export function capsFor(d: DeviceInfo): Caps {
	const small = d.coarse || d.width < 768;
	let maxA = small ? 1 : 2;
	if ((d.cores && d.cores <= 4) || (d.memory && d.memory <= 4)) maxA = Math.min(maxA, 0.8);
	if (d.saveData) maxA = Math.min(maxA, 0.5);
	return { maxA, maxCount: small ? 160 : HARD_CAP, dpr: small ? 1.5 : 2 };
}

/** How many particles a kind draws on a w×h screen at amount factor a (1 = the theme's own). */
export function budget(kind: Kind, w: number, h: number, a = 1, cap = HARD_CAP): number {
	if (a <= 0 || w <= 0 || h <= 0) return 0;
	const max = Math.min(cap, HARD_CAP);
	if (kind === 'code') return Math.min(max, Math.max(4, Math.round(Math.ceil(w / CODE_COL) * (0.15 + 0.6 * a))));
	if (kind === 'aquarium') return Math.min(max, aquariumPlan(w, h, a).total);
	const area = Math.max(0.25, Math.min(2.5, (w * h) / REF));
	return Math.min(max, Math.max(BASE[kind] ? 6 : 0, Math.round(BASE[kind] * area * a)));
}

/** The depth layer for the i-th particle: spread evenly so every count keeps the 50/35/15 mix. */
export function layerOf(i: number): number {
	const u = (i * 0.6180339887) % 1;
	return u < LAYER[0].share ? 0 : u < LAYER[0].share + LAYER[1].share ? 1 : 2;
}

/** A new particle; `fresh` places it anywhere on screen (first frame), otherwise just off the edge it enters from.
 *  `a` is the amount (only the tank lays out by it); `size` scales every particle. */
export function spawn(kind: Kind, w: number, h: number, rnd: () => number, fresh: boolean, i = 0, a = 1, size = 1): Particle {
	const q = spawnBase(kind, w, h, rnd, fresh, i, a, size);
	// Fish are pictures: the gentler scale keeps them readable fish at the smallest size.
	if (kind !== 'code') q.r *= kind === 'aquarium' ? 0.6 + 0.4 * size : size;
	return q;
}

function spawnBase(kind: Kind, w: number, h: number, rnd: () => number, fresh: boolean, i: number, a: number, size: number): Particle {
	const z = layerOf(i);
	const L = LAYER[z];
	const sp = L.v;
	const p: Particle = { x: rnd() * w, y: rnd() * h, vx: 0, vy: 0, r: 1, ph: rnd() * Math.PI * 2, rot: rnd() * Math.PI * 2, vr: 0, c: Math.floor(rnd() * COLOURS[kind].length), z };
	const top = fresh ? p.y : -10 - rnd() * 40;
	switch (kind) {
		case 'snow':
			return { ...p, y: top, r: (1.6 + rnd() * 1.6) * L.s, vy: (40 + rnd() * 30) * sp, vx: -6 + rnd() * 12 };
		case 'rain':
			return { ...p, y: fresh ? p.y : -30 - rnd() * 60, r: (12 + rnd() * 16) * (0.7 + 0.3 * L.s), vy: (600 + rnd() * 500) * sp, vx: 0 };
		case 'stars':
			return { ...p, r: (0.8 + rnd() * 1.1) * (0.6 + 0.4 * L.s), vx: -(2 + rnd() * 6) * L.v, vr: 0.4 + rnd(), x: fresh ? p.x : w + 4 };
		case 'fireflies':
			return { ...p, r: (2.2 + rnd() * 1.4) * (0.7 + 0.3 * L.s), vx: 8 + rnd() * 8, vr: 0.5 + rnd() * 0.7 };
		case 'leaves':
			return { ...p, y: top, r: (10 + rnd() * 8) * (0.7 + 0.3 * L.s), vy: (30 + rnd() * 40) * sp, vx: -12 + rnd() * 20, vr: -1.2 + rnd() * 2.4 };
		case 'code':
			return codeDrop(p, w, h, rnd, fresh, i, CODE_COL * size);
		case 'aquarium':
			return spawnAquarium(p, w, h, rnd, fresh, i, a);
		default:
			return p;
	}
}

function codeDrop(p: Particle, w: number, h: number, rnd: () => number, fresh: boolean, i: number, cw: number): Particle {
	const cols = Math.max(1, Math.ceil(w / cw));
	// Columns spread by the golden ratio, so any number of drops covers the full width evenly (never just the left part).
	const col = Math.floor(((i * 0.6180339887 + rnd() / cols) % 1) * cols);
	const y = fresh ? rnd() * h : -rnd() * h * 0.6;
	// s is the last cell drawn; a fresh drop draws from where it is. r is the cell size.
	return { ...p, z: 1, x: col * cw + cw / 2, y, vy: (90 + rnd() * 170) * (cw / CODE_COL), r: cw, s: Math.floor(y / cw) - 1 };
}

/** A fresh wind state. */
export function newEnv(): Env {
	return { wind: 0, windTo: 0, windAt: 0, shoot: null, shootAt: 8 };
}

/** Eases the shared wind toward a new random target every 4-8 s (τ about 1.5 s), and runs the odd shooting star. */
export function stepEnv(env: Env, kind: Kind, dt: number, t: number, w: number, h: number, rnd: () => number) {
	if (t >= env.windAt) {
		env.windTo = (rnd() * 2 - 1) * 40;
		env.windAt = t + 4 + rnd() * 4;
	}
	env.wind += (env.windTo - env.wind) * Math.min(1, dt / 1.5);
	if (kind !== 'stars') return;
	if (env.shoot) {
		env.shoot.x += env.shoot.vx * dt;
		env.shoot.y += env.shoot.vy * dt;
		env.shoot.life -= dt;
		if (env.shoot.life <= 0) env.shoot = null;
	} else if (t >= env.shootAt) {
		const sp = 700 + rnd() * 400;
		env.shoot = { x: w * (0.2 + rnd() * 0.7), y: h * rnd() * 0.35, vx: -sp * 0.8, vy: sp * 0.45, life: 0.9 };
		env.shootAt = t + 14 + rnd() * 16;
	}
}

/** Moves one particle on by dt seconds; answers false when it left the screen and needs a new one. */
export function step(kind: Kind, p: Particle, dt: number, t: number, w: number, h: number, rnd: () => number, wind = 0): boolean {
	const gust = wind * (0.5 + 0.5 * LAYER[p.z]?.v);
	switch (kind) {
		case 'snow':
			p.x += (p.vx + gust + Math.sin(t * 0.8 + p.ph) * 14) * dt;
			p.y += p.vy * dt;
			break;
		case 'rain':
			p.vx = gust * 3 - 40;
			p.x += p.vx * dt;
			p.y += p.vy * dt;
			break;
		case 'stars':
			p.x += p.vx * dt;
			return p.x > -6;
		case 'fireflies':
			// A slowly bending heading (rot) at the firefly's own speed (vx): a lazy meander, never jitter.
			p.rot += Math.sin(t * 0.7 + p.ph * 3) * 0.9 * dt;
			p.x = (((p.x + Math.cos(p.rot) * p.vx * dt) % w) + w) % w;
			p.y = (((p.y + Math.sin(p.rot) * p.vx * 0.7 * dt) % h) + h) % h;
			return true;
		case 'leaves':
			p.x += (p.vx + gust + Math.sin(t * 1.1 + p.ph) * 28) * dt;
			p.y += p.vy * dt;
			p.rot += (p.vr + Math.sin(t * 0.9 + p.ph) * 0.6) * dt;
			break;
		case 'code':
			p.y += p.vy * dt;
			// The trail on the canvas fades on its own, so a drop starts over once its head is just past the bottom.
			return p.y < h + p.r;
		case 'aquarium':
			return stepAquarium(p, dt, t, w, h, rnd);
		case 'orbs':
			return true;
		default:
			p.x += p.vx * dt;
			p.y += p.vy * dt;
	}
	return p.y < h + 40 && p.x > -60 && p.x < w + 60;
}

/** The glow sprite: a soft round dot, drawn once per colour and blitted after. */
export function makeSprite(colour: string, size = 32): CanvasImageSource | null {
	if (typeof document === 'undefined') return null;
	const c = document.createElement('canvas');
	c.width = c.height = size;
	const x = c.getContext('2d');
	if (!x) return null;
	const g = x.createRadialGradient(size / 2, size / 2, 0, size / 2, size / 2, size / 2);
	g.addColorStop(0, colour);
	g.addColorStop(0.25, colour);
	g.addColorStop(1, 'transparent');
	x.fillStyle = g;
	x.fillRect(0, 0, size, size);
	return c;
}

/** A leaf outline around 0,0 at radius r, straight onto the context (no objects per frame): 0 pointed, 1 maple, 2 oak. */
function leafPath(ctx: CanvasRenderingContext2D, shape: number, r: number) {
	ctx.beginPath();
	if (shape === 0) {
		ctx.moveTo(0, -r);
		ctx.quadraticCurveTo(r * 0.75, -r * 0.1, 0, r);
		ctx.quadraticCurveTo(-r * 0.75, -r * 0.1, 0, -r);
		return;
	}
	const n = shape === 1 ? 10 : 14;
	for (let i = 0; i <= n; i++) {
		const a = (i / n) * Math.PI * 2 - Math.PI / 2;
		// Maple: sharp lobes alternating long and short. Oak: a long, gently waved outline.
		const k = shape === 1 ? (i % 2 ? 0.45 : 1) : (0.78 + 0.22 * Math.cos(i * Math.PI)) ;
		const x = Math.cos(a) * r * k * (shape === 2 ? 0.62 : 1);
		const y = Math.sin(a) * r * k;
		if (i === 0) ctx.moveTo(x, y);
		else ctx.lineTo(x, y);
	}
	ctx.closePath();
}

/** Draws every particle; `dark` tells the theme mode, since light pages want a little more ink. */
export function draw(ctx: CanvasRenderingContext2D, kind: Kind, ps: Particle[], colours: string[], t: number, w: number, h: number, dark: boolean, o: DrawOpts = {}) {
	const layer = o.layer ?? 'all';
	if (kind === 'code') return drawCode(ctx, ps, colours, w, h, dark, o);
	ctx.clearRect(0, 0, w, h);
	const front = layer === 'front';
	if (front && !FRONT.has(kind)) return;
	// The front canvas holds only the near layer, half see-through, so text over it stays easy to read.
	const keep = (p: Particle) => (layer === 'all' || !FRONT.has(kind) ? !front : front === (p.z === 2));
	const ink = (dark ? 1 : 0.85) * (o.alpha ?? 1) * (front ? 0.5 : 1);
	const col = (p: Particle) => colours[p.c % colours.length];
	const glow = (c: string, x: number, y: number, r: number) => {
		const s = o.sprite?.(c);
		if (s) ctx.drawImage(s, x - r, y - r, r * 2, r * 2);
		else {
			ctx.beginPath();
			ctx.arc(x, y, r / 3, 0, Math.PI * 2);
			ctx.fill();
		}
	};
	const add = dark ? 'lighter' : 'source-over';
	switch (kind) {
		case 'snow':
			for (const p of ps) {
				if (!keep(p)) continue;
				ctx.globalAlpha = [0.35, 0.7, 0.9][p.z] * ink;
				ctx.fillStyle = col(p);
				ctx.beginPath();
				ctx.arc(p.x, p.y, p.r, 0, Math.PI * 2);
				ctx.fill();
			}
			break;
		case 'stars': {
			ctx.globalCompositeOperation = add;
			const glintC = colours[colours.length - 1];
			for (const p of ps) {
				// sin² twinkle: a short bright peak and a long dim rest, each star on its own rate and phase.
				const s1 = 0.5 + 0.5 * Math.sin(t * p.vr + p.ph);
				const tw = s1 * s1;
				const a = (0.4 + 0.6 * tw) * (0.6 + 0.4 * LAYER[p.z].a) * ink;
				ctx.globalAlpha = Math.min(1, a);
				ctx.fillStyle = colours[0];
				ctx.beginPath();
				ctx.arc(p.x, p.y, p.r, 0, Math.PI * 2);
				ctx.fill();
				// A 4-point glint on half the near stars, growing with the twinkle.
				if (p.z === 2 && p.c % 2 === 0 && tw > 0.15) {
					const l = p.r * (2.5 + 4 * tw);
					ctx.globalAlpha = Math.min(1, a * tw);
					ctx.fillStyle = glintC;
					ctx.beginPath();
					ctx.moveTo(p.x, p.y - l);
					ctx.quadraticCurveTo(p.x, p.y, p.x + l, p.y);
					ctx.quadraticCurveTo(p.x, p.y, p.x, p.y + l);
					ctx.quadraticCurveTo(p.x, p.y, p.x - l, p.y);
					ctx.quadraticCurveTo(p.x, p.y, p.x, p.y - l);
					ctx.fill();
				}
			}
			const s = o.env?.shoot;
			if (s) {
				const g = ctx.createLinearGradient(s.x, s.y, s.x - s.vx * 0.12, s.y - s.vy * 0.12);
				g.addColorStop(0, colours[colours.length - 1]);
				g.addColorStop(1, 'transparent');
				ctx.globalAlpha = Math.min(1, s.life * 2) * ink;
				ctx.strokeStyle = g;
				ctx.lineWidth = 1.6;
				ctx.beginPath();
				ctx.moveTo(s.x, s.y);
				ctx.lineTo(s.x - s.vx * 0.12, s.y - s.vy * 0.12);
				ctx.stroke();
			}
			break;
		}
		case 'rain':
			ctx.lineCap = 'round';
			for (const p of ps) {
				if (!keep(p)) continue;
				ctx.globalAlpha = [0.25, 0.4, 0.6][p.z] * ink;
				ctx.lineWidth = p.z === 2 ? 1.4 : 1;
				ctx.strokeStyle = col(p);
				ctx.beginPath();
				ctx.moveTo(p.x, p.y);
				ctx.lineTo(p.x + (p.vx / p.vy) * p.r, p.y + p.r);
				ctx.stroke();
			}
			break;
		case 'fireflies':
			ctx.globalCompositeOperation = add;
			for (const p of ps) {
				if (!keep(p)) continue;
				// Blink on, fade out, dark gap: max(0, sin)² with a faint floor, offset per firefly.
				const s1 = Math.max(0, Math.sin(t * p.vr + p.ph));
				const pulse = 0.22 + 0.78 * s1 * s1;
				ctx.globalAlpha = 0.75 * pulse * ink;
				ctx.fillStyle = col(p);
				glow(col(p), p.x, p.y, p.r * 7);
				ctx.globalAlpha = Math.min(1, (0.35 + 0.65 * pulse) * ink);
				ctx.beginPath();
				ctx.arc(p.x, p.y, p.r * 0.7, 0, Math.PI * 2);
				ctx.fill();
				ctx.globalAlpha = pulse * ink;
				ctx.fillStyle = WHITE;
				ctx.beginPath();
				ctx.arc(p.x, p.y, p.r * 0.32, 0, Math.PI * 2);
				ctx.fill();
			}
			break;
		case 'leaves':
			for (const p of ps) {
				if (!keep(p)) continue;
				ctx.globalAlpha = Math.min(1, 0.9 * LAYER[p.z].a * ink);
				ctx.fillStyle = col(p);
				ctx.save();
				ctx.translate(p.x, p.y);
				ctx.rotate(p.rot);
				// A 3D flip: the leaf narrows to its edge and back as it tumbles.
				ctx.scale(Math.max(0.15, Math.abs(Math.cos(t * (0.8 + Math.abs(p.vr)) + p.ph))), 1);
				leafPath(ctx, Math.floor(p.ph * 7) % 3, p.r);
				ctx.fill();
				ctx.restore();
			}
			break;
		case 'aquarium':
			drawAquarium(ctx, ps, colours, t, w, h, dark, { front, ink, fish: o.fish, dpr: o.dpr });
			break;
	}
	ctx.globalCompositeOperation = 'source-over';
	ctx.globalAlpha = 1;
}

// The matrix: classic falling code. The canvas is never cleared, only faded (destination-out keeps it see-through), so every drop
// leaves a 20-35 glyph trail; each frame writes just the cells drops stepped into: a bright head, and the last head rewritten in the
// trail green. The fade runs in 15 steps a second, not every frame: tiny per-frame fades round to nothing in 8-bit alpha and leave
// faint stuck streaks down the columns.
/** Sets the code glyph font once per canvas size; resizing a canvas resets it (ThemeParticles fit). */
export function setupCode(ctx: CanvasRenderingContext2D) {
	ctx.font = `${CODE_COL - 1}px ui-monospace, 'Cascadia Mono', Menlo, monospace`;
	ctx.textAlign = 'center';
	ctx.textBaseline = 'middle';
}

function drawCode(ctx: CanvasRenderingContext2D, ps: Particle[], colours: string[], w: number, h: number, dark: boolean, o: DrawOpts) {
	if ((o.layer ?? 'all') === 'front') return;
	const trail = 21;
	// A mid-speed drop moves about 11.7 cells a second; fade to 2% over its trail.
	const life = trail / 11.7;
	const env = o.env;
	const due = (env ? (env.fadeDue = (env.fadeDue ?? 0) + (o.dt ?? 1 / 60)) : 1 / 15) >= 1 / 15;
	if (due) {
		const step = env?.fadeDue ?? 1 / 15;
		if (env) env.fadeDue = 0;
		ctx.globalCompositeOperation = 'destination-out';
		ctx.globalAlpha = 1 - Math.pow(0.02, step / life);
		ctx.fillRect(0, 0, w, h);
		ctx.globalCompositeOperation = 'source-over';
	}
	const ink = (dark ? 1 : 0.9) * (o.alpha ?? 1);
	const cs = CODE_COL * (o.size ?? 1);
	ctx.font = `${cs - 1}px ui-monospace, 'Cascadia Mono', Menlo, monospace`;
	const head = dark ? WHITE : colours[2 % colours.length];
	for (const p of ps) {
		const cell = Math.floor(p.y / cs);
		const last = p.s ?? cell - 1;
		if (cell <= last) continue;
		ctx.globalAlpha = 0.9 * ink;
		ctx.fillStyle = colours[p.c % 2];
		for (let c = last; c < cell; c++) {
			const y = c * cs + cs / 2;
			if (y > -cs && y < h + cs) ctx.fillText(glyph(p, c), p.x, y);
		}
		const y = cell * cs + cs / 2;
		if (y > -cs && y < h + cs) {
			ctx.globalAlpha = ink;
			ctx.fillStyle = head;
			ctx.fillText(glyph(p, cell), p.x, y);
		}
		p.s = cell;
	}
	ctx.globalAlpha = 1;
}

function glyph(p: Particle, cell: number): string {
	const n = Math.abs(Math.floor(p.ph * 1000) + cell * 7919) % GLYPHS.length;
	return GLYPHS[n];
}
