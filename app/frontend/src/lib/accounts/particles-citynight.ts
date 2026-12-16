// Cyberpunk's weather over its street video (ThemeBackdrop.svelte). The video already has the neon, so this only adds what a
// camera would see in front of it. Dark: rain in three depths (far streaks short, faint and slow; near ones long, fast and
// brighter), a slight slant, tinted by the signs (mostly cool white, some magenta, some cyan); small splash rings on the wet
// street in the bottom third; and now and then one drop sliding down the "glass". Light (the pastel dusk street): no rain, only a
// few warm motes drifting slowly in the haze. The amount sets how hard it rains (rainLevel names it in the editor).
// Cost: streaks are batched into one path per depth and tint, so a full screen is a handful of strokes.
import type { Particle } from './particles.ts';

/** Depth: share of streaks, streak length (px), fall speed (px/s), alpha, line width. */
const DEPTH = [
	{ len: 12, v: 750, a: 0.16, lw: 0.7 },
	{ len: 22, v: 1050, a: 0.26, lw: 0.9 },
	{ len: 38, v: 1450, a: 0.38, lw: 1.2 },
];
/** Rain tints picked up from the signs; most drops cool white. */
const RAIN = ['rgb(214 222 255)', 'rgb(214 222 255)', 'rgb(214 222 255)', 'rgb(255 170 232)', 'rgb(160 236 255)'];
const MOTES = ['rgb(255 214 196)', 'rgb(255 234 208)', 'rgb(232 212 255)'];
/** How far the rain slants: x speed as a share of fall speed. */
const SLANT = -0.13;

// Kinds of particle (Particle.k): streak, splash ring, drop on the glass. Particle.s = 1 marks the few that are motes in light mode.
const STREAK = 0, SPLASH = 1, DRIP = 2;

/** The editor's words for an amount factor (0..2). */
export function rainLevel(a: number): 'drizzle' | 'light' | 'steady' | 'heavy' | 'downpour' {
	return a < 0.35 ? 'drizzle' : a < 0.75 ? 'light' : a < 1.25 ? 'steady' : a < 1.7 ? 'heavy' : 'downpour';
}

/** The mode the last frame was drawn in; step() reads it so light mode moves only its motes. */
let night = true;

export function spawnRain(p: Particle, w: number, h: number, rnd: () => number, fresh: boolean, i: number): Particle {
	const mote = i % 9 === 4 ? 1 : 0;
	if (i % 50 === 25) {
		// A drop on the glass: sits, then slides a little, then sits again.
		return { ...p, k: DRIP, s: mote, z: 2, x: rnd() * w, y: fresh ? rnd() * h * 0.8 : -10 - rnd() * h, r: 1.6 + rnd() * 1.4, vy: 0, vx: 0, ph: rnd() * 3, tx: [], ty: [] };
	}
	if (i % 7 === 3) {
		// A splash: ph counts down to when it lands, rot is its age.
		return { ...p, k: SPLASH, s: mote, z: 0, x: rnd() * w, y: h * (0.7 + rnd() * 0.3), r: 3 + rnd() * 6, ph: rnd() * (fresh ? 2 : 1.2), rot: 0 };
	}
	const d = DEPTH[p.z] ?? DEPTH[0];
	const vy = d.v * (0.85 + rnd() * 0.3);
	return { ...p, k: STREAK, s: mote, x: rnd() * (w + 200), y: fresh ? rnd() * h : -d.len - rnd() * 80, vy, vx: vy * SLANT, r: d.len * (0.8 + rnd() * 0.4), c: Math.floor(rnd() * RAIN.length) };
}

