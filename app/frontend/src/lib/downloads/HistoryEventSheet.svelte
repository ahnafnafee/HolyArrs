<script lang="ts">
	import { personText } from '#lib/core/plain.ts';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import Sheet from '#lib/ui/Sheet.svelte';
	import Detail from './HistoryDetail.svelte';
	import type { HistoryRow } from './history.ts';
	import { panelView } from './history-panel.ts';
	import type { Snippet } from 'svelte';
	import type { TitleView } from '#lib/core/types.ts';

	// One History row in a sheet (bottom sheet on phones): the same content and order as the details panel.
	let { row = $bindable(null), titleById, people, me, actions }: { row: HistoryRow | null; titleById: Map<number, TitleView>; people?: Map<number, string>; me?: number; /** Extra buttons for the row. */ actions: Snippet<[HistoryRow]> } = $props();
	let open = $state(false);
	$effect(() => {
		open = !!row;
	});
	const title = $derived(row ? personText(panelView(row, { titles: titleById, people, me }).title) : '');
</script>

<Sheet bind:open title={title || t('downloads.hes.event')} placement="auto" size="md" hideTitle onclose={() => (row = null)}>
	{#if row}
		<div class="es" data-testid="hv-sheet"><Detail {row} {titleById} {people} {me} {actions} down oncollapse={() => (row = null)} /></div>
	{/if}
</Sheet>

<style>
	.es { min-width: 0; margin: 8px -6px 0; }
</style>
