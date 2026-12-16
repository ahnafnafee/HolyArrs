<!-- The theme's particles. Snow is the holyarrs.com snow (CSS tiles from snow.ts, thinned or thickened by the amount); the Glass orbs
     are four soft CSS blobs; every other kind is drawn on a canvas behind the page, and the near layer of some kinds on a second canvas
     over it (sparse and half see-through, like the snow). Never in the way: no pointer, hidden from screen readers. Off with Reduce
     motion (device or app), with Show particles off, at amount 0, and while the tab is hidden. -->
<script lang="ts">
	import { onMount, untrack } from 'svelte';
	import { particlesPref } from './particles-pref.svelte.ts';
	import { KIND_PARAMS, amountFactor, budget, capsFor, COLOURS, draw, FRONT, isKind, makeSprite, newEnv, setupCode, spawn, step, stepEnv, type Caps, type Kind, type Particle } from './particles.ts';
	import { SNOW_LEVEL_AMOUNT, snowLevel, snowTile } from './snow.ts';
	import { flockAquarium, loadFishArt } from './particles-aquarium.ts';
	import ThemeBackdrop from './ThemeBackdrop.svelte';
	import OwnParticles from './OwnParticles.svelte';
	import { tabIcon, type PartSpec } from './theme-custom.svelte.ts';
	import { activeTheme } from './theme.svelte.ts';

	let canvas = $state<HTMLCanvasElement | null>(null);
	let front = $state<HTMLCanvasElement | null>(null);
	let kind = $state<Kind | null>(null);
	let themeAmount = $state(50);
	// The editor's shared Size and Speed (draft.effects.size/speed), handed over on the page root.
	let pSize = $state(1), pSpeed = $state(1);
	let still = $state(false);
	let hidden = $state(false);
	let darkMode = $state(false);
	// The theme in use, for its backdrop; re-read whenever the page's theme attributes change.
	let backdropFile = $state<ReturnType<typeof activeTheme> | null>(null);
	let ownParts = $state<PartSpec | null>(null);
	let caps = $state<Caps>({ maxA: 2, maxCount: 400, dpr: 2 });

	// The person's slider is 0-100 with 50 the theme's own, so it reads as percent ×2.
	const a = $derived(amountFactor(themeAmount, particlesPref.amount * 2, caps.maxA));
	const on = $derived(!!kind && particlesPref.on && a > 0);
	const css = $derived(kind === 'snow' || kind === 'orbs');
	const running = $derived(on && !css && !still && !hidden);
	const hasFront = $derived(!!kind && FRONT.has(kind) && kind !== 'snow');
	// Snow's amount on the site's own 0-100 scale.
	const snowLvl = $derived(snowLevel(Math.max(1, Math.min(100, Math.round(a * 50)))));
	const snowAmount = $derived(SNOW_LEVEL_AMOUNT[snowLvl]);
	const tiles = $derived(kind === 'snow' ? { f: snowTile('f', snowAmount), m: snowTile('m', snowAmount), n: snowTile('n', snowAmount), storm: snowTile('storm', snowAmount) } : null);

	onMount(() => {
		const root = document.documentElement;
		const mq = matchMedia('(prefers-reduced-motion: reduce)');
		const coarse = matchMedia('(pointer: coarse)');
		const read = () => {
			const k = root.dataset.particles;
			kind = isKind(k) ? k : null;
			const n = Number.parseInt(root.dataset.particlesAmount ?? '', 10);
			themeAmount = Number.isFinite(n) ? Math.max(0, Math.min(100, n)) : 50;
			pSize = Number.parseFloat(root.dataset.particlesSize ?? '') || 1;
			pSpeed = Number.parseFloat(root.dataset.particlesSpeed ?? '') || 1;
			still = mq.matches || root.dataset.motion === 'reduce';
			darkMode = root.dataset.theme === 'dark';
			const f = activeTheme();
			backdropFile = f.backdrop || f.custom?.bg ? f : null;
			ownParts = f.custom?.particles?.on ? f.custom.particles : null;
			tabIcon(f.custom);
		};
		const device = () => {
			const nav = navigator as Navigator & { deviceMemory?: number; connection?: { saveData?: boolean } };
			const c = capsFor({ coarse: coarse.matches, width: window.innerWidth, cores: nav.hardwareConcurrency, memory: nav.deviceMemory, saveData: nav.connection?.saveData });
			// Only a real change restarts the drawing; a phone's address bar resizes the window all the time.
			if (c.maxA !== caps.maxA || c.maxCount !== caps.maxCount || c.dpr !== caps.dpr) caps = c;
		};
		read();
		device();
		hidden = document.hidden;
		const mo = new MutationObserver(read);
		mo.observe(root, { attributes: true, attributeFilter: ['data-particles', 'data-particles-amount', 'data-particles-size', 'data-particles-speed', 'data-motion', 'data-theme', 'style'] });
		mq.addEventListener?.('change', read);
		coarse.addEventListener?.('change', device);
		window.addEventListener('resize', device);
		return () => {
			mo.disconnect();
			mq.removeEventListener?.('change', read);
			coarse.removeEventListener?.('change', device);
			window.removeEventListener('resize', device);
		};
	});

	// Cards are see-through only while something is drawn behind them (tokens.css --card-veil).
	$effect(() => {
		const root = document.documentElement;
		if (on && !still) delete root.dataset.particlesIdle;
		else root.dataset.particlesIdle = '';
	});

	// The amount as the running loop reads it: a change adds or drops particles in place instead of starting over.
	let liveA = 1;
	$effect(() => {
		liveA = a;
	});

	$effect(() => {
		if (!running || !canvas || !kind) return;
		const k = kind, sz = pSize, spd = pSpeed;
		let amt = untrack(() => a);
		const cap = caps;
		const cv = canvas;
		const fv = hasFront ? front : null;
		const ctx = cv.getContext('2d');
		const fctx = fv?.getContext('2d') ?? null;
		if (!ctx) return;
		const root = document.documentElement;
		const env = newEnv();
		// The tank's fish pictures: fetched only while the tank shows.
		const spriteDir = getComputedStyle(root).getPropertyValue('--particles-sprites').trim().replace(/^"|"$/g, '');
		const fish = k === 'aquarium' ? loadFishArt(spriteDir) : null;
		let dprNow = 1;
		const sprites = new Map<string, CanvasImageSource | null>();
		const sprite = (c: string) => {
			if (!sprites.has(c)) sprites.set(c, makeSprite(c));
			return sprites.get(c) ?? null;
		};
		let w = 0, h = 0, dark = false, pace = 1, colours: string[] = [], ps: Particle[] = [];
		// The frame watchdog: a quarter fewer particles when frames run long, up to three times; back one step after 10 s of easy frames.
		let level = 0, easy = 0, frames = 0, sum = 0;
		const count = () => Math.round(budget(k, w, h, amt, cap.maxCount) * Math.pow(0.75, level));
		const css = () => {
			const s = getComputedStyle(root);
			colours = COLOURS[k].map((n) => (n.startsWith('#') ? n : s.getPropertyValue(`--${n}`).trim()) || '#888888');
			sprites.clear();
			// The theme's particle parameters (theme-apply.ts), else the kind's own: a dark draw mode draws bright in both modes.
			const drawMode = s.getPropertyValue('--particles-draw').trim() || KIND_PARAMS[k]?.drawMode || 'auto';
			dark = root.dataset.theme === 'dark' || drawMode === 'dark';
			// The theme's own motion setting paces the particles too.
			// A fixed pace (the theme's particles.pace, or the kind's own) wins over the theme motion.
			const fixedPace = Number.parseFloat(s.getPropertyValue('--particles-pace')) || KIND_PARAMS[k]?.pace || 0;
			pace = (fixedPace > 0 ? fixedPace : root.dataset.themeMotion === 'calm' ? 0.75 : root.dataset.themeMotion === 'lively' ? 1.2 : 1) * spd;
		};
		const fit = (c: HTMLCanvasElement, x: CanvasRenderingContext2D, dpr: number) => {
			const cw = Math.round(w * dpr), ch = Math.round(h * dpr);
			// Setting a canvas size wipes it, so only do that when the size really changed.
			if (c.width === cw && c.height === ch) return;
			c.width = cw;
			c.height = ch;
			x.setTransform(dpr, 0, 0, dpr, 0, 0);
			if (k === 'code') setupCode(x);
		};
		const refill = (n: number) => {
			// The tank is laid out by index, so it starts over; the rest (the code too) keep who is already on screen.
			if (k === 'aquarium' || n > ps.length) ps = Array.from({ length: n }, (_, i) => (i < ps.length && k !== 'aquarium' ? ps[i] : spawn(k, w, h, Math.random, true, i, amt, sz)));
			else ps = ps.slice(0, n);
		};
		const size = () => {
			const dpr = Math.min(window.devicePixelRatio || 1, cap.dpr);
			dprNow = dpr;
			fish?.cache.clear();
			const nw = document.documentElement.clientWidth || window.innerWidth;
			// The code only ever grows taller, so a phone's address bar showing or hiding doesn't wipe the rain.
			const nh = k === 'code' && nw === w ? Math.max(h, window.innerHeight) : window.innerHeight;
			const changed = nw !== w || nh !== h;
			w = nw;
			h = nh;
			fit(cv, ctx, dpr);
			if (fv && fctx) fit(fv, fctx, dpr);
			// Only start over when the count changes, so a phone's address bar showing or hiding doesn't make everything jump.
			const n = count();
			if (n !== ps.length || (changed && (k === 'aquarium' || k === 'code'))) {
				ps = [];
				refill(n);
			} else ps = ps.map((p, i) => (p.x > w + 80 || p.y > h + 80 ? spawn(k, w, h, Math.random, true, i, amt, sz) : p));
		};
		css();
		size();
		// Palette changes (light/dark, accent, the editor's draft) recolour without starting over.
		const mo = new MutationObserver(css);
		mo.observe(root, { attributes: true, attributeFilter: ['data-theme', 'data-theme-motion', 'style'] });
		let alpha = 0.7 + 0.3 * Math.min(amt, 1);
		let raf = 0, last = performance.now();
		const frame = (now: number) => {
			const gap = now - last;
			const dt = Math.min(0.05, gap / 1000) * pace;
			last = now;
			const t = (now / 1000) * pace;
			if (liveA !== amt) {
				amt = liveA;
				alpha = 0.7 + 0.3 * Math.min(amt, 1);
				refill(count());
			}
			stepEnv(env, k, dt, t, w, h, Math.random);
			if (fish) flockAquarium(ps);
			for (let i = 0; i < ps.length; i++) {
				if (!step(k, ps[i], dt, t, w, h, Math.random, env.wind)) ps[i] = spawn(k, w, h, Math.random, false, i, amt, sz);
			}
			draw(ctx, k, ps, colours, t, w, h, dark, { layer: fctx ? 'back' : 'all', alpha, dt, sprite, env, a: amt, fish, dpr: dprNow, size: sz });
			if (fctx) draw(fctx, k, ps, colours, t, w, h, dark, { layer: 'front', alpha, dt, sprite, env, a: amt, size: sz });
			sum += gap;
			if (++frames === 60) {
				const avg = sum / 60;
				frames = sum = 0;
				if (avg > 20 && level < 3) {
					level++;
					easy = 0;
					refill(count());
				} else if (avg < 12 && level > 0) {
					// About 10 s of 60-frame windows.
					if (++easy >= 10) (level--, (easy = 0), refill(count()));
				} else easy = 0;
			}
			raf = requestAnimationFrame(frame);
		};
		raf = requestAnimationFrame(frame);
		let timer = 0;
		const resized = () => {
			clearTimeout(timer);
			timer = window.setTimeout(size, 150);
		};
		window.addEventListener('resize', resized);
		return () => {
			cancelAnimationFrame(raf);
			clearTimeout(timer);
			mo.disconnect();
			window.removeEventListener('resize', resized);
			ctx.clearRect(0, 0, w, h);
			fctx?.clearRect(0, 0, w, h);
		};
	});
