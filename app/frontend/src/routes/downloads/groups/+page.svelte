<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	// Followed release groups and their new releases (#1623). Owner and admins only.
	import { FollowedGroups } from '#lib/sources/index.ts';
</script>

<svelte:head><title>{t('sources.groups.title')}</title></svelte:head>

<FollowedGroups />
