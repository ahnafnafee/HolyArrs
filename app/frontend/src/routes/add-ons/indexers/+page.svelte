<!-- Add-ons › Indexers: the sites HolyArrs can search by itself, each added with one press. -->
<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { session } from '#lib/core/session.svelte.ts';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import { SitesSection } from '#lib/sources/index.ts';
	import { AddOnHub, AddSheet, flagSvg } from '#lib/plugins/index.ts';
	import AddOnsTabs from '../AddOnsTabs.svelte';
	import '../../(frame)/settings-content.css';
</script>

<svelte:head><title>{t('core.settings.sources.label')} · {t('plugins.title')} · HolyArrs</title></svelte:head>
<h1 class="sr-only">{t('plugins.title')}</h1>
{#if session.s.role === 'owner'}
	<AddOnsTabs />
	<div data-testid="addons-indexers">
		<SitesSection Hub={AddOnHub} Sheet={AddSheet} {flagSvg} />
	</div>
{:else}
	<EmptyState icon="shield" title={t('plugins.title')} text={t('plugins.ownerOnly')} />
{/if}
