<script lang="ts">
	import { outcomeLine, outcomeNote, whyWords, type SearchOutcome } from '#lib/ui/search-outcome.ts';
	import { api } from '../core/api.ts';
	import { to } from '../core/paths.ts';
	import { ago } from '../core/format.ts';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';

	// One line when a Title's newest search found nothing. Owners and admins see which Sources were paused or failed, each a link to that Source; everyone else sees "No results yet".
	let { titleId }: { titleId: number } = $props();
	let o = $state<SearchOutcome | null>(null);

	// A live update asks again for the same title: what shows stays until the answer is in.
	let shownId = 0;
	$effect(() => {
		const id = titleId;
		if (id !== shownId) o = null;
		shownId = id;
		if (!id) return;
		let live = true;
		api.get<SearchOutcome>(`/titles/${id}/search-outcome`).then((r) => live && (o = r), () => {});
		return () => (live = false);
	});
	const line = $derived(outcomeLine(o));
	const note = $derived(outcomeNote(o));
	// When the search ran, so an empty result never looks like no search at all.
	const when = $derived(o?.at ? ago(o.at) : '');
	const shown = $derived(o?.refused ? [] : (o?.sources ?? []));
</script>

{#if line}
	<p class="outcome" data-testid="search-outcome">
		{#if when}{t('requests.outcome.searchedAt', { when })}{' · '}{/if}{line}
		{#each shown as s, i (s.id)}
			<span>{i ? ', ' : ' '}<a href={to('/settings/sources/' + s.id)}>{s.name}</a> {whyWords(s.why)}</span>
		{/each}
		{#if note}<span data-testid="search-outcome-note"> · {note}</span>{/if}
	</p>
{/if}

<style>
	.outcome { margin: 0; font: 500 14px/1.35 var(--font-ui); color: var(--text-muted); overflow-wrap: anywhere; }
	a { color: inherit; text-decoration: underline; text-underline-offset: 3px; }
	a:focus-visible { box-shadow: var(--focus-ring); border-radius: calc(4px * var(--radius-scale, 1)); }
</style>
