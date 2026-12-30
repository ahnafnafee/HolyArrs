<!-- The Library toolbar's amber pair for music: a warning button listing the artists whose found files fit no track (each opens that artist's page, where they are matched), joined to a button that searches all music for better copies. Amber only when there is something to fix; with nothing to fix it draws nothing. -->
<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import Icon from '#lib/ui/Icon.svelte';
	import Menu, { type MenuItem } from '#lib/ui/Menu.svelte';
	import { api } from '#lib/core/api.ts';
	import { to } from '#lib/core/paths.ts';

	type Artist = { title_id: number; name: string; files: number };
	let { unmatched = false, betterCount = 0, searching = false, onfind }: { unmatched?: boolean; betterCount?: number; searching?: boolean; onfind: () => void } = $props();
	let total = $state(0);
	let artists = $state<Artist[]>([]);

	$effect(() => {
		if (!unmatched) { total = 0; return; }
		void (async () => {
			try {
				const r = await api.get<{ total: number; artists: Artist[] }>('/library/unmatched-music');
				total = r.total ?? 0;
				artists = r.artists ?? [];
			} catch {
				total = 0;
			}
		})();
	});
	const heading = $derived(t(total === 1 ? 'library.unmatchedMusic.one' : 'library.unmatchedMusic.other', { n: total }));
	const items = $derived<MenuItem[]>([
		{ kind: 'heading', label: heading },
		...artists.map((a): MenuItem => ({ label: a.name, hint: String(a.files), href: to(`/library/${a.title_id}`) }))
	]);
	const findLabel = $derived(t('library.page.searchAllBetter.artist'));
</script>

{#if (unmatched && total > 0) || betterCount > 0}
	<span class="mf" data-testid="unmatched-music">
		{#if unmatched && total > 0}
			<span class="w">
				<Menu label={heading} variant="icon" items={items} width={280} align="end" panelClass="mf-menu">
					{#snippet trigger()}<Icon name="alert" size={19} /><b class="bd" aria-hidden="true">{total > 99 ? '99+' : total}</b>{/snippet}
				</Menu>
			</span>
		{/if}
		{#if betterCount > 0}
			<button type="button" class="f" aria-label={findLabel} title={findLabel} disabled={searching} onclick={onfind} data-testid="search-all-better-tb"><Icon name="search" size={19} /></button>
		{/if}
	</span>
{/if}

<style>
	.mf { --amb: var(--warn-text, #f5a524); position: relative; display: inline-flex; align-items: stretch; height: 44px; box-sizing: border-box; border: 1px solid color-mix(in srgb, var(--amb) 40%, transparent); border-radius: var(--r-btn); background: color-mix(in srgb, var(--amb) 10%, transparent); }
	.w { position: relative; display: inline-flex; }
	.mf :global(.trigger.icon), .f { width: 42px; height: 42px; display: inline-grid; place-items: center; padding: 0; border: 0; border-radius: var(--r-btn); background: none; color: var(--amb); cursor: pointer; transition: background var(--dur-fast) var(--ease-out); }
	.mf :global(.trigger.icon:hover), .mf :global(.trigger.icon[aria-expanded='true']), .f:hover:not(:disabled) { background: color-mix(in srgb, var(--amb) 18%, transparent); color: var(--amb); }
	.f:disabled { opacity: var(--disabled-opacity); cursor: not-allowed; }
	.f:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	/* Joined: one box, one shared edge. */
	.w + .f { position: relative; border-start-start-radius: 0; border-end-start-radius: 0; }
	.w:has(+ .f) :global(.trigger.icon) { border-start-end-radius: 0; border-end-end-radius: 0; }
	.w + .f::before { content: ''; position: absolute; inset-block: 10px; inset-inline-start: 0; width: 1px; background: color-mix(in srgb, var(--amb) 40%, transparent); }
	.bd { position: absolute; top: -5px; inset-inline-start: -5px; box-sizing: border-box; display: grid; place-items: center; background: var(--amb); color: #111; box-shadow: 0 0 0 2px var(--bg); pointer-events: none; min-width: var(--count-h); height: var(--count-h); padding: var(--count-pad); border-radius: var(--count-r); font: var(--count-font); }
	:global(.mf-menu .heading) { color: var(--amb, var(--warn-text, #f5a524)); }
	@media (max-width: 639px) {
		.mf { height: 36px; }
		.mf.mf :global(.trigger.icon), .mf .f { width: 34px; height: 34px; min-height: 0; background: none; }
		.mf.mf :global(.trigger.icon:hover), .mf .f:hover:not(:disabled) { background: color-mix(in srgb, var(--amb) 18%, transparent); }
		.w + .f::before { inset-block: 8px; }
	}
</style>
