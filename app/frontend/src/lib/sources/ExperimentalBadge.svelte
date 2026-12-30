<script lang="ts">
	// Marks a built-in site nobody has tried with an account yet; hovering says what to do.
	import { t } from '../core/i18n/i18n.svelte.ts';
	import Badge from '../ui/Badge.svelte';
</script>

<Badge label={t('sources.sites.experimental')} title={t('sources.sites.experimentalTip')} />
