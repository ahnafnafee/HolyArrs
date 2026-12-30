<script lang="ts">
	// Open in Plex, Jellyfin or Emby for a Library title: one button per media
	// server that has it (Jellyfin and Emby only with an address browsers reach). Shown only to people who
	// manage the Library (the route needs manage_library). Nothing shows while
	// it loads, when no server has the title, or when asking fails.
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import ActionButton from '#lib/ui/ActionButton.svelte';
	import { api } from '#lib/core/api.ts';
	import type { WatchLink } from './types.ts';

	let { titleId }: { titleId: number } = $props();

	let links = $state<WatchLink[]>([]);

	// Runs again on every live update of the title; only another title empties the buttons, or the row would jump each time.
	let shown = 0;
	$effect(() => {
		const id = titleId;
		if (id !== shown) links = [];
		shown = id;
		api.get<{ links: WatchLink[] }>(`/media-servers/watch-links?title=${id}`).then(
			(r) => {
				if (id === titleId) links = r.links;
			},
			() => {}
		);
	});

	const kindName = { plex: 'Plex', jellyfin: 'Jellyfin', emby: 'Emby', silo: 'Silo' } as const;
	// Two servers of one kind are told apart by their names; a plugin's server always goes by its own name.
	const nameOf = (l: WatchLink) => (l.kind === 'plugin' || links.filter((o) => o.kind === l.kind).length > 1 ? l.server : kindName[l.kind]);
</script>

{#each links as l (l.url)}
	<ActionButton icon="play" pill href={l.url} target="_blank" label={t('mediaservers.openIn', { name: nameOf(l) })} data-testid="watch-link" />
{/each}
