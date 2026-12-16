<!-- The Themes section of Settings > Appearance and Add-ons › Themes: built-in, installed pack, own and plugin theme cards, the option rows, and Customize, Build with AI, Import and Share. -->
<script lang="ts">
	import { onMount } from 'svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import Button from '#lib/ui/Button.svelte';
	import ThemeCards from './ThemeCards.svelte';
	import ThemeOptions from './ThemeOptions.svelte';
	import ThemeEditor from './ThemeEditor.svelte';
	import ThemeSheets from './ThemeSheets.svelte';
	import ThemeAddSheet from './ThemeAddSheet.svelte';
	import { BUILT_IN } from './theme-file.ts';
	import { activeTheme, loadOwnThemes, ownThemes, switchTheme, theme } from './theme.svelte.ts';

	let editing = $state(false);
	let sheet = $state<'' | 'ai' | 'share'>('');
	// Import is the Add window's file import.
	let addOpen = $state(false), addBack = $state('');
	const openImport = () => ((sheet = ''), (addBack = 'import'), (addOpen = true));

	const builtIns = $derived(BUILT_IN.map((f) => ({ key: f.id, file: f })));
	const mine = $derived(ownThemes.list.map((o) => ({ key: `mine-${o.id}`, file: o.theme, mine: o.id })));
	const packs = $derived(ownThemes.packs.filter((p) => !BUILT_IN.some((b) => b.id === p.id)).map((p) => ({ key: p.id, file: p.theme })));
	const fromPlugins = $derived(ownThemes.plugins.map((p) => ({ key: `plugin-${p.plugin}-${p.theme.id}`, file: p.theme, plugin: p.plugin, by: p.plugin_name })));
	const selected = $derived(theme.mine ? `mine-${theme.mine}` : theme.plugin ? `plugin-${theme.plugin}-${theme.id}` : theme.id);

	onMount(() => void loadOwnThemes().catch(() => {}));

	function pick(key: string) {
		if (key === selected) return;
		const own = mine.find((m) => m.key === key);
		const pl = fromPlugins.find((m) => m.key === key);
		const pk = packs.find((m) => m.key === key);
		const before = own ? switchTheme({ id: own.file.id, mine: own.mine, file: own.file }) : pl ? switchTheme({ id: pl.file.id, mine: 0, plugin: pl.plugin, file: pl.file }) : pk ? switchTheme({ id: pk.key, mine: 0, plugin: '', file: pk.file }) : switchTheme({ id: key, mine: 0, plugin: '' });
		undoToast(before, (own ?? pl ?? pk ?? builtIns.find((b) => b.key === key))?.file.name ?? '');
	}

	// Every switch can be taken back for 10 seconds.
	function undoToast(before: ReturnType<typeof switchTheme>, name: string) {
		toasts.push(t('accounts.theme.switched', { name }), 'info', { ms: 10_000, action: { label: t('accounts.theme.undo'), run: () => switchTheme(before) } });
	}
</script>

<div class="picker" data-testid="theme-picker">
	<ThemeOptions />

	<h3 class="grp">{t('accounts.theme.builtIn')}</h3>
	<ThemeCards themes={builtIns} {selected} onpick={pick} label={t('accounts.theme.builtIn')} />

	{#if packs.length}
		<h3 class="grp">{t('accounts.theme.installedTitle')}</h3>
		<ThemeCards themes={packs} {selected} onpick={pick} label={t('accounts.theme.installedTitle')} />
	{/if}

	<div class="mine-head">
		<h3 class="grp">{t('accounts.theme.mine')}</h3>
		<div class="tools">
			<Button size="sm" variant="secondary" icon="pencil" onclick={() => (editing = true)} data-testid="theme-customize">{t('accounts.theme.customize')}</Button>
			<Button size="sm" variant="secondary" icon="sparkle" onclick={() => (sheet = 'ai')} data-testid="theme-ai">{t('accounts.theme.buildAi')}</Button>
			<Button size="sm" variant="secondary" icon="upload" onclick={openImport} data-testid="theme-import">{t('accounts.theme.import')}</Button>
			<Button size="sm" variant="secondary" icon="arrowUpRight" onclick={() => (sheet = 'share')} data-testid="theme-share">{t('accounts.theme.share')}</Button>
		</div>
	</div>
	{#if mine.length}
		<ThemeCards themes={mine} {selected} onpick={pick} label={t('accounts.theme.mine')} />
	{:else if ownThemes.loaded}
		<p class="empty">{t('accounts.theme.mineEmpty')}</p>
	{/if}

	{#if fromPlugins.length}
		<h3 class="grp">{t('accounts.theme.fromPlugins')}</h3>
		<ThemeCards themes={fromPlugins} {selected} onpick={pick} label={t('accounts.theme.fromPlugins')} />
	{/if}

</div>

<ThemeEditor bind:open={editing} />
<ThemeSheets bind:show={sheet} sharing={sheet === 'share' ? activeTheme() : null} onimport={() => ((sheet = ''), (addBack = 'import-ai'), (addOpen = true))} />
<ThemeAddSheet bind:open={addOpen} bind:back={addBack} reload={loadOwnThemes} onstep={() => (sheet = 'ai')} oncreated={() => {}} />

<style>
	.picker { display: grid; gap: 12px; padding-block: 12px 4px; }
	.grp { margin: 0; color: var(--text-muted); font: 600 11px/1.2 var(--font-ui); letter-spacing: .08em; text-transform: uppercase; }
	.mine-head { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px; margin-top: 8px; }
	.tools { display: flex; flex-wrap: wrap; gap: 6px; }
	.empty { margin: 0; color: var(--text-muted); font: var(--t-subhead); }
</style>
