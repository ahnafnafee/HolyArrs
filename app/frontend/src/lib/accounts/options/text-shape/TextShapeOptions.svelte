<script lang="ts">
	// The theme editor's Text & shape page: a live specimen of the theme (a picture, not a control) beside the font and shape controls.
	// The parent passes its own controls as snippets, so bindings, the locked state, uploads and "Save as new theme" keep working.
	import type { Snippet } from 'svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import type { ThemeFile } from '../../theme-file.ts';
	import { FONTS } from '../../theme-apply.ts';
	import ThemeMini from '../../ThemeMini.svelte';
	import { demoFor, tint } from '../../demo-titles.ts';
	// Fallback specimen posters: the free demo catalogue.
	const POSTERS = demoFor('text-shape', 12).filter((t) => t.p || t.b).slice(0, 3);

	let {
		draft = $bindable(),
		canName,
		bgUrl = '',
		bgType = '',
		bgColour = '',
		fontOpts,
		upErr = '',
		onSaveNew,
		fontEdit,
		radius,
		shadow,
		controls,
		edges,
		file,
		mode = ''
	}: {
		draft: ThemeFile;
		canName: boolean;
		bgUrl?: string;
		bgType?: string;
		bgColour?: string;
		fontOpts: { value: string; label: string }[];
		upErr?: string;
		onSaveNew: () => void;
		fontEdit: Snippet;
		radius: Snippet;
		shadow: Snippet;
		controls: Snippet;
		edges: Snippet;
		/** The draft as the page draws it (light or dark applied); the preview is the real Home, zoomed to its top. */
		file?: ThemeFile;
		mode?: string;
	} = $props();
	let pw = $state(0);
	// The Home's top area in its 1280×720 frame: greeting, Home | System, search and the first tiles (sidebar left out).
	const AREA = { x: 214, y: 70, w: 620 };
	const zoom = $derived(pw ? `translate(${-AREA.x * (pw / AREA.w)}px, ${-AREA.y * (pw / AREA.w)}px) scale(${1280 / AREA.w})` : 'none');

	const fam = $derived(FONTS[draft.type.display] ?? 'inherit');
	const fname = $derived(fontOpts.find((o) => o.value === draft.type.display)?.label ?? draft.type.display);
	const caps = $derived(draft.type.uppercase ? 'uppercase' : 'none');
	// Read-only font showcase for locked themes: category and weights per built-in font.
	// Category names (Sans, Serif, Mono, Display) and weights are font terms and stay as they are.
	const META: Record<string, { cat: string; w: string }> = {
		geist: { cat: 'Sans', w: '400 · 500 · 700' },
		anton: { cat: 'Display', w: '400' },
		chakra: { cat: 'Sans', w: '400 · 600 · 700' },
		vt323: { cat: 'Mono', w: '400' },
		serif: { cat: 'Serif', w: '400 · 700' },
		system: { cat: 'Sans', w: '400 · 600 · 700' }
	};
	const showcase = $derived([
		{ k: t('accounts.theme.ts.titleFont'), id: draft.type.display, name: fname, fam, big: draft.name || 'Aa', line: t('accounts.theme.ts.titleLine'), tt: caps },
		{ k: t('accounts.theme.ts.bodyFont'), id: draft.type.ui, name: draft.type.ui === 'system' ? t('accounts.theme.system') : 'Geist', fam: FONTS[draft.type.ui] ?? FONTS.geist, big: 'Aa', line: t('accounts.theme.ts.bodyLine'), tt: 'none' }
	]);
	const r = $derived(draft.shape.radius);
	const sh = $derived(draft.shape.shadow === 'soft' ? '0 8px 20px -8px color-mix(in srgb, var(--shade, #000) 55%, transparent)' : draft.shape.shadow === 'hard' ? '4px 4px 0 color-mix(in srgb, var(--shade, #000) 75%, transparent)' : '0 0 0 transparent');
	const bw = $derived(draft.shape.border > 1 ? 2 : 1);
	const cr = $derived(draft.shape.controls === 'modern' ? 999 : draft.shape.controls === 'square' ? 2 : 6);
	const cardStyle = $derived(`border-radius:${r}px;box-shadow:${sh}, inset 0 0 0 ${bw}px var(--line-strong)`);
</script>

