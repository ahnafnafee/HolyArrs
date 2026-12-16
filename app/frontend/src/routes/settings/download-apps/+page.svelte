<script lang="ts">
	// Download Apps: no second setup. Each outside download or indexer app is set up once, in Downloads.
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import Icon from '#lib/ui/Icon.svelte';
	import PageHeader from '#lib/ui/PageHeader.svelte';
	import SettingsTile from '#lib/ui/SettingsTile.svelte';
	import { to } from '#lib/core/paths.ts';

	const rows = $derived([
		{ href: '/settings/downloaders', icon: 'downloader' as const, tint: 'green' as const, name: t('settings.downloadApps.downloaders'), what: t('settings.downloadApps.downloadersWhat') },
		{ href: '/settings/sources', icon: 'source' as const, tint: 'blue' as const, name: t('settings.downloadApps.indexers'), what: t('settings.downloadApps.indexersWhat') }
	]);
</script>

<svelte:head><title>{t('core.settings.downloadApps.label')} · HolyArrs</title></svelte:head>

<PageHeader title={t('core.settings.downloadApps.label')} />

<p class="intro">{t('settings.downloadApps.intro')}</p>

<ul class="card links" data-testid="download-apps">
	{#each rows as r (r.href)}
		<li>
			<a href={to(r.href)}>
				<SettingsTile icon={r.icon} tint={r.tint} />
				<span class="txt"><strong>{r.name}</strong><span>{r.what}</span></span>
				<Icon name="chevronRight" size={16} />
			</a>
		</li>
	{/each}
</ul>

<style>
	.intro { margin: 0; color: var(--text-muted); font: var(--t-subhead); }
	.links { margin: 0; padding: 4px 0 !important; list-style: none; }
	.links li + li { box-shadow: inset 0 1px 0 var(--line); }
	.links a { display: flex; align-items: center; gap: 14px; min-height: 64px; padding: 10px 18px; color: var(--text); text-decoration: none; }
	.links a > :global(.icon:last-child) { margin-inline-start: auto; color: var(--text-muted); }
	.txt { display: block; flex: 1; min-width: 0; }
	.txt strong { display: block; font: 600 15px/1.3 var(--font-ui); }
	.txt span { display: block; margin-top: 2px; color: var(--text-muted); font: 400 13px/1.35 var(--font-ui); }
</style>
