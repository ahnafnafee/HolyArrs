<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import Field from '#lib/ui/Field.svelte';
	import SettingsCard from '#lib/ui/SettingsCard.svelte';
	import type { DownloaderSettings, DownloaderView } from './downloaders.ts';

	let { space = $bindable(), list }: { space: NonNullable<DownloaderSettings['unpack_space']>; list: DownloaderView[] } = $props();
</script>

<SettingsCard id="space-card" title={t('settings.downloaders.space')}>
	<label class="checkline">
		<input type="checkbox" data-testid="reserve-space" bind:checked={space.enabled} />
		<span>{t('settings.downloaders.spaceOn')}</span>
	</label>
	{#if space.enabled}
		<p class="hint">{t('settings.downloaders.spaceHint')}</p>
		<Field id="space-estimate" label={t('settings.downloaders.estimate')} unit="%">
			<input class="input" id="space-estimate" type="number" required min="100" max="1000" bind:value={space.percent} />
		</Field>
		{#each list as d (d.id)}
			{#if space.paths[d.id]}
				{@const paths = space.paths[d.id]}
				<b>{d.name}</b>
				<Field id={`space-from-${d.id}`} label={t('settings.downloaders.spaceFrom')}>
					<input class="input" id={`space-from-${d.id}`} bind:value={paths.download} />
				</Field>
				<Field id={`space-to-${d.id}`} label={t('settings.downloaders.spaceTo')}>
					<input class="input" id={`space-to-${d.id}`} bind:value={paths.unpack} />
				</Field>
				<label class="checkline"><input type="checkbox" bind:checked={paths.copy} />{t('settings.downloaders.copy')}</label>
			{/if}
		{/each}
	{/if}
</SettingsCard>
