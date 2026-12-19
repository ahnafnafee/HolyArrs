<!-- The theme editor's Background page: a big stage that shows the background behind a sketch of the app, and the controls beside it, one group at a time (Look or Framing). -->
<script lang="ts">
	import SegmentedControl from '#lib/ui/SegmentedControl.svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import type { Snippet } from 'svelte';
	import type { BgSpec } from '../../theme-custom.svelte.ts';
	import { demoFor, tint } from '../../demo-titles.ts';

	type Fit = BgSpec['fit'];
	let {
		bgm,
		url,
		colour = '',
		modeName,
		limitText,
		readable,
		upErr,
		set,
		pick,
		drop,
		remove,
		own = false,
		fixWash,
		behind,
		pattern = 'none'
	}: {
		bgm: BgSpec | undefined;
		url: string;
		colour?: string;
		modeName: string;
		limitText: string;
		readable: number;
		upErr: string;
		set: (k: keyof BgSpec, val: unknown) => void;
		pick: () => void;
		drop: (e: DragEvent) => void;
		remove: () => void;
		own?: boolean;
		fixWash: () => void;
		behind?: Snippet;
		/** The backdrop pattern (none, grid, dots), drawn on the stage when there is no picture. */
		pattern?: string;
	} = $props();

	const POS = ['0% 0%', '50% 0%', '100% 0%', '0% 50%', '50% 50%', '100% 50%', '0% 100%', '50% 100%', '100% 100%'];
	const POSN = $derived(['topLeft', 'top', 'topRight', 'left', 'centre', 'right', 'bottomLeft', 'bottom', 'bottomRight'].map((p) => t('accounts.theme.bg.pos.' + p)));
	const TYPES = $derived([{ value: 'none', label: t('accounts.theme.none') }, { value: 'picture', label: t('accounts.theme.bg.picture') }, { value: 'video', label: t('accounts.theme.bg.video') }]);
	const FITS = $derived([{ value: 'cover', label: t('accounts.theme.bg.cover') }, { value: 'contain', label: t('accounts.theme.bg.contain') }]);
	const on = $derived(!!bgm && bgm.type !== 'none');
	const type = $derived(bgm?.type ?? 'none');
	const wash = $derived(bgm?.wash ?? 40);
	const blur = $derived(bgm?.blur ?? 0);
	const low = $derived(!!readable && readable < 4.5);
	const posName = $derived(POSN[POS.indexOf(bgm?.pos ?? '50% 50%')] ?? POSN[4]);
	// One group of controls at a time.
	let group = $state<'look' | 'frame'>('look');
	// The app sketch is drawn at one fixed size and scaled to the stage, so text never rewraps.
	let sw = $state(640), sh = $state(360);
	const k = $derived(sw / 640);
	const NAV = $derived(['home', 'explore', 'newPopular', 'movies', 'shows', 'music', 'requests', 'calendar', 'downloads'].map((n) => t('frame.nav.' + n)));
	// The free demo catalogue (public domain / open films): posters first, then titles with a still.
	const pool = demoFor('background', 24);
	const POSTERS = [...pool.filter((t) => t.p), ...pool.filter((t) => !t.p && t.b)].slice(0, 6);
	const rest = pool.filter((t) => !POSTERS.includes(t));
	const DL = [{ t: rest[0], pct: 68 }, { t: rest[1], pct: 31 }];
	const NEXT = rest.slice(2, 4);
	let broken = $state<Record<string, boolean>>({});
</script>

