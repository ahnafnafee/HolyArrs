<script lang="ts">
	import type { Snippet } from 'svelte';
	import { settingsNow } from '#lib/alerts/index.ts';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { serverWords } from '#lib/core/i18n/server-words.ts';
	import Icon from '#lib/ui/Icon.svelte';

	let { children }: { children: Snippet } = $props();
	const warnings = $derived(settingsNow.answer?.items.filter((item) => item.href === '/settings/sources' && item.severity !== 'info') ?? []);
</script>

{#if warnings.length}
	<div class="notice warn" role="status" data-testid="source-warnings">
		<Icon name="info" size={18} />
		<div>
			<p><strong>{t('core.settings.sources.label')}</strong></p>
			{#each warnings as warning}
				<p>{serverWords(warning.text)}</p>
			{/each}
		</div>
	</div>
{/if}

{@render children()}
