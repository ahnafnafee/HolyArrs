// holyarrs.com's snow (seasonal-hero.css + seasonal-hero.js, preset "light"), as tiles for ThemeParticles.svelte. The site thins
// its flake tiles to a density (thin(k, d)); here the amount picks that density: 1 is about 1%, 50 is the site's own 2% (these
// tiles exactly), 100 is 8%. Flakes past the site's own are added from a fixed seed, in the same size and opacity range as the
// layer's, so the snow keeps its look and only gets thinner or thicker. Opacity moves a little with it (0.8× to 1.2×).

type Flake = [cx: number, cy: number, r: number, o: number];

interface Layer {
	size: number;
	blur: number;
	flakes: Flake[];
}

// The site's tiles at density 2%: far, mid, near and the wind-blown storm layer.
export const SNOW_LAYERS: Record<'f' | 'm' | 'n' | 'storm', Layer> = {
	f: { size: 200, blur: 0.35, flakes: [[130.0, 180.9, 0.61, 0.5], [92.0, 167.1, 0.59, 0.4], [14.1, 49.5, 0.87, 0.68], [114.4, 66.8, 0.52, 0.69]] },
	m: { size: 260, blur: 0.6, flakes: [[33.4, 243.2, 1.51, 0.79], [98.7, 6.2, 1.73, 0.71]] },
	n: { size: 380, blur: 1.3, flakes: [[260.9, 242.5, 3.11, 0.94]] },
	storm: { size: 160, blur: 0.3, flakes: [[39.2, 54.5, 0.86, 0.58], [121.5, 17.9, 0.64, 0.78]] }
};

/** The site's density (0.01-0.08) for an amount (1-100); 50 is 0.02. */
export function snowDensity(amount: number): number {
	const a = Math.max(1, Math.min(100, Math.round(amount)));
	return a <= 50 ? 0.01 + ((a - 1) / 49) * 0.01 : 0.02 + ((a - 50) / 50) * 0.06;
}

/** One layer's tile as a CSS url(), thinned or thickened to the amount. */
export function snowTile(layer: keyof typeof SNOW_LAYERS, amount = 50): string {
	const L = SNOW_LAYERS[layer];
	const k = snowDensity(amount) / 0.02;
	const n = Math.max(1, Math.round(L.flakes.length * k));
	const op = Math.min(1.2, Math.max(0.8, 0.8 + 0.4 * (Math.max(0, Math.min(100, amount)) / 100)));
	const flakes = L.flakes.slice(0, n);
	const rs = L.flakes.map((f) => f[2]), os = L.flakes.map((f) => f[3]);
	const [rLo, rHi, oLo, oHi] = [Math.min(...rs) * 0.9, Math.max(...rs) * 1.1, Math.min(...os), Math.max(...os)];
	let seed = L.size * 7919 + 17;
	const rnd = () => ((seed = (seed * 16807) % 2147483647) / 2147483647);
	while (flakes.length < n) flakes.push([rnd() * L.size, rnd() * L.size, rLo + rnd() * (rHi - rLo), oLo + rnd() * (oHi - oLo)]);
	const dots = flakes.map(([x, y, r, o]) => `<circle cx='${x.toFixed(1)}' cy='${y.toFixed(1)}' r='${r.toFixed(2)}' fill='#fff' fill-opacity='${Math.min(1, o * op).toFixed(2)}'/>`).join('');
	const s = L.size;
	const svg = `<svg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 ${s} ${s}' width='${s}' height='${s}'><defs><filter id='b' x='-50%' y='-50%' width='200%' height='200%'><feGaussianBlur stdDeviation='${L.blur}'/></filter></defs><g filter='url(#b)'></g>${dots}</svg>`;
	return `url("data:image/svg+xml;utf8,${encodeURIComponent(svg)}")`;
}

/** The three named snow levels the amount maps to (the editor shows the name): Barely snow is the far layer only and thin,
 *  Regular is the site's own snow (amount 50, as before), Snowstorm is every layer thick and faster. */
export type SnowLevel = 'barely' | 'regular' | 'storm';
export function snowLevel(amount: number): SnowLevel {
	return amount < 34 ? 'barely' : amount < 67 ? 'regular' : 'storm';
}
/** The tile density each level draws at. */
export const SNOW_LEVEL_AMOUNT: Record<SnowLevel, number> = { barely: 30, regular: 50, storm: 100 };
