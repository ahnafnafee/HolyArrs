// Show particles and Particle amount: a person can turn a theme's particles off, or ask for fewer or more. Saved in this browser,
// like Reduce motion. Amount is 0-100 with 50 the theme's own; it multiplies the theme's amount (lib/accounts/particles.ts amountFactor).
// <html data-particles-off> lets the theme card previews stop too; Reduce motion stops them all the same.

const KEY = 'holyarrs-particles';
const AMOUNT_KEY = 'holyarrs-particles-amount';
export const DEFAULT_AMOUNT = 50;

export const particlesPref = $state<{ on: boolean; amount: number }>({ on: read(), amount: readAmount() });
if (typeof document !== 'undefined') mark(particlesPref.on);

export function setParticlesPref(on: boolean) {
	particlesPref.on = on;
	mark(on);
	try {
		if (on) localStorage.removeItem(KEY);
		else localStorage.setItem(KEY, 'off');
	} catch {
		// Private windows may refuse storage; the choice then lasts this visit.
	}
}

/** Sets the person's Particle amount (0-100, 50 = the theme's own). */
export function setParticlesAmount(amount: number) {
	const v = clampAmount(amount);
	particlesPref.amount = v;
	try {
		if (v === DEFAULT_AMOUNT) localStorage.removeItem(AMOUNT_KEY);
		else localStorage.setItem(AMOUNT_KEY, String(v));
	} catch {
		// As above: kept for this visit only.
	}
}

function clampAmount(v: unknown): number {
	const n = typeof v === 'number' ? v : Number.parseInt(String(v), 10);
	return Number.isFinite(n) ? Math.max(0, Math.min(100, Math.round(n))) : DEFAULT_AMOUNT;
}

function mark(on: boolean) {
	if (typeof document === 'undefined') return;
	if (on) delete document.documentElement.dataset.particlesOff;
	else document.documentElement.dataset.particlesOff = '';
}

function read(): boolean {
	try {
		return typeof localStorage === 'undefined' || localStorage.getItem(KEY) !== 'off';
	} catch {
		return true;
	}
}

function readAmount(): number {
	try {
		const v = typeof localStorage === 'undefined' ? null : localStorage.getItem(AMOUNT_KEY);
		return v === null ? DEFAULT_AMOUNT : clampAmount(v);
	} catch {
		return DEFAULT_AMOUNT;
	}
}
