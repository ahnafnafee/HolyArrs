<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import type { LogoCtx } from './ctx.ts';
	let { c }: { c: LogoCtx } = $props();
	const W = ['sidebar', 'loading', 'tab'] as const;
</script>
{#if c.lg}
	<div class="w" role="group" aria-label={t('accounts.theme.logo2.where')}><span class="sl">{t('accounts.theme.logo2.showsOn')}</span>{#each W as k (k)}<button type="button" class="chip" aria-pressed={c.lg[k]} onclick={() => c.patch({ [k]: !c.lg?.[k] })}>{t('accounts.theme.logo2.at.' + k)}</button>{/each}</div>
{/if}
<style>
	.w { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
	.sl { font: var(--t-footnote); color: var(--text-muted); }
	.chip { height: 32px; padding: 0 12px; border: 0; border-radius: var(--r-pill); background: transparent; box-shadow: inset 0 0 0 1px var(--line-strong); color: var(--text-muted); font: 600 13px/1 var(--font-ui); cursor: pointer; }
	.chip[aria-pressed='true'] { background: var(--surface-3); color: var(--text); }
</style>
