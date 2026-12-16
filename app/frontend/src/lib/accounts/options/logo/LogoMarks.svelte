<!-- The theme editor's Logo page, right half: the logo and the loading screen, each a live sample beside its colours. -->
<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import BrandMark from '#lib/ui/BrandMark.svelte';
	import { loaderBoxStyle, loaderMarkPx, loaderMarkStyle } from '#lib/ui/loader-mark.ts';

	let { vars, mark, mode, own, colOf, hex, set, drag }: {
		/** The logo colours and the person's own decoration, as CSS variables. */
		vars: string;
		/** The theme's logo decoration. */
		mark: string;
		mode: string;
		/** A person's own decoration is on, so the sample can be dragged to place it. */
		own: boolean;
		colOf: (k: string) => string;
		hex: (v: string) => string;
		set: (k: string, hex: string) => void;
		drag: (e: PointerEvent) => void;
	} = $props();

	const LOGO = ['logo-red', 'logo-grey', 'logo-base', 'logo-star', 'logo-edge'];
	const LOADER = ['logo-ring', 'logo-track'];
</script>

{#snippet list(keys: string[], by: string)}
	<ul class="colours" aria-labelledby={by}>
		{#each keys as key (key)}
			<li>
				<label class="col">
					<input type="color" value={hex(colOf(key))} oninput={(e) => set(key, e.currentTarget.value)} data-testid="theme-editor-{key}" />
					<span class="cname">{t('accounts.theme.c.' + key)}</span>
				</label>
			</li>
		{/each}
	</ul>
{/snippet}

<div class="lpair">
	<div class="lcard">
		<h3 id="th-ed-l">{t('accounts.theme.logo')}</h3>
		<div class="logo-row">
			<div class="logo-prev" class:drag={own} data-theme={mode} style={vars} onpointerdown={drag} role="presentation" data-testid="theme-editor-logo-preview" title={own ? t('accounts.theme.ed.dragDeco') : undefined}><BrandMark size={44} logo={mark} at="always" /></div>
			{@render list(LOGO, 'th-ed-l')}
		</div>
	</div>
	<div class="lcard">
		<h3 id="th-ed-ld">{t('accounts.theme.loading')}</h3>
		<div class="logo-row">
			<div class="logo-prev" data-theme={mode} style={vars} data-testid="theme-editor-loading-preview">
				<div class="ld" style={loaderBoxStyle} aria-hidden="true">
					<svg viewBox="0 0 100 100"><circle cx="50" cy="50" r="46" fill="none" stroke="var(--logo-track)" stroke-width="1.6" /></svg>
					<span class="ld-mark" style={loaderMarkStyle}><BrandMark size={loaderMarkPx} logo={mark} at="always" /></span>
					<svg class="ld-ring" viewBox="0 0 100 100"><circle cx="50" cy="50" r="46" fill="none" stroke="var(--logo-ring)" stroke-width="1.8" stroke-linecap="round" stroke-dasharray="60 229" /></svg>
				</div>
			</div>
			{@render list(LOADER, 'th-ed-ld')}
		</div>
	</div>
</div>

<style>
	h3 { display: flex; align-items: center; min-height: 20px; margin: 0; color: var(--text-muted); font: var(--t-caption); letter-spacing: .08em; text-transform: uppercase; }
	.lpair { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; min-height: 0; }
	.lcard { display: grid; gap: 8px; align-content: start; min-height: 0; }
	.logo-row { display: grid; grid-template-columns: minmax(0, 1fr); justify-items: start; gap: 8px; }
	.logo-prev { display: grid; place-items: center; width: 64px; height: 64px; border-radius: var(--r-card); background: var(--bg); box-shadow: 0 0 0 1px var(--line); }
	.logo-prev.drag { cursor: grab; touch-action: none; }
	/* Names never cut off: fit in full, wrap to a second line if a translation is long. */
	.colours { display: grid; grid-template-columns: repeat(2, minmax(max-content, 1fr)); gap: 4px 8px; width: 100%; margin: 0; padding: 0; list-style: none; }
	.colours li { display: flex; align-items: center; gap: 8px; min-width: 0; min-height: var(--row, 32px); }
	.col { display: flex; align-items: center; gap: 8px; min-width: 0; cursor: pointer; }
	.col input { flex: none; width: var(--sw, 28px); height: var(--sw, 28px); padding: 0; border: 0; border-radius: 50%; background: none; cursor: pointer; }
	.col input::-webkit-color-swatch-wrapper { padding: 0; }
	.col input::-webkit-color-swatch { border: 0; border-radius: 50%; box-shadow: inset 0 0 0 1px var(--line-strong); }
	.cname { font: var(--t-subhead); line-height: 1.2; }
	.ld svg { position: absolute; inset: 0; width: 100%; height: 100%; overflow: visible; }
	.ld-mark { display: block; }
	.ld-ring { animation: ld-turn 1.17s linear infinite; }
	@keyframes ld-turn { to { transform: rotate(360deg); } }
	@media (prefers-reduced-motion: reduce) { .ld-ring { animation: none; } }
	@media (min-width: 768px) {
		.lpair { gap: 0; }
		.lcard:first-child { padding-inline-end: 16px; }
		.lcard + .lcard { padding-inline-start: 16px; border-inline-start: 1px solid var(--line); }
		.logo-prev { width: auto; height: min(140px, calc(var(--bodyh, 340px) - 200px)); aspect-ratio: 1; }
	}
	@media (max-width: 560px) { .lpair { grid-template-columns: minmax(0, 1fr); } }
</style>