{#snippet media(filt = true)}
	<span class="m" aria-hidden="true">
		{#if url}
			{#if type === 'video'}<video src={url} muted playsinline preload="metadata" style:object-fit={bgm?.fit} style:object-position={bgm?.pos} style:filter={filt ? `blur(${blur / 3}px)` : ''}></video>{:else}<img src={url} alt="" style:object-fit={bgm?.fit} style:object-position={bgm?.pos} style:filter={filt ? `blur(${blur / 3}px)` : ''} />{/if}
			{#if filt}<i class="wash" style:opacity={wash / 100}></i>{/if}
		{/if}
	</span>
{/snippet}
{#snippet fakeui()}
	<span class="ui" aria-hidden="true" bind:clientWidth={sw} bind:clientHeight={sh}>
		<span class="app" style:transform={`scale(${k})`} style:height={`${sh / k}px`}>
			<span class="side"><b class="logo">HolyArrs</b>{#each NAV as n, i (n)}<span class="nv" class:cur={i === 0}>{n}</span>{/each}</span>
			<span class="main">
				<span class="hi"><b>{t('home.goodEvening2')}</b><span class="sw2"><span class="cur">{t('home.home')}</span><span>{t('home.system')}</span></span></span>
				<span class="lbl">{t('home.recentlyAdded2')}</span>
				<span class="row">{#each POSTERS as p (p.n)}{@const tc = tint(p)}<span class="pc" style:background={`linear-gradient(160deg, ${tc[0]}, ${tc[1]})`}>{#if !broken[p.n]}<img src={p.p || p.b} alt="" loading="lazy" decoding="async" onerror={() => (broken[p.n] = true)} />{/if}<b>{p.n}</b><small>{p.y ?? ''}</small></span>{/each}</span>
				<span class="bento">
					<span class="tile"><small>{t('home.downloads')}</small><b>{t('accounts.theme.demo.active', { n: 2 })}</b>{#each DL as d (d.t.n)}<span class="it"><span class="nm">{d.t.n}</span><span class="pr"><i style:width="{d.pct}%"></i></span><span class="pct">{d.pct}%</span></span>{/each}</span>
					<span class="tile"><small>{t('accounts.theme.demo.upNext')}</small><b>{t('accounts.theme.demo.thisWeek', { n: 3 })}</b>{#each NEXT as n, i (n.n)}<span class="it nx"><span class="nm">{n.n}</span><span class="when">{i ? t('accounts.theme.demo.sat') : t('accounts.theme.demo.thu')}</span></span>{/each}</span>
					<span class="tile"><small>{t('accounts.theme.demo.storage')}</small><b>{t('accounts.theme.demo.free')}</b><span class="pr st"><i style:width="70%"></i></span><span class="sub">{t('accounts.theme.demo.used')}</span></span>
				</span>
			</span>
		</span>
	</span>
{/snippet}
{#snippet dropzone()}
	<button type="button" class="dz" class:fill={!on && !!colour} style:background-color={!on && colour ? colour : undefined} disabled={!on} ondragover={(e) => e.preventDefault()} ondrop={drop} onclick={pick} data-testid="theme-editor-bg-drop">
		<b>{on ? t(type === 'video' ? 'accounts.theme.bg.dropVideo' : 'accounts.theme.bg.dropPicture') : t('accounts.theme.bg.pickFirst')}</b>
		<span>{on ? limitText : t(modeName === 'dark' ? 'accounts.theme.bg.forDark' : 'accounts.theme.bg.forLight')}</span>
	</button>
{/snippet}
{#snippet fileacts()}
	<span class="acts"><button type="button" class="btn" onclick={pick}>{t('accounts.theme.ed.replace')}</button>{#if own}<button type="button" class="btn" onclick={remove}>{t('accounts.theme.ed.remove')}</button>{/if}</span>
{/snippet}
{#snippet fixchip()}
	{#if low}<span class="warn">{t('accounts.theme.bg.textRatio', { ratio: readable })}</span><button type="button" class="lnk" onclick={fixWash} data-testid="theme-editor-bg-fix">{t('accounts.theme.bg.fix')}</button>{/if}
{/snippet}
{#snippet washS(label = t('accounts.theme.bg.wash'))}
	<label class="rng">
		<span class="lb">{label}{@render fixchip()}</span>
		<input type="range" min="0" max="80" step="5" value={wash} disabled={!on} oninput={(e) => set('wash', +e.currentTarget.value)} data-testid="theme-editor-bg-wash" />
		<output>{wash}%</output>
	</label>
{/snippet}
{#snippet blurS(label = t('accounts.theme.bg.blur'))}
	<label class="rng"><span class="lb">{label}</span><input type="range" min="0" max="20" step="1" value={blur} disabled={!on} oninput={(e) => set('blur', +e.currentTarget.value)} /><output>{blur}px</output></label>
{/snippet}
{#snippet fitS()}
	<SegmentedControl label={t('accounts.theme.bg.fit')} size="sm" options={FITS} value={bgm?.fit ?? 'cover'} onchange={(x: string) => set('fit', x as Fit)} />
{/snippet}
{#snippet posS()}
	<div class="pos" role="radiogroup" aria-label={t('accounts.theme.bg.position')}>{#each POS as p, i (p)}<button type="button" role="radio" disabled={!on} aria-checked={bgm?.pos === p} aria-label={POSN[i]} class:on={bgm?.pos === p} onclick={() => set('pos', p)}></button>{/each}</div>
{/snippet}
{#snippet moveS()}
	<label class="sw"><input type="checkbox" disabled={!on} checked={bgm?.drift ?? false} onchange={(e) => set('drift', e.currentTarget.checked)} /><span class="knob" aria-hidden="true"></span><span>{t('accounts.theme.bg.drift')}</span></label>
{/snippet}
{#snippet typeS()}
	<SegmentedControl label={t('accounts.theme.bg.type')} size="sm" options={TYPES} value={type} onchange={(x: string) => set('type', x)} />
{/snippet}
{#snippet behindG()}
	<!-- The pattern only shows behind no picture: for Picture and Video it is hidden (the saved value is kept). -->
	{#if behind && !on}<div class="behind" role="group" aria-label={t('accounts.theme.bg.backdrop')}><span class="small">{t('accounts.theme.bg.backdrop')}</span>{@render behind()}</div>{/if}
{/snippet}
{#snippet locked()}
	{#if !on}<p class="hint">{t(modeName === 'dark' ? 'accounts.theme.bg.lockedDark' : 'accounts.theme.bg.lockedLight')}</p>{/if}
{/snippet}

<div class="bgo">
	<!-- Focus: a big stage; the side panel shows one group at a time (Look or Framing). -->
	<div class="split">
		<div class="col"><div class="stage" class:plain={!on} class:lt={modeName === 'light'} data-pat={on ? undefined : pattern} style:background-color={!on && colour ? colour : undefined}>{#if on && url}{@render media()}{@render fakeui()}{:else if !on}{@render fakeui()}{:else}{@render dropzone()}{/if}</div></div>
		<div class="col" class:none={!on}>
			{@render typeS()}
			{#if on && url}<div class="row between"><span class="small">{t(type === 'video' ? 'accounts.theme.bg.yourVideo' : 'accounts.theme.bg.yourPicture')}</span>{@render fileacts()}</div>{/if}
			{#if on}
			<div class="gtabs" role="group" aria-label={t('accounts.theme.bg.settings')}>
				<button type="button" aria-pressed={group === 'look'} disabled={!on} onclick={() => (group = 'look')}>{t('accounts.theme.bg.look')}<small>{wash}% · {blur}px</small></button>
				<button type="button" aria-pressed={group === 'frame'} disabled={!on} onclick={() => (group = 'frame')}>{t('accounts.theme.bg.framing')}<small>{(bgm?.fit ?? 'cover') === 'cover' ? FITS[0].label : FITS[1].label} · {posName}</small></button>
			</div>
			<fieldset disabled={!on} class="gbody">
				{#if group === 'look'}{@render washS()}{@render blurS()}{@render moveS()}{:else}<div class="row between">{@render fitS()}{@render posS()}</div>{/if}
			</fieldset>
			{:else}{@render behindG()}<div class="nodz"><b>{t('accounts.theme.bg.useOwn')}</b><span>{t('accounts.theme.bg.useOwnText')}</span><span class="acts"><button type="button" class="btn" onclick={() => set('type', 'picture')}>{t('accounts.theme.bg.picture')}</button><button type="button" class="btn" onclick={() => set('type', 'video')}>{t('accounts.theme.bg.video')}</button></span></div>{/if}
			{@render locked()}
		</div>
	</div>
	{#if upErr}<p class="err" role="alert">{upErr}</p>{/if}
</div>

<style>
	/* The section around this page lives in ThemeEditor. */
	:global(.bgpills) { grid-column: 1 / -1; display: flex; flex-wrap: wrap; align-items: center; gap: 4px; padding-block: 8px 0; }
	:global(.bgpills .bgmode) { margin-inline-start: auto; }
	:global(section.bgx) { grid-column: 1 / -1; min-width: 0; }
	:global(.bgx-h) { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }

	.bgo { container-type: inline-size; display: grid; gap: 12px; min-width: 0; }
	fieldset { display: grid; gap: 8px; min-width: 0; margin: 0; padding: 0; border: 0; }
	fieldset:disabled { opacity: 0.45; }
	.row { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 12px; min-width: 0; }
	.between { justify-content: space-between; }
	.split { display: grid; grid-template-columns: minmax(0, 1.35fr) minmax(0, 1fr); gap: 16px; align-items: start; }
	.col { display: grid; align-content: start; gap: 12px; min-width: 0; }
	.hint { margin: 0; color: var(--text-muted); font: 500 12px/1.4 var(--font-ui); }
	.behind { display: flex; flex-wrap: nowrap; align-items: center; gap: 12px; min-width: 0; }
	.behind > :global(.ui-seg) { flex: 0 1 auto; min-width: 0; }
	.behind > :global(.switch) { flex: none; min-height: 0; white-space: nowrap; }
	.small { color: var(--text-muted); font: 600 12px/1.2 var(--font-ui); }
	.err { margin: 0; color: var(--fail-text, var(--fail)); font: 600 12px/1.3 var(--font-ui); }

	.rng { display: grid; grid-template-columns: auto minmax(0, 1fr) 5ch; align-items: center; gap: 8px; min-width: 0; font: 600 12px/1.2 var(--font-ui); }
	.rng input { width: 100%; min-width: 0; accent-color: var(--accent); }
	.rng output { color: var(--text-muted); font-variant-numeric: tabular-nums; text-align: end; }
	.lb { display: inline-flex; align-items: center; gap: 8px; white-space: nowrap; }
	.warn { padding: 0 8px; border-radius: 999px; background: color-mix(in srgb, var(--wait) 18%, transparent); color: var(--wait-text, var(--wait)); font: 600 11px/20px var(--font-ui); }
	.lnk { padding: 0; border: 0; background: none; color: var(--accent-text); font: 600 12px/1.2 var(--font-ui); cursor: pointer; }

	.btn { height: 32px; padding: 0 12px; border: 0; border-radius: var(--r-btn); background: var(--surface-2); box-shadow: inset 0 0 0 1px var(--line-strong); color: var(--text); font: 600 12px/1 var(--font-ui); cursor: pointer; }
	.acts { display: inline-flex; gap: 8px; }

	.pos { display: grid; grid-template-columns: repeat(3, 14px); gap: 4px; }
	.pos button { width: 14px; height: 14px; padding: 0; border: 0; border-radius: 4px; background: var(--surface-3); box-shadow: inset 0 0 0 1px var(--line-strong); cursor: pointer; }
	.pos button.on { background: var(--accent); box-shadow: none; }

	.sw { position: relative; display: inline-flex; align-items: center; gap: 8px; font: 600 12px/1.2 var(--font-ui); cursor: pointer; }
	.sw input { position: absolute; opacity: 0; width: 1px; height: 1px; }
	.knob { position: relative; width: 32px; height: 18px; border-radius: 999px; background: var(--surface-3); box-shadow: inset 0 0 0 1px var(--line-strong); transition: background 150ms ease-out; }
	.knob::after { content: ''; position: absolute; top: 2px; left: 2px; width: 14px; height: 14px; border-radius: 50%; background: var(--text); transition: transform 150ms ease-out; }
	.sw input:checked + .knob { background: var(--accent); }
	.sw input:checked + .knob::after { transform: translateX(14px); background: #fff; }
	.sw input:focus-visible + .knob { outline: 2px solid color-mix(in srgb, var(--text, #fff) 35%, transparent); outline-offset: 2px; }

	/* The stage: the picture, the wash, then a sketch of the app on top. */
	.stage { position: relative; height: 216px; border-radius: 12px; overflow: hidden; background: var(--bg); box-shadow: 0 0 0 1px var(--line-strong); }
	.m { position: absolute; inset: 0; overflow: hidden; }
	.m img, .m video { display: block; width: 100%; height: 100%; }
	.wash { position: absolute; inset: 0; background: var(--bg); pointer-events: none; }
	.ui { position: absolute; inset: 0; overflow: hidden; pointer-events: none; user-select: none; }
	.app { position: absolute; top: 0; left: 0; width: 640px; display: grid; grid-template-columns: 112px minmax(0, 1fr); transform-origin: 0 0; color: var(--text); font: 500 11px/1.25 var(--font-ui); }
	.app b { font-weight: 650; }
	.side { display: grid; align-content: start; gap: 2px; padding: 14px 8px; background: color-mix(in srgb, var(--sidebar-bg, var(--surface-1)) 70%, transparent); box-shadow: inset -1px 0 0 color-mix(in srgb, var(--line) 70%, transparent); }
	.logo { padding: 0 8px 10px; font: 700 13px/1 var(--font-display, var(--font-ui)); }
	.nv { padding: 5px 8px; border-radius: calc(8px * var(--radius-scale, 1)); color: var(--text-muted); white-space: nowrap; }
	.nv.cur { color: var(--text); background: color-mix(in srgb, var(--accent) 18%, transparent); }
	.main { display: grid; align-content: start; gap: 10px; min-width: 0; padding: 16px 18px; overflow: hidden; }
	.hi { display: flex; align-items: center; justify-content: space-between; }
	.hi b { font: 700 20px/1.1 var(--font-display, var(--font-ui)); }
	.sw2 { display: flex; padding: 2px; border-radius: 999px; background: color-mix(in srgb, var(--surface-1) 75%, transparent); box-shadow: inset 0 0 0 1px var(--line); }
	.sw2 span { padding: 3px 10px; border-radius: 999px; color: var(--text-muted); }
	.sw2 .cur { color: var(--accent-text, var(--text)); background: color-mix(in srgb, var(--accent) 22%, transparent); }
	.lbl { color: var(--text-muted); font-weight: 600; }
	.row { display: grid; grid-template-columns: repeat(6, minmax(0, 1fr)); gap: 8px; }
	.pc { position: relative; display: grid; align-content: end; gap: 1px; aspect-ratio: 2 / 3; padding: 6px; border-radius: calc(10px * var(--radius-scale, 1)); color: #fff; box-shadow: inset 0 0 0 1px rgb(255 255 255 / 10%); overflow: hidden; }
	.pc b { font: 700 10px/1.15 var(--font-display, var(--font-ui)); }
	.pc small { font-size: 9px; opacity: .75; }
	.bento { display: grid; grid-template-columns: 1.3fr 1fr 1fr; gap: 8px; }
	.tile { display: grid; gap: 4px; padding: 10px 12px; border-radius: calc(16px * var(--radius-scale, 1)); background: color-mix(in srgb, var(--surface-1) 78%, transparent); box-shadow: var(--edge, inset 0 0 0 1px var(--line)); -webkit-backdrop-filter: blur(8px); backdrop-filter: blur(8px); }
	.tile small, .tile .sub { color: var(--text-muted); font-size: 10px; }
	.tile b { font-size: 13px; }
	.dz { position: absolute; inset: 0; display: grid; place-items: center; align-content: center; gap: 4px; padding: 12px; border: 1.5px dashed var(--line-strong); border-radius: 12px; background: var(--surface-2); color: var(--text); font: 600 13px/1.3 var(--font-ui); cursor: pointer; text-align: center; }
	.dz span { color: var(--text-muted); font: 500 12px/1.3 var(--font-ui); }
	.dz:disabled { cursor: not-allowed; }
	/* No picture or video: the stage shows the theme's own background colour. */
	.dz.fill b, .dz.fill span { padding: 2px 8px; border-radius: 6px; background: color-mix(in srgb, var(--surface-1) 85%, transparent); }

	/* One group at a time */
	.gtabs { display: grid; grid-template-columns: 1fr 1fr; gap: 8px; }
	.gtabs button { display: grid; gap: 4px; padding: 8px 12px; border: 0; border-radius: 12px; background: var(--surface-2); box-shadow: inset 0 0 0 1px var(--line); color: var(--text-muted); font: 600 12px/1.2 var(--font-ui); text-align: start; cursor: pointer; transition: box-shadow 150ms ease-out; }
	.gtabs small { overflow: hidden; color: var(--text-muted); font: 500 11px/1.2 var(--font-ui); text-overflow: ellipsis; white-space: nowrap; text-transform: capitalize; }
	.gtabs button[aria-pressed='true'] { color: var(--text); box-shadow: inset 0 0 0 2px color-mix(in srgb, var(--text) 35%, transparent); }
	.gtabs button:disabled { opacity: 0.45; cursor: not-allowed; }
	.gbody { min-height: 88px; align-content: start; }

	@container (max-width: 560px) {
		.split { grid-template-columns: minmax(0, 1fr); }
		.stage { height: 168px; }
	}
	/* The editor body has one fixed height; the preview grows to fill it. */
	@media (min-width: 768px) {
		:global(.editor section.bgx) { align-content: stretch; }
		.bgo { grid-template-rows: minmax(0, 1fr); }
		.split { align-items: stretch; }
		.split > .col:first-child { grid-template-rows: minmax(0, 1fr) auto; align-content: stretch; }
		.split > .col:first-child .stage { height: auto; min-height: 168px; }
	}
	/* Real pictures from the free catalogue; the tint shows only if a picture fails. */
	.pc img { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: cover; }
	.pc::after { content: ''; position: absolute; inset: 40% 0 0; background: linear-gradient(transparent, rgb(0 0 0 / .75)); }
	.pc b, .pc small { position: relative; z-index: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	/* Bento rows like the real Home: name, thin progress track, value. */
	.it { display: grid; grid-template-columns: minmax(0, 1fr) 44px 26px; align-items: center; gap: 6px; font-size: 10px; color: var(--text); }
	.it.nx { grid-template-columns: minmax(0, 1fr) auto; }
	.it .nm { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.it .pct, .it .when { color: var(--text-muted); text-align: end; font-variant-numeric: tabular-nums; }
	.pr { display: block; height: 3px; border-radius: 3px; background: color-mix(in srgb, var(--text) 14%, transparent); overflow: hidden; }
	.pr i { display: block; height: 100%; border-radius: inherit; background: var(--accent); }
	.pr.st { height: 4px; }
	/* None: the mini Home on the theme colour, the backdrop pattern drawn behind it. */
	.stage.plain[data-pat='grid'] { background-image: linear-gradient(rgb(128 128 128 / .32) 1px, transparent 1px), linear-gradient(90deg, rgb(128 128 128 / .32) 1px, transparent 1px); background-size: 18px 18px; }
	.stage.plain[data-pat='dots'] { background-image: radial-gradient(rgb(128 128 128 / .55) 1.2px, transparent 1.6px); background-size: 14px 14px; }
	.behind { display: grid; gap: 6px; }
	@media (min-width: 768px) { .split > .col.none { grid-template-rows: auto auto minmax(0, 1fr) auto; align-content: stretch; } }
	.nodz { display: grid; place-items: center; align-content: center; gap: 6px; min-height: 0; padding: 12px; border: 1.5px dashed var(--line-strong); border-radius: 12px; text-align: center; }
	.nodz span { color: var(--text-muted); font: 500 12px/1.3 var(--font-ui); }
	.nodz .acts { display: flex; gap: 8px; margin-top: 4px; }
	/* Light mode with no picture: the sketch uses light-mode inks so it reads on the light background. */
	.stage.plain.lt .ui { --text: #16181d; --text-muted: #5b6270; --surface-1: #ffffff; --surface-2: #eef0f3; --sidebar-bg: #f4f5f7; --line: rgb(0 0 0 / .1); color: var(--text); }
</style>
