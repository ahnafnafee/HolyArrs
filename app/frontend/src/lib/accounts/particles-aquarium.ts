// Ocean's fish tank. The water, plants, sand and light are a looping video behind the page (ThemeBackdrop.svelte); this draws what
// lives in it: real fish pictures that wander on smooth noise-steered paths, turn with a short squash-and-flip, wag their tails
// (the picture is cut into upright strips that ride a sine wave growing toward the tail) and bob gently; neon tetras school as
// boids. Depth is one number per fish (0 far .. 1 near): far fish are smaller, slower, fainter, softly blurred and tinted toward
// the water (all baked once into cached copies per depth layer, never filtered per frame). Bubble streams and drifting specks stay.
// The amount sets how many fish and bubbles.

import type { Particle } from './particles.ts';

const REF = 1920 * 1080;
const WHITE = '#ffffff';
// Bubble streams rise from these spots along the bottom.
const STREAMS = [0.12, 0.37, 0.69, 0.9];

export const FISH = 0, BUBBLE = 1, SPECK = 3;

/** The fish pictures, all facing right, in the theme's sprites folder (particles.sprites). */
export const SPECIES = ['angelfish', 'betta', 'blue-tang', 'clownfish', 'neon-tetra', 'yellow-tang'] as const;
const TETRA = 4;

interface Kind {
	/** Length of a near fish on a 1080-high screen, px. */
	len: number;
	/** Cruising speed of a near fish, px/s. */
	speed: number;
	/** Tail beats a second at cruising speed. */
	beat: number;
	/** How far the tail end swings, as a share of the fish's height. */
	wag: number;
	/** How quickly it changes heading (radians a second at most). */
	turn: number;
}

// Real relative sizes: tetra smallest, clownfish small, angelfish and betta medium, the tangs medium-large.
const KINDS: Kind[] = [
	{ len: 140, speed: 24, beat: 1.1, wag: 0.035, turn: 0.45 }, // angelfish: slow and graceful
	{ len: 132, speed: 22, beat: 1.3, wag: 0.075, turn: 0.5 }, // betta: slow, big flowing fins
	{ len: 176, speed: 52, beat: 2.2, wag: 0.04, turn: 0.8 }, // blue tang
	{ len: 100, speed: 48, beat: 2.8, wag: 0.045, turn: 0.9 }, // clownfish
	{ len: 46, speed: 70, beat: 4.5, wag: 0.05, turn: 1.6 }, // neon tetra
	{ len: 158, speed: 50, beat: 2.2, wag: 0.04, turn: 0.8 }, // yellow tang
];
// The loners, in the order they join the tank.
const LONERS = [2, 3, 0, 5, 1];

export interface TankPlan {
	fish: number;
	/** Of the fish, how many are one school of neon tetras (first in the list). */
	school: number;
	bubbles: number;
	specks: number;
	total: number;
}

/** How many of each thing the tank holds on a w×h screen at amount factor a (1 = the theme's own, 2 the most).
 *  Desktop: 1-30 fish, 10 at 1. Phones: 1-14, 5 at 1. Tetras come as one school of 5-9 once there is room for it. */
/** Fish in the tank at amount factor a (0-2): grows faster than the slider, so the top end is a crowded tank. */
export function fishCount(a: number, small = false): number {
	if (a <= 0) return 0;
	const n = Math.round((small ? 5 : 10) * Math.pow(a, 1.6));
	return Math.max(1, Math.min(small ? 14 : 30, n));
}

export function aquariumPlan(w: number, h: number, a: number): TankPlan {
	if (a <= 0) return { fish: 0, school: 0, bubbles: 0, specks: 0, total: 0 };
	const small = w < 768;
	const area = Math.min(1, (w * h) / REF);
	const fish = fishCount(a, small);
	const school = fish >= 8 ? Math.max(5, Math.min(9, Math.round(fish * 0.45))) : 0;
	const bubbles = Math.round((14 + 30 * area) * a);
	const specks = Math.round(8 + 14 * area);
	return { fish, school, bubbles, specks, total: fish + bubbles + specks };
}

/** One length unit for the screen: fish keep their size on big screens and shrink on small ones. */
export function tankUnit(w: number, h: number): number {
	return Math.max(0.42, Math.min(1.15, Math.min(w * 0.7, h) / 1080));
}

// The swim band: under the surface glare and above the sand.
const TOP = 0.1, BOTTOM = 0.74;

