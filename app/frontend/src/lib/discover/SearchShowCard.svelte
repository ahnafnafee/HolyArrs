<!-- A show TMDB does not know has no title page: like an artist, its card adds or asks for it by its own id. -->
<script lang="ts">
	import Button from '#lib/ui/Button.svelte';
	import WideCard from '#lib/ui/WideCard.svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import type { LookupShow } from '#lib/core/types.ts';
	import { showCard, type Card } from './search-cards.svelte.ts';

	let { c, show, list, manage, typed, open }: {
		c: Card;
		show: LookupShow;
		list: Card[] | null;
		manage: boolean;
		typed: boolean;
		open: (act: 'add' | 'ask', done: (change: Partial<LookupShow>) => void) => void;
	} = $props();

	/** A show added or asked for from its card: the card reads so from now on. */
	function done(change: Partial<LookupShow>) {
		const i = list?.findIndex((x) => x.key === c.key) ?? -1;
		if (list && i >= 0) list[i] = showCard({ ...show, ...change }, i);
	}
</script>

<WideCard cover title={c.name} image={c.wide} poster={c.image} logo={c.logo} art={c.art} kind="show" subtitle={c.subtitle} owned={c.owned} {typed}>
	{#snippet action()}
		{#if manage}<Button variant="primary" icon="plus" onclick={() => open('add', done)}>{t('discover.search.add')}</Button>
		{:else}<Button variant="primary" icon="wish" onclick={() => open('ask', done)}>{show.ask ? t('discover.search.askToo') : t('discover.search.ask')}</Button>{/if}
	{/snippet}
</WideCard>
