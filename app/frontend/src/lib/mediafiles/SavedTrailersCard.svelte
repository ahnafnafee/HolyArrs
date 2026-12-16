<!-- Settings: save trailers beside movies and shows. -->
<script lang="ts">
	import { onMount } from 'svelte';
	import { api } from '#lib/core/api.ts';
	import { appLocale, t } from '#lib/core/i18n/i18n.svelte.ts';
	import { plainMessage } from '#lib/core/settings.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import Field from '#lib/ui/Field.svelte';
	import SettingsCard from '#lib/ui/SettingsCard.svelte';

	type Settings = { movies: boolean; shows: boolean; quality: number; language: string };
	let settings = $state<Settings | null>(null);
	let busy = $state(false);

	const codes = ['en', 'es', 'fr', 'de', 'it', 'pt', 'nl', 'pl', 'sv', 'no', 'da', 'fi', 'cs', 'hu', 'ro', 'el', 'tr', 'ru', 'uk', 'he', 'ar', 'hi', 'th', 'id', 'vi', 'ja', 'ko', 'zh'];
	const languages = $derived.by(() => {
		const names = new Intl.DisplayNames([appLocale() ?? 'en'], { type: 'language' });
		return codes.map((code) => ({ code, name: names.of(code) ?? code })).sort((a, b) => a.name.localeCompare(b.name));
	});

	onMount(async () => {
		try {
			settings = await api.get<Settings>('/settings/trailers');
		} catch {
			settings = null; // No settings permission, or both parts off: no card.
		}
	});

	async function save(change: Partial<Settings>) {
		if (!settings) return;
		const before = { ...settings };
		settings = { ...settings, ...change };
		busy = true;
		try {
			settings = await api.put<Settings>('/settings/trailers', change);
			toasts.push(t('settings.libraryFolders.trailersSaved'), 'ok');
		} catch (e) {
			settings = before;
			toasts.push(t('settings.libraryFolders.trailersNotSaved'), 'fail', { body: plainMessage(e) });
		} finally {
			busy = false;
		}
	}
</script>

{#if settings}
	<div class="sc-form" data-testid="saved-trailers">
		<SettingsCard id="trailers" title={t('settings.libraryFolders.trailers')} description={t('settings.libraryFolders.trailersDesc')} icon="film">
			<label class="checkline">
				<input type="checkbox" checked={settings.movies} disabled={busy} onchange={(e) => save({ movies: e.currentTarget.checked })} data-testid="trailers-movies" />
				<span><b>{t('settings.libraryFolders.trailersMovies')}</b><br /><span class="hint">{t('settings.libraryFolders.trailersMoviesHint')}</span></span>
			</label>
			<label class="checkline">
				<input type="checkbox" checked={settings.shows} disabled={busy} onchange={(e) => save({ shows: e.currentTarget.checked })} data-testid="trailers-shows" />
				<span><b>{t('settings.libraryFolders.trailersShows')}</b><br /><span class="hint">{t('settings.libraryFolders.trailersShowsHint')}</span></span>
			</label>
			<Field id="trailers-quality" label={t('settings.libraryFolders.trailersQuality')} hint={t(settings.quality === 2160 ? 'settings.libraryFolders.trailersQualityHint4k' : 'settings.libraryFolders.trailersQualityHint')}>
				<select id="trailers-quality" class="input" value={String(settings.quality)} disabled={busy} onchange={(e) => save({ quality: Number(e.currentTarget.value) })}>
					<option value="2160">4K</option>
					<option value="1080">1080p</option>
					<option value="720">720p</option>
				</select>
			</Field>
			<Field id="trailers-language" label={t('settings.libraryFolders.trailersLanguage')} hint={t('settings.libraryFolders.trailersLanguageHint')}>
				<select id="trailers-language" class="input" value={settings.language} disabled={busy} onchange={(e) => save({ language: e.currentTarget.value })}>
					<option value="">{t('settings.libraryFolders.trailersOriginal')}</option>
					{#each languages as l (l.code)}
						<option value={l.code}>{l.name}</option>
					{/each}
				</select>
			</Field>
		</SettingsCard>
	</div>
{/if}
