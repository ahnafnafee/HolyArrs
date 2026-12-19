<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	// Followed release groups moved: the list is in Settings > Searching, the feed is a tab on History. Old links land on that tab.
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { to } from '#lib/core/paths.ts';

	onMount(() => {
		void goto(to('/downloads/history?tab=groups'), { replaceState: true });
	});
</script>

<svelte:head><title>{t('sources.groups.title')}</title></svelte:head>
