<script lang="ts">
	// Profile › Home & Explore: what you see first, how title pages open, trailers and previews.
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import PageHeader from '#lib/ui/PageHeader.svelte';
	import { Account } from '#lib/accounts/index.ts';
</script>

<svelte:head><title>{t('core.settings.homeExplore.label')} · HolyArrs</title></svelte:head>

<PageHeader title={t('core.settings.homeExplore.label')} />
<div class="account-view"><Account part="look" /></div>

<style>
	.account-view {
		width: 100%;
	}
</style>
