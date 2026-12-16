<!-- A theme's particles inside one Themes card. The same drawing as ThemeParticles.svelte (particles.ts, snow.ts,
     the Glass orbs), sized to the card's 1280×720 page and drawn at the card's real pixel size, so a small card costs little.
     `play` false: one frame is drawn and held (snow and orbs hold still). Off under Reduce motion (device or app). -->
<script lang="ts">
	import { untrack } from 'svelte';
	import { KIND_PARAMS, budget, COLOURS, draw, isKind, makeSprite, newEnv, setupCode, spawn, step, stepEnv, type Kind, type Particle } from './particles.ts';
	import { SNOW_LEVEL_AMOUNT, snowLevel, snowTile } from './snow.ts';
	import { flockAquarium, loadFishArt } from './particles-aquarium.ts';

	let { root, play, scale, k: kindName, amount = 50, tint, still = false, size = 1, speed = 1 }: { root: HTMLElement; play: boolean; scale: number; k?: string; amount?: number; tint?: string; still?: boolean; size?: number; speed?: number } = $props();
	const W = 1280, H = 720;

	const kind = $derived<Kind | null>(isKind(kindName) ? kindName : null);
	const a = $derived(Math.max(0, Math.min(100, amount)) / 50);
	const motionOff = typeof matchMedia !== 'undefined' && (matchMedia('(prefers-reduced-motion: reduce)').matches || document.documentElement.dataset.motion === 'reduce');
	// `still`: under Reduce motion hold one frame instead of drawing nothing (the theme editor's preview).
	const reduced = $derived(motionOff && !still);
	const playing = $derived(play && !motionOff);
	const css = $derived(kind === 'snow' || kind === 'orbs');
	const lvl = $derived(snowLevel(Math.max(1, Math.min(100, Math.round(a * 50)))));
	const tiles = $derived(kind === 'snow' ? { f: snowTile('f', SNOW_LEVEL_AMOUNT[lvl]), m: snowTile('m', SNOW_LEVEL_AMOUNT[lvl]), n: snowTile('n', SNOW_LEVEL_AMOUNT[lvl]) } : null);
	let canvas = $state<HTMLCanvasElement | null>(null);
	// The amount as the running loop reads it: a change adds or drops particles in place instead of starting over.
	let liveA = 1;
	// Held still: the last frame function, so an amount change redraws the held frame.
	let held: ((now: number) => void) | null = null;
	$effect(() => {
		liveA = a;
		if (held) requestAnimationFrame(held);
	});

	$effect(() => {
		root.toggleAttribute('data-particles-idle', !kind || reduced || !playing);
	});

	$effect(() => {
		if (!canvas || !kind || css || reduced) return;
		const k = kind, on = playing, tc = tint, sz = size, spd = speed;
		let amt = untrack(() => a);
		const ctx = canvas.getContext('2d');
		if (!ctx) return;
		// Drawn at the card's real size: a 300px-wide card draws a quarter of the pixels.
		const dpr = Math.min(1.5, Math.max(0.2, scale * (devicePixelRatio || 1)));
		canvas.width = Math.round(W * dpr);
		canvas.height = Math.round(H * dpr);
		ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
		if (k === 'code') setupCode(ctx);
		const s = getComputedStyle(root);
		const colours = COLOURS[k].map((n) => tc || (n.startsWith('#') ? n : s.getPropertyValue(`--${n}`).trim()) || '#888888');
		const drawMode = s.getPropertyValue('--particles-draw').trim() || KIND_PARAMS[k]?.drawMode || 'auto';
		const dark = root.dataset.theme === 'dark' || drawMode === 'dark';
		const pace = (Number.parseFloat(s.getPropertyValue('--particles-pace')) || KIND_PARAMS[k]?.pace || 1) * spd;
		const spriteDir = s.getPropertyValue('--particles-sprites').trim().replace(/^"|"$/g, '');
		const fish = k === 'aquarium' ? loadFishArt(spriteDir) : null;
		const sprites = new Map<string, CanvasImageSource | null>();
		const sprite = (c: string) => (sprites.has(c) ? sprites.get(c)! : (sprites.set(c, makeSprite(c)), sprites.get(c)!));
		const env = newEnv();
		// Fewer particles than a full page: the card is small, and a third of the count still reads the same.
		// The code is one drop per column and the tank is laid out by count, so both keep the full page count (a third would thin them).
		const count = () => (k === 'code' || k === 'aquarium' ? budget(k, W, H, amt, 400) : Math.max(8, Math.round(budget(k, W, H, amt, 400) / 3)));
		let ps: Particle[] = Array.from({ length: count() }, (_, i) => spawn(k, W, H, Math.random, true, i, amt, sz));
		let raf = 0, last = performance.now();
		const frame = (now: number) => {
			const dt = Math.min(0.05, (now - last) / 1000) * pace;
			last = now;
			const t = (now / 1000) * pace;
			if (liveA !== amt) {
				amt = liveA;
				const n = count();
				// The tank is laid out by index, so it starts over; the rest keep who is already on screen.
				if (k === 'aquarium') ps = Array.from({ length: n }, (_, i) => spawn(k, W, H, Math.random, true, i, amt, sz));
				else if (n > ps.length) ps = ps.concat(Array.from({ length: n - ps.length }, (_, j) => spawn(k, W, H, Math.random, true, ps.length + j, amt, sz)));
				else ps = ps.slice(0, n);
				if (!on) for (let i = 0; i < 20; i++) for (let j = 0; j < ps.length; j++) if (!step(k, ps[j], 0.05, i * 0.05, W, H, Math.random, 0)) ps[j] = spawn(k, W, H, Math.random, false, j, amt, sz);
			}
			stepEnv(env, k, dt, t, W, H, Math.random);
			if (fish) flockAquarium(ps);
			for (let i = 0; i < ps.length; i++) if (!step(k, ps[i], dt, t, W, H, Math.random, env.wind)) ps[i] = spawn(k, W, H, Math.random, false, i, amt, sz);
			draw(ctx, k, ps, colours, t, W, H, dark, { layer: 'all', alpha: 1, dt, sprite, env, a: amt, fish, dpr, size: sz });
			if (on) raf = requestAnimationFrame(frame);
			else held = frame;
		};
		// Held still: a few steps so the drawing has settled in, then one frame.
		if (!on) for (let i = 0; i < 20; i++) stepEnv(env, k, 0.05, i * 0.05, W, H, Math.random);
		raf = requestAnimationFrame(frame);
		return () => {
			cancelAnimationFrame(raf);
			held = null;
		};
	});
