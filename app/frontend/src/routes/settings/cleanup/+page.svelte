<script lang="ts">
	// Libraries › Cleanup: rules that pick titles to remove (watched, old, unwatched), each previewed before it can run.
	import { onMount } from 'svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { api, message } from '#lib/core/api.ts';
	import type { LibraryFolder } from '#lib/core/types.ts';
	import PageHeader from '#lib/ui/PageHeader.svelte';
	import SettingsCard from '#lib/ui/SettingsCard.svelte';
	import LoadError from '#lib/ui/LoadError.svelte';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import { CleanupRules } from '#lib/mediafiles/index.ts';
	import { to } from '#lib/core/paths.ts';

	let folders = $state<LibraryFolder[] | null>(null);
	let error = $state('');

	onMount(() => void load());

	async function load() {
		try {
			folders = (await api.get<{ library_folders: LibraryFolder[] }>('/library-folders')).library_folders;
			error = '';
		} catch (e) {
			error = message(e);
		}
	}
</script>

<svelte:head><title>{t('core.settings.cleanup.label')} · HolyArrs</title></svelte:head>

<PageHeader title={t('core.settings.cleanup.label')} />

{#if error}
	<LoadError hasData={false} message={error} onretry={load} />
{:else if folders && !folders.length}
	<EmptyState icon="folder" title={t('settings.cleanup.noLibraries')} text={t('settings.cleanup.noLibrariesText')} action={{ label: t('settings.cleanup.addLibrary'), href: to('/settings/library-folders?add') }} />
{:else if folders}
	<div class="sc-form">
		<SettingsCard id="cleanup" title={t('mediafiles.cleanup.title')} description={t('mediafiles.cleanup.desc')}>
			<CleanupRules {folders} />
		</SettingsCard>
	</div>
{/if}
