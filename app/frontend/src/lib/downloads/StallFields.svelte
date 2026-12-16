<script lang="ts">
	import { tick } from 'svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import Field from '#lib/ui/Field.svelte';

	// Stalled after and Try the next Release after, which may not cross: a download is never
	// acted on before it counts as stalled. The page keeps the check at save time.
	let { after = $bindable(), act = $bindable(), savedAct }: { after?: number; act?: number; savedAct?: number } = $props();
	let error = $state('');
	let actInput = $state<HTMLInputElement>();
	let followed: number | undefined;

	// While Try the next Release after is still the saved value (or the one set here), it follows
	// Stalled after as it is typed: never below it and never below the saved value. Lowering Stalled
	// after again, or typing a number its field refuses, brings the saved value back, so nothing is
	// lost. One the person changed is theirs: it stays, and a save that would cross is refused on it.
	function follow(e: Event) {
		error = '';
		const input = e.currentTarget as HTMLInputElement;
		const v = input.validity.valid ? Number(input.value) : 0;
		if (savedAct === undefined || (Number(act) !== Number(savedAct) && Number(act) !== followed)) return;
		act = followed = Math.max(Number(savedAct), v);
	}

	// Says why a save was refused on the field to change and puts the cursor there. Advanced
	// opens first if it was closed, since a closed one hides both.
	export async function refuse(message: string) {
		error = message;
		const advanced = actInput?.closest('details');
		if (advanced && !advanced.open) advanced.open = true;
		await tick();
		actInput?.focus();
	}

	// Discard puts the saved values back, so a refusal of the edited ones no longer applies.
	export function clear() {
		error = '';
		followed = undefined;
	}
</script>

<!-- An edit to either field takes the message away (input fires only on edits, never as the cursor leaves). -->
<Field id="st-stall" label={t('settings.downloaders.stalledAfter')} hint={t('settings.downloaders.stalledAfterHint')} unit={t('health.unit.hours')}>
	<input id="st-stall" class="input" type="number" min="0.1" max="168" step="any" bind:value={after} oninput={follow} />
</Field>
<Field id="st-act" label={t('settings.downloaders.tryNext')} hint={t('settings.downloaders.tryNextHint')} unit={t('health.unit.hours')} {error}>
	<input
		bind:this={actInput}
		id="st-act"
		class="input"
		type="number"
		min="0.1"
		max="720"
		step="any"
		bind:value={act}
		oninput={() => ((error = ''), (followed = undefined))}
		aria-invalid={error ? true : undefined}
		aria-describedby={error ? 'st-act-error' : undefined}
	/>
</Field>