{#snippet lockedNote(label = t('accounts.theme.ts.saveNewFont'))}
	<div class="lk" data-testid="theme-editor-font-showcase">
		{#each showcase as f (f.k)}
			{@const m = META[f.id] ?? { cat: 'Sans', w: '' }}
			<article class="fc">
				<header class="fc-h"><span class="ey">{f.k}</span><span class="fc-n">{f.name}<span class="fc-c">{m.cat}</span></span></header>
				<div class="fc-s" style:font-family={f.fam} style:text-transform={f.tt}><span class="fc-big" title={f.big}>{f.big}</span><span class="fc-l">{f.line}</span></div>
				<footer class="fc-f">
					{#if m.w}<span class="fc-w">{m.w}</span>{/if}
					<span class="fc-g" style:font-family={f.fam}>ABCDEFGHIJKLM abcdefghijklm 0123456789</span>
				</footer>
			</article>
		{/each}
		<button type="button" class="tso-new" onclick={onSaveNew}>{label}</button>
	</div>
{/snippet}
{#snippet fontPart()}
	{#if canName}{@render fontEdit()}{:else}{@render lockedNote()}{/if}
{/snippet}
{#snippet btns()}
	<span class="sp-row">
		<span class="sp-btn" style:border-radius="{cr}px">{t('accounts.theme.ts.play')}</span>
		<span class="sp-btn ghost" style:border-radius="{cr}px" style:box-shadow="inset 0 0 0 {bw}px var(--line-strong)">{t('accounts.theme.ts.later')}</span>
	</span>
{/snippet}
{#snippet input()}
	<span class="sp-in" style:border-radius="{Math.min(cr, 18)}px" style:box-shadow="inset 0 0 0 {bw}px var(--line-strong)">{t('accounts.theme.ts.search')}</span>
{/snippet}
{#snippet title()}
	<span class="sp-t" style:font-family={fam} style:text-transform={caps}>{t('accounts.theme.ts.greeting')}</span>
{/snippet}

<div class="tso" style="grid-column: 1 / -1" data-testid="theme-editor-text-shape">
	<!-- Two balanced columns filling the body height: preview with the shape controls (2×2) under it on the left, fonts on the right. -->
	<div class="two">
		<section class="col left">
			<figure class="stage" style:background-color={bgColour || undefined} data-testid="theme-editor-text-shape-preview">
				{#if bgUrl}{#if bgType === 'video'}<video class="bgm" src={bgUrl} muted playsinline preload="metadata" aria-hidden="true"></video>{:else}<img class="bgm" src={bgUrl} alt="" />{/if}{/if}
				{#if file}<div class="real" bind:clientWidth={pw} inert aria-hidden="true"><div class="rz" style:width="{pw}px" style:transform={zoom}><ThemeMini k="editor-text" {file} {mode} label="" /></div></div>
				{:else}
				<div class="screen" role="img" aria-label={t('accounts.theme.ts.previewLabel')} inert>
					<div class="sp-top">{@render title()}{@render input()}</div>
					<span class="sp-lbl">{t('home.recentlyAdded2')}</span>
					<div class="sp-posters">
						{#each POSTERS as p (p.n)}
								<span class="sp-pc" style:border-radius="{Math.max(4, r * 0.6)}px" style:box-shadow={sh} style:background="linear-gradient(160deg, {tint(p)[0]}, {tint(p)[1]})"><img class="sp-img" src={p.p || p.b} alt="" loading="lazy" decoding="async" onerror={(e) => e.currentTarget.remove()} /><b style:font-family={fam} style:text-transform={caps}>{p.n}</b><small>{p.y ?? ''}</small></span>
							{/each}
					</div>
					<div class="sp-card" style={cardStyle}><span class="sp-ct" style:font-family={fam} style:text-transform={caps}>{t('accounts.theme.ts.cardTitle')}</span><span class="sp-b">{t('accounts.theme.ts.cardBody')}</span>{@render btns()}</div>
				</div>
				{/if}
				<figcaption class="tag">{t('accounts.theme.ed.preview')}</figcaption>
			</figure>
			<div class="shp">{@render radius()}{@render controls()}{@render shadow()}{@render edges()}</div>
		</section>
		<section class="col right" class:fonts={!canName}>{@render fontPart()}</section>
	</div>
	{#if upErr}<p class="uperr" role="alert">{upErr}</p>{/if}
</div>

<style>
	.tso { display: grid; gap: 12px; padding-block: 12px 8px; min-width: 0; min-height: 0; }
	.tso > .two { min-height: 0; }
	.col { display: grid; align-content: start; gap: 12px; min-width: 0; }
	.col.left { grid-template-rows: minmax(0, 1fr); align-content: stretch; }
	.col.right { align-content: space-between; row-gap: 10px; }
	/* Desktop: the editor body has one fixed height; both columns fill it. */
	@media (min-width: 768px) {
		.two { grid-template-columns: minmax(0, 1.2fr) minmax(0, 1fr); grid-template-rows: minmax(0, 1fr); gap: 16px; }
		.shp > :global(.sws) { display: flex; flex-wrap: wrap; align-content: end; align-self: stretch; gap: 2px 16px; }
		.shp :global(.sws > *) { white-space: nowrap; }
		.two > .col { min-height: 0; overflow: hidden; }
		.col.left { grid-template-rows: minmax(0, 1fr) auto; gap: 12px; }
		.stage { min-height: 0; }
		.shp { gap: 10px 16px; align-items: start; }
		.shp :global(.line) { gap: 4px; }
		.tag { display: none; }
		.screen { align-content: space-evenly; gap: 8px; padding: 12px 14px; }
		.sp-top { grid-template-columns: minmax(0, 1fr) minmax(0, 120px); gap: 10px; }
		.sp-t { font-size: 18px; }
		.sp-in { height: 26px; font-size: 12px; line-height: 26px; }
		.sp-lbl { display: none; }
		.sp-posters { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 8px; }
		.sp-pc:nth-child(3) { display: none; }
		.sp-pc { aspect-ratio: auto; height: 40px; padding: 5px 8px; }
		.sp-pc b { font-size: 13px; }
		.sp-card { grid-template-columns: minmax(0, 1fr) auto; align-items: center; gap: 2px 12px; padding: 10px 12px; }
		.sp-card > .sp-ct, .sp-card > .sp-b { grid-column: 1; }
		.sp-card > :global(.sp-row) { grid-column: 2; grid-row: 1 / span 2; margin: 0; }
		.sp-ct { font-size: 15px; }
		.sp-btn { height: 24px; padding: 0 12px; font-size: 12px; line-height: 24px; }
		/* Editable: title fonts and body fonts each take half the column; Uppercase sits beside the body fonts. */
		.col.right:not(.fonts) { grid-template-columns: minmax(0, 1fr) auto; grid-template-rows: minmax(0, 1fr) minmax(0, 1fr); align-content: stretch; gap: 12px 16px; }
		.col.right:not(.fonts) > :global(*) { grid-column: 1 / -1; }
		.col.right:not(.fonts) > :global(.line:nth-child(2)) { grid-column: 1; }
		.col.right:not(.fonts) > :global(.switch) { grid-column: 2; align-self: end; min-height: 46px; }
		.col.right :global(.line) { grid-template-rows: auto minmax(0, 1fr); }
		.col.right :global(.ftiles) { grid-template-columns: repeat(auto-fit, minmax(46px, 1fr)); grid-auto-rows: minmax(46px, 1fr); gap: 8px; }
		.col.right :global(.ftile) { height: auto; padding: 4px; }
		/* Locked: the two showcase cards share the column, Save as new theme at the bottom. */
		.col.right.fonts { grid-template-rows: minmax(0, 1fr); }
		.lk { grid-template-rows: minmax(0, 1fr) minmax(0, 1fr) auto; height: auto; min-height: 0; }
		.fc { padding: 8px 12px; gap: 4px; }
		.fc-s { gap: 2px; min-height: 0; }
		.fc-big { font-size: 26px; line-height: 1.3; }
		.fc + .fc .fc-big { font-size: 22px; }
		.fc-l { display: block; font-size: 13px; line-height: 1.3; white-space: nowrap; text-overflow: ellipsis; }
		.fc-f { gap: 2px; padding-top: 4px; }
		.fc-w, .fc-g { font-size: 11px; line-height: 14px; }
		.fc-g { display: none; }
	}
	.tso { grid-template-rows: minmax(0, 1fr) auto; }
	.two { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: 12px 24px; align-items: stretch; }
	.shp { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: 14px 16px; align-items: center; padding-inline: 2px; }
	@media (max-width: 767px) { .two, .shp { grid-template-columns: minmax(0, 1fr); } .lk { grid-template-rows: auto auto auto; } }

	/* A slice of the app: the theme background fills the frame, content in the theme fonts and shapes on top. */
	.stage { position: relative; display: grid; margin: 0; min-height: 160px; border-radius: 12px; background: var(--bg); box-shadow: inset 0 0 0 1px var(--line); overflow: hidden; }
	.bgm { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: cover; }
	.tag { position: absolute; inset-block-start: 10px; inset-inline-end: 10px; padding: 2px 8px; border-radius: 999px; background: color-mix(in srgb, var(--surface-1) 80%, transparent); color: var(--text-muted); font: 600 11px/18px var(--font-ui); letter-spacing: .04em; }
	.ey { display: inline-flex; align-items: center; gap: 6px; flex: none; white-space: nowrap; color: var(--text-muted); font: var(--t-caption); letter-spacing: .08em; text-transform: uppercase; }
	.screen { position: relative; display: grid; align-content: center; gap: 14px; padding: 36px 24px 24px; min-width: 0; cursor: default; user-select: none; }
	.sp-top { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 180px); align-items: center; gap: 16px; min-width: 0; }
	.sp-lbl { color: var(--text-muted); font: 600 12px/1.2 var(--font-ui); }
	.sp-posters { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 10px; }
	.sp-pc { display: grid; align-content: end; gap: 2px; aspect-ratio: 16 / 10; padding: 8px 10px; color: #fff; overflow: hidden; }
	.sp-pc b { font-size: 14px; line-height: 1.15; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.sp-pc small { font: 500 11px/1.2 var(--font-ui); opacity: .8; }
	.sp-ct { font-size: 18px; line-height: 1.2; color: var(--text); }
	.screen * { pointer-events: none; }
	.sp-card { display: grid; gap: 8px; padding: 16px; background: var(--surface-1); transition: border-radius .15s, box-shadow .15s; min-width: 0; }
	.sp-t { display: block; font-size: 22px; line-height: 1.2; color: var(--text); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.sp-b { font: var(--t-footnote); color: var(--text-muted); }
	.sp-in { display: block; height: 32px; padding: 0 12px; background: var(--surface-2); color: var(--text-muted); font: 13px/32px var(--font-ui); white-space: nowrap; overflow: hidden; transition: border-radius .15s; }
	.sp-row { display: flex; gap: 8px; margin-top: 4px; }
	.sp-btn { height: 32px; padding: 0 16px; background: var(--accent); color: var(--on-accent, #fff); font: 600 13px/32px var(--font-ui); transition: border-radius .15s; }
	.sp-btn.ghost { background: transparent; color: var(--text); }

	.col.fonts { align-self: stretch; }
	.lk { display: grid; grid-template-rows: 1fr 1fr auto; gap: 12px; height: 100%; min-width: 0; }
	.fc { display: grid; grid-template-rows: auto 1fr auto; gap: 8px; min-width: 0; min-height: 0; padding: 12px; border-radius: 12px; background: var(--surface-1); box-shadow: inset 0 0 0 1px var(--line); overflow: hidden; }
	.fc-h { display: flex; align-items: baseline; justify-content: space-between; gap: 8px; min-width: 0; }
	.fc-n { display: inline-flex; align-items: baseline; gap: 8px; min-width: 0; color: var(--text); font: 600 14px/1.2 var(--font-ui); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
	.fc-c { padding: 2px 6px; border-radius: 6px; background: var(--surface-2); color: var(--text-muted); font: var(--t-caption); }
	.fc-s { display: grid; align-content: center; gap: 4px; min-width: 0; color: var(--text); }
	.fc-big { font-size: clamp(28px, 4.2vh, 44px); line-height: 1.05; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
	.fc-l { font-size: 15px; line-height: 1.35; color: var(--text-muted); display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; }
	.fc-f { display: grid; gap: 4px; min-width: 0; padding-top: 8px; box-shadow: inset 0 1px 0 var(--line); }
	.fc-w { color: var(--text-muted); font: var(--t-caption); }
	.fc-g { color: var(--text); font-size: 13px; letter-spacing: .04em; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
	.lk .tso-new { justify-self: stretch; height: 36px; }
	.tso-new { height: 32px; padding: 0 12px; border: 0; border-radius: var(--r-btn, 8px); background: var(--surface-2); box-shadow: inset 0 0 0 1px var(--line-strong); color: var(--text); font: 600 13px/1 var(--font-ui); cursor: pointer; white-space: nowrap; }
	.tso-new:hover { box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--text) 35%, transparent); }
	.uperr { margin: 0; color: var(--bad-text, #e66); font: var(--t-footnote); }
	/* The real Home, zoomed to its top; inert, a picture of the theme. */
	.real { position: absolute; inset: 0; overflow: hidden; pointer-events: none; }
	.rz { transform-origin: 0 0; }
	.sp-pc { position: relative; }
	.sp-img { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: cover; }
	.sp-pc b, .sp-pc small { position: relative; }
</style>
