<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import Field from '#lib/ui/Field.svelte';

	// What happens when a failed download leaves no other Release that passes
	// and no copy in place: ask (Needs a decision) or wait (looked for again).
	let { value = $bindable() }: { value?: 'ask' | 'wait' } = $props();
</script>

<Field id="failed-nothing" label={t('settings.downloaders.failedNothing')} hint={t('settings.downloaders.failedNothingHint')}>
	<select id="failed-nothing" class="input" bind:value>
		<option value="ask">{t('settings.downloaders.failedAsk')}</option>
		<option value="wait">{t('settings.downloaders.failedWait')}</option>
	</select>
</Field>
