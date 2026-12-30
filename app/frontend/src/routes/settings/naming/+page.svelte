<script lang="ts">
	import { LOCALES, t } from '#lib/core/i18n/i18n.svelte.ts';
	import { SkSettings } from '#lib/ui/sk/index.ts';
	import Field from '#lib/ui/Field.svelte';
	import SettingsCard from '#lib/ui/SettingsCard.svelte';
	import PageHeader from '#lib/ui/PageHeader.svelte';
	import Button from '#lib/ui/Button.svelte';
	import SaveBar from '#lib/ui/SaveBar.svelte';
	import LoadError from '#lib/ui/LoadError.svelte';
	import { airDateChoices, colonChoices, deletedChoice, deletedChoices, multiEpisodeChoices, illegalChoices, withDeletedChoice, type DeletedChoice, musicWords, showWords, type EpisodeExamples, type FileRules, type MusicExamples, type NamingSettings, type NamingView } from '#lib/mediafiles/index.ts';
	import { onMount } from 'svelte';
	import { to } from '#lib/core/paths.ts';
	import { api } from '#lib/core/api.ts';
	import { plainMessage as message } from '#lib/core/settings.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';

	let ns = $state<NamingSettings>({ file_pattern: '', folder_pattern: '', colon: 'smart', illegal: 'replace', rename_on_import: true, adopt_scan_limit: 5000, title_language: '' });
	let fr = $state<FileRules>({ holding_days: 7, delete_at_once: false, min_free_mb: 100, skip_free_space_check: false, unkeep_deleted_movies: false, unkeep_deleted_episodes: false, look_again_deleted_movies: false, look_again_deleted_episodes: false, unkeep_deleted_tracks: false, look_again_deleted_tracks: true, id_files: 'off' });
	let words = $state<Record<string, string>>({});
	let example = $state('');
	let exampleFolder = $state('');
	let episodes = $state<EpisodeExamples | undefined>(undefined);
	let music = $state<MusicExamples | undefined>(undefined);
	let exampleError = $state('');
	let loaded = $state(false);
	let busy = $state(false);
	let cleaning = $state(false);
	let error = $state('');
	let loadError = $state('');
	let ask = 0;
	// What the server holds now, to tell changes and to put them back.
	let saved = $state('');
	// The deleted-file choices as the page opened: switching one to Look for them again says what happens to files already missing.
	let opened = $state<FileRules | null>(null);
	const nowLooking = (k: 'movies' | 'episodes' | 'tracks') => !!opened && deletedChoice(fr, k) === 'look_again' && deletedChoice(opened, k) !== 'look_again';
	const snapshot = () => JSON.stringify({ ns, fr });
	const dirty = $derived(loaded && !!saved && snapshot() !== saved);
	function discard() {
		const v = JSON.parse(saved);
		ns = v.ns;
		fr = v.fr;
	}

	async function load() {
		loaded = false;
		loadError = '';
		try {
			const [n, f] = await Promise.all([api.get<NamingView>('/settings/naming'), api.get<FileRules>('/settings/files')]);
			ns = n.naming;
			mergedNote = mergeNote(n.naming);
			words = n.words;
			example = n.example;
			exampleFolder = n.example_folder;
			episodes = n.example_episodes;
			music = n.example_music;
			fr = f;
			opened = { ...f };
			saved = snapshot();
		} catch (e) {
			loadError = message(e);
		} finally {
			loaded = true;
		}
	}
	onMount(load);

	// Shows and music now follow the movie colon and character rules. When their saved
	// rules differed, say once which old values the next save replaces.
	let mergedNote = $state('');
	function mergeNote(n: NamingSettings): string {
		const name = (list: [string, string][], v: string) => list.find(([k]) => k === v)?.[1] ?? v;
		const old: string[] = [];
		for (const [kind, colon, illegal] of [[t('arrapi.seerr.shows'), n.show_colon, n.show_illegal], [t('arrapi.seerr.music'), n.music_colon, n.music_illegal]] as const) {
			if (colon && colon !== n.colon) old.push(`${kind}: ${name(colonChoices, colon)}`);
			if (illegal && illegal !== n.illegal) old.push(`${kind}: ${name(illegalChoices, illegal)}`);
		}
		return old.length ? t('settings.naming.mergedNote', { old: old.join(' · ') }) : '';
	}

	// The live example: what the patterns on screen would name a sample movie. Nothing is saved.
	$effect(() => {
		if (!loaded || loadError) return;
		const body = {
			file_pattern: ns.file_pattern,
			folder_pattern: ns.folder_pattern,
			colon: ns.colon,
			illegal: ns.illegal,
			rename_on_import: ns.rename_on_import,
			group_by_genre: ns.group_by_genre ?? false,
			group_by_letter: ns.group_by_letter ?? false,
			show_group_by_letter: ns.show_group_by_letter ?? false,
			letter_keep_articles: ns.letter_keep_articles ?? false,
			show_colon: ns.colon,
			show_illegal: ns.illegal,
			music_colon: ns.colon,
			music_illegal: ns.illegal,
			title_language: ns.title_language ?? '',
			show_folder_pattern: ns.show_folder_pattern,
			season_folders: ns.season_folders,
			season_folder_pattern: ns.season_folder_pattern,
			specials_folder: ns.specials_folder,
			episode_pattern: ns.episode_pattern,
			daily_pattern: ns.daily_pattern,
			anime_pattern: ns.anime_pattern,
			multi_episode_style: ns.multi_episode_style,
			air_date_style: ns.air_date_style,
			absolute_digits: Number(ns.absolute_digits) || undefined,
			artist_folder_pattern: ns.artist_folder_pattern,
			album_folder_pattern: ns.album_folder_pattern,
			track_pattern: ns.track_pattern,
			multi_disc_track_pattern: ns.multi_disc_track_pattern,
			disc_folders: ns.disc_folders,
			disc_folder_pattern: ns.disc_folder_pattern
		};
		const mine = ++ask;
		const timer = setTimeout(async () => {
			try {
				const r = await api.post<{ example: string; example_folder: string; example_episodes?: EpisodeExamples; example_music?: MusicExamples }>(
					'/settings/naming/example',
					body
				);
				if (mine !== ask) return;
				example = r.example;
				exampleFolder = r.example_folder;
				episodes = r.example_episodes;
				music = r.example_music;
				exampleError = '';
			} catch (e) {
				if (mine === ask) exampleError = message(e);
			}
		}, 250);
		return () => clearTimeout(timer);
	});

	async function save(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		const days = Number(fr.holding_days);
		const floor = Number(fr.min_free_mb);
		if (!Number.isInteger(days) || days < 0) {
			error = t('settings.naming.useDays');
			return;
		}
		if (!Number.isFinite(floor) || floor < 100) {
			error = t('settings.naming.keepFree');
			return;
		}
		const scanLimit = Number(ns.adopt_scan_limit);
		if (!Number.isInteger(scanLimit) || scanLimit < 10 || scanLimit > 100000) {
			error = t('settings.naming.useRange');
			return;
		}
		const musicLimit = Number(ns.music_adopt_scan_limit ?? 50);
		if (!Number.isInteger(musicLimit) || musicLimit < 10 || musicLimit > 100000) {
			error = t('settings.naming.useRange');
			return;
		}
		busy = true;
		try {
			const n = await api.put<NamingView>('/settings/naming', { ...ns, adopt_scan_limit: scanLimit, music_adopt_scan_limit: musicLimit, show_colon: ns.colon, music_colon: ns.colon, show_illegal: ns.illegal, music_illegal: ns.illegal });
			ns = n.naming;
			mergedNote = mergeNote(n.naming);
			fr = await api.put<FileRules>('/settings/files', { holding_days: days, delete_at_once: fr.delete_at_once, min_free_mb: floor, skip_free_space_check: fr.skip_free_space_check, unkeep_deleted_movies: fr.unkeep_deleted_movies, unkeep_deleted_episodes: fr.unkeep_deleted_episodes, look_again_deleted_movies: fr.look_again_deleted_movies, look_again_deleted_episodes: fr.look_again_deleted_episodes, unkeep_deleted_tracks: fr.unkeep_deleted_tracks, look_again_deleted_tracks: fr.look_again_deleted_tracks, id_files: fr.id_files });
			saved = snapshot();
			toasts.push(t('settings.naming.saved'), 'ok');
		} catch (err) {
			error = message(err);
		} finally {
			busy = false;
		}
	}

	async function cleanNow() {
		cleaning = true;
		try {
			await api.post('/holding/clean');
			toasts.push(
				fr.holding_days > 0 ? t('settings.naming.removingHeld') : t('settings.naming.nothingRemoved'),
				'info', { body: fr.holding_days > 0 ? t('settings.naming.olderThan', { n: fr.holding_days }) : t('settings.naming.keptUntil') }
			);
		} catch (e) {
			toasts.push(t('settings.naming.cleanFailed'), 'fail', { body: message(e) });
		} finally {
			cleaning = false;
		}
	}

	// Names each media server reads ids and editions from (the TRaSH guides' styles).
	const tail = ' [{quality_full}][{audio} {audio_channels}][{hdr_type}][{video_codec}]-{group}';
	const serverStyles: Record<string, { folder: string; file: string; show: string; episode: string }> = {
		Plex: {
			folder: '{title} ({year}) {tmdb-{tmdb}}',
			file: '{title} ({year}) {tmdb-{tmdb}} - {edition-{edition}}' + tail,
			show: '{title} ({year}) {tvdb-{tvdb}}',
			episode: '{title} ({year}) - {episode} - {episode_title}' + tail
		},
		Jellyfin: {
			folder: '{title} ({year}) [tmdbid-{tmdb}]',
			file: '{title} ({year}) [tmdbid-{tmdb}] - {{edition}}' + tail,
			show: '{title} ({year}) [tvdbid-{tvdb}]',
			episode: '{title} ({year}) - {episode} - {episode_title}' + tail
		},
		Emby: {
			folder: '{title} ({year}) [tmdb-{tmdb}]',
			file: '{title} ({year}) [tmdb-{tmdb}] - {edition-{edition}}' + tail,
			show: '{title} ({year}) [tvdb-{tvdb}]',
			episode: '{title} ({year}) - {episode} - {episode_title}' + tail
		}
	};
	function useServerStyle(name: string) {
		const st = serverStyles[name];
		ns.folder_pattern = st.folder;
		ns.file_pattern = st.file;
		ns.show_folder_pattern = st.show;
		ns.episode_pattern = st.episode;
	}

	type PatternKey = 'file_pattern' | 'folder_pattern' | 'show_folder_pattern' | 'season_folder_pattern' | 'episode_pattern' | 'specials_folder' | 'daily_pattern' | 'anime_pattern' | 'artist_folder_pattern' | 'album_folder_pattern' | 'track_pattern' | 'multi_disc_track_pattern' | 'disc_folder_pattern';
	type WordList = 'movie' | 'show' | 'music';
	// The word lists add to the pattern whose "?" opened them last (the main file pattern until then).
	let wordTarget = $state<Record<WordList, PatternKey>>({ movie: 'file_pattern', show: 'episode_pattern', music: 'track_pattern' });
	let wordLists = $state<Record<WordList, HTMLDetailsElement | undefined>>({ movie: undefined, show: undefined, music: undefined });
	function addWord(list: WordList, w: string) {
		const target = wordTarget[list];
		const cur = ns[target] ?? '';
		ns[target] = cur + (cur && !cur.endsWith(' ') ? ' ' : '') + `{${w}}`;
	}
	function openWords(list: WordList, target: PatternKey) {
		wordTarget[list] = target;
		const el = wordLists[list];
		if (!el) return;
		el.open = true;
		el.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
		el.querySelector('summary')?.focus({ preventScroll: true });
	}
	// The folder part of a sample path, when the server does not send it on its own.
	const head = (path: string | undefined, parts: number) => (path ? path.split('/').slice(0, parts).join('/') : '');
	const seeError = $derived(exampleError ? t('settings.naming.seeError') : '');
