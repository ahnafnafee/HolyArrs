<script lang="ts">
	// The Library folders of this kind, one tap each, above the list: shown only to people who manage the Library, and only when the kind has more than one folder (#1808).
	import Chip from '#lib/ui/Chip.svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { folderChoicesFor } from './folder-choices.ts';

	interface Props {
		kind: string;
		folders: { id: number; path: string; kind: string; label: string }[];
		chosen: number;
		count: (id: number) => number | undefined;
		choose: (id: number) => void;
	}
	let { kind, folders, chosen, count, choose }: Props = $props();
	const choices = $derived(folderChoicesFor(folders, kind));
</script>

{#if kind !== 'all' && choices.length > 1}
	<div class="row" role="group" aria-label={t('mediafiles.copy.libraryFolder')} data-testid="library-folder-row">
		<Chip label={t('mediafiles.sortFilter.anyFolder')} selected={!chosen} onclick={() => choose(0)} />
		{#each choices as f (f.id)}<Chip label={f.label || f.path} count={count(f.id)} selected={chosen === f.id} onclick={() => choose(chosen === f.id ? 0 : f.id)} />{/each}
	</div>
{/if}

<style>
	.row { display: flex; gap: 8px; min-width: 0; overflow-x: auto; scrollbar-width: none; scroll-snap-type: x proximity; }
	.row::-webkit-scrollbar { display: none; }
	.row > :global(*) { flex: none; scroll-snap-align: start; max-width: 70vw; }
</style>