</script>

<svelte:document onvisibilitychange={() => (hidden = document.hidden)} />

{#if ownParts && particlesPref.on}<OwnParticles spec={ownParts} amount={themeAmount} play={!still && !hidden} fixed={true} />{/if}
{#if backdropFile}<ThemeBackdrop file={backdropFile} dark={darkMode} still={still || !particlesPref.on} {hidden} />{/if}

{#if kind === 'snow' && on && !still && tiles}
	<!-- holyarrs.com's snow: the site's "light" preset (speed 141, edge 100) worked out ahead of time; density from the amount. -->
	<div class="xs-sky" aria-hidden="true" data-testid="theme-particles" data-kind="snow" style:--sz={pSize} style:--sp={pSpeed} data-amount={snowAmount} data-level={snowLvl}>
		<div class="xs-snow f" style:background-image={tiles.f}></div>{#if snowLvl !== 'barely'}<div class="xs-snow m" style:background-image={tiles.m}></div><div class="xs-snow n" style:background-image={tiles.n}></div><div class="xs-storm" style:background-image={tiles.storm}></div>{/if}
	</div>
{:else if kind === 'orbs' && on && !still}
	<!-- Glass's backdrop: four big soft blobs in the accent, info and ok colours, drifting over a minute. -->
	<div class="orbs" aria-hidden="true" data-testid="theme-particles" data-kind="orbs" style:--orb-s={0.95 * pSize} style:--sp={pSpeed}>
		<!-- Amount: how many glows (1-4); Size: how big; Speed: how fast they drift. -->
		<i class="o1"></i>{#if a >= 0.4}<i class="o2"></i>{/if}{#if a >= 0.8}<i class="o3"></i>{/if}{#if a >= 1.3}<i class="o4"></i>{/if}
	</div>
{:else if on && !still && !css}
	<canvas bind:this={canvas} class="particles" aria-hidden="true" data-testid="theme-particles" data-kind={kind}></canvas>
	{#if hasFront}<canvas bind:this={front} class="particles near" aria-hidden="true"></canvas>{/if}
{/if}

<style>
	/* Fades in when a theme with particles is picked, so the drawing never pops on. */
	.particles { position: fixed; inset: 0; z-index: -1; width: 100%; height: 100%; pointer-events: none; opacity: 1; transition: opacity 400ms var(--ease-out, ease-out); }
	/* The near layer floats over the page, under menus and dialogs. */
	.particles.near { z-index: 50; }
	@starting-style { .particles { opacity: 0; } }
	@media (prefers-reduced-motion: reduce) { .particles { display: none; } }
	:global(html[data-motion='reduce']) .particles { display: none; }
	/* holyarrs.com snow (seasonal-hero.css + seasonal-hero.js, preset "light"): durations divided by the 1.41 playback rate,
	   and the site's drop-shadow edge so flakes show on light backgrounds. The tiles come from snow.ts. */
	.xs-sky { position: fixed; inset: 0; z-index: 55; overflow: hidden; pointer-events: none; filter: drop-shadow(0 0 .6px rgb(70 85 110 / .55)) drop-shadow(0 1px 1px rgb(70 85 110 / .25)); }
	.xs-snow { position: absolute; left: -40px; right: -40px; top: calc(-380px * var(--sz, 1)); bottom: 0; background-repeat: repeat; will-change: transform; }
	.xs-snow.f { background-size: calc(200px * var(--sz, 1)); animation: xs-f calc(18.44s / var(--sp, 1)) linear infinite; z-index: 1; }
	.xs-snow.m { background-size: calc(260px * var(--sz, 1)); background-position: 90px 40px; animation: xs-m calc(8.511s / var(--sp, 1)) linear infinite, xs-sway 2.128s ease-in-out infinite alternate; z-index: 3; }
	.xs-snow.n { background-size: calc(380px * var(--sz, 1)); background-position: 150px 210px; animation: xs-n calc(4.255s / var(--sp, 1)) linear infinite, xs-sway 1.702s ease-in-out infinite alternate; z-index: 4; }
	/* Snowstorm: the same layers, a third faster. */
	.xs-sky[data-level='storm'] .xs-snow.f { animation-duration: 12.29s; }
	.xs-sky[data-level='storm'] .xs-snow.m { animation-duration: 5.674s, 1.419s; }
	.xs-sky[data-level='storm'] .xs-snow.n { animation-duration: 2.837s, 1.135s; }
	.xs-sky[data-level='storm'] .xs-storm { animation-duration: 1.371s; }
	.xs-storm { position: absolute; left: -320px; right: -40px; top: -340px; bottom: 0; z-index: 3; background-position: 0 0; background-size: 160px 160px; background-repeat: repeat; will-change: transform; animation: xs-wind 2.057s linear infinite; }
	@keyframes xs-f { to { transform: translateY(calc(200px * var(--sz, 1))); } }
	@keyframes xs-m { to { transform: translateY(calc(260px * var(--sz, 1))); } }
	@keyframes xs-n { to { transform: translateY(calc(380px * var(--sz, 1))); } }
	@keyframes xs-sway { from { translate: -10px 0; } to { translate: 10px 0; } }
	@keyframes xs-wind { to { transform: translate(160px, 160px); } }
	@media (prefers-reduced-motion: reduce) { .xs-sky { display: none; } }
	:global(html[data-motion='reduce']) .xs-sky { display: none; }
	/* Glass orbs: composited transforms only (no repaint per frame), blurred once by the browser as a layer. */
	.orbs { position: fixed; inset: 0; z-index: -1; overflow: hidden; pointer-events: none; opacity: var(--orb-a, 1); }
	.orbs i { position: absolute; width: 56vmax; height: 56vmax; border-radius: 50%; scale: var(--orb-s, 1); transition: scale .4s ease; will-change: transform; animation: orb calc(55s / var(--sp, 1)) ease-in-out infinite alternate, orbBreathe calc(11s / var(--sp, 1)) ease-in-out infinite alternate; }
	.orbs .o1 { left: -14vmax; top: -18vmax; background: radial-gradient(closest-side, color-mix(in srgb, var(--accent) var(--orb-mix, 30%), transparent), transparent 70%); }
	.orbs .o2 { right: -16vmax; top: -6vmax; width: 48vmax; height: 48vmax; background: radial-gradient(closest-side, color-mix(in srgb, var(--info) var(--orb-mix, 30%), transparent), transparent 70%); animation-duration: calc(47s / var(--sp, 1)); animation-delay: -12s; }
	.orbs .o3 { left: 18vmax; bottom: -26vmax; width: 60vmax; height: 60vmax; background: radial-gradient(closest-side, color-mix(in srgb, color-mix(in srgb, var(--accent), var(--fail) 55%) calc(var(--orb-mix, 30%) * .8), transparent), transparent 70%); animation-duration: calc(68s / var(--sp, 1)); animation-delay: -30s; }
	.orbs .o4 { right: -8vmax; bottom: -20vmax; width: 42vmax; height: 42vmax; background: radial-gradient(closest-side, color-mix(in srgb, var(--accent) calc(var(--orb-mix, 30%) * .7), color-mix(in srgb, var(--info) 30%, transparent)), transparent); animation-duration: calc(41s / var(--sp, 1)); animation-delay: -20s; }
	@keyframes orbBreathe { from { opacity: .7; } to { opacity: 1; } }
	@keyframes orb { 0% { transform: translate(0, 0) scale(1); } 50% { transform: translate(8vmax, 6vmax) scale(1.08); } 100% { transform: translate(-6vmax, 10vmax) scale(.94); } }
	@media (prefers-reduced-motion: reduce) { .orbs { display: none; } }
</style>