</script>

<svelte:head><title>{t('core.settings.naming.label')} · HolyArrs</title></svelte:head>

<PageHeader title={t('core.settings.naming.label')} />

<!-- A pattern box with its "?" (opens the words list for that pattern) and the live example of what it makes, right under it. -->
{#snippet pattern(id: string, key: PatternKey, list: WordList, ex: string, disabled: boolean)}
	{@const tid = id === 'file-pattern' ? 'naming-example' : id === 'episode-pattern' ? 'episode-examples' : id === 'track-pattern' ? 'music-examples' : `${id}-example`}
	<div class="pat">
		<div class="pat-box">
			<input {id} class="input mono" bind:value={ns[key]} autocomplete="off" spellcheck="false" {disabled} aria-describedby="{id}-example" />
			<button type="button" class="pat-help" aria-label={t('settings.naming.words')} title={t('settings.naming.words')} onclick={() => openWords(list, key)} data-testid="{id}-help"><span aria-hidden="true">?</span></button>
		</div>
		<div class="pat-ex" id="{id}-example" aria-live="polite" data-testid={tid}>
			{#if id === 'file-pattern' && exampleError}
				<p class="form-error" role="alert">{exampleError}</p>
			{:else if ex}
				<span class="mono path">{ex}</span>
				{#if id === 'track-pattern' && !exampleError && music?.various}<span class="mono path">{music.various}</span>{/if}
			{/if}
		</div>
	</div>
{/snippet}

<!-- Takes the hint's place right after Look for them again is picked: files already marked missing need the disk check. -->
{#snippet earlier(k: 'movies' | 'episodes' | 'tracks')}
	{#if nowLooking(k)}<span class="hint" role="status" data-testid="deleted-earlier-{k}">{t('settings.naming.deletedEarlier')} <a href={to('/settings/library-folders')}>{t('settings.naming.deletedEarlierLink')}</a></span>{/if}
{/snippet}

{#if !loaded}
	<SkSettings rows={4} />
{:else if loadError}
	<LoadError hasData={false} message={loadError} onretry={load} />
{:else}
	<form class="sc-form stack" id="naming-form" onsubmit={save} aria-label={t('settings.naming.title')}>
		<SettingsCard id="where-files-go" title={t('settings.naming.where')} advancedName={t('settings.naming.whereAdvanced')}>
			{#if mergedNote}<p class="hint" role="status" data-testid="naming-merged-note">{mergedNote}</p>{/if}
			<Field id="holding-days" label={t('settings.naming.holdingDays')} unit={t('health.unit.days')}>
				<input id="holding-days" class="input narrow" type="number" min="0" max="3650" bind:value={fr.holding_days} />
				<span class="hint" title={t('settings.naming.holdingTitle')}>{t('settings.naming.holdingHint')}</span>
			</Field>
			<label class="checkline">
				<input id="delete-at-once" type="checkbox" bind:checked={fr.delete_at_once} />
				<span><b>{t('settings.naming.deleteAtOnce')}</b><br /><span class="hint">{t('settings.naming.deleteAtOnceHint')}</span></span>
			</label>
			<!-- A file deleted outside HolyArrs: leave it, stop looking (the old apps' "unmonitor deleted"), or look for it again. -->
			<Field id="deleted-movies" label={t('settings.naming.deletedMovies')} hint={nowLooking('movies') ? undefined : t('settings.naming.deletedHint')}>
				<select id="deleted-movies" class="input" value={deletedChoice(fr, 'movies')} onchange={(e) => (fr = withDeletedChoice(fr, 'movies', e.currentTarget.value as DeletedChoice))}>
					{#each deletedChoices as [v, label] (v)}<option value={v}>{label}</option>{/each}
				</select>
				{@render earlier('movies')}
			</Field>
			<Field id="deleted-episodes" label={t('settings.naming.deletedEpisodes')} hint={nowLooking('episodes') ? undefined : t('settings.naming.deletedHint')}>
				<select id="deleted-episodes" class="input" value={deletedChoice(fr, 'episodes')} onchange={(e) => (fr = withDeletedChoice(fr, 'episodes', e.currentTarget.value as DeletedChoice))}>
					{#each deletedChoices as [v, label] (v)}<option value={v}>{label}</option>{/each}
				</select>
				{@render earlier('episodes')}
			</Field>
			<Field id="deleted-tracks" label={t('settings.naming.deletedTracks')} hint={nowLooking('tracks') ? undefined : t('settings.naming.deletedHint')}>
				<select id="deleted-tracks" class="input" value={deletedChoice(fr, 'tracks')} onchange={(e) => (fr = withDeletedChoice(fr, 'tracks', e.currentTarget.value as DeletedChoice))}>
					{#each deletedChoices as [v, label] (v)}<option value={v}>{label}</option>{/each}
				</select>
				{@render earlier('tracks')}
			</Field>
			<Field id="id-files" label={t('settings.naming.idFiles')} hint={t('settings.naming.idFilesHint')}>
				<select id="id-files" class="input" bind:value={fr.id_files}>
					<option value="off">{t('settings.naming.idFilesOff')}</option>
					<option value="plex">{t('settings.naming.idFilesPlex')}</option>
					<option value="nfo">{t('settings.naming.idFilesNfo')}</option>
					<option value="both">{t('settings.naming.idFilesBoth')}</option>
				</select>
			</Field>
			{#snippet advanced()}
			<Field id="min-free" label={t('settings.naming.minFree')} hint={t('settings.naming.minFreeHint')} unit={t('health.unit.mb')}>
				<input id="min-free" class="input narrow" type="number" min="100" bind:value={fr.min_free_mb} />
			</Field>
			<Field id="colon" label={t('settings.naming.colon')} hint={t('settings.naming.colonHint')}>
				<select id="colon" class="input" bind:value={ns.colon}>
					{#each colonChoices as [v, label] (v)}<option value={v}>{label}</option>{/each}
				</select>
			</Field>
			<Field id="illegal" label={t('settings.naming.illegal')} hint={t('settings.naming.illegalHint')}>
				<select id="illegal" class="input" bind:value={ns.illegal}>
					{#each illegalChoices as [v, label] (v)}<option value={v}>{label}</option>{/each}
				</select>
			</Field>
			{/snippet}
		</SettingsCard>

		<SettingsCard id="movie-names" title={t('settings.naming.movieNames')}>
			<div class="server-styles" data-testid="server-styles">
				<p class="small"><b>{t('settings.naming.serverStyle')}</b></p>
				<div class="row">
					{#each Object.keys(serverStyles) as name (name)}
						<Button variant="secondary" type="button" onclick={() => useServerStyle(name)}>{name}</Button>
					{/each}
				</div>
				<p class="hint">{t('settings.naming.serverStyleHint')}</p>
			</div>
			<Field id="file-pattern" label={t('settings.naming.filePattern')} hint={t('settings.naming.filePatternHint')}>
				{@render pattern('file-pattern', 'file_pattern', 'movie', exampleError ? '' : `${exampleFolder}/${example}`, false)}
			</Field>
			<Field id="folder-pattern" label={t('settings.naming.folderPattern')} hint={t('settings.naming.folderPatternHint')}>
				{@render pattern('folder-pattern', 'folder_pattern', 'movie', exampleError ? '' : exampleFolder, false)}
			</Field>
			<label class="checkline" data-testid="group-by-genre">
				<input id="group-by-genre" type="checkbox" bind:checked={ns.group_by_genre} onchange={() => ns.group_by_genre && (ns.group_by_letter = false)} />
				<span><b>{t('settings.naming.groupByGenre')}</b><br /><span class="hint">{t('settings.naming.groupByGenreHint')} {t('settings.naming.groupFlatNote')}</span></span>
			</label>
			<label class="checkline" data-testid="group-by-letter">
				<input id="group-by-letter" type="checkbox" checked={ns.group_by_letter || ns.show_group_by_letter} onchange={(e) => { const on = e.currentTarget.checked; ns.group_by_letter = on; ns.show_group_by_letter = on; if (on) ns.group_by_genre = false; }} />
				<span><b>{t('settings.naming.groupByLetter')}</b><br /><span class="hint">{t('settings.naming.groupByLetterHint')}</span></span>
			</label>
			<label class="checkline" data-testid="keep-articles">
				<input id="keep-articles" type="checkbox" bind:checked={ns.letter_keep_articles} disabled={!ns.group_by_letter && !ns.show_group_by_letter} />
				<span><b>{t('settings.naming.keepArticles')}</b><br /><span class="hint">{t('settings.naming.keepArticlesHint')}</span></span>
			</label>
			<Field id="title-language" label={t('settings.naming.titleLanguage')} hint={t('settings.naming.titleLanguageHint')}>
				<select id="title-language" class="input" bind:value={ns.title_language}>
					<option value="">{t('settings.naming.titleLanguageDefault')}</option>
					{#each LOCALES.filter((l) => l.code !== 'en') as l (l.code)}<option value={l.code}>{l.name}</option>{/each}
				</select>
			</Field>
			<details class="words" bind:this={wordLists.movie}>
				<summary class="small">{t('settings.naming.words')}</summary>
				<dl>
					{#each Object.entries(words)
						.filter(([w]) => !showWords.includes(w) && !musicWords.includes(w))
						.sort() as [w, about] (w)}
						<dt>
							<Button variant="plain" class="mono" type="button" onclick={() => addWord('movie', w)} aria-label={t('settings.naming.addToFile', { word: '{' + w + '}' })}>{'{'}{w}{'}'}</Button>
						</dt>
						<dd class="small muted">{about}</dd>
					{/each}
				</dl>
			</details>
		</SettingsCard>

		<SettingsCard id="show-names" title={t('settings.naming.showNames')} advancedName={t('settings.naming.showNamesAdvanced')}>
			<Field id="show-folder-pattern" label={t('settings.naming.showFolder')} hint={t('settings.naming.showFolderHint')}>
				{@render pattern('show-folder-pattern', 'show_folder_pattern', 'show', seeError || episodes?.show_folder || head(episodes?.episode, 1), false)}
			</Field>
			<label class="checkline">
				<input id="season-folders" type="checkbox" bind:checked={ns.season_folders} />
				<span><b>{t('settings.naming.seasonFolders')}</b></span>
			</label>
			<Field id="season-folder-pattern" label={t('settings.naming.seasonPattern')}>
				{@render pattern('season-folder-pattern', 'season_folder_pattern', 'show', seeError || head(episodes?.episode, 2), !ns.season_folders)}
				<span class="hint">{t('settings.naming.seasonPatternHint')}</span>
			</Field>
			<Field id="episode-pattern" label={t('settings.naming.episodePattern')}>
				{@render pattern('episode-pattern', 'episode_pattern', 'show', seeError || episodes?.episode || '', false)}
				<span class="hint">{t('settings.naming.episodePatternHint')}</span>
			</Field>
			<details class="words" bind:this={wordLists.show}>
				<summary class="small">{t('settings.naming.wordsEpisodes')}</summary>
				<dl>
					{#each Object.entries(words)
						.filter(([w]) => showWords.includes(w) || ['title', 'sort_title', 'title_year', 'sort_title_year', 'title_first', 'year', 'quality', 'audio', 'hdr', 'group', 'release', 'release_torrent'].includes(w))
						.sort() as [w, about] (w)}
						<dt>
							<Button variant="plain" class="mono" type="button" onclick={() => addWord('show', w)} aria-label={t('settings.naming.addToEpisode', { word: '{' + w + '}' })}
								>{'{'}{w}{'}'}</Button>
						</dt>
						<dd class="small muted">{about}</dd>
					{/each}
				</dl>
			</details>
			{#snippet advanced()}
			<Field id="specials-folder" label={t('settings.naming.specials')} hint={t('settings.naming.specialsHint')}>
				{@render pattern('specials-folder', 'specials_folder', 'show', seeError || episodes?.special || '', !ns.season_folders)}
			</Field>
			<Field id="daily-pattern" label={t('settings.naming.daily')} hint={t('settings.naming.dailyHint')}>
				{@render pattern('daily-pattern', 'daily_pattern', 'show', seeError || episodes?.daily || '', false)}
			</Field>
			<Field id="anime-pattern" label={t('settings.naming.anime')} hint={t('settings.naming.animeHint')}>
				{@render pattern('anime-pattern', 'anime_pattern', 'show', seeError || episodes?.anime || '', false)}
			</Field>
			<Field id="multi-style" label={t('settings.naming.multi')} hint={t('settings.naming.multiHint')}>
				<select id="multi-style" class="input" bind:value={ns.multi_episode_style}>
					{#each multiEpisodeChoices as [v, label] (v)}<option value={v}>{label}</option>{/each}
				</select>
				{#if episodes?.multi && !exampleError}<span class="pat-ex field-ex mono path" data-testid="multi-style-example">{episodes.multi}</span>{/if}
			</Field>
			<Field id="air-date-style" label={t('settings.naming.airDay')} hint={t('settings.naming.airDayHint')}>
				<select id="air-date-style" class="input" bind:value={ns.air_date_style}>
					{#each airDateChoices as [v, label] (v)}<option value={v}>{label}</option>{/each}
				</select>
			</Field>
			<Field id="absolute-digits" label={t('settings.naming.digits')} hint={t('settings.naming.digitsHint')}>
				<select id="absolute-digits" class="input" bind:value={ns.absolute_digits}>
					<option value={2}>2: 07</option>
					<option value={3}>3: 007</option>
					<option value={4}>4: 0007</option>
				</select>
			</Field>
			{/snippet}
		</SettingsCard>

		<div data-testid="music-naming">
			<SettingsCard id="music-names" title={t('settings.naming.musicNames')} advancedName={t('settings.naming.musicNamesAdvanced')}>
				<Field id="artist-folder-pattern" label={t('settings.naming.artistFolder')}>
					{@render pattern('artist-folder-pattern', 'artist_folder_pattern', 'music', seeError || music?.artist_folder || head(music?.track, 1), false)}
					<span class="hint" title={t('settings.naming.artistFolderTitle')}>{t('settings.naming.artistFolderHint')}</span>
				</Field>
				<Field id="album-folder-pattern" label={t('settings.naming.albumFolder')}>
					{@render pattern('album-folder-pattern', 'album_folder_pattern', 'music', seeError || music?.album_folder || head(music?.track, 2), false)}
					<span class="hint">{t('settings.naming.albumFolderHint')}</span>
				</Field>
				<Field id="track-pattern" label={t('settings.naming.trackPattern')}>
					{@render pattern('track-pattern', 'track_pattern', 'music', seeError || music?.track || '', false)}
					<span class="hint">{t('settings.naming.trackPatternHint')}</span>
				</Field>
				<details class="words" bind:this={wordLists.music}>
					<summary class="small">{t('settings.naming.wordsMusic')}</summary>
					<dl>
						{#each Object.entries(words)
							.filter(([w]) => musicWords.includes(w) || ['year', 'edition'].includes(w))
							.sort() as [w, about] (w)}
							<dt>
								<Button variant="plain" class="mono" type="button" onclick={() => addWord('music', w)} aria-label={t('settings.naming.addToTrack', { word: '{' + w + '}' })}
									>{'{'}{w}{'}'}</Button>
							</dt>
							<dd class="small muted">{about}</dd>
						{/each}
					</dl>
				</details>
				{#snippet advanced()}
				<Field id="multi-disc-pattern" label={t('settings.naming.multiDisc')}>
					{@render pattern('multi-disc-pattern', 'multi_disc_track_pattern', 'music', seeError || music?.multi_disc || '', !!ns.disc_folders)}
					<span class="hint">{t('settings.naming.multiDiscHint')}</span>
				</Field>
				<label class="checkline">
					<input id="disc-folders" type="checkbox" bind:checked={ns.disc_folders} />
					<span><b>{t('settings.naming.discFolders')}</b><br /><span class="hint">{t('settings.naming.discFoldersHint')}</span></span>
				</label>
				<Field id="disc-folder-pattern" label={t('settings.naming.discPattern')}>
					{@render pattern('disc-folder-pattern', 'disc_folder_pattern', 'music', seeError || music?.multi_disc || '', !ns.disc_folders)}
					<span class="hint">{t('settings.naming.discPatternHint')}</span>
				</Field>
				<label class="checkline">
					<input id="read-tags" type="checkbox" bind:checked={ns.music_read_tags} />
					<span
						><b>{t('settings.naming.readTags')}</b><br /><span class="hint"
							>{t('settings.naming.readTagsHint')}</span
						></span
					>
				</label>
				{/snippet}
			</SettingsCard>
		</div>

		<SettingsCard id="importing" title={t('settings.naming.importing')}>
			<fieldset class="rename-parts">
				<legend><b>{t('settings.naming.rename')}</b></legend>
				<label class="checkline"><input id="rename-on-import" type="checkbox" bind:checked={ns.rename_on_import} /><span>{t('settings.naming.renameMovies')}</span></label>
				<label class="checkline"><input id="show-rename-on-import" type="checkbox" bind:checked={ns.show_rename_on_import} /><span>{t('settings.naming.renameShows')}</span></label>
				<label class="checkline"><input id="music-rename-on-import" type="checkbox" bind:checked={ns.music_rename_on_import} /><span>{t('settings.naming.renameMusic')}</span></label>
				<span class="hint">{t('settings.naming.renameHint')}</span>
			</fieldset>
		</SettingsCard>

		{#if error}<p class="form-error" role="alert">{error}</p>{/if}
	</form>

	<SettingsCard id="holding-card" title={t('settings.naming.holding')}>
		<div class="srow">
			<div class="txt"><span class="label">{t('settings.naming.clearOld')}</span><span class="hint">{t('settings.naming.clearOldHint')}</span></div>
			<div class="ctl"><Button type="button" onclick={cleanNow} disabled={cleaning} aria-busy={cleaning}>{t('settings.naming.clearNow')}</Button></div>
		</div>
	</SettingsCard>
	<SaveBar {dirty} form="naming-form" saving={busy} disabled={!!exampleError} ondiscard={discard} />
{/if}

<style>
	.stack {
		display: flex;
		flex-direction: column;
	}
	.narrow {
		max-width: 160px;
	}
	/* Pattern box: the "?" sits inside the box at its end; the live example reads right under it. */
	.pat {
		display: grid;
		gap: 4px;
		min-width: 0;
		width: 100%;
	}
	.pat-box {
		position: relative;
		display: flex;
		min-width: 0;
	}
	.pat-box .input {
		flex: 1;
		min-width: 0;
		width: 100%;
		padding-inline-end: 40px;
	}
	.pat-help {
		position: absolute;
		inset-block: 4px;
		inset-inline-end: 4px;
		aspect-ratio: 1;
		display: grid;
		place-items: center;
		padding: 0;
		border: 0;
		border-radius: 6px;
		background: var(--surface-2);
		color: var(--text-muted);
		font: 600 13px/1 var(--font-ui);
		cursor: pointer;
	}
	.pat-help:hover {
		color: var(--text);
		background: var(--surface-3, var(--surface-2));
	}
	.pat-help:focus-visible {
		outline: none;
		box-shadow: var(--focus-ring);
	}
	.pat-ex {
		display: grid;
		gap: 2px;
		min-width: 0;
		color: var(--text-muted);
		font-size: 12.5px;
		line-height: 1.4;
	}
	.pat-ex:empty {
		display: none;
	}
	.pat-ex .form-error {
		margin: 0;
	}
	.path {
		overflow-wrap: anywhere;
	}
	.server-styles .row {
		display: flex;
		flex-wrap: wrap;
		gap: 8px;
		margin: 4px 0;
	}
	.words {
		margin-bottom: var(--s-4);
	}
	.words dl {
		display: grid;
		grid-template-columns: auto minmax(0, 1fr);
		gap: var(--s-1) var(--s-3);
		align-items: center;
		margin-top: var(--s-2);
	}
	.words dd {
		margin: 0;
	}
	.rename-parts {
		border: 0;
		padding: 0;
		margin: 0;
		min-width: 0;
	}
	.rename-parts .checkline {
		margin-top: var(--s-2);
	}
</style>
