<script lang="ts" module>
	import type { MenuItem } from './Menu.svelte';
	export type VersionRow = {
		id: number;
		name: string;
		/** Shown as a Main tag next to the name (only when it adds something). */
		mainTag?: boolean;
		/** Read out for a screen reader when there is no visible Main tag. */
		mainSr?: string;
		/** The one short value kept on the closed row, like its Pick rules. */
		chip: string;
		/** Every value, shown once the row is open. */
		facts: [string, string][];
		/** Extra lines the Details entry reveals. */
		more?: [string, string][];
		menu?: MenuItem[];
		onchange?: () => void;
	};
</script>

<script lang="ts">
	// Versions of a title: closed rows show the name and the rules, an open row shows every value, Change and the ⋯ menu.
	import Button from './Button.svelte';
	import Icon from './Icon.svelte';
	import Menu from './Menu.svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';

	let { rows, id, changeLabel, menuLabel }: { rows: VersionRow[]; id: string; changeLabel?: (r: VersionRow) => string; menuLabel: (r: VersionRow) => string } = $props();

	let detailed = $state<Record<number, boolean>>({});

	function items(r: VersionRow): MenuItem[] {
		const own = r.menu ?? [];
		if (!r.more?.length) return own;
		return [{ label: detailed[r.id] ? t('ui.versions.hideDetails') : t('ui.versions.details'), icon: 'info', onselect: () => (detailed[r.id] = !detailed[r.id]) }, ...own];
	}
</script>

<div class="vrows" {id}>
	{#each rows as r (r.id)}
		<details class="vrow" data-testid="version">
			<summary>
				<span class="cv" aria-hidden="true"><Icon name="chevronRight" size={16} /></span>
				<b class="nm">{r.name}{#if r.mainTag}<span class="tag" data-testid="version-main">{t('ui.versions.main')}</span>{:else if r.mainSr}<span class="sr-only" data-testid="version-main">{r.mainSr}</span>{/if}</b>
				<span class="chip-rules">{r.chip}</span>
			</summary>
			<div class="body">
				<dl>
					{#each r.facts as [k, v] (k)}<dt>{k}</dt><dd>{v}</dd>{/each}
					{#if detailed[r.id]}{#each r.more ?? [] as [k, v] (k)}<dt>{k}</dt><dd class="path">{v}</dd>{/each}{/if}
				</dl>
				{#if r.onchange || items(r).length}
					<div class="acts">
						{#if r.onchange}<Button size="sm" onclick={r.onchange} aria-label={changeLabel?.(r)}>{t('ui.versions.change')}</Button>{/if}
						{#if items(r).length}<Menu label={menuLabel(r)} items={items(r)} width={r.menu && r.menu.length > 3 ? 360 : 260} align="start" />{/if}
					</div>
				{/if}
			</div>
		</details>
	{/each}
</div>

<style>
	.vrows { display: flex; flex-direction: column; gap: 8px; min-width: 0; }
	.vrow { min-width: 0; border-radius: var(--r-panel); background: var(--surface-1); box-shadow: 0 0 0 1px var(--line); }
	summary { display: flex; align-items: center; gap: 10px; min-height: 48px; padding: 8px 16px; cursor: pointer; list-style: none; border-radius: var(--r-panel); min-width: 0; }
	summary::-webkit-details-marker { display: none; }
	summary:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	.cv { display: grid; flex: none; color: var(--text-muted); transition: transform var(--dur-fast) var(--ease-out); }
	.vrow[open] .cv { transform: rotate(90deg); }
	:global([dir='rtl']) .vrow:not([open]) .cv { transform: scaleX(-1); }
	:global([dir='rtl']) .vrow[open] .cv { transform: rotate(90deg); }
	.nm { display: inline-flex; align-items: center; gap: 8px; flex-wrap: wrap; min-width: 0; margin-inline-end: auto; font: 600 15px/1.2 var(--font-ui); overflow-wrap: anywhere; }
	.tag { display: inline-flex; align-items: center; border: 1px solid color-mix(in srgb, var(--text) 30%, transparent); color: var(--text-muted); height: var(--tag-h); padding: var(--tag-pad); border-radius: var(--tag-r); font: var(--tag-font); }
	.chip-rules { display: inline-block; box-sizing: border-box; flex: none; max-width: 50%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; background: color-mix(in srgb, var(--text) 7%, transparent); color: var(--text-muted); height: var(--pill-h); padding: var(--pill-pad); border-radius: var(--pill-r); font: var(--pill-font); line-height: var(--pill-h); }
	/* The open row lists the rules below, so the chip steps aside. */
	.vrow[open] .chip-rules { display: none; }
	.body { display: flex; flex-direction: column; gap: 12px; padding: 2px 16px 14px 42px; }
	dl { display: grid; grid-template-columns: auto minmax(0, 1fr); gap: 4px 16px; margin: 0; font: 500 13px/1.4 var(--font-ui); }
	dt { color: var(--text-muted); }
	dd { margin: 0; min-width: 0; overflow-wrap: anywhere; }
	.path { font-family: var(--font-mono, ui-monospace, monospace); font-size: 12px; }
	.acts { display: flex; align-items: center; gap: 8px; }
	@media (prefers-reduced-motion: reduce) { .cv { transition: none; } }
	@media (max-width: 600px) { .body { padding-inline-start: 16px; } }
</style>
