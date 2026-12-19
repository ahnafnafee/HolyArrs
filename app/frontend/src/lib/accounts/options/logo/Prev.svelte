<script lang="ts">
	import BrandMark from '#lib/ui/BrandMark.svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import type { LogoCtx } from './ctx.ts';
	let { c, px = 96, mark = 52 }: { c: LogoCtx; px?: number; mark?: number } = $props();
	const live = $derived(!!(c.own && c.lg?.file));
</script>
<button type="button" class="pv" class:drag={live} data-theme={c.mode} style="{c.vars};width:{px}px;height:{px}px" onpointerdown={c.drag} onkeydown={c.key} tabindex={live ? 0 : -1} aria-label={t('accounts.theme.logo2.position')} data-testid="theme-editor-logo-thumb"><BrandMark size={mark} logo={c.mark} at="always" /></button>
<style>
	.pv { display: grid; padding: 0; border: 0; place-items: center; flex: none; border-radius: var(--r-card); background: var(--bg); box-shadow: 0 0 0 1px var(--line); }
	.pv.drag { cursor: grab; touch-action: none; }
	.pv:focus-visible { outline: 2px solid color-mix(in srgb, var(--text, #fff) 35%, transparent); outline-offset: 2px; }
</style>