export function spawnAquarium(p: Particle, w: number, h: number, rnd: () => number, fresh: boolean, i: number, a: number): Particle {
	const plan = aquariumPlan(w, h, a);
	const small = w < 768 ? 0.8 : 1;
	if (i < plan.fish) {
		const school = i < plan.school;
		// The school swims together at one middling depth; loners spread far to near.
		const j = i - plan.school, loners = plan.fish - plan.school;
		const s = school ? TETRA : LONERS[j % LONERS.length];
		const z = school ? 0.5 + rnd() * 0.12 : Math.min(1, (j + 0.2 + rnd() * 0.6) / Math.max(1, loners));
		const L = KINDS[s].len * tankUnit(w, h) * (0.45 + 0.55 * z);
		const dir = rnd() < 0.5 ? -1 : 1;
		const sp = KINDS[s].speed * (0.55 + 0.45 * z) * tankUnit(w, h);
		const x = school ? w * (0.3 + rnd() * 0.08) : fresh ? L + rnd() * Math.max(1, w - 2 * L) : dir > 0 ? -L : w + L;
		const y = school ? h * (0.35 + rnd() * 0.08) : h * (TOP + 0.05 + rnd() * (BOTTOM - TOP - 0.1));
		return { ...p, k: FISH, s, z, r: L, rot: dir, f: dir, vx: sp * dir, vy: 0, x, y, hd: dir > 0 ? 0 : Math.PI, tp: rnd() * 6.28, ph: school ? 1.3 : rnd() * 100, c: school ? 1 : 0, ax: 0, ay: 0 };
	}
	i -= plan.fish;
	if (i < plan.bubbles) {
		const z = i % 7 === 0 ? 2 : i % 3 === 0 ? 0 : 1;
		const stream = rnd() < 0.7;
		const x = stream ? STREAMS[Math.floor(rnd() * STREAMS.length)] * w + (rnd() - 0.5) * 10 : rnd() * w;
		return { ...p, k: BUBBLE, z, x, y: fresh ? rnd() * h : h + rnd() * 60, r: (1.5 + rnd() * 3) * (0.6 + 0.4 * z) * small, vy: -(30 + rnd() * 40) * (0.7 + 0.25 * z), c: 3 };
	}
	return { ...p, k: SPECK, z: 0, r: 0.8 + rnd() * 0.9, vx: -4 + rnd() * 8, vy: 3 + rnd() * 5, c: 5 };
}

/** Boids for the school: each tetra steers toward the school's middle, along its heading and away from close neighbours.
 *  Writes the pull into ax/ay; stepAquarium adds it to the tetra's own wander. */
export function flockAquarium(ps: Particle[]) {
	let n = 0, cx = 0, cy = 0, vx = 0, vy = 0;
	for (const p of ps) if (p.k === FISH && p.c === 1) (n++, (cx += p.x), (cy += p.y), (vx += p.vx), (vy += p.vy));
	if (n < 2) return;
	cx /= n; cy /= n; vx /= n; vy /= n;
	for (const p of ps) {
		if (p.k !== FISH || p.c !== 1) continue;
		const room = p.r * 1.3;
		let sx = 0, sy = 0;
		for (const q of ps) {
			if (q === p || q.k !== FISH || q.c !== 1) continue;
			const dx = p.x - q.x, dy = p.y - q.y, d2 = dx * dx + dy * dy;
			if (d2 < room * room && d2 > 0.01) {
				const d = Math.sqrt(d2);
				sx += (dx / d) * (room - d);
				sy += (dy / d) * (room - d);
			}
		}
		p.ax = (cx - p.x) * 0.5 + (vx - p.vx) * 1.2 + sx * 4;
		p.ay = (cy - p.y) * 0.5 + (vy - p.vy) * 1.2 + sy * 4;
	}
}

// Smooth value noise in -1..1 from three slow sines, different per fish phase.
const wander = (t: number, ph: number) => Math.sin(t * 0.31 + ph) * 0.55 + Math.sin(t * 0.73 + ph * 1.7) * 0.3 + Math.sin(t * 1.37 + ph * 2.9) * 0.15;

