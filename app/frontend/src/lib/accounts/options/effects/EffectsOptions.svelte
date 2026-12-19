<script lang="ts">
	// The theme editor's Effects page: a big live stage with the particle kinds beside it and every control below.
	import SegmentedControl from '#lib/ui/SegmentedControl.svelte';
	import { mediaUrl } from '../../theme-custom.svelte.ts';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { SCHEMA, fishOf, hasFish } from '../../theme-file.ts';
	import MiniParticles from '../../MiniParticles.svelte';
	import { loadFishArt, type FishArt } from '../../particles-aquarium.ts';
	import { budget, COLOURS, draw, isKind, makeSprite, newEnv, setupCode, spawn, step, stepEnv, type Kind, type Particle, type Env } from '../../particles.ts';

	let { draft, ownParts, setParticles, spriteUpload, upErr, amountText, mode = 'dark' }: {
		mode?: 'light' | 'dark';
		draft: any; ownParts: boolean; setParticles: (v: string) => void; spriteUpload: () => void; upErr: string | null | undefined; amountText: () => string;
	} = $props();

	const pt = $derived(draft.custom?.particles);
	const kind = $derived(ownParts ? '__own' : draft.effects.particles);
	const on = $derived(kind !== 'none');
	// The fish tank is offered only when the theme brings fish pictures.
	const KINDS = $derived([...(SCHEMA.effects.particles as readonly string[]).filter((p) => p !== 'aquarium' || hasFish(draft)), '__own']);
	const name = (p: string) => (p === '__own' ? t('accounts.theme.ed.yourOwn') : p === 'none' ? t('accounts.theme.none') : t('accounts.theme.p.' + p));
	const GLYPH: Record<string, string> = { none: '∅', snow: '❄', aquarium: '🐟', stars: '✦', fireflies: '✺', leaves: '❦', rain: '╱', code: '⌗', orbs: '●', __own: '✎' };
	const glyph = (p: string) => GLYPH[p] ?? '•';

	// The particle's colour: its own palette colours (default), or one colour for all of it.
	const TINTS = $derived(['own', 'accent', 'text', 'custom'].map((value) => ({ value, label: t('accounts.theme.fx.tint.' + value) })));
	const tintMode = $derived<string>(draft.effects.tint ?? 'own');
	let fxo = $state<HTMLElement | null>(null);
	const tintC = $derived.by(() => {
		if (!fxo || tintMode === 'own') return undefined;
		if (tintMode === 'custom') return draft.effects.tintColour ?? '#ffffff';
		return getComputedStyle(fxo).getPropertyValue(tintMode === 'accent' ? '--accent' : '--text').trim() || undefined;
	});

	// Big stage: the real engine (MiniParticles) on a 1280×720 page scaled to cover the stage.
	let sw = $state(0), sh = $state(0);
	let world = $state<HTMLElement | null>(null);
	const sc = $derived(Math.max(sw / 1280, sh / 720) || 0.3);
	let seen = $state(true);
	const motionOff = typeof matchMedia !== 'undefined' && matchMedia('(prefers-reduced-motion: reduce)').matches;
	const dark = typeof document !== 'undefined' && document.documentElement.dataset.theme === 'dark';
	$effect(() => {
		if (!fxo) return;
		const io = new IntersectionObserver(([e]) => (seen = e.isIntersecting));
		io.observe(fxo);
		return () => io.disconnect();
	});

	// Tile previews: the same engine on a small 160×96 page, one shared frame loop, paused off screen. Drawn bright (additive) so
	// thin kinds like snow and rain still read at tile size.
	const CW = 160, CH = 96;
	const fx = $derived({ size: draft.effects.size ?? 1, speed: draft.effects.speed ?? 1 });
	let spd = 1;
	$effect(() => { spd = fx.speed; });
	// The page's own particle layer (ThemeParticles) reads Size and Speed from the page root, so the page behind follows too.
	$effect(() => {
		const r = document.documentElement.dataset;
		r.particlesSize = String(fx.size); r.particlesSpeed = String(fx.speed);
		return () => { delete r.particlesSize; delete r.particlesSpeed; };
	});
	type Mini = { k: Kind; ctx: CanvasRenderingContext2D; ps: Particle[]; env: Env; cols: string[]; sprites: Map<string, CanvasImageSource | null> };
	const minis = new Set<Mini>();
	let tileFish: FishArt | undefined;
	let raf = 0, last = 0;
	const colsFor = (k: Kind) => { const st = fxo ? getComputedStyle(fxo) : null; return k === 'snow' && !tintC ? ['#ffffff', '#f1f5ff'] : COLOURS[k].map((n) => tintC || (n.startsWith('#') ? n : st?.getPropertyValue(`--${n}`).trim()) || '#888888'); };
	function paint(m: Mini, dt: number, t: number) {
		stepEnv(m.env, m.k, dt, t, CW, CH, Math.random);
		for (let i = 0; i < m.ps.length; i++) if (!step(m.k, m.ps[i], dt, t, CW, CH, Math.random, m.env.wind)) m.ps[i] = spawn(m.k, CW, CH, Math.random, false, i, 1);
		const sprite = (c: string) => (m.sprites.has(c) ? m.sprites.get(c)! : (m.sprites.set(c, makeSprite(c)), m.sprites.get(c)!));
		draw(m.ctx, m.k, m.ps, m.cols, t, CW, CH, true, { layer: 'all', alpha: 1, dt, sprite, env: m.env, a: 1, dpr: 2, fish: m.k === 'aquarium' ? (tileFish ??= loadFishArt(fishOf(draft, mode))) : undefined });
	}
	function loop(now: number) {
		const dt = Math.min(0.05, (now - last) / 1000) * spd;
		last = now;
		for (const m of minis) paint(m, dt, (now / 1000) * spd);
		raf = minis.size && seen ? requestAnimationFrame(loop) : 0;
	}
	$effect(() => {
		if (seen && minis.size && !raf && !motionOff) { last = performance.now(); raf = requestAnimationFrame(loop); }
		return () => { cancelAnimationFrame(raf); raf = 0; };
	});
	$effect(() => {
		void tintC;
		for (const m of minis) { m.cols = colsFor(m.k); if (motionOff) paint(m, 0, 1); }
	});
	function chip(cv: HTMLCanvasElement, k: Kind) {
		const ctx = cv.getContext('2d');
		if (!ctx) return;
		cv.width = CW * 2; cv.height = CH * 2;
		ctx.setTransform(2, 0, 0, 2, 0, 0);
		if (k === 'code') setupCode(ctx);
		const n = k === 'code' ? 8 : Math.min(60, Math.max(10, budget(k, CW, CH, 1)));
		const ps = Array.from({ length: n }, (_, i) => spawn(k, CW, CH, Math.random, true, i, 1));
		const m: Mini = { k, ctx, ps, env: newEnv(), cols: colsFor(k), sprites: new Map() };
		for (let i = 0; i < 40; i++) paint(m, 0.05, i * 0.05);
		minis.add(m);
		if (!raf && seen && !motionOff) { last = performance.now(); raf = requestAnimationFrame(loop); }
		return { destroy: () => minis.delete(m) };
	}
	const canvasKind = (p: string): Kind | null => (isKind(p) && p !== 'orbs' ? p : null);
	const MOVES = $derived(['fall', 'rise', 'drift', 'float', 'twinkle'].map((value) => ({ value, label: t('accounts.theme.fx.move.' + value) })));
	const SHAPES = [{ value: 'dot', label: '●' }, { value: 'star', label: '★' }, { value: 'heart', label: '♥' }, { value: 'leaf', label: '❦' }, { value: 'sparkle', label: '✦' }];
	const shapeVal = $derived(pt ? (pt.char || pt.files.length ? '' : pt.shape) : '');
	const setShape = (v: string) => { if (pt) { pt.shape = v; pt.char = ''; pt.files = []; } };

	const count = (k: string, cap: number) => (k === 'none' ? 0 : Math.min(cap, Math.max(3, Math.round(draft.effects.amount / 6))));
	const ownGlyph = $derived(pt?.on ? pt.char || (SHAPES.find((s) => s.value === pt.shape)?.label ?? '•') : '');
	const ownPic = $derived(pt?.on && pt.files.length ? mediaUrl(pt.files[0]) : undefined);