export function stepRain(p: Particle, dt: number, t: number, w: number, h: number, rnd: () => number, gust: number): boolean {
	if (!night) {
		if (p.s !== 1) return true;
		// A mote: slow drift on its own sway, wrapping round the screen.
		p.x = (((p.x + (6 + Math.sin(t * 0.21 + p.ph) * 5) * dt) % w) + w) % w;
		p.y = (((p.y + Math.cos(t * 0.17 + p.ph * 1.3) * 4 * dt) % h) + h) % h;
		return true;
	}
	if (p.k === SPLASH) {
		if (p.ph > 0) (p.ph -= dt);
		else p.rot += dt;
		return p.rot < 0.35;
	}
	if (p.k === DRIP) {
		// Stick for a while, then run down in a short burst.
		p.ph -= dt;
		if (p.ph <= 0) {
			p.vy = p.vy > 0 ? 0 : 40 + rnd() * 70;
			p.ph = p.vy > 0 ? 0.4 + rnd() * 0.8 : 1 + rnd() * 3;
		}
		p.y += p.vy * dt;
		p.x += Math.sin(p.y * 0.05 + p.ph) * 4 * dt * (p.vy > 0 ? 1 : 0);
		return p.y < h + 10;
	}
	p.vx = p.vy * SLANT + gust * 2;
	p.x += p.vx * dt;
	p.y += p.vy * dt;
	return p.y < h + p.r && p.x > -60;
}

export function drawRain(ctx: CanvasRenderingContext2D, ps: Particle[], t: number, dark: boolean, keep: (p: Particle) => boolean, ink: number, front: boolean, sprite?: (c: string) => CanvasImageSource | null) {
	night = dark;
	if (!dark) {
		if (front) return;
		for (const p of ps) {
			if (p.s !== 1) continue;
			const c = MOTES[p.c % MOTES.length];
			const r = 2 + (p.z + 1) * 1.6;
			ctx.globalAlpha = (0.22 + 0.14 * Math.sin(t * 0.6 + p.ph)) * ink;
			const s = sprite?.(c);
			if (s) ctx.drawImage(s, p.x - r * 2, p.y - r * 2, r * 4, r * 4);
			else {
				ctx.fillStyle = c;
				ctx.beginPath();
				ctx.arc(p.x, p.y, r, 0, Math.PI * 2);
				ctx.fill();
			}
		}
		ctx.globalAlpha = 1;
		return;
	}
	ctx.lineCap = 'round';
	// Streaks: one path per depth and tint.
	for (let z = 0; z < DEPTH.length; z++) {
		const d = DEPTH[z];
		for (let c = 0; c < RAIN.length; c++) {
			let any = false;
			ctx.beginPath();
			for (const p of ps) {
				if (p.k !== STREAK || p.z !== z || p.c !== c || !keep(p)) continue;
				const f = p.r / p.vy;
				ctx.moveTo(p.x, p.y);
				ctx.lineTo(p.x - p.vx * f, p.y - p.r);
				any = true;
			}
			if (!any) continue;
			ctx.strokeStyle = RAIN[c];
			ctx.lineWidth = d.lw;
			ctx.globalAlpha = d.a * ink;
			ctx.stroke();
		}
	}
	// Splashes: a thin flattened ring that grows and fades.
	ctx.strokeStyle = RAIN[0];
	ctx.lineWidth = 0.8;
	for (const p of ps) {
		if (p.k !== SPLASH || p.ph > 0 || !keep(p)) continue;
		const u = p.rot / 0.35;
		ctx.globalAlpha = 0.35 * (1 - u) * ink;
		ctx.beginPath();
		ctx.ellipse(p.x, p.y, p.r * (0.3 + u), p.r * (0.3 + u) * 0.28, 0, 0, Math.PI * 2);
		ctx.stroke();
	}
	// Drops on the glass: a small lens with a faint wet trail above it.
	for (const p of ps) {
		if (p.k !== DRIP || !keep(p)) continue;
		ctx.globalAlpha = 0.12 * ink;
		ctx.lineWidth = p.r * 0.9;
		ctx.beginPath();
		ctx.moveTo(p.x, p.y);
		ctx.lineTo(p.x, p.y - p.r * 10);
		ctx.stroke();
		ctx.globalAlpha = 0.45 * ink;
		ctx.fillStyle = RAIN[0];
		ctx.beginPath();
		ctx.ellipse(p.x, p.y, p.r, p.r * 1.25, 0, 0, Math.PI * 2);
		ctx.fill();
	}
	ctx.globalAlpha = 1;
}
