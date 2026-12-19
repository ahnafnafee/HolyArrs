<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	// The tab row of a title page (movie, show, artist): Overview, Library, History, Settings. Writes the open tab to ?tab=, sticky on phones.
	import { replaceState } from '$app/navigation';
	import { page } from '$app/state';
	import { tabUrl, type TitleTab, type TitleTabItem } from './title-tabs.ts';

	let {
		tabs,
		value,
		onchange,
		fallback = 'overview',
		landing,
		testid = 'own-tabs',
		label
	}: {
		tabs: TitleTabItem[];
		value: TitleTab;
		/** Asked to open a tab (the page may first ask a question, or refuse). */
		onchange: (v: TitleTab) => void;
		/** The tab the address leaves out. */
		fallback?: TitleTab;
		/** Scrolls the row into view when the page opens on a tab (the Library landing). */
		landing?: (node: HTMLElement) => void | { destroy: () => void };
		testid?: string;
		label?: string;
	} = $props();

	// Keeps the open tab in the address, so reload and Back land on the same tab. The first run only learns the start.
	let shown: TitleTab | null = null;
	$effect(() => {
		const v = value;
		if (shown === null) {
			shown = v;
			return;
		}
		if (v === shown) return;
		shown = v;
		replaceState(tabUrl(location.href, v, fallback), page.state);
	});

	function key(e: KeyboardEvent) {
		const d = e.key === 'ArrowRight' ? 1 : e.key === 'ArrowLeft' ? -1 : e.key === 'Home' ? -99 : e.key === 'End' ? 99 : 0;
		if (!d) return;
		e.preventDefault();
		const row = e.currentTarget as HTMLElement;
		const i = tabs.findIndex((x) => x.v === value);
		// In a right-to-left language the arrows swap.
		const step = Math.abs(d) === 1 && getComputedStyle(row).direction === 'rtl' ? -d : d;
		const next = Math.abs(step) === 99 ? tabs[step < 0 ? 0 : tabs.length - 1] : tabs[(i + step + tabs.length) % tabs.length];
		onchange(next.v);
		requestAnimationFrame(() => row.querySelector<HTMLElement>('[aria-selected="true"]')?.focus());
	}
	function land(node: HTMLElement) {
		return landing?.(node);
	}
</script>

{#if tabs.length > 1}
	<!-- svelte-ignore a11y_interactive_supports_focus, a11y_no_noninteractive_element_interactions -->
	<div use:land id="h-library" class="title-tabs" role="tablist" aria-label={label} data-testid={testid} onkeydown={key}>
		{#each tabs as tab (tab.v)}
			<button type="button" role="tab" aria-selected={value === tab.v} tabindex={value === tab.v ? 0 : -1} class:on={value === tab.v} data-tab={tab.v} onclick={() => onchange(tab.v)}>
				{tab.label}{#if tab.count}<span class="count">{tab.count}</span>{/if}{#if tab.alert}<span class="alert" data-testid="tab-alert">{tab.alert}</span><span class="sr-only">{t('discover.titlePage.needsAttention')}</span>{/if}
			</button>
		{/each}
	</div>
{/if}

<style>
	.title-tabs { display: flex; gap: 6px; border-bottom: 1px solid var(--line); scroll-margin-top: calc(var(--topbar, 56px) + 16px); overflow-x: auto; scrollbar-width: none; }
	.title-tabs::-webkit-scrollbar { display: none; }
	button { position: relative; flex: none; display: inline-flex; align-items: center; gap: 6px; height: 40px; padding: 0 14px; border: 0; border-bottom: 2px solid transparent; background: none; color: var(--text-muted); font: 600 14px/1 var(--font-ui); cursor: pointer; transition: color var(--dur-fast) var(--ease-out), border-color var(--dur-fast) var(--ease-out); }
	button:hover, button.on { color: var(--text); }
	button.on { border-bottom-color: var(--text); }
	button:focus-visible { outline: none; box-shadow: var(--focus-ring); border-radius: var(--r-sm); }
	.count { color: var(--text-muted); font: 600 12px/1 var(--font-ui); font-variant-numeric: tabular-nums; }
	/* Amber, not red: something needs a look, nothing is broken for good. */
	.alert { display: inline-flex; align-items: center; height: 18px; padding: 0 7px; border-radius: calc(99px * var(--radius-scale, 1)); background: color-mix(in srgb, var(--wait) 18%, transparent); color: var(--wait-text); font: 700 11px/1 var(--font-ui); white-space: nowrap; }
	@media (pointer: coarse) { button { height: 44px; } }
	/* Phones: the row stays under the top bar while the page scrolls. */
	@media (max-width: 767px) {
		.title-tabs { position: sticky; top: var(--topbar, 56px); z-index: 5; background: var(--bg); }
	}
</style>
