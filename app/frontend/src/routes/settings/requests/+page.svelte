<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { SkSettings } from '#lib/ui/sk/index.ts';
	import Field from '#lib/ui/Field.svelte';
	import PageHeader from '#lib/ui/PageHeader.svelte';
	import SettingsCard from '#lib/ui/SettingsCard.svelte';
	import SaveBar from '#lib/ui/SaveBar.svelte';
	import LoadError from '#lib/ui/LoadError.svelte';
	import { PlexFriends, WetrakrAppCard, QualityLines, StreamingServices, approveChanges, approveRows, type ApproveRow, type ApproveUser, type AskSettings, type QualityLine } from '#lib/requests/index.ts';
	import { onMount } from 'svelte';
	import { to } from '#lib/core/paths.ts';
	import { api } from '#lib/core/api.ts';
	import { plainMessage as message } from '#lib/core/settings.ts';
	import { session } from '#lib/core/session.svelte.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import type { LibraryFolder, PickRulesView } from '#lib/core/types.ts';
	import { StreamingCleanup, grouped } from '#lib/mediafiles/index.ts';

	let settings = $state<AskSettings>({
		movies_per_week: 10,
		shows_per_week: 10,
		music_per_week: 10,
		library_folder_id: 0,
		pick_rules_id: 0,
		search_on_approve: true,
		show_library_folder_id: 0,
		show_pick_rules_id: 0,
		music_library_folder_id: 0,
		music_pick_rules_id: 0,
		four_k_library_folder_id: 0,
		four_k_pick_rules_id: 0,
		show_four_k_library_folder_id: 0,
		show_four_k_pick_rules_id: 0,
		anime_library_folder_id: 0,
		show_anime_library_folder_id: 0,
		anime_pick_rules_id: 0,
		show_anime_pick_rules_id: 0,
		anime_four_k: '',
		show_anime_four_k: '',
		anime_four_k_library_folder_id: 0,
		show_anime_four_k_library_folder_id: 0,
		anime_four_k_pick_rules_id: 0,
		show_anime_four_k_pick_rules_id: 0,
		plex_watchlists: false,
		plex_watchlists_everyone: false,
		plex_watchlist_add: false,
		media_favourites: false,
		plex_friends: false,
		owner_auto_approve: true,
		owner_auto_approve_shows: true,
		streaming_region: '',
		streaming_services: [],
		skip_on_services: false
	});
	// "Approve requests automatically": the owner's switch is a Request setting, everyone else's is their own permission.
	let users = $state<ApproveUser[]>([]);
	let people = $state<ApproveRow[]>([]);
	let savedPeople = $state('[]');
	let folders = $state<LibraryFolder[]>([]);
	let rules = $state<PickRulesView[]>([]);
	let busy = $state(false);
	let error = $state('');
	let loaded = $state(false);
	let loading = $state(false);
	let loadError = $state('');
	let saved = $state('');
	// The library check reads the saved services, so it waits until they are saved.
	const streamingSaved = $derived.by(() => {
		const s: AskSettings | null = saved ? JSON.parse(saved) : null;
		return !!s?.streaming_region && !!s.streaming_services?.length;
	});
	const dirty = $derived(loaded && !!saved && (JSON.stringify(settings) !== saved || JSON.stringify(people) !== savedPeople));

	const movieFolders = $derived(folders.filter((f) => f.kind === 'movie'));
	const movieRules = $derived(rules.filter((r) => !r.kinds.length || r.kinds.includes('movie')));
	const showFolders = $derived(folders.filter((f) => f.kind === 'show'));
	const showRules = $derived(rules.filter((r) => !r.kinds.length || r.kinds.includes('show')));
	const musicFolders = $derived(folders.filter((f) => f.kind === 'music'));
	const musicRules = $derived(rules.filter((r) => !r.kinds.length || r.kinds.includes('music')));
	// Anime movies and anime shows each have their own folder, quality and 4K choice.
	const animeKinds = $derived([
		{ id: 'ask-anime', title: t('settings.requests.animeMovies'), folders: movieFolders, rules: movieRules, folder: 'anime_library_folder_id', quality: 'anime_pick_rules_id', fourK: 'anime_four_k', fourKFolder: 'anime_four_k_library_folder_id', fourKQuality: 'anime_four_k_pick_rules_id' },
		{ id: 'ask-show-anime', title: t('settings.requests.animeShows'), folders: showFolders, rules: showRules, folder: 'show_anime_library_folder_id', quality: 'show_anime_pick_rules_id', fourK: 'show_anime_four_k', fourKFolder: 'show_anime_four_k_library_folder_id', fourKQuality: 'show_anime_four_k_pick_rules_id' }
	] as const);
	const kinds = $derived([
		{ key: 'movies_per_week', id: 'per-week-movies', label: t('settings.requests.movieReq'), hint: '' },
		{ key: 'shows_per_week', id: 'per-week-shows', label: t('settings.requests.showReq'), hint: t('settings.requests.showReqHint') },
		{ key: 'music_per_week', id: 'per-week-music', label: t('settings.requests.musicReq'), hint: t('settings.requests.musicReqHint') }
	] as const);

	// What people can ask for: each line's name, whether it is shown and its place. Standard and 4K take their Pick rules from the settings above; a line the owner added has its own.
	const lineKinds = $derived([
		{ kind: 'movie', title: t('settings.requests.movieReq'), plain: settings.pick_rules_id, fourK: settings.four_k_pick_rules_id, rules: movieRules, folders: movieFolders },
		{ kind: 'show', title: t('settings.requests.showReq'), plain: settings.show_pick_rules_id, fourK: settings.show_four_k_pick_rules_id, rules: showRules, folders: showFolders }
	] as const);
	function lineHint(l: QualityLine, plain: number, fourK: number): string {
		const own = l.id.startsWith('own-');
		// An owner's line says what its switch says now, before it is saved.
		const extra = own ? l.own_copy : l.extra;
		const id = own ? l.pick_rules_id : l.extra ? fourK : plain;
		const name = id ? (rules.find((r) => r.id === id)?.name ?? '') : t(l.extra ? 'settings.requests.fourKNamedRules' : 'settings.requests.folderQuality');
		const line = t(extra ? 'settings.requests.choiceOwn' : 'settings.requests.choiceMain', { rules: name });
		return l.ready ? line : `${line}. ${t('settings.requests.choiceNotReady')}`;
	}

	async function load() {
		loading = true;
		loadError = '';
		try {
			settings = await api.get<AskSettings>('/settings/asks');
			saved = JSON.stringify(settings);
			await loadPeople().catch(() => {});
		} catch (e) {
			loadError = message(e);
		} finally {
			loaded = true;
			loading = false;
		}
	}

	async function loadPeople() {
		if (!session.can('users')) {
			people = [];
		} else {
			users = (await api.get<{ users: ApproveUser[] }>('/users')).users;
			people = approveRows(users, { movies: settings.owner_auto_approve !== false, shows: settings.owner_auto_approve_shows !== false }, { id: session.s.id, role: session.s.role });
		}
		savedPeople = JSON.stringify(people);
	}

	function setOn(r: ApproveRow, kind: 'movies' | 'shows', on: boolean) {
		r[kind] = on;
		if (!r.owner) return;
		if (kind === 'movies') settings.owner_auto_approve = on;
		else settings.owner_auto_approve_shows = on;
	}

	onMount(async () => {
		await load();
		api
			.get<{ library_folders: LibraryFolder[] }>('/library-folders')
			.then((r) => (folders = r.library_folders))
			.catch(() => {});
		api
			.get<{ pick_rules: PickRulesView[] }>('/pick-rules')
			.then((r) => (rules = r.pick_rules))
			.catch(() => {});
	});

	async function save(e: SubmitEvent) {
		e.preventDefault();
		busy = true;
		error = '';
		try {
			settings = await api.put<AskSettings>('/settings/asks', {
				...settings,
				movies_per_week: Number(settings.movies_per_week),
				shows_per_week: Number(settings.shows_per_week),
				music_per_week: Number(settings.music_per_week)
			});
			saved = JSON.stringify(settings);
			try {
				for (const c of approveChanges(users, JSON.parse(savedPeople), people)) {
					await api.put(`/users/${c.id}`, { perms: c.perms });
				}
			} finally {
				await loadPeople().catch(() => {});
			}
			toasts.push(t('settings.requests.saved'), 'ok');
		} catch (err) {
			error = message(err);
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head><title>{t('core.settings.requests.label')} · HolyArrs</title></svelte:head>

<PageHeader title={t('core.settings.requests.label')} />

{#if !loaded}
	<SkSettings rows={3} />
{:else if !saved}
	<LoadError hasData={false} message={loadError} onretry={load} busy={loading} />
{:else}
	<form class="sc-form" id="wishlist-form" onsubmit={save} aria-label={t('settings.requests.title')}>
		<SettingsCard id="weekly-limits" title={t('settings.requests.weekly')} description={t('settings.requests.weeklyDesc')}>
			<fieldset class="kinds">
				<div class="kind-row">
					{#each kinds as k (k.key)}
						<div class="field">
							<label for={k.id}>{k.label}</label>
							<input id={k.id} class="input narrow" type="number" min="0" max="1000" required bind:value={settings[k.key]} aria-describedby={k.hint ? `${k.id}-hint` : undefined} />
							{#if k.hint}<span id="{k.id}-hint" class="hint">{k.hint}</span>{/if}
						</div>
					{/each}
				</div>
				<span class="hint">
					{t('settings.requests.defaultsA')}
					{#if session.can('users')}<a href={to(`/settings/users`)}>{t('settings.requests.usersAndRoles')}</a>{:else}{t('settings.requests.usersAndRoles')}{/if} {t('settings.requests.defaultsB')}
				</span>
			</fieldset>
		</SettingsCard>
		<SettingsCard id="approved-asks" title={t('settings.requests.approved')} advancedName={t('settings.requests.approvedAdvanced')}>
			<Field id="ask-folder" label={t('settings.requests.movieFolder')}>
				<select id="ask-folder" class="input" bind:value={settings.library_folder_id}>
					<!-- 0 lets the storage groups pick when they hold a folder of the kind, else it is the first folder. -->
					<option value={0}>{grouped(folders, 'movie') ? t('requests.add.autoFolder') : t('settings.requests.firstMovie')}</option>
					{#each movieFolders as f (f.id)}
						<option value={f.id}>{f.label || f.path} ({f.path})</option>
					{/each}
				</select>
			</Field>
			<Field id="ask-show-folder" label={t('settings.requests.showFolder')}>
				<select id="ask-show-folder" class="input" bind:value={settings.show_library_folder_id}>
					<option value={0}>{grouped(folders, 'show') ? t('requests.add.autoFolder') : t('settings.requests.firstShow')}</option>
					{#each showFolders as f (f.id)}
						<option value={f.id}>{f.label || f.path} ({f.path})</option>
					{/each}
				</select>
			</Field>
			<Field id="ask-music-folder" label={t('settings.requests.musicFolder')} hint={t('settings.requests.musicFolderHint')}>
				<select id="ask-music-folder" class="input" bind:value={settings.music_library_folder_id}>
					<option value={0}>{grouped(folders, 'music') ? t('requests.add.autoFolder') : t('settings.requests.firstMusic')}</option>
					{#each musicFolders as f (f.id)}
						<option value={f.id}>{f.label || f.path} ({f.path})</option>
					{/each}
				</select>
			</Field>
			<label class="checkline">
				<input id="search-approved" type="checkbox" bind:checked={settings.search_on_approve} />
				<span><b>{t('settings.requests.search')}</b><br /><span class="hint">{t('settings.requests.searchHint')}</span></span>
			</label>
			{#snippet advanced()}
				<Field id="ask-rules" label={t('settings.requests.movieQuality')} hint={t('settings.requests.movieQualityHint')}>
					<select id="ask-rules" class="input" bind:value={settings.pick_rules_id}>
						<option value={0}>{t('settings.requests.folderQuality')}</option>
						{#each movieRules as r (r.id)}
							<option value={r.id}>{r.name}</option>
						{/each}
					</select>
				</Field>
				<Field id="ask-show-rules" label={t('settings.requests.showQuality')}>
					<select id="ask-show-rules" class="input" bind:value={settings.show_pick_rules_id}>
						<option value={0}>{t('settings.requests.folderQuality')}</option>
						{#each showRules as r (r.id)}
							<option value={r.id}>{r.name}</option>
						{/each}
					</select>
				</Field>
				<Field id="ask-music-rules" label={t('settings.requests.musicQuality')}>
					<select id="ask-music-rules" class="input" bind:value={settings.music_pick_rules_id}>
						<option value={0}>{t('settings.requests.folderQuality')}</option>
						{#each musicRules as r (r.id)}
							<option value={r.id}>{r.name}</option>
						{/each}
					</select>
				</Field>
			{/snippet}
		</SettingsCard>
		<SettingsCard id="approvals" title={t('settings.requests.approvals')}>
			<h3>{t('settings.requests.autoApprove')}</h3>
			{#if people.length}
				{#each people as r (r.id)}
					<div class="approve-row" role="group" aria-label={r.name}>
						<span class="who">{r.name}{#if r.owner}{` · ${t('settings.requests.ownerTag')}`}{/if}</span>
						<span class="kinds">
							<label class="switch q-shown">
								<input type="checkbox" checked={r.movies} disabled={r.locked} onchange={(e) => setOn(r, 'movies', e.currentTarget.checked)} data-testid="auto-approve-{r.id}" />
								<span class="sw" aria-hidden="true"></span>
								<span>{t('requests.lists.movies')}</span>
							</label>
							<label class="switch q-shown">
								<input type="checkbox" checked={r.shows} disabled={r.locked} onchange={(e) => setOn(r, 'shows', e.currentTarget.checked)} data-testid="auto-approve-shows-{r.id}" />
								<span class="sw" aria-hidden="true"></span>
								<span>{t('requests.lists.shows')}</span>
							</label>
						</span>
					</div>
				{/each}
			{:else}
				<div class="approve-row" role="group" aria-label={t('settings.requests.ownerTag')}>
					<span class="who">{t('settings.requests.ownerTag')}</span>
					<span class="kinds">
						<label class="switch q-shown">
							<input type="checkbox" bind:checked={settings.owner_auto_approve} data-testid="auto-approve-owner" />
							<span class="sw" aria-hidden="true"></span>
							<span>{t('requests.lists.movies')}</span>
						</label>
						<label class="switch q-shown">
							<input type="checkbox" bind:checked={settings.owner_auto_approve_shows} data-testid="auto-approve-shows-owner" />
							<span class="sw" aria-hidden="true"></span>
							<span>{t('requests.lists.shows')}</span>
						</label>
					</span>
				</div>
			{/if}
			<p class="hint">{t('settings.requests.autoApproveKinds')}</p>
		</SettingsCard>
		<SettingsCard id="four-k" title={t('settings.requests.fourK')} description={t('settings.requests.fourKDesc')}>
			<Field id="ask-4k-folder" label={t('settings.requests.movieFolder')}>
				<select id="ask-4k-folder" class="input" bind:value={settings.four_k_library_folder_id}>
					<option value={0}>{t('settings.requests.fourKSameFolder')}</option>
					{#each movieFolders as f (f.id)}
						<option value={f.id}>{f.label || f.path} ({f.path})</option>
					{/each}
				</select>
			</Field>
			<Field id="ask-4k-rules" label={t('settings.requests.movieQuality')}>
				<select id="ask-4k-rules" class="input" bind:value={settings.four_k_pick_rules_id}>
					<option value={0}>{t('settings.requests.fourKNamedRules')}</option>
					{#each movieRules as r (r.id)}
						<option value={r.id}>{r.name}</option>
					{/each}
				</select>
			</Field>
			<Field id="ask-show-4k-folder" label={t('settings.requests.showFolder')}>
				<select id="ask-show-4k-folder" class="input" bind:value={settings.show_four_k_library_folder_id}>
					<option value={0}>{t('settings.requests.fourKSameFolder')}</option>
					{#each showFolders as f (f.id)}
						<option value={f.id}>{f.label || f.path} ({f.path})</option>
					{/each}
				</select>
			</Field>
			<Field id="ask-show-4k-rules" label={t('settings.requests.showQuality')}>
				<select id="ask-show-4k-rules" class="input" bind:value={settings.show_four_k_pick_rules_id}>
					<option value={0}>{t('settings.requests.fourKNamedRules')}</option>
					{#each showRules as r (r.id)}
						<option value={r.id}>{r.name}</option>
					{/each}
				</select>
			</Field>
		</SettingsCard>
		<SettingsCard id="anime" title={t('settings.requests.anime')} description={t('settings.requests.animeDesc')}>
			{#each animeKinds as k (k.id)}
				<div class="q-group">
					<h3 class="q-kind">{k.title}</h3>
					<Field id="{k.id}-folder" label={t('settings.requests.animeFolder')}>
						<select id="{k.id}-folder" class="input" bind:value={settings[k.folder]}>
							<option value={0}>{t('settings.requests.fourKSameFolder')}</option>
							{#each k.folders as f (f.id)}<option value={f.id}>{f.label || f.path} ({f.path})</option>{/each}
						</select>
					</Field>
					<Field id="{k.id}-rules" label={t('settings.requests.animeQuality')}>
						<select id="{k.id}-rules" class="input" bind:value={settings[k.quality]}>
							<option value={0}>{t('settings.requests.fourKSameFolder')}</option>
							{#each k.rules as r (r.id)}<option value={r.id}>{r.name}</option>{/each}
						</select>
					</Field>
					<Field id="{k.id}-4k" label={t('settings.requests.animeFourK')}>
						<select id="{k.id}-4k" class="input" bind:value={settings[k.fourK]}>
							<option value="">{t('settings.requests.fourKSameFolder')}</option>
							<option value="on">{t('settings.requests.animeFourKOn')}</option>
							<option value="off">{t('settings.requests.animeFourKOff')}</option>
						</select>
					</Field>
					{#if settings[k.fourK] !== 'off'}
						<Field id="{k.id}-4k-folder" label={t('settings.requests.animeFourKFolder')}>
							<select id="{k.id}-4k-folder" class="input" bind:value={settings[k.fourKFolder]}>
								<option value={0}>{t('settings.requests.fourKSameFolder')}</option>
								{#each k.folders as f (f.id)}<option value={f.id}>{f.label || f.path} ({f.path})</option>{/each}
							</select>
						</Field>
						<Field id="{k.id}-4k-rules" label={t('settings.requests.animeFourKQuality')}>
							<select id="{k.id}-4k-rules" class="input" bind:value={settings[k.fourKQuality]}>
								<option value={0}>{t('settings.requests.fourKSameFolder')}</option>
								{#each k.rules as r (r.id)}<option value={r.id}>{r.name}</option>{/each}
							</select>
						</Field>
					{/if}
				</div>
			{/each}
		</SettingsCard>
		{#if settings.qualities}
			<SettingsCard id="ask-qualities" title={t('settings.requests.choices')} description={t('settings.requests.choicesDesc')}>
				{#each lineKinds as k (k.kind)}
					<div class="q-group">
						<h3>{k.title}</h3>
						<QualityLines bind:lines={settings.qualities[k.kind]} kind={k.kind} rules={k.rules} folders={k.folders} hint={(l) => lineHint(l, k.plain, k.fourK)} />
					</div>
				{/each}
				<label class="checkline">
					<input type="checkbox" bind:checked={settings.pick_many} data-testid="pick-many" />
					<span><b>{t('settings.requests.pickMany')}</b><br /><span class="hint">{t('settings.requests.pickManyHint')}</span></span>
				</label>
			</SettingsCard>
		{/if}
		<SettingsCard id="plex-watchlists" title={t('settings.requests.plex')} description={t('settings.requests.plexDesc')}>
			<label class="checkline">
				<input id="plex-watchlists-on" type="checkbox" bind:checked={settings.plex_watchlists} />
				<span><b>{t('settings.requests.plexOn')}</b><br /><span class="hint">{t('settings.requests.plexOnHint')}</span></span>
			</label>
			<label class="checkline">
				<input id="plex-watchlists-everyone" type="checkbox" bind:checked={settings.plex_watchlists_everyone} disabled={!settings.plex_watchlists} />
				<span><b>{t('settings.requests.plexEveryone')}</b><br /><span class="hint">{t('settings.requests.plexEveryoneHint')}</span></span>
			</label>
			<label class="checkline">
				<input id="plex-watchlist-add" type="checkbox" bind:checked={settings.plex_watchlist_add} data-testid="plex-watchlist-add" />
				<span><b>{t('settings.requests.plexAdd')}</b><br /><span class="hint">{t('settings.requests.plexAddHint')}</span></span>
			</label>
			<label class="checkline">
				<input id="plex-friends" type="checkbox" bind:checked={settings.plex_friends} disabled={!settings.plex_watchlists} data-testid="plex-friends" />
				<span><b>{t('settings.requests.plexFriends')}</b><br /><span class="hint">{t('settings.requests.plexFriendsHint')}</span></span>
			</label>
			<PlexFriends on={!!settings.plex_watchlists && !!settings.plex_friends} />
		</SettingsCard>
		<WetrakrAppCard />
		<SettingsCard id="media-favourites" title={t('settings.requests.favourites')} description={t('settings.requests.favouritesDesc')}>
			<label class="checkline">
				<input id="media-favourites-on" type="checkbox" bind:checked={settings.media_favourites} data-testid="media-favourites" />
				<span><b>{t('settings.requests.favouritesOn')}</b><br /><span class="hint">{t('settings.requests.favouritesOnHint')}</span></span>
			</label>
		</SettingsCard>
		<SettingsCard id="my-streaming" title={t('settings.requests.streaming')} description={t('settings.requests.streamingDesc')}>
			<StreamingServices bind:region={settings.streaming_region} bind:services={settings.streaming_services} bind:skip={settings.skip_on_services} />
			<h3>{t('settings.requests.cleanup')}</h3>
			<p class="hint">{t('settings.requests.cleanupDesc')}</p>
			<StreamingCleanup ready={streamingSaved} {dirty} />
		</SettingsCard>
		{#if error}<p class="form-error" role="alert">{error}</p>{/if}
	</form>
	<SaveBar {dirty} form="wishlist-form" saving={busy} ondiscard={() => ((settings = JSON.parse(saved)), (people = JSON.parse(savedPeople)))} />
{/if}

<style>
	.narrow {
		max-width: 160px;
	}
	.kinds {
		border: 0;
		padding: 0;
		margin: 0 0 var(--s-4);
	}
	/* One block per kind: its heading, its lines and its Add button, so the card draws one divider per kind, not one per line. */
	.q-group {
		display: grid;
		gap: var(--s-2);
		padding-block: var(--s-4);
	}
	.q-shown {
		display: inline-flex;
		align-items: center;
		gap: var(--s-2);
		min-height: 44px;
		font: var(--t-callout);
		white-space: nowrap;
	}
	.approve-row {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		column-gap: var(--s-4);
	}
	/* The three limits on one line, the shared hint under them (side by side the hint squeezed the limits to a letter wide). */
	.kinds {
		display: flex;
		flex-direction: column;
		row-gap: var(--s-3);
	}
	.who {
		flex: 1 1 160px;
		min-width: 0;
		overflow-wrap: anywhere;
		font: var(--t-callout);
	}
	.kind-row {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
		gap: var(--s-3);
	}
	/* Each person's two switches sit side by side at the end of their line. */
	.approve-row .kinds { flex-direction: row; flex-wrap: wrap; column-gap: var(--s-4); margin: 0; }
	/* Anime: on a wide card one kind's boxes pair up, its heading over both. */
	@container settings (min-width: 700px) {
		.q-group:has(> :global(.field) + :global(.field)) { grid-template-columns: repeat(2, minmax(0, 1fr)); column-gap: 12px; row-gap: 0; }
		.q-group > :not(:global(.field)) { grid-column: 1 / -1; }
	}
</style>
