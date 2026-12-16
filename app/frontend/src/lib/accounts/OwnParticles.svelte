<!-- A person's own particles (theme "custom.particles"): their pictures, a quick shape or a character, moving one of
     five ways. At most 150. Still under Reduce motion (device or app) and while the tab is hidden. Decorative: no pointer, hidden from
     screen readers. -->
<script lang="ts">
	import { onMount } from 'svelte';
	import { mediaUrl, type PartSpec } from './theme-custom.svelte.ts';

	let { spec, amount = 50, play = true, fixed = false }: { spec: PartSpec; amount?: number; play?: boolean; fixed?: boolean } = $props();

	let cv = $state<HTMLCanvasElement | null>(null);
	let hidden = $state(false);
	const reduce = typeof matchMedia !== 'undefined' && matchMedia('(prefers-reduced-motion: reduce)').matches;
	const count = $derived(Math.max(0, Math.min(150, Math.round(amount * 1.5))));
	const urls = $derived(spec.files.map((f) => mediaUrl(f)).filter(Boolean));

	const PATHS: Record<string, string> = {
		star: 'M0-1L.29-.4L.95-.31L.47.15L.59.81L0 .5L-.59.81L-.47.15L-.95-.31L-.29-.4Z',
		heart: 'M0 .9C-.9.3-1-.2-.8-.55C-.55-.95 0-.75 0-.4C0-.75 .55-.95 .8-.55C1-.2 .9.3 0 .9Z',
		leaf: 'M0-1C.7-.5 .7.4 0 1C-.7.4-.7-.5 0-1Z',
		sparkle: 'M0-1Q.12-.12 1 0Q.12 .12 0 1Q-.12 .12-1 0Q-.12-.12 0-1Z'
	};

	type P = { x: number; y: number; s: number; v: number; a: number; r: number; vr: number; img: number; ph: number };

	onMount(() => {
		const vis = () => (hidden = document.hidden);
		document.addEventListener('visibilitychange', vis);
		return () => document.removeEventListener('visibilitychange', vis);
	});

	$effect(() => {
		const c = cv;
		if (!c) return;
		const s = $state.snapshot(spec) as PartSpec;
		const n = count;
		const pics = urls.map((u) => Object.assign(new Image(), { src: u }));
		const moving = play && !hidden && !reduce && !document.documentElement.matches('[data-motion="reduce"]');
		const g = c.getContext('2d')!;
		const box = c.getBoundingClientRect();
		const dpr = Math.min(2, devicePixelRatio || 1);
		const W = (c.width = Math.max(1, Math.round((fixed ? innerWidth : c.offsetWidth || box.width) * dpr)));
		const H = (c.height = Math.max(1, Math.round((fixed ? innerHeight : c.offsetHeight || box.height) * dpr)));
		const cs = getComputedStyle(c);
		const tint = s.tint === 'accent' ? cs.getPropertyValue('--accent').trim() : s.tint === 'text' ? cs.getPropertyValue('--text').trim() : s.tint === 'custom' ? s.colour : '#ffffff';
		const rnd = (a: number, b: number) => a + Math.random() * (b - a);
		const ps: P[] = Array.from({ length: n }, () => ({ x: rnd(0, W), y: rnd(0, H), s: rnd(s.min, s.max) * dpr, v: rnd(0.4, 1) * s.speed * dpr, a: rnd(0, Math.PI * 2), r: rnd(0, Math.PI * 2), vr: s.spin ? rnd(-0.02, 0.02) : 0, img: Math.floor(Math.random() * Math.max(1, pics.length)), ph: rnd(0, Math.PI * 2) }));
		const drawOne = (p: P, t: number) => {
			g.save();
			g.translate(p.x, p.y);
			g.rotate(p.r);
			let alpha = s.opacity / 100;
			if (s.move === 'twinkle') alpha *= 0.35 + 0.65 * Math.abs(Math.sin(t / 900 + p.ph));
			g.globalAlpha = alpha;
			const z = p.s;
			const pic = pics[p.img];
			if (pic && pic.complete && pic.naturalWidth) g.drawImage(pic, -z / 2, -z / 2, z, z);
			else if (s.char) {
				g.fillStyle = tint;
				g.font = `${z}px system-ui, sans-serif`;
				g.textAlign = 'center';
				g.textBaseline = 'middle';
				g.fillText(s.char, 0, 0);
			} else {
				g.fillStyle = tint;
				if (s.shape === 'dot' || !PATHS[s.shape]) { g.beginPath(); g.arc(0, 0, z / 2, 0, Math.PI * 2); g.fill(); }
				else { g.scale(z / 2, z / 2); g.fill(new Path2D(PATHS[s.shape])); }
			}
			g.restore();
		};
		const step = (p: P) => {
			const m = s.move;
			if (m === 'fall') { p.y += p.v; p.x += Math.sin(p.a += 0.01) * 0.3 * dpr; }
			else if (m === 'rise') { p.y -= p.v; p.x += Math.sin(p.a += 0.01) * 0.3 * dpr; }
			else if (m === 'drift') { p.x += p.v; p.y += Math.sin(p.a += 0.01) * 0.2 * dpr; }
			else if (m === 'float') { p.x += Math.cos(p.a += 0.004) * p.v * 0.4; p.y += Math.sin(p.a * 1.3) * p.v * 0.4; }
			p.r += p.vr;
			const e = p.s;
			if (p.y > H + e) p.y = -e; else if (p.y < -e) p.y = H + e;
			if (p.x > W + e) p.x = -e; else if (p.x < -e) p.x = W + e;
		};
		let raf = 0;
		const frame = (t: number) => {
			g.clearRect(0, 0, W, H);
			for (const p of ps) { if (moving) step(p); drawOne(p, t); }
			if (moving) raf = requestAnimationFrame(frame);
		};
		// Pictures may still be loading: draw once now and again shortly, even when still.
		frame(0);
		const late = setTimeout(() => { if (!moving) frame(0); }, 400);
		return () => { cancelAnimationFrame(raf); clearTimeout(late); };
	});
</script>

<canvas bind:this={cv} class="own-parts" class:fixed aria-hidden="true" data-testid="own-particles" data-part="particles"></canvas>

<style>
	.own-parts { position: absolute; inset: 0; width: 100%; height: 100%; pointer-events: none; z-index: 0; }
	.own-parts.fixed { position: fixed; z-index: -1; }
</style>
