<!-- The Add-ons page's tabs: Plugins (/add-ons), Themes, Languages and Indexers. Links, so each tab has its own address. -->
<script lang="ts">
	import { page } from '$app/state';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { partOff } from '#lib/mediafiles/index.ts';
	import { to, appPath } from '#lib/core/paths.ts';

	const path = $derived(appPath(page.url.pathname));
	const tabs = $derived([
		{ href: '/add-ons', label: t('plugins.tabPlugins') },
		{ href: '/add-ons/themes', label: t('accounts.theme.themesTitle') },
		{ href: '/add-ons/languages', label: t('plugins.languages') },
		...(partOff('sources') ? [] : [{ href: '/add-ons/indexers', label: t('core.settings.sources.label') }])
	]);
</script>

<nav class="kinds" aria-label={t('plugins.title')} data-testid="addons-tabs">
	{#each tabs as tab (tab.href)}
		<a href={to(tab.href)} aria-current={path === tab.href ? 'page' : undefined} class:on={path === tab.href}>{tab.label}</a>
	{/each}
</nav>

<style>
	.kinds { display: flex; flex-wrap: wrap; gap: 4px; margin-block-end: var(--s-4, 16px); border-block-end: 1px solid var(--line); }
	a { position: relative; display: inline-flex; align-items: center; min-height: 40px; padding: 0 12px; color: var(--text-muted); font: var(--t-callout); font-weight: 600; text-decoration: none; }
	a:hover { color: var(--text); }
	a.on { color: var(--text); }
	a.on::after { content: ''; position: absolute; inset-inline: 8px; bottom: -1px; height: 2px; border-radius: calc(2px * var(--radius-scale, 1)); background: var(--accent); }
	a:focus-visible { outline: none; box-shadow: var(--focus-ring); border-radius: var(--r-sm); }
</style>
