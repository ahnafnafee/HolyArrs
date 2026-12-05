<script lang="ts">
	// The Library folders one person's approved requests land in, per kind (movies, shows, music), in the person editor (Settings > Users).
	// 0 is the Request settings' folder. The person never sees it.
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { api } from '#lib/core/api.ts';
	import Field from '#lib/ui/Field.svelte';

	let { value = $bindable() }: { value: { movie: number; show: number; music: number } } = $props();
	let folders = $state<{ id: number; kind: string; label: string; path: string }[]>([]);
	$effect(() => {
		api
			.get<{ library_folders: typeof folders }>('/library-folders')
			.then((r) => {
				folders = r.library_folders;
				// A chosen folder that was removed is skipped when used; show it as the default.
				for (const k of ['movie', 'show', 'music'] as const)
					if (value[k] && !folders.some((f) => f.id === value[k] && f.kind === k)) value[k] = 0;
			})
			.catch(() => {});
	});
	// Only kinds with a Library folder get a picker.
	const kinds = $derived(
		(
			[
				{ kind: 'movie', label: t('settings.users.movieFolder') },
				{ kind: 'show', label: t('settings.users.showFolder') },
				{ kind: 'music', label: t('settings.users.musicFolder') }
			] as const
		).filter((k) => folders.some((f) => f.kind === k.kind))
	);
</script>

{#if kinds.length}
	<fieldset class="field" aria-describedby="folders-hint">
		<legend class="label">{t('settings.users.folders')}</legend>
		<div class="row">
			{#each kinds as k (k.kind)}
				<Field id="person-{k.kind}-folder" label={k.label}>
					<select id="person-{k.kind}-folder" class="input" bind:value={value[k.kind]}>
						<option value={0}>{t('settings.users.sameAsSettings')}</option>
						{#each folders.filter((f) => f.kind === k.kind) as f (f.id)}
							<option value={f.id}>{f.label || f.path}</option>
						{/each}
					</select>
				</Field>
			{/each}
		</div>
		<span id="folders-hint" class="hint">{t('settings.users.foldersHint')}</span>
	</fieldset>
{/if}

<style>
	fieldset { border: 0; padding: 0; margin: 0 0 var(--s-3); min-width: 0; }
	legend { padding: 0; }
	.row {
		display: grid;
		grid-template-columns: repeat(3, minmax(0, 1fr));
		align-items: end;
		gap: var(--s-2);
		margin-bottom: var(--s-2);
	}
	.row > :global(.field) {
		margin: 0;
	}
	@media (max-width: 600px) {
		.row {
			grid-template-columns: 1fr;
		}
	}
</style>