</script>

{#if kind && !reduced}
	{#if kind === 'snow' && tiles}
		<div class="xs-sky" class:held={!playing} class:tinted={!!tint} style:--tint={tint} style:--sz={size} style:--sp={speed} aria-hidden="true" data-part="snow">
			<div class="xs-snow f" style:background-image={tint ? undefined : tiles.f} style:--tile={tiles.f}></div>{#if lvl !== 'barely'}<div class="xs-snow m" style:background-image={tint ? undefined : tiles.m} style:--tile={tiles.m}></div><div class="xs-snow n" style:background-image={tint ? undefined : tiles.n} style:--tile={tiles.n}></div>{/if}
		</div>
	{:else if kind === 'orbs'}
		<div class="orbs" class:held={!playing} style={tint ? `--accent:${tint};--info:${tint};--fail:${tint}` : undefined} style:--orb-s={0.95 * size} style:--sp={speed} aria-hidden="true" data-part="background"><i class="o1"></i>{#if a >= 0.4}<i class="o2"></i>{/if}{#if a >= 0.8}<i class="o3"></i>{/if}{#if a >= 1.3}<i class="o4"></i>{/if}</div>
	{:else}
		<canvas bind:this={canvas} class="particles" aria-hidden="true" data-part="particles"></canvas>
	{/if}
{/if}

<style>
	.particles { position: absolute; inset: 0; z-index: 0; width: 1280px; height: 720px; pointer-events: none; }
	.held, .held * { animation-play-state: paused !important; }
	.xs-sky { position: absolute; inset: 0; z-index: 55; overflow: hidden; pointer-events: none; filter: drop-shadow(0 0 .6px rgb(70 85 110 / .55)); }
	.xs-snow { position: absolute; left: -40px; right: -40px; top: -380px; bottom: 0; background-repeat: repeat; will-change: transform; }
	/* A chosen colour: the same flake tiles used as a mask over that colour. */
	.tinted .xs-snow { background-color: var(--tint); -webkit-mask-image: var(--tile); mask-image: var(--tile); -webkit-mask-size: inherit; mask-size: inherit; }
	.tinted .xs-snow.f { mask-size: calc(200px * var(--sz, 1)); -webkit-mask-size: calc(200px * var(--sz, 1)); }
	.tinted .xs-snow.m { mask-size: calc(260px * var(--sz, 1)); -webkit-mask-size: calc(260px * var(--sz, 1)); mask-position: 90px 40px; }
	.tinted .xs-snow.n { mask-size: calc(380px * var(--sz, 1)); -webkit-mask-size: calc(380px * var(--sz, 1)); mask-position: 150px 210px; }
	/* Size scales the flake tiles; Speed divides the fall time. */
	.xs-snow { top: calc(-380px * var(--sz, 1)); }
	.xs-snow.f { background-size: calc(200px * var(--sz, 1)); animation: xs-f calc(18.44s / var(--sp, 1)) linear infinite; }
	.xs-snow.m { background-size: calc(260px * var(--sz, 1)); background-position: 90px 40px; animation: xs-m calc(8.511s / var(--sp, 1)) linear infinite; }
	.xs-snow.n { background-size: calc(380px * var(--sz, 1)); background-position: 150px 210px; animation: xs-n calc(4.255s / var(--sp, 1)) linear infinite; }
	@keyframes xs-f { to { transform: translateY(calc(200px * var(--sz, 1))); } }
	@keyframes xs-m { to { transform: translateY(calc(260px * var(--sz, 1))); } }
	@keyframes xs-n { to { transform: translateY(calc(380px * var(--sz, 1))); } }
	/* The orbs in 1280×720 page units (the full page uses vmax). */
	.orbs { position: absolute; inset: 0; z-index: 0; overflow: hidden; pointer-events: none; }
	.orbs i { position: absolute; width: 717px; height: 717px; border-radius: 50%; scale: var(--orb-s, 1); transition: scale .4s ease; will-change: transform; animation: orb calc(55s / var(--sp, 1)) ease-in-out infinite alternate, orbBreathe calc(11s / var(--sp, 1)) ease-in-out infinite alternate; }
	.orbs .o1 { left: -179px; top: -230px; background: radial-gradient(closest-side, color-mix(in srgb, var(--accent) var(--orb-mix, 30%), transparent), transparent 70%); }
	.orbs .o2 { right: -205px; top: -77px; width: 614px; height: 614px; background: radial-gradient(closest-side, color-mix(in srgb, var(--info) var(--orb-mix, 30%), transparent), transparent 70%); animation-duration: calc(47s / var(--sp, 1)); animation-delay: -12s; }
	.orbs .o3 { left: 230px; bottom: -333px; width: 768px; height: 768px; background: radial-gradient(closest-side, color-mix(in srgb, color-mix(in srgb, var(--accent), var(--fail) 55%) calc(var(--orb-mix, 30%) * .8), transparent), transparent 70%); animation-duration: calc(68s / var(--sp, 1)); animation-delay: -30s; }
	.orbs .o4 { right: -102px; bottom: -256px; width: 538px; height: 538px; background: radial-gradient(closest-side, color-mix(in srgb, var(--accent) calc(var(--orb-mix, 30%) * .7), color-mix(in srgb, var(--info) 30%, transparent)), transparent); animation-duration: calc(41s / var(--sp, 1)); animation-delay: -20s; }
	@keyframes orbBreathe { from { opacity: .7; } to { opacity: 1; } }
	@keyframes orb { 0% { transform: translate(0, 0) scale(1); } 50% { transform: translate(102px, 77px) scale(1.08); } 100% { transform: translate(-77px, 128px) scale(.94); } }
</style>