export function stepAquarium(p: Particle, dt: number, t: number, w: number, h: number, rnd: () => number): boolean {
	switch (p.k) {
		case FISH: {
			const K = KINDS[p.s ?? 0];
			const u = tankUnit(w, h);
			const cruise = K.speed * (0.55 + 0.45 * p.z) * u;
			// Heading wanders on smooth noise (schools share one phase so they wander as one).
			let hd = (p.hd ?? 0) + wander(t, p.ph) * K.turn * dt;
			// Keep mostly level: real fish rarely swim steeply.
			let dx = Math.cos(hd), dy = Math.sin(hd) * 0.35;
			// The glass and the band: steer back in well before the edge.
			const m = p.r * 0.6 + 40;
			if (p.x < m) dx += (m - p.x) / m * 2;
			else if (p.x > w - m) dx -= (p.x - (w - m)) / m * 2;
			if (p.y < h * TOP) dy += 0.8;
			else if (p.y > h * BOTTOM) dy -= 0.8;
			const len = Math.hypot(dx, dy) || 1;
			let tx = (dx / len) * cruise, ty = (dy / len) * cruise;
			if (p.c === 1) (tx += (p.ax ?? 0) * dt * 8, (ty += (p.ay ?? 0) * dt * 8));
			const ease = Math.min(1, dt * (p.c === 1 ? 2.4 : 1.1));
			p.vx += (tx - p.vx) * ease;
			p.vy += (ty - p.vy) * ease;
			const sp = Math.hypot(p.vx, p.vy);
			if (sp > cruise * 1.6) (p.vx *= (cruise * 1.6) / sp, (p.vy *= (cruise * 1.6) / sp));
			hd = Math.atan2(p.vy / 0.35, p.vx);
			p.hd = hd;
			p.x += p.vx * dt;
			p.y += p.vy * dt;
			// Facing follows the swim direction with some give, and turns over 0.4 s instead of mirroring at once.
			if (p.vx > cruise * 0.15) p.rot = 1;
			else if (p.vx < -cruise * 0.15) p.rot = -1;
			const f = p.f ?? p.rot;
			p.f = f + Math.sign(p.rot - f) * Math.min(Math.abs(p.rot - f), dt * 5);
			// The tail beats faster when the fish swims faster.
			p.tp = (p.tp ?? 0) + dt * Math.PI * 2 * K.beat * (0.5 + 0.7 * Math.min(2, Math.hypot(p.vx, p.vy) / Math.max(1, cruise)));
			if (!Number.isFinite(p.x) || !Number.isFinite(p.y)) (p.x = w / 2, (p.y = h / 2), (p.vx = cruise), (p.vy = 0));
			void rnd;
			return true;
		}
		case BUBBLE:
			p.x += Math.sin(t * 3 + p.ph) * 10 * dt;
			p.y += p.vy * dt;
			return p.y > -10;
		case SPECK:
			p.x = (((p.x + (p.vx + Math.sin(t * 0.3 + p.ph) * 3) * dt) % w) + w) % w;
			p.y += p.vy * dt;
			if (p.y > h) p.y = 0;
			return true;
		default:
			return true;
	}
}

/** The fish pictures and their cached copies: per species, per depth layer (far, mid, near), pre-scaled, and for far and mid
 *  pre-blurred and tinted toward the water. Built once per screen size, pixel ratio and mode. */
export interface FishArt {
	imgs: (HTMLImageElement | null)[];
	cache: Map<string, Copy>;
}

/** Starts loading the six pictures; they draw as soon as each one has arrived. No folder, no fish. */
export function loadFishArt(base: string): FishArt {
	const art: FishArt = { imgs: SPECIES.map(() => null), cache: new Map() };
	if (base) SPECIES.forEach((name, i) => {
		const img = new Image();
		img.decoding = 'async';
		img.onload = () => (art.imgs[i] = img);
		img.src = `${base}${name}.webp`;
	});
	return art;
}

// Layers: the scale the copy is made at (fish in that layer are drawn at or under it), blur in CSS px, water tint, opacity.
const LAYERS = [
	{ top: 0.62, blur: 1.4, tint: 0.38, alpha: 0.62 },
	{ top: 0.82, blur: 0.5, tint: 0.16, alpha: 0.86 },
	{ top: 1, blur: 0, tint: 0, alpha: 1 },
];
const layerFor = (z: number) => (0.45 + 0.55 * z < 0.62 ? 0 : 0.45 + 0.55 * z < 0.82 ? 1 : 2);

interface Copy {
	c: HTMLCanvasElement;
	/** Room left round the picture for the blur, in canvas pixels. */
	pad: number;
}

function copyOf(art: FishArt, s: number, layer: number, u: number, dpr: number, dark: boolean): Copy | null {
	const img = art.imgs[s];
	if (!img || typeof document === 'undefined') return null;
	const key = `${s}:${layer}:${u.toFixed(3)}:${dpr}:${dark ? 1 : 0}`;
	const had = art.cache.get(key);
	if (had) return had;
	const L = LAYERS[layer];
	const pad = Math.ceil(L.blur * 2 * dpr);
	const cw = Math.max(4, Math.round(KINDS[s].len * u * L.top * dpr));
	const ch = Math.max(4, Math.round((cw * img.naturalHeight) / img.naturalWidth));
	const c = document.createElement('canvas');
	c.width = cw + pad * 2;
	c.height = ch + pad * 2;
	const x = c.getContext('2d');
	if (!x) return null;
	x.imageSmoothingQuality = 'high';
	if (L.blur) x.filter = `blur(${L.blur * dpr}px)`;
	x.drawImage(img, pad, pad, cw, ch);
	x.filter = 'none';
	if (L.tint) {
		x.globalCompositeOperation = 'source-atop';
		x.globalAlpha = L.tint * (dark ? 1.3 : 1);
		x.fillStyle = dark ? '#0a3442' : '#4aa6ac';
		x.fillRect(0, 0, c.width, c.height);
	}
	const copy = { c, pad };
	art.cache.set(key, copy);
	return copy;
}