</script>

{#snippet amount()}<label class="amt"><span class="sl">{t('accounts.theme.amount')}</span><input type="range" min={SCHEMA.effects.amount[0]} max={SCHEMA.effects.amount[1]} step="5" bind:value={draft.effects.amount} data-testid="theme-editor-amount" /><output>{amountText()}</output></label>{/snippet}
{#snippet size()}<label class="amt"><span class="sl">{t('accounts.theme.fx.size')}</span><input type="range" min="0.5" max="2.5" step="0.1" value={fx.size} oninput={(e) => (draft.effects.size = +e.currentTarget.value)} /><output>×{fx.size}</output></label>{/snippet}
{#snippet speed()}<label class="amt"><span class="sl">{t('accounts.theme.fx.speed')}</span><input type="range" min="0.2" max="3" step="0.1" value={fx.speed} oninput={(e) => (draft.effects.speed = +e.currentTarget.value)} /><output>×{fx.speed}</output></label>{/snippet}
{#snippet tint()}<div class="tseg" role="radiogroup" aria-label={t('accounts.theme.fx.colour')}>{#each TINTS as o (o.value)}{@const on = tintMode === o.value}{#if o.value === 'custom'}<label class="tb" class:on><input type="radio" class="vh" name="fx-tint" checked={on} onchange={() => (draft.effects.tint = 'custom')} /><i class="dot" class:neutral={!draft.effects.tintColour} style:background={draft.effects.tintColour}></i>{o.label}<input type="color" class="vh" value={draft.effects.tintColour ?? '#ffffff'} onclick={() => (draft.effects.tint = 'custom')} oninput={(e) => { draft.effects.tint = 'custom'; draft.effects.tintColour = e.currentTarget.value; }} aria-label={t('accounts.theme.fx.customColour')} /></label>{:else}<label class="tb" class:on><input type="radio" class="vh" name="fx-tint" checked={on} onchange={() => (draft.effects.tint = o.value)} /><i class="dot" class:multi={o.value === 'own'} style:background={o.value === 'accent' ? 'var(--accent)' : o.value === 'text' ? 'var(--text)' : undefined}></i>{o.label}</label>{/if}{/each}</div>{/snippet}
{#snippet shapeCtl()}
	<div class="shp"><SegmentedControl label={t('accounts.theme.fx.shape')} size="sm" options={SHAPES} value={shapeVal} onchange={setShape} />
		<input class="pick chr" maxlength="2" placeholder="🎃" aria-label={t('accounts.theme.fx.char')} value={pt.char} oninput={(e) => { pt.char = e.currentTarget.value; }} />
		<button type="button" class="pick up" onclick={spriteUpload} title={t('accounts.theme.fx.uploadTip')}>{pt.files.length ? t('accounts.theme.fx.pics', { n: pt.files.length }) : t('accounts.theme.fx.upload')}</button></div>
{/snippet}
{#snippet moveSel()}<select class="pick" bind:value={pt.move} aria-label={t('accounts.theme.fx.movement')}>{#each MOVES as m (m.value)}<option value={m.value}>{m.label}</option>{/each}</select>{/snippet}
{#snippet opacity()}<label class="amt"><span class="sl">{t('accounts.theme.fx.opacity')}</span><input type="range" min="10" max="100" step="5" bind:value={pt.opacity} /><output>{pt.opacity}%</output></label>{/snippet}
{#snippet spin()}<label class="switch"><input type="checkbox" bind:checked={pt.spin} /><span class="sw" aria-hidden="true"></span><span>{t('accounts.theme.fx.spin')}</span></label>{/snippet}

{#snippet stage(k: string, cls = '', cap = 24)}
	<div class="stage {cls}" class:lt={cls === 'big' && mode === 'light'} style:--stage-bg={cls === 'big' ? (draft[mode]?.bg ?? null) : null} bind:clientWidth={sw} bind:clientHeight={sh} class:glass={draft.effects.glass} class:glow={draft.effects.glow} data-pat={draft.effects.pattern} data-move={k === '__own' && pt?.on ? pt.move : 'fall'} aria-hidden="true" style="--sp:{fx.speed};--op:{k === '__own' && pt?.on ? pt.opacity / 100 : 0.8}{tintC ? `;--accent:${tintC}` : ''}">
		{#if k !== '__own'}<div class="world" bind:this={world} style="transform:translate(-50%,-50%) scale({sc})">{#if world && isKind(k)}{#key k + mode}<MiniParticles root={world} play={seen} scale={sc} {k} amount={draft.effects.amount} tint={tintC} size={fx.size} speed={fx.speed} still />{/key}{/if}</div>{:else}{#each Array.from({ length: count(k, cap) }, (_, i) => i) as i (i)}<i class:spin={k === '__own' && pt?.on && pt.spin} style="--x:{(i * 37) % 96}%;--y:{(i * 23) % 85}%;--d:{(i % 7) * 0.4}s;--s:{Math.round((10 + ((i * 5) % 9)) * fx.size)}px">{#if k === '__own' && ownPic}<img src={ownPic} alt="" />{:else}{k === '__own' ? ownGlyph || glyph(k) : glyph(k)}{/if}</i>{/each}{/if}
		<span class="tag">{name(k)}</span>
	</div>
{/snippet}

<div class="fxo" bind:this={fxo}>
	<div class="lay">
		<div class="stwrap">{@render stage(kind, 'big', 48)}<button type="button" class="off" aria-pressed={!on} onclick={() => setParticles(on ? 'none' : 'snow')}>{on ? t('accounts.theme.fx.turnOff') : t('accounts.theme.fx.off')}</button></div>
		<div class="chips" role="radiogroup" aria-label={t('accounts.theme.particles')} data-testid="theme-editor-particles">{#each KINDS.filter((x) => x !== 'none') as p (p)}<button type="button" role="radio" aria-checked={kind === p} class:on={kind === p} onclick={() => setParticles(p)}><span class="g" aria-hidden="true">{#if canvasKind(p)}<canvas use:chip={canvasKind(p)!}></canvas>{:else if p === 'orbs'}<i class="corbs" style={tintC ? `--accent:${tintC};--info:${tintC}` : undefined}></i>{:else}<b>{p === '__own' && ownGlyph ? ownGlyph : glyph(p)}</b>{/if}</span><span class="n">{name(p)}</span></button>{/each}</div>
	</div>
	<div class="ctl">
		{#if pt?.on}<div class="own">{@render shapeCtl()}{@render moveSel()}{@render opacity()}{@render spin()}</div>{/if}
		{#if on}<div class="shared">{@render amount()}{@render size()}{@render speed()}{@render tint()}</div>{/if}
	</div>
	{#if upErr}<p class="uperr" role="alert">{upErr}</p>{/if}
</div>

<style>
	.fxo { display: grid; gap: 8px; min-width: 0; --row: 28px; container: fx / inline-size; }
	.pick { width: 100%; min-width: 0; height: var(--row); padding: 0 12px; border: 0; border-radius: var(--r-btn); background-color: var(--surface-2); box-shadow: inset 0 0 0 1px var(--line-strong); color: var(--text); font: var(--t-body); cursor: pointer; }
	.pick:focus-visible, button:focus-visible { outline: 2px solid color-mix(in srgb, var(--text, #fff) 35%, transparent); outline-offset: 2px; }
	.amt { display: grid; grid-template-columns: auto minmax(0, 1fr) auto; align-items: center; gap: 8px; min-width: 0; }
	.amt input { width: 100%; min-width: 0; height: var(--row); margin: 0; accent-color: var(--accent); }
	.amt output { font: var(--t-footnote); font-variant-numeric: tabular-nums; white-space: nowrap; }
	.sl { font: var(--t-footnote); color: var(--text-2, var(--text)); }
	.shp { display: flex; gap: 8px; align-items: center; min-width: 0; }
	.shp > :global(.ui-seg) { flex: 0 1 auto; }
	.shp .chr { width: 52px; flex: none; text-align: center; padding: 0 4px; }
	.shp .up { flex: 0 0 auto; width: auto; font: var(--t-subhead); white-space: nowrap; }
	.tint { display: flex; gap: 8px; align-items: center; min-width: 0; }
	.tint > :global(*) { min-width: 0; }
	.tcol { width: 36px; height: 28px; padding: 0; border: 0; background: none; }
	.hint { margin: 0; font: var(--t-footnote); color: var(--text-2, var(--text)); }
	.uperr { margin: 0; color: var(--danger, #e5484d); font: var(--t-footnote); }
	.fxo :global(.ui-seg) { min-width: 0; max-width: 100%; }
	.fxo :global(.ui-seg button) { min-width: 0; padding-inline: 8px; }
	.fxo :global(.switch) { white-space: nowrap; }

	/* stage */
	.stage { position: relative; overflow: hidden; border-radius: var(--r-card, 12px); background: var(--stage-bg, var(--bg, var(--surface))); box-shadow: inset 0 0 0 1px var(--line-strong); }
	/* The big preview follows the mode being edited: light mode gets a light page and dark ink, so stars and snow read as they will. */
	.stage.lt { --stage-bg: #f6f7f9; --text: #16181d; --text-muted: #5b6270; --surface-2: #e9ecf0; --line: rgb(0 0 0 / .1); --line-strong: rgb(0 0 0 / .16); color: var(--text); }
	.stage[data-pat='grid'] { background-image: linear-gradient(var(--line) 1px, transparent 1px), linear-gradient(90deg, var(--line) 1px, transparent 1px); background-size: 16px 16px; }
	.stage[data-pat='dots'] { background-image: radial-gradient(var(--line-strong) 1px, transparent 1px); background-size: 12px 12px; }
	.stage.glow { box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--text) 35%, transparent); }
	.stage i { position: absolute; left: var(--x); top: var(--y); font-size: var(--s); font-style: normal; color: var(--accent); opacity: var(--op); animation: fx-fall calc(5s / var(--sp)) linear var(--d) infinite; }
	.stage i img { width: var(--s); height: var(--s); object-fit: contain; }
	.stage i.spin { animation-name: fx-fall, fx-spin; animation-duration: calc(5s / var(--sp)), 3s; animation-iteration-count: infinite; animation-timing-function: linear; }
	.stage[data-move='rise'] i { animation-direction: reverse; }
	.stage[data-move='twinkle'] i, .stage[data-move='float'] i { animation-name: fx-tw; }
	.stage .tag { position: absolute; left: 8px; bottom: 8px; padding: 2px 8px; border-radius: 999px; background: var(--surface-2); font: var(--t-footnote); }
	.stage.glass .tag { backdrop-filter: blur(8px); background: color-mix(in srgb, var(--surface-2) 60%, transparent); }
	@keyframes fx-fall { from { transform: translateY(-260px); } to { transform: translateY(260px); } }
	@keyframes fx-tw { 50% { opacity: 0.15; transform: scale(0.7); } }
	@keyframes fx-spin { to { rotate: 360deg; } }
	@media (prefers-reduced-motion: reduce) { .stage i { animation: none; } }

	/* layout: the stage on the left, ten equal tiles (2×5) filling the right column from the stage's top to its bottom. */
	.lay { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, clamp(280px, 38%, 380px)); gap: 12px; }
	.big { min-height: 216px; }
	.chips { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); grid-template-rows: repeat(5, minmax(0, 1fr)); gap: 6px; }
	.chips button { position: relative; display: block; min-width: 0; min-height: 40px; padding: 0; border: 0; border-radius: var(--r-btn); overflow: hidden; background: var(--bg, #000); box-shadow: inset 0 0 0 1px var(--line-strong); color: var(--text); cursor: pointer; }
	.chips button.on { box-shadow: 0 0 0 2px color-mix(in srgb, var(--text) 35%, transparent); }
	.chips .g { position: absolute; inset: 0; display: grid; place-items: center; }
	.chips .g canvas, .chips .g i { display: block; width: 100%; height: 100%; object-fit: cover; }
	.chips .g b { font-size: 20px; font-weight: 400; color: var(--text-2, var(--text)); }
	.chips .n { position: absolute; left: 0; right: 0; bottom: 0; padding: 10px 8px 3px; font: var(--t-footnote); text-align: start; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; background: linear-gradient(transparent, color-mix(in srgb, var(--bg, #000) 85%, transparent)); }
	.chips button.on .n { color: var(--text); font-weight: 600; }
	.ctl { display: grid; gap: 8px; }
	/* The shared set: Amount, Size, Speed, Colour, the same for every effect: one row when wide, 2×2 below. */
	.shared { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)) minmax(300px, 1.3fr); gap: 8px 16px; align-items: center; }
	@container fx (max-width: 900px) { .shared { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 8px 24px; } }
	.own { display: grid; grid-template-columns: auto 120px minmax(0, 1fr) auto; gap: 12px; align-items: center; }
	.world { position: absolute; left: 50%; top: 50%; width: 1280px; height: 720px; transform-origin: 50% 50%; pointer-events: none; }
	.corbs { background: radial-gradient(circle at 25% 30%, color-mix(in srgb, var(--accent) 38%, transparent), transparent 55%), radial-gradient(circle at 80% 70%, color-mix(in srgb, var(--info) 32%, transparent), transparent 55%); }
	@container fx (max-width: 760px) {
		.lay, .own { grid-template-columns: minmax(0, 1fr); }
		.big { min-height: 160px; }
		.chips { grid-template-rows: none; grid-auto-rows: 64px; }
		.shp { flex-wrap: wrap; }
	}
	@container fx (max-width: 480px) { .shared { grid-template-columns: minmax(0, 1fr); } }
	/* The editor body has one fixed height; the stage and tiles grow to fill it. */
	@media (min-width: 768px) {
		:global(.editor section.fx) { align-content: stretch; grid-template-rows: minmax(0, 1fr); }
		.fxo { grid-template-rows: minmax(0, 1fr) auto; min-height: 0; }
		.lay { min-height: 0; }
		.big { min-height: 160px; }
	}
	/* Colour: four even segments, each with a swatch of what it means; Custom opens the colour picker. */
	.tseg { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 2px; width: 100%; min-width: 0; height: var(--row); padding: 2px; border-radius: var(--r-btn); background: var(--surface-2); box-shadow: inset 0 0 0 1px var(--line); box-sizing: border-box; }
	.tb { position: relative; display: flex; align-items: center; justify-content: center; gap: 5px; min-width: 0; padding: 0 6px; border-radius: calc(var(--r-btn) - 2px); color: var(--text-muted); font: 500 12px/1 var(--font-ui); white-space: nowrap; overflow: hidden; cursor: pointer; }
	.tb.on { background: var(--surface-1); color: var(--text); font-weight: 600; box-shadow: 0 0 0 1px var(--line-strong); }
	.tb:focus-within { outline: 2px solid color-mix(in srgb, var(--text, #fff) 35%, transparent); outline-offset: 1px; }
	.dot { flex: none; width: 10px; height: 10px; border-radius: 50%; box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--text) 25%, transparent); }
	.dot.multi { background: conic-gradient(var(--accent), var(--info, #4aa3ff), var(--ok, #3fb950), var(--wait, #e3b341), var(--accent)); }
	.dot.neutral { background: repeating-conic-gradient(var(--surface-3, #888) 0 25%, var(--surface-1) 0 50%) 50% / 6px 6px; }
	.vh { position: absolute; width: 1px; height: 1px; opacity: 0; overflow: hidden; clip-path: inset(50%); }
	.tb input[type='color'].vh { inset: 0; width: 100%; height: 100%; clip-path: none; cursor: pointer; }
	/* Effects layout: a smaller stage (40%), the effects as a 3×3 grid of larger tiles, Off on the stage itself. */
	.stwrap { position: relative; display: grid; min-width: 0; min-height: 0; }
	.stwrap > .stage { min-height: 0; }
	.off { position: absolute; inset-block-start: 8px; inset-inline-end: 8px; height: 24px; padding: 0 10px; border: 1px solid transparent; border-radius: 999px; background: color-mix(in srgb, var(--surface-1) 78%, transparent); box-shadow: 0 0 0 1px var(--line-strong); color: var(--text-muted); font: 600 11px/1 var(--font-ui); cursor: pointer; transition: color 150ms ease-out, background-color 150ms ease-out; }
	@media (hover: hover) { .off:hover { color: var(--text); } }
	.off[aria-pressed='true'] { color: var(--text); }
	.off:focus-visible { outline: 2px solid color-mix(in srgb, var(--text, #fff) 35%, transparent); outline-offset: 2px; }
	@media (min-width: 768px) {
		.lay { grid-template-columns: minmax(0, 2fr) minmax(0, 3fr); gap: 12px; }
		.chips { grid-template-columns: repeat(3, minmax(0, 1fr)); grid-template-rows: repeat(3, minmax(0, 1fr)); gap: 8px; }
		.chips button { min-height: 0; }
		.chips .n { padding: 14px 10px 6px; font-size: 12px; }
		.ctl { gap: 10px; }
		.own { grid-template-columns: auto 110px minmax(0, 1fr) auto; gap: 16px; }
		.amt { gap: 8px; }
		.amt output { font-size: 11px; color: var(--text-muted); min-width: 3ch; }
		.sl { font-size: 12px; color: var(--text-muted); }
	}
	@media (prefers-reduced-motion: reduce) { .off { transition: none; } }
</style>
