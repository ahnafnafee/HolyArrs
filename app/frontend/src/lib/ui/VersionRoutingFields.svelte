<script lang="ts">
	// Where one Version's downloads go: its Downloader and category, both optional.
	import { api } from '../core/api.ts';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';

	let { id, downloader = $bindable(0), category = $bindable('') }: { id: string; downloader?: number; category?: string } = $props();

	let options = $state<{ id: number; name: string }[]>([]);

	// Call when the dialog opens, after setting both values.
	export async function load() {
		// Read each time: a Downloader may have been removed since the last open.
		options = (await api.get<{ downloaders: { id: number; name: string }[] }>('/downloaders')).downloaders;
		// A removed Downloader leaves the Version on automatic.
		if (!options.some((d) => d.id === downloader)) downloader = 0;
	}
</script>

<div class="field">
	<label for="{id}-downloader">{t('ui.versionRouting.downloader')}</label>
	<select id="{id}-downloader" class="input" bind:value={downloader}>
		<option value={0}>{t('ui.versionRouting.automatic')}</option>
		{#each options as d (d.id)}<option value={d.id}>{d.name}</option>{/each}
	</select>
	<span class="hint">{t('ui.versionRouting.downloaderHint')}</span>
</div>
<div class="field">
	<label for="{id}-category">{t('ui.versionRouting.category')}</label>
	<input id="{id}-category" class="input" bind:value={category} maxlength="64" autocomplete="off" autocapitalize="off" spellcheck="false" />
	<span class="hint">{t('ui.versionRouting.categoryHint')}</span>
</div>
