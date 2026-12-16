<script lang="ts">
	// The Logo decoration block: the theme's own decoration or none, or your own picture placed on a stage.
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import Prev from "./Prev.svelte";
	import Where from "./Where.svelte";
	import Tb from "./Tb.svelte";
	import SegmentedControl from "#lib/ui/SegmentedControl.svelte";
	import type { LogoCtx } from "./ctx.ts";
	let { c }: { c: LogoCtx } = $props();
</script>
<SegmentedControl label={c.title} size="sm" options={c.choices} value={c.choice} onchange={c.setChoice} />
<div class="st" role="group" aria-label={c.title} ondragover={(e) => e.preventDefault()} ondrop={c.own ? c.drop : undefined}>
	<Prev {c} px={96} mark={52} />
	{#if c.own}<div class="dock"><Tb {c} file /></div>{/if}
</div>
{#if c.own && c.lg}<Where {c} />{:else}<p class="h">{t('accounts.theme.logo2.hint', { own: t('accounts.theme.ed.yourOwn') })}</p>{/if}
<style>
	.st { position: relative; display: grid; place-items: center; min-height: 148px; padding: 8px 8px 52px; border-radius: var(--r-card); background: repeating-conic-gradient(var(--surface-1) 0 25%, transparent 0 50%) 0 0 / 16px 16px; box-shadow: inset 0 0 0 1px var(--line); }
	.dock { position: absolute; inset-inline: 8px; bottom: 8px; display: flex; justify-content: center; }
	.dock :global(.tb) { flex-wrap: nowrap; overflow-x: auto; max-width: 100%; scrollbar-width: none; }
	.h { margin: 0; font: var(--t-footnote); color: var(--text-muted); }
	@media (max-width: 560px) { .st { padding-bottom: 96px; } .dock :global(.tb) { flex-wrap: wrap; } }
</style>