interface TankOpts {
	front: boolean;
	ink: number;
	fish?: FishArt | null;
	dpr?: number;
}

const STRIPS = [8, 10, 14];

export function drawAquarium(ctx: CanvasRenderingContext2D, ps: Particle[], colours: string[], t: number, w: number, h: number, dark: boolean, o: TankOpts) {
	if (o.front) {
		for (const p of ps) if (p.k === BUBBLE && p.z === 2) bubble(ctx, p, colours, o.ink);
		return;
	}
	for (const p of ps) if (p.k === SPECK) {
		ctx.globalAlpha = (dark ? 0.22 : 0.3) * o.ink;
		ctx.fillStyle = dark ? colours[5] : WHITE;
		ctx.fillRect(p.x, p.y, p.r, p.r);
	}
	for (const p of ps) if (p.k === BUBBLE && p.z < 2) bubble(ctx, p, colours, o.ink);
	const art = o.fish;
	if (!art) return;
	const fish = ps.filter((p) => p.k === FISH).sort((a, b) => a.z - b.z);
	const u = tankUnit(w, h), dpr = o.dpr ?? 1;
	for (const p of fish) {
		const layer = layerFor(p.z);
		const c = copyOf(art, p.s ?? 0, layer, u, dpr, dark);
		if (c) swim(ctx, p, c.c, c.pad, layer, t, o.ink);
	}
}

// One fish: the cached copy cut into upright strips, each nudged up or down on a wave that grows toward the tail.
function swim(ctx: CanvasRenderingContext2D, p: Particle, c: HTMLCanvasElement, pad: number, layer: number, t: number, ink: number) {
	const K = KINDS[p.s ?? 0];
	const L = p.r;
	const scale = L / Math.max(1, c.width - pad * 2);
	const dw = c.width * scale, dh = c.height * scale;
	const f = p.f ?? 1;
	// Turning: the fish narrows through edge-on and back out, a little taller as it squashes.
	const sx = (f < 0 ? -1 : 1) * Math.max(0.06, Math.abs(f));
	const sy = 1 + 0.1 * (1 - Math.abs(f));
	const tilt = Math.max(-0.22, Math.min(0.22, Math.atan2(p.vy, Math.abs(p.vx) + 1)));
	const bob = Math.sin(t * 0.9 + p.ph) * L * 0.025;
	ctx.save();
	ctx.globalAlpha = LAYERS[layer].alpha * ink;
	ctx.translate(p.x, p.y + bob);
	ctx.scale(sx, sy);
	ctx.rotate(tilt);
	const n = STRIPS[layer];
	const sw = c.width / n, dsw = dw / n;
	const amp = K.wag * dh;
	const tp = p.tp ?? 0;
	for (let j = 0; j < n; j++) {
		// u: 1 at the tail (left edge, the pictures face right), 0 at the head. The head third barely moves.
		const k = 1 - (j + 0.5) / n;
		const g = Math.max(0, k - 0.3) / 0.7;
		const dy = Math.sin(tp - k * 2.4) * amp * g * g;
		ctx.drawImage(c, j * sw, 0, sw + (j < n - 1 ? 1 : 0), c.height, -dw / 2 + j * dsw, -dh / 2 + dy, dsw + (j < n - 1 ? 0.6 : 0), dh);
	}
	ctx.restore();
}

function bubble(ctx: CanvasRenderingContext2D, p: Particle, colours: string[], ink: number) {
	const a = [0.35, 0.55, 0.7][p.z] * ink;
	ctx.globalAlpha = a;
	ctx.lineWidth = p.z === 2 ? 1.4 : 1;
	ctx.strokeStyle = WHITE;
	ctx.beginPath();
	ctx.arc(p.x, p.y, p.r, 0, Math.PI * 2);
	ctx.stroke();
	ctx.globalAlpha = a * 0.9;
	ctx.fillStyle = WHITE;
	ctx.beginPath();
	ctx.arc(p.x - p.r * 0.35, p.y - p.r * 0.35, Math.max(0.6, p.r * 0.25), 0, Math.PI * 2);
	ctx.fill();
	void colours;
}
